package house

import (
	"errors"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	auditModel "github.com/flipped-aurora/gin-vue-admin/server/model/audit"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"github.com/flipped-aurora/gin-vue-admin/server/model/human"
	"github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	auditService "github.com/flipped-aurora/gin-vue-admin/server/service/audit"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 房东端房源管理（原型 17 / 17c / 17d）。
//
// 和经纪人端的区别不只是数据过滤：房东的 userID 是 wx_users.id，
// 所有查询都必须走 ScopeOwnedByLandlord，不能用 owner 字段。
// 调用方必须用 utils.GetLandlordUserID 取 ID，不能用 GetUserID。

type LandlordResourceService struct{}

// MaxLandlordImages 房东最多能传 6 张图（原型 17c）。
const MaxLandlordImages = 6

// LandlordResourceItem 房东房源列表项。
//
// 不直接返回 house.Resource：那个结构体带 Phone、LandlordUserID 这类
// 不该出现在列表响应里的字段，而且房东列表要的是"状态标签"这种
// 前端直接能用的派生值。
type LandlordResourceItem struct {
	ID        uint   `json:"id"`
	Xiaoqu    string `json:"xiaoqu"`
	DoorNo    string `json:"doorNo"`
	HouseType string `json:"houseType"`
	RentType  string `json:"rentType"`
	Price     int    `json:"price"`
	// StateLabel 给前端直接展示的状态：待审核/已上架/已下架/未通过。
	// 房源表上没有单一的状态字段能表达这些，要靠 status + approval_status
	// 组合推导，所以在服务层算好，不让前端各自拼。
	StateLabel        string               `json:"stateLabel"`
	RejectReason      string               `json:"rejectReason"`
	RejectReasonText  string               `json:"rejectReasonText"`
	InviterUserID     uint                 `json:"inviterUserId"`
	InviterName       string               `json:"inviterName"`
	InviterCompany    string               `json:"inviterCompany"`
	InvitedAt         string               `json:"invitedAt"`
	CommissionEnabled bool                 `json:"commissionEnabled"`
	CommissionAmount  int                  `json:"commissionAmount"`
	Attachments       common.AttachmentMap `json:"attachments"`
	UpdatedAt         string               `json:"updatedAt"`
}

// deriveStateLabel 把 status + approval_status 翻译成房东看得懂的状态。
//
// 为什么要推导：房源表用两个字段表达状态——status 管上下架，
// approval_status 管审核结论。房东端的"待审核"是
// 「已下架 + 审核状态为空」这个组合，没有单独的字段。
func deriveStateLabel(status, approvalStatus string) string {
	if status == house.ResourceStatusOnShelf {
		return "已上架"
	}
	switch approvalStatus {
	case house.ResourceApprovalRejected:
		return "未通过"
	case house.ResourceApprovalNone:
		// 下架且没有审核结论 = 刚授权完还没审，或者授权后被打回重审。
		return "待审核"
	default:
		// 审核通过过但现在是下架状态 = 房东或后台主动下架了。
		return "已下架"
	}
}

// GetMyResources 房东的房源列表。
//
// 只返回 source_type = landlord_direct 且 landlord_user_id 匹配的房源。
// 两个条件都要：少了前者会把经纪人录入的房源混进来（如果 owner 恰好
// 等于这个房东的 wx_users.id），少了后者会泄露别人的房源。
func (service *LandlordResourceService) GetMyResources(landlordUserID uint, page, pageSize int) ([]LandlordResourceItem, int64, error) {
	if landlordUserID == 0 {
		return nil, 0, errors.New("请以业主身份登录")
	}
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 10
	}

	db := global.GVA_DB.Model(&house.Resource{}).
		Scopes(house.ScopeOwnedByLandlord(landlordUserID))

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []house.Resource
	err := db.Order("updated_last_at desc, id desc").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&rows).Error
	if err != nil {
		return nil, 0, err
	}

	// 佣金在邀约表上，不在房源表上。一次批量查出来，避免 N+1。
	commissions := service.loadCommissions(rows)
	inviters, err := service.loadInviterDetails(rows)
	if err != nil {
		return nil, 0, err
	}

	list := make([]LandlordResourceItem, 0, len(rows))
	for _, item := range rows {
		entry := LandlordResourceItem{
			ID:          item.ID,
			Xiaoqu:      item.Xiaoqu,
			DoorNo:      item.DoorNo,
			HouseType:   item.HouseType,
			RentType:    item.RentType,
			Price:       item.Price,
			StateLabel:  deriveStateLabel(item.Status, item.ApprovalStatus),
			Attachments: item.Attachments,
			UpdatedAt:   item.UpdatedLastAt.Format(time.DateTime),
		}
		if item.ApprovalStatus == house.ResourceApprovalRejected {
			entry.RejectReason = house.RejectReasonLabel(item.ApprovalRejectReasonCode)
			entry.RejectReasonText = item.ApprovalRejectReasonText
		}
		if c, ok := commissions[item.ID]; ok {
			entry.CommissionEnabled = c.CommissionEnabled
			entry.CommissionAmount = c.CommissionAmount
		}
		if inviter, ok := inviters[item.ID]; ok {
			entry.InviterUserID = inviter.UserID
			entry.InviterName = inviter.Name
			entry.InviterCompany = inviter.Company
			entry.InvitedAt = inviter.InvitedAt.Format(time.DateTime)
		}
		list = append(list, entry)
	}
	return list, total, nil
}

