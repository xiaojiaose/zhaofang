package house

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	auditModel "github.com/flipped-aurora/gin-vue-admin/server/model/audit"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/request"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	response2 "github.com/flipped-aurora/gin-vue-admin/server/model/house/response"
	"github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	auditService "github.com/flipped-aurora/gin-vue-admin/server/service/audit"
	membershipService "github.com/flipped-aurora/gin-vue-admin/server/service/membership"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ContactQuotaService struct{}

// GrantByPhone 后台按手机号给经纪人加直租查看次数。
//
// 额度切到权益批次后，这里必须建批次而不是改 sys_users.contact_view_quota_total：
// 扣次那边已经只读批次了，继续写旧字段的话后台充值会完全不生效，
// 而且不报错——运营以为加上了，经纪人点开还是"次数不足"。
func (service *ContactQuotaService) GrantByPhone(operatorID uint, req request.ContactQuotaCreate) error {
	if req.Amount <= 0 {
		return errors.New("充值次数必须大于 0")
	}
	// 联系方式查看次数挂在用户账号上，而不是挂在某一套房源上。
	// 后台按经纪人手机号加次数，本质上是在给该账号做额度充值。
	var user system.SysUser
	if err := global.GVA_DB.Where("phone = ?", req.UserPhone).First(&user).Error; err != nil {
		return err
	}

	entitlement := membershipService.EntitlementService{}
	var remaining int
	err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		lot := membership.MembershipUserBenefit{
			UserID:          user.ID,
			EntitlementType: membership.EntitlementLandlordContact,
			// 算独立包而不是会员额度：它不随会员到期清零，
			// 会员中心也该把它显示在"独立包剩余"里——
			// 算进会员额度会让用户以为这是套餐送的，续费时才发现对不上。
			SourceKind:        membership.SourceKindPackage,
			SourceProductCode: "admin_grant",
			TotalAmount:       req.Amount,
			StartsAt:          time.Now(),
			// 不设到期时间：切轨前这个额度是永久的，
			// 凭空给后台充值加一个有效期会让已充的次数某天突然消失，
			// 而运营并没有做过这个承诺。要做有效期得先改后台表单。
			Status: membership.LotStatusActive,
		}
		if err := tx.Create(&lot).Error; err != nil {
			return err
		}
		if err := tx.Create(&membership.MembershipUserBenefitRecord{
			UserID: user.ID, EntitlementType: membership.EntitlementLandlordContact,
			EntitlementLotID: lot.ID, Action: "grant", ChangeAmount: req.Amount,
			SourceType: "admin_adjust", OperatorID: operatorID, Remark: req.Remark,
			BalanceAfter: req.Amount, IdempotencyKey: fmt.Sprintf("grant:admin_adjust:%d", lot.ID),
		}).Error; err != nil {
			return err
		}

		var err error
		remaining, err = entitlement.RemainingTx(tx, user.ID, membership.EntitlementLandlordContact)
		if err != nil {
			return err
		}

		return tx.Create(&house.ContactQuotaLog{
			UserID:          user.ID,
			OperatorID:      operatorID,
			UserPhone:       user.Phone,
			Action:          house.ContactQuotaActionGrant,
			ChangeAmount:    req.Amount,
			RemainingAmount: remaining,
			Remark:          req.Remark,
		}).Error
	})
	return err
}