// commissionInfo 佣金的最小投影，只取要用的两个字段。
type commissionInfo struct {
	ResourceID        uint
	CommissionEnabled bool
	CommissionAmount  int
}

// loadCommissions 批量取这批房源的佣金信息。
//
// 一套房源可能有多条邀约（重复发起会作废旧的），
// 所以只取 authorized 那条——它才是生效的授权。
func (service *LandlordResourceService) loadCommissions(rows []house.Resource) map[uint]commissionInfo {
	result := map[uint]commissionInfo{}
	if len(rows) == 0 {
		return result
	}
	ids := make([]uint, 0, len(rows))
	for _, item := range rows {
		ids = append(ids, item.ID)
	}

	var infos []commissionInfo
	err := global.GVA_DB.Model(&house.LandlordInvite{}).
		Select("resource_id, commission_enabled, commission_amount").
		Where("resource_id IN ? AND status = ?", ids, house.InviteStatusAuthorized).
		Scan(&infos).Error
	if err != nil {
		// 佣金查不出来不该让整个列表失败，降级成不展示佣金。
		global.GVA_LOG.Error("房东房源列表查询佣金失败，降级展示")
		return result
	}
	for _, info := range infos {
		result[info.ResourceID] = info
	}
	return result
}

type inviterDetail struct {
	UserID    uint
	Name      string
	Company   string
	InvitedAt time.Time
}

// loadInviterDetails resolves the authorized invitation that created each
// resource, then batches the agent and company lookups for the landlord list.
func (service *LandlordResourceService) loadInviterDetails(rows []house.Resource) (map[uint]inviterDetail, error) {
	result := make(map[uint]inviterDetail)
	if len(rows) == 0 {
		return result, nil
	}
	resourceIDs := make([]uint, 0, len(rows))
	for _, row := range rows {
		resourceIDs = append(resourceIDs, row.ID)
	}
	var invites []house.LandlordInvite
	if err := global.GVA_DB.Where("resource_id IN ? AND status = ?", resourceIDs, house.InviteStatusAuthorized).Find(&invites).Error; err != nil {
		return nil, err
	}
	inviterIDs := make([]uint, 0, len(invites))
	inviteByResource := make(map[uint]house.LandlordInvite, len(invites))
	for _, invite := range invites {
		if invite.InviterUserID == 0 {
			continue
		}
		inviteByResource[invite.ResourceID] = invite
		inviterIDs = append(inviterIDs, invite.InviterUserID)
	}
	inviterIDs = uniqueUint(inviterIDs)
	agents := make(map[uint]system.SysUser, len(inviterIDs))
	if len(inviterIDs) > 0 {
		var users []system.SysUser
		if err := global.GVA_DB.Where("id IN ?", inviterIDs).Find(&users).Error; err != nil {
			return nil, err
		}
		for _, user := range users {
			agents[user.ID] = user
		}
	}
	var members []membership.CompanyMember
	if len(inviterIDs) > 0 {
		if err := global.GVA_DB.Where("user_id IN ?", inviterIDs).Find(&members).Error; err != nil {
			return nil, err
		}
	}
	companyIDs := make([]uint, 0, len(members))
	memberCompany := make(map[uint]uint, len(members))
	for _, member := range members {
		memberCompany[member.UserID] = member.CompanyID
		companyIDs = append(companyIDs, member.CompanyID)
	}
	companyIDs = uniqueUint(companyIDs)
	companies := make(map[uint]membership.Company, len(companyIDs))
	if len(companyIDs) > 0 {
		var rows []membership.Company
		if err := global.GVA_DB.Where("id IN ?", companyIDs).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, company := range rows {
			companies[company.ID] = company
		}
	}
	for resourceID, invite := range inviteByResource {
		user := agents[invite.InviterUserID]
		name := preferredUserName(user)
		companyName := ""
		if companyID, ok := memberCompany[invite.InviterUserID]; ok {
			companyName = companies[companyID].Name
		}
		result[resourceID] = inviterDetail{UserID: invite.InviterUserID, Name: name, Company: companyName, InvitedAt: invite.CreatedAt}
	}
	return result, nil
}

// GetProfile 取房东档案。
//
// 档案是授权时才创建的，所以刚登录但没授权过任何房源的房东查不到——
// 这种情况返回一个零值档案而不是报错：前端要据此展示实名弹层（原型 17b），
// 报错会让它没法区分"没档案"和"查询失败"。
func (service *LandlordResourceService) GetProfile(landlordUserID uint) (*human.LandlordProfile, error) {
	if landlordUserID == 0 {
		return nil, errors.New("请以业主身份登录")
	}
	var profile human.LandlordProfile
	err := global.GVA_DB.Where("wx_user_id = ?", landlordUserID).First(&profile).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &human.LandlordProfile{
			WxUserID:       landlordUserID,
			IdentityStatus: human.IdentityNone,
		}, nil
	}
	if err != nil {
		return nil, err
	}
	return &profile, nil
}

// LandlordEditRequest 房东编辑房源（原型 17c）。
type LandlordEditRequest struct {
	ID    uint `json:"id" binding:"required"`
	Price int  `json:"price"` // 月租金，0 表示不改
	// Attachments 图片，最多 6 张。传 nil 表示不改；
	// 传空 map 表示清空——这两种要区分开，否则房东改价格时会把图删掉。
	Attachments common.AttachmentMap `json:"attachments"`
	// 佣金落在邀约表上，不在房源表。
	CommissionEnabled *bool `json:"commissionEnabled"`
	CommissionAmount  *int  `json:"commissionAmount"`
}