// Consume 查看房东房源联系方式扣一次额度（R-24）。
//
// 额度来自权益批次（会员额度 → 直租查看包 → 存量迁移批次），
// 按 FEFO 顺序扣减，不再读写 sys_users.contact_view_quota_total。
//
// 返回扣减后的剩余次数。
func (service *ContactQuotaService) Consume(userID, resourceID uint, remark string) (int, error) {
	// 房东房源查看联系方式时按“查看一次扣一次”处理，
	// 同时记录消耗流水，方便后台追踪剩余次数和使用次数。
	var user system.SysUser
	entitlement := membershipService.EntitlementService{}
	var remaining int
	// 在事务外取一次时间：事务内多处用到（去重判断、窗口截止时间），
	// 必须是同一个时刻，否则判断用的时间和写入的时间会差出几毫秒。
	now := time.Now()
	err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var resource house.Resource
		if err := tx.Where("id = ?", resourceID).First(&resource).Error; err != nil {
			return err
		}
		// 业务约定：自己查看自己录入的房源不扣次数，也不生成查看记录。
		// 这条豁免只针对经纪人自己录入的房源（找房超市场景）——房东电话是该
		// 经纪人手工填进去的，不该让他花钱看自己填的数据。
		//
		// 房东直租房源（landlord_direct，含邀约授权来的）不适用：产品已确认
		// 所有经纪人统一标准，邀约来这套房源的经纪人也照样扣次，只受 24 小时去重约束。
		// 这里必须显式判断 source_type，不能只靠「房东房源 owner 恒为 0」兜底：
		// 哪天有人给邀约房源写了 owner，豁免就会意外生效。
		if resource.Owner == userID && !house.IsLandlordSource(resource.SourceType) {
			// 不扣次，但仍要返回当前剩余——接口要把这个数字显示给用户。
			var err error
			remaining, err = entitlement.RemainingTx(tx, userID, membership.EntitlementLandlordContact)
			return err
		}

		// 锁住当前用户行，避免并发查看时多次读到同一个剩余额度。
		//
		// 这把锁同时是 R-24 去重的并发保障：双击、重试、并发请求都会在这里
		// 排队，后进来的那个必然看到前一个写下的事件。所以去重查询必须放在
		// 加锁之后——放前面的话两个并发请求会同时查到「没有有效事件」，
		// 各自扣一次。
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", userID).First(&user).Error; err != nil {
			return err
		}

		// R-24：24 小时内重复查看同一套房源，返回原授权、不重复扣次。
		var lastEvent house.ContactEvent
		err := tx.Where("viewer_user_id = ? AND resource_id = ? AND event_type = ?",
			userID, resourceID, house.ContactEventReveal).
			Order("dedupe_until_at desc").
			First(&lastEvent).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		var last *house.ContactEvent
		if err == nil {
			last = &lastEvent
		}
		dedupeUntil := house.CalcDedupeUntil(now)
		if !house.ShouldChargeContactView(last, now) {
			// 命中去重：额度不动，不写额度流水，也不再生成一条查看记录
			// （同一次授权重复查看，后台列表里不该出现两条）。
			var err error
			remaining, err = entitlement.RemainingTx(tx, userID, membership.EntitlementLandlordContact)
			return err
		}

		// 扣批次。放在同一个事务里：扣次和下面的授权事件必须同生同死，
		// 否则会出现"扣了次但没解锁"或"解锁了没扣次"。
		//
		// 幂等键用「用户 + 房源 + 本次去重窗口截止时间」拼：
		// 同一个 24 小时窗口内只会扣一次（上面的 ContactEvent 判断保证），
		// 所以这个键在一个窗口内唯一；下个窗口截止时间变了，能正常再扣。
		// 不用随机值——随机值等于没有幂等，重放会扣两次。
		//
		// DedupeKey 留空：R-24 的去重已经由 ContactEvent 唯一负责。
		// 再往批次流水里写一个去重键，就有两套去重机制，
		// 哪天两边窗口算得不一样，排查会非常痛苦。
		_, err = entitlement.ConsumeOnceTx(tx, membershipService.ConsumeOnceRequest{
			UserID:          userID,
			EntitlementType: membership.EntitlementLandlordContact,
			ResourceID:      resourceID,
			IdempotencyKey: fmt.Sprintf("contact_view:%d:%d:%d",
				userID, resourceID, dedupeUntil.Unix()),
		})
		if errors.Is(err, membershipService.ErrInsufficient) {
			// 文案保持和切轨前完全一致：用户看到的提示没有变化。
			return errors.New("查看次数不足，请联系客服购买")
		}
		if err != nil {
			return err
		}

		remaining, err = entitlement.RemainingTx(tx, userID, membership.EntitlementLandlordContact)
		if err != nil {
			return err
		}

		if err := tx.Create(&house.ContactQuotaLog{
			UserID:            user.ID,
			OperatorID:        userID,
			UserPhone:         user.Phone,
			Action:            house.ContactQuotaActionUse,
			ChangeAmount:      -1,
			UsedAmount:        1,
			RemainingAmount:   remaining,
			Remark:            remark,
			RelatedResourceID: resourceID,
		}).Error; err != nil {
			return err
		}

		// 写授权事件：下一次 24 小时内的查看靠它命中去重，
		// 门牌号是否解锁也查它（扣次时一起解锁）。
		if err := tx.Create(&house.ContactEvent{
			ResourceID:      resourceID,
			ViewerUserID:    userID,
			PublisherUserID: resource.Owner,
			LandlordUserID:  resource.LandlordUserID,
			EventType:       house.ContactEventReveal,
			QuotaCost:       1,
			DedupeUntilAt:   dedupeUntil,
		}).Error; err != nil {
			return err
		}

		// 审计写在同一个事务里：§10.3 要求联系方式授权必须有审计记录。
		//
		// 和上面的 ContactEvent 不重复：那张表是业务状态（当前有没有解锁、
		// 去重窗口到什么时候），会被后续查看覆盖读取；审计是不可变的时间线，
		// 记的是"谁在什么时候花了一次额度看了哪套房"。
		// 对账和投诉处理要的是后者——前者只能看出当前状态。
		recorder := auditService.RecorderService{}
		err = recorder.Record(tx, auditService.Event{
			EventType:    auditModel.EventContactRevealed,
			ObjectType:   auditModel.ObjectResource,
			ObjectID:     resourceID,
			OperatorID:   userID,
			OperatorType: auditModel.OperatorAgent,
			Source:       auditModel.SourceAPI,
			AfterState:   "revealed",
			ReasonText:   remark,
			Detail: map[string]interface{}{
				"quotaCost":       1,
				"remainingAfter":  remaining,
				"publisherUserId": resource.Owner,
				"landlordUserId":  resource.LandlordUserID,
				"dedupeUntilAt":   dedupeUntil,
			},
			OccurredAt: now,
		})
		if err != nil {
			return err
		}

		return service.createLandlordContactViewRecord(tx, userID, resourceID)
	})
	return remaining, err
}

// ActiveContactEvent 取该用户当前对这套房源的有效解锁事件，没有则返回 nil。
//
// 发呼叫 token 时需要它的 ID：把「花了一次额度」和「打了这个电话」串起来，
// 对账时能对上。和 HasUnlockedContact 用同一个窗口判断。
//
// 注意自己的房源没有事件（豁免路径不写），所以这里可能返回 nil 而
// HasUnlockedContact 返回 true——调用方要能接受 contactEventID 为 0。
func (service *ContactQuotaService) ActiveContactEvent(userID, resourceID uint) (*house.ContactEvent, error) {
	if userID == 0 {
		return nil, nil
	}
	var event house.ContactEvent
	err := global.GVA_DB.Where("viewer_user_id = ? AND resource_id = ? AND event_type = ?",
		userID, resourceID, house.ContactEventReveal).
		Order("dedupe_until_at desc").
		First(&event).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if house.ShouldChargeContactView(&event, time.Now()) {
		// 窗口已过，等于没解锁。
		return nil, nil
	}
	return &event, nil
}

// HasUnlockedContact 该用户当前是否已解锁这套房源的联系方式。
//
// 用于门牌号可见性：产品确认门牌号跟联系方式「一起解锁」，
// 未扣次的经纪人门牌号不得进入响应体（不靠前端隐藏）。
//
// 判断依据是去重窗口内有没有有效事件——和扣次用的是同一个窗口，
// 所以「扣过次的 24 小时内能看到门牌号」这件事自动成立，
// 窗口过了门牌号重新上锁，下次查看会重新扣次。
//
// 两种不写事件但应当可见的情况在这里显式放行：
//  1. 经纪人自己录入的房源——门牌号是他自己填的。
//  2. 房东看自己的直租房源。
//
// 两者都走 CanEditBy，和编辑权限同一套判断。
func (service *ContactQuotaService) HasUnlockedContact(userID, resourceID uint) (bool, error) {
	if userID == 0 {
		return false, nil
	}

	var resource house.Resource
	if err := global.GVA_DB.Where("id = ?", resourceID).First(&resource).Error; err != nil {
		return false, err
	}
	// 自己的房源：本来就没扣过次，也不该被挡。
	if resource.BelongsToAgent(userID) {
		return true, nil
	}

	var event house.ContactEvent
	err := global.GVA_DB.Where("viewer_user_id = ? AND resource_id = ? AND event_type = ?",
		userID, resourceID, house.ContactEventReveal).
		Order("dedupe_until_at desc").
		First(&event).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// 复用扣次那边的窗口判断：要扣次说明窗口已过，也就是没解锁。
	return !house.ShouldChargeContactView(&event, time.Now()), nil
}

func (service *ContactQuotaService) GetPage(req request.ContactQuotaSearch) (list []house.ContactQuotaLog, total int64, err error) {
	// 这里返回的是流水列表，不是用户汇总表。
	// 这样后台能同时看到充值记录和使用记录。
	db := global.GVA_DB.Model(&house.ContactQuotaLog{})
	if req.UserPhone != "" {
		db = db.Where("user_phone = ?", req.UserPhone)
	}
	err = db.Count(&total).Error
	if err != nil {
		return
	}
	err = db.Order("id desc").Offset((req.Page - 1) * req.PageSize).Limit(req.PageSize).Find(&list).Error
	return
}