// EditResource 房东编辑自己的房源。
//
// 编辑不改变上下架或审核状态。
func (service *LandlordResourceService) EditResource(landlordUserID uint, req LandlordEditRequest) error {
	if landlordUserID == 0 {
		return errors.New("请以业主身份登录")
	}
	if len(req.Attachments) > 0 {
		total := 0
		for _, arr := range req.Attachments {
			total += len(arr)
		}
		if total > MaxLandlordImages {
			return errors.New("最多上传 6 张图片")
		}
	}
	if req.CommissionAmount != nil && *req.CommissionAmount < 0 {
		return errors.New("佣金金额不能为负")
	}

	now := time.Now()
	err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var resource house.Resource
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&resource, req.ID).Error; err != nil {
			return err
		}
		if !resource.BelongsToLandlord(landlordUserID) {
			return errors.New("无权操作该房源")
		}
		updates := map[string]interface{}{"updated_last_at": now}
		if req.Price > 0 {
			updates["price"] = req.Price
		}
		if req.Attachments != nil {
			updates["attachments"] = req.Attachments
			count := 0
			for _, images := range req.Attachments {
				count += len(images)
			}
			updates["has_pic"] = count > 0
		}
		if err := tx.Model(&house.Resource{}).
			Where("id = ?", req.ID).
			Updates(updates).Error; err != nil {
			return err
		}

		var beforeCommission house.LandlordInvite
		if err := tx.Where("resource_id = ? AND landlord_user_id = ? AND status = ?", req.ID, landlordUserID, house.InviteStatusAuthorized).First(&beforeCommission).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		// 佣金更新到生效中的那条邀约上。
		if req.CommissionEnabled != nil || req.CommissionAmount != nil {
			if beforeCommission.ID == 0 {
				return errors.New("未找到有效的授权佣金记录")
			}
			enabled, amount := beforeCommission.CommissionEnabled, beforeCommission.CommissionAmount
			if req.CommissionEnabled != nil {
				enabled = *req.CommissionEnabled
			}
			if req.CommissionAmount != nil {
				amount = *req.CommissionAmount
			}
			if enabled && amount <= 0 {
				return errors.New("有佣金时请填写佣金金额")
			}
			price := 0
			if enabled {
				price = amount
			}
			if err := tx.Model(&house.Resource{}).Where("id = ?", req.ID).Update("commission_price", price).Error; err != nil {
				return err
			}
			commissionUpdates := map[string]interface{}{}
			if req.CommissionEnabled != nil {
				commissionUpdates["commission_enabled"] = *req.CommissionEnabled
			}
			if req.CommissionAmount != nil {
				commissionUpdates["commission_amount"] = *req.CommissionAmount
			}
			if err := tx.Model(&house.LandlordInvite{}).
				Where("resource_id = ? AND landlord_user_id = ? AND status = ?",
					req.ID, landlordUserID, house.InviteStatusAuthorized).
				Updates(commissionUpdates).Error; err != nil {
				return err
			}
		}
		return (&auditService.RecorderService{}).Record(tx, auditService.Event{
			EventType: auditModel.EventResourceEdited, ObjectType: auditModel.ObjectResource, ObjectID: req.ID,
			OperatorID: landlordUserID, OperatorType: auditModel.OperatorLandlord, Source: auditModel.SourceAPI,
			BeforeState: resource.Status, AfterState: resource.Status,
			Detail: map[string]interface{}{"before": map[string]interface{}{"price": resource.Price, "attachments": resource.Attachments, "commissionEnabled": beforeCommission.CommissionEnabled, "commissionAmount": beforeCommission.CommissionAmount}, "updates": updates, "commissionEnabled": req.CommissionEnabled, "commissionAmount": req.CommissionAmount},
		})
	})
	if err != nil {
		return err
	}
	if err := (&ResourceService{}).SyncIndexByIDs([]uint{req.ID}); err != nil {
		global.GVA_LOG.Error("房东编辑后同步搜索索引失败")
	}
	return nil
}

// LandlordOffShelfRequest 房东下架房源（原型 17d）。
type LandlordOffShelfRequest struct {
	ID uint `json:"id" binding:"required"`
	// RentalPeriod 签约周期，必选（R-09）。
	RentalPeriod string `json:"rentalPeriod" binding:"required"`
	// Source 操作来源：业主自助或客服代办。
	Source string `json:"source"`
}

// LandlordOnShelfRequest 房东重新上架房源。
type LandlordOnShelfRequest struct {
	ID uint `json:"id" binding:"required"`
}

// 下架操作来源。
const (
	OffShelfSourceSelf    = "landlord_self" // 业主自助
	OffShelfSourceSupport = "support"       // 客服代办
)

// IsValidRentalPeriod 签约周期是否合法。
//
// 抽成导出函数是为了能单测：这个值校验失败的后果是 R-09 形同虚设——
// 房东随便传个字符串就能绕过"必须选签约周期"。
func IsValidRentalPeriod(period string) bool {
	switch period {
	case house.RentalPeriodNone, house.RentalPeriodOneMonth,
		house.RentalPeriodTwoMonths, house.RentalPeriodThreeMonths,
		house.RentalPeriodFourMonths, house.RentalPeriodFiveMonths,
		house.RentalPeriodSixMonths, house.RentalPeriodSevenMonths,
		house.RentalPeriodEightMonths, house.RentalPeriodNineMonths,
		house.RentalPeriodTenMonths, house.RentalPeriodElevenMonths,
		house.RentalPeriodUnderYear, house.RentalPeriodOneYear,
		house.RentalPeriodOverYear:
		return true
	default:
		return false
	}
}