func (service *ContactQuotaService) GetLandlordContactViewPage(req request.LandlordContactViewSearch) (list []response2.LandlordContactViewResponse, total int64, err error) {
	db := global.GVA_DB.Model(&house.LandlordContactView{})
	if req.Status != "" {
		db = db.Where("status = ?", req.Status)
	}
	if req.PublisherPhone != "" {
		db = db.Where("publisher_phone = ?", req.PublisherPhone)
	}
	if req.ViewerPhone != "" {
		db = db.Where("viewer_phone = ?", req.ViewerPhone)
	}
	err = db.Count(&total).Error
	if err != nil {
		return
	}
	var records []house.LandlordContactView
	err = db.Order("id desc").Offset((req.Page - 1) * req.PageSize).Limit(req.PageSize).Find(&records).Error
	if err != nil {
		return
	}
	for _, item := range records {
		list = append(list, response2.LandlordContactViewResponse{
			ID:              item.ID,
			ResourceID:      item.ResourceID,
			Xiaoqu:          item.Xiaoqu,
			DoorNo:          item.DoorNo,
			PublisherUserID: item.PublisherUserID,
			PublisherName:   item.PublisherName,
			PublisherPhone:  item.PublisherPhone,
			ResourceAt:      item.ResourceCreatedAt.Format(time.DateTime),
			ViewerUserID:    item.ViewerUserID,
			ViewerName:      item.ViewerName,
			ViewerPhone:     item.ViewerPhone,
			ViewAt:          item.CreatedAt.Format(time.DateTime),
			Status:          item.Status,
			LastOperateAt:   time.UnixMilli(item.LastOperatedAtUnixMilli).Format(time.DateTime),
		})
	}
	return
}

func (service *ContactQuotaService) UpdateLandlordContactViewStatus(req request.LandlordContactViewAction) error {
	statusMap := map[string]string{
		"processing": house.LandlordViewStatusProcessing,
		"approve":    house.LandlordViewStatusApproved,
		"paid":       house.LandlordViewStatusPaid,
		"reject":     house.LandlordViewStatusRejected,
	}
	status, ok := statusMap[req.Action]
	if !ok {
		return errors.New("不支持的操作")
	}
	return global.GVA_DB.Model(&house.LandlordContactView{}).Where("id = ?", req.ID).Updates(map[string]interface{}{
		"status":                      status,
		"last_operated_at_unix_milli": time.Now().UnixMilli(),
	}).Error
}

func (service *ContactQuotaService) createLandlordContactViewRecord(tx *gorm.DB, viewerID, resourceID uint) error {
	var resource house.Resource
	if err := tx.Where("id = ?", resourceID).First(&resource).Error; err != nil {
		return err
	}
	if !isLandlordResourceForQuota(resource) {
		// 只有房东房源联系方式查看才会进入该记录表。
		return nil
	}
	if resource.IsLandlordResource() && resource.Owner == 0 {
		// New landlord-origin listings have no sys_users publisher. Their
		// contact event already records the landlord separately.
		return nil
	}
	var publisher system.SysUser
	if err := tx.Where("id = ?", resource.Owner).First(&publisher).Error; err != nil {
		return err
	}
	var viewer system.SysUser
	if err := tx.Where("id = ?", viewerID).First(&viewer).Error; err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	return tx.Create(&house.LandlordContactView{
		ResourceID:              resource.ID,
		Xiaoqu:                  resource.Xiaoqu,
		DoorNo:                  resource.DoorNo,
		ResourceCreatedAt:       resource.CreatedAt,
		PublisherUserID:         publisher.ID,
		PublisherName:           preferredUserName(publisher),
		PublisherPhone:          publisher.Phone,
		ViewerUserID:            viewer.ID,
		ViewerName:              preferredUserName(viewer),
		ViewerPhone:             viewer.Phone,
		Status:                  house.LandlordViewStatusPending,
		LastOperatedAtUnixMilli: now,
	}).Error
}

func preferredUserName(user system.SysUser) string {
	if user.WxNickName != "" {
		return user.WxNickName
	}
	if user.NickName != "" {
		return user.NickName
	}
	return user.Username
}

func isLandlordResourceForQuota(resource house.Resource) bool {
	houseType := strings.TrimSpace(resource.HouseType)
	rentType := strings.TrimSpace(resource.RentType)
	return strings.Contains(houseType, "房东房源") || strings.Contains(rentType, "房东房源")
}