// OffShelf 房东下架房源。
//
// 下架后（原型 17d 的四条）：房源移出直租池、虚拟号立即失效、
// 联系方式不再可用、下架记录保留。
//
// 前三条靠这个方法；第四条靠不物理删除——下架只改 status，记录一直在。
func (service *LandlordResourceService) OffShelf(landlordUserID uint, req LandlordOffShelfRequest) error {
	if landlordUserID == 0 {
		return errors.New("请以业主身份登录")
	}
	// 签约周期必须是枚举内的值。只靠 binding:"required" 不够——
	// 那只拦空串，拦不住乱传的字符串。
	if !IsValidRentalPeriod(req.RentalPeriod) {
		return errors.New("请选择有效的签约周期")
	}

	var resource house.Resource
	if err := global.GVA_DB.Where("id = ?", req.ID).First(&resource).Error; err != nil {
		return err
	}
	if !resource.BelongsToLandlord(landlordUserID) {
		return errors.New("无权操作该房源")
	}
	if resource.Status == house.ResourceStatusOffShelf {
		return errors.New("该房源已是下架状态")
	}

	source := req.Source
	if source == "" {
		source = OffShelfSourceSelf
	}

	err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&house.Resource{}).
			// 带状态条件，避免和并发的后台下架互相覆盖。
			Where("id = ? AND status = ?", req.ID, house.ResourceStatusOnShelf).
			Updates(map[string]interface{}{
				"status": house.ResourceStatusOffShelf,
				// 房东主动下架记 rented：原型 17d 的四个周期选项
				// 都是"租出去了"的语境（连"不租了"也是退出出租）。
				"off_shelf_reason": house.OffShelfReasonRented,
				"rental_period":    req.RentalPeriod,
				"off_shelf_source": source,
				"updated_last_at":  time.Now(),
				// 下架即释放推广位，和到期下架同一个口径。
				"is_promoted": false,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return errors.New("房源状态已变更，请刷新后重试")
		}

		// 审计写在事务里：§10.3 要求房源下架必须有审计记录。
		//
		// 这条路径尤其需要——签约周期（rental_period）只存在房源行上，
		// 下次这套房重新上架再下架就会被覆盖。审计里留一份快照，
		// 后台统计"这套房租出去过几次、每次签多久"才有依据。
		recorder := auditService.RecorderService{}
		err := recorder.Record(tx, auditService.Event{
			EventType:    auditModel.EventResourceOffShelf,
			ObjectType:   auditModel.ObjectResource,
			ObjectID:     req.ID,
			OperatorID:   landlordUserID,
			OperatorType: auditModel.OperatorLandlord,
			Source:       auditModel.SourceAPI,
			BeforeState:  house.ResourceStatusOnShelf,
			AfterState:   house.ResourceStatusOffShelf,
			Reason:       house.OffShelfReasonRented,
			ReasonText:   "房东自助下架",
			Detail: map[string]interface{}{
				"rentalPeriod":   req.RentalPeriod,
				"offShelfSource": source,
			},
		})
		if err != nil {
			return err
		}

		// 虚拟号立即失效，挂在同一个事务上——
		// 下架和失效是一个整体，不能出现"下架了但电话还能拨"的中间态。
		virtual := VirtualNumberService{}
		return virtual.ReleaseByResource(tx, req.ID, "房东下架房源")
	})
	if err != nil {
		return err
	}

	resourceService := ResourceService{}
	if err := resourceService.SyncIndexByIDs([]uint{req.ID}); err != nil {
		global.GVA_LOG.Error("房东下架后同步搜索索引失败")
	}
	return nil
}

// OnShelf 房东重新上架自己的房源。
//
// 只有审核通过且当前已下架的房东直租房源可以直接恢复展示。房东直租
// 房源不占经纪人上架额度，也不需要重新审核。
func (service *LandlordResourceService) OnShelf(landlordUserID uint, req LandlordOnShelfRequest) error {
	if landlordUserID == 0 {
		return errors.New("请以业主身份登录")
	}

	var resource house.Resource
	if err := global.GVA_DB.Where("id = ?", req.ID).First(&resource).Error; err != nil {
		return err
	}
	if !resource.BelongsToLandlord(landlordUserID) {
		return errors.New("无权操作该房源")
	}
	if resource.Status == house.ResourceStatusOnShelf {
		return errors.New("该房源已是上架状态")
	}
	if resource.ApprovalStatus != house.ResourceApprovalPassed {
		return errors.New("房源需要先通过审核")
	}

	return (&ResourceService{}).setOnShelfWithQuota([]uint{resource.ID}, nil)
}
