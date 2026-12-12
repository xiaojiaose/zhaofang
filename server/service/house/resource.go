package house

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	auditModel "github.com/flipped-aurora/gin-vue-admin/server/model/audit"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/request"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	"github.com/flipped-aurora/gin-vue-admin/server/model/search"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	auditService "github.com/flipped-aurora/gin-vue-admin/server/service/audit"
	membershipService "github.com/flipped-aurora/gin-vue-admin/server/service/membership"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ResourceService struct{}

func (service *ResourceService) FilterOptions() (list map[string]map[string]string, err error) {
	list = make(map[string]map[string]string)

	list["rentType"] = map[string]string{"1": "整租", "2": "分整租", "3": "合租", "4": "房东房源"}
	list["houseType"] = map[string]string{"1": "1居", "2": "2居", "3": "3居", "4": "4居+", "5": "开间", "6": "主卧", "7": "次卧", "8": "暗间", "9": "房东房源"}

	list["feature"] = map[string]string{"1": "可短租", "2": "包物业", "3": "南北通透", "4": "全南项"}
	list["price"] = map[string]string{"1": "500以下", "2": "500-1000元", "3": "1000-1500元", "4": "1500-2000元", "5": "2000-2500元", "6": "2500-3000元", "7": "3000元以上"}

	return
}

func (service *ResourceService) FilterOptions1() (list []request.RentType, err error) {
	list = append(list,
		request.RentType{
			Name:      "整租",
			HouseType: []string{"1居", "2居", "3居", "4居+", "开间"}, // 可短租，有电梯，可注册办公，密码看房、包物业
			Feature:   []string{"可短租", "包物业", "有电梯", "密码看房", "可办公注册"},
		},
		request.RentType{
			Name:      "分整租",
			HouseType: []string{"1居", "2居", "3居", "4居+"}, // 可短租，有电梯、有原卫、有阳台，有燃气，朝南
			Feature:   []string{"带阳台", "有电梯", "有原卫", "朝南", "有燃气", "可短租"},
		},
		request.RentType{
			Name:      "合租",
			HouseType: []string{"2居", "3居", "4居+"}, // 可短租、有电梯，有独卫，有阳台，可做饭、纯女生
			Feature:   []string{"带阳台", "可短租", "有电梯", "有独卫", "可做饭", "纯女生"},
		},
		request.RentType{
			Name:      "房东房源",
			HouseType: []string{"1居", "2居", "3居", "4居+", "开间"}, // 可短租，有电梯，可注册办公，密码看房、包物业
			Feature:   []string{"可短租", "包物业", "有电梯", "密码看房", "可办公注册"},
		},
	)

	return
}

var priceRanges = map[string][]int{
	"1": {0, 500},
	"2": {500, 1000},
	"3": {1000, 1500},
	"4": {1500, 2000},
	"5": {2000, 2500},
	"6": {2500, 3000},
	"7": {3000, 100000},
}

func (service *ResourceService) GetPriceByOption(key string) []int {
	return priceRanges[key]
}

func (service *ResourceService) CreateOrUpdate(resource *house.Resource, updateRemarks ...bool) (err error) {
	// 房源的"团队房源标识"和默认联系方式都依赖发布人资料，
	// 每次保存前都重新补齐，避免前端漏传或传了旧值。
	if err = service.fillUserRelatedFields(resource); err != nil {
		return err
	}
	var doorNo string
	if resource.BuildingId != "" {
		// 如果接的是字典式楼栋/单元/房号，就在保存前拼出可展示的 DoorNo；
		// 这样前台和搜索索引都能直接复用统一的门牌字段。
		var building house.DictBuilding
		err = global.GVA_DB.Model(&house.DictBuilding{}).Where("building_open_id = ? ", resource.BuildingId).First(&building).Error
		if err != nil {
			global.GVA_LOG.Error(err.Error())
			err = nil
		} else {
			doorNo = building.EncryptBuildingName + "号楼 "
		}
	}

	if resource.UnitId != "" {
		var unit house.DictUnit
		err = global.GVA_DB.Model(&house.DictUnit{}).Where("unit_open_id = ? ", resource.UnitId).First(&unit).Error
		if err != nil {
			global.GVA_LOG.Error(err.Error())
			err = nil
		} else {
			doorNo = doorNo + unit.EncryptUnitName + "单元 "
		}

	}

	if resource.HouseId != "" {
		var house1 house.DictHouse
		err = global.GVA_DB.Model(&house.DictHouse{}).Where("house_open_id = ? ", resource.HouseId).First(&house1).Error
		if err != nil {
			global.GVA_LOG.Error(err.Error())
			err = nil
		} else {
			doorNo = doorNo + house1.EncryptHouseName + "室"
		}
	}

	if doorNo != "" {
		resource.DoorNo = doorNo
	}

	if imgs, ok := resource.Attachments["house"]; ok && len(imgs) > 0 {
		resource.HasPic = true
	}

	now := time.Now()
	resource.UpdatedLastAt = now
	if resource.Status == "" {
		resource.Status = house.ResourceStatusOnShelf
	}
	// 只有新建房源（ID==0）且要上架时才校验额度，编辑已有房源不校验。
	if resource.ID == 0 && resource.Status == house.ResourceStatusOnShelf {
		// 实名校验排在额度校验之前：没实名的人连额度都不该去查，
		// 否则他会先看到"额度不足"，实名之后才发现真正的拦截点是另一个。
		if err = service.ensureIdentityVerified(resource.Owner); err != nil {
			return err
		}
	}

	// R-01：重算到期时间。创建和编辑都算一次，起算点就是这次保存的时间
	// （编辑保存是「更新」，窗口要重新开始）。
	//
	// 只有经纪人房源参与过期；房东直租房源审核通过后长期展示，expires_at 留空。
	if resource.Status == house.ResourceStatusOnShelf && !house.IsLandlordSource(resource.SourceType) {
		expiry := ResourceExpiryService{}
		expiresAt := expiry.CalcExpiresAt(now)
		resource.ExpiresAt = &expiresAt
		if resource.PublishedAt == nil {
			resource.PublishedAt = &now
		}
	}
	newResource := resource.ID == 0
	err = global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		if !newResource {
			// Editing must not restore stale listing or promotion state after an
			// entitlement expiry or another concurrent state transition.
			if err := tx.Model(&house.Resource{}).Where("id = ?", resource.ID).
				Omit("Owner", "SourceType", "LandlordUserID", "Status", "ApprovalStatus", "PublishedAt", "IsPromoted", "PromotedAt", "OffShelfReason", "OffShelfSource", "LandlordPrivatePhone", "Follow", "View", "Shared", "Click").Updates(resource).Error; err != nil {
				return err
			}
			if len(updateRemarks) > 0 && updateRemarks[0] {
				return tx.Model(&house.Resource{}).Where("id = ?", resource.ID).Update("remarks", resource.Remarks).Error
			}
			return nil
		}
		needsSlot := resource.Status == house.ResourceStatusOnShelf && !house.IsLandlordSource(resource.SourceType)
		if needsSlot {
			if e := ensurePublishQuotaTx(tx, resource.Owner, 0); e != nil {
				return e
			}
		}
		if e := tx.Create(resource).Error; e != nil {
			return e
		}

		return nil
	})
	if err == nil {
		if !newResource {
			// The caller's copy can predate a concurrent expiry or promotion change.
			if e := global.GVA_DB.First(resource, resource.ID).Error; e != nil {
				return e
			}
		}

		// 房源库和地图检索都依赖 ES/Zinc 索引，所以每次保存成功后都立即同步搜索索引。
		//
		// 同步失败不再往上抛（§10.1 允许"先提交事务，再通过可靠重试队列补偿"）。
		// 原来抛出去是错的：数据库已经提交了，房源确实保存成功，
		// 而用户看到的是"保存失败"——他会再提交一次，于是多出一套重复房源。
		if e := global.Gva_ResourceSearch.Add(context.Background(), *search.FromDeviceDB(resource)); e != nil {
			indexSync := IndexSyncService{}
			indexSync.Enqueue(resource.ID, search.IndexActionUpsert, e)
			global.GVA_LOG.Error("房源保存后同步索引失败，已入补偿队列",
				zap.Uint("resourceID", resource.ID), zap.Error(e))
		}
	}

	return
}

func ensurePublishQuotaTx(tx *gorm.DB, userID, excludeID uint) error {
	if userID == 0 {
		return errors.New("请先登录")
	}
	var user system.SysUser
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, userID).Error; err != nil {
		return err
	}
	now := time.Now()
	var capacity int64
	if err := tx.Model(&membership.MembershipUserBenefit{}).
		Where("user_id = ? AND entitlement_type = ? AND status = ?", userID, membership.EntitlementPublishSlot, membership.LotStatusActive).
		Where("starts_at <= ? AND (expires_at IS NULL OR expires_at > ?)", now, now).
		Select("COALESCE(SUM(total_amount), 0)").Scan(&capacity).Error; err != nil {
		return err
	}
	var count int64
	query := tx.Model(&house.Resource{}).Scopes(house.ScopeAgentResources).
		Where("owner = ? AND status = ?", userID, house.ResourceStatusOnShelf)
	if excludeID != 0 {
		query = query.Where("id <> ?", excludeID)
	}
	if err := query.Count(&count).Error; err != nil {
		return err
	}
	if count >= capacity {
		return errors.New("可上架房源额度不足")
	}
	return nil
}

// setOnShelfWithQuota serializes the quota check and state transition.
func (service *ResourceService) setOnShelfWithQuota(ids []uint, approval *string) error {
	unique := make(map[uint]struct{}, len(ids))
	for _, id := range ids {
		if id != 0 {
			unique[id] = struct{}{}
		}
	}
	if len(unique) == 0 {
		return errors.New("请选择房源")
	}
	var initial []house.Resource
	if err := global.GVA_DB.Where("id IN ?", ids).Find(&initial).Error; err != nil {
		return err
	}
	if len(initial) != len(unique) {
		return errors.New("部分房源不存在")
	}
	for _, resource := range initial {
		if resource.IsAgentResource() {
			if err := service.ensureIdentityVerified(resource.Owner); err != nil {
				return err
			}
		}
	}
	before := service.statusSnapshot(ids)
	now := time.Now()
	expiresAt := (&ResourceExpiryService{}).CalcExpiresAt(now)
	err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		owners := make([]uint, 0, len(initial))
		originalOwners := make(map[uint]uint, len(initial))
		originalSources := make(map[uint]string, len(initial))
		for _, resource := range initial {
			originalOwners[resource.ID] = resource.Owner
			originalSources[resource.ID] = resource.SourceType
			if resource.IsAgentResource() && resource.Owner != 0 {
				owners = append(owners, resource.Owner)
			}
		}
		if len(owners) > 0 {
			var users []system.SysUser
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id IN ?", owners).Order("id ASC").Find(&users).Error; err != nil {
				return err
			}
		}
		var resources []house.Resource
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id IN ?", ids).
			Order("owner ASC, id ASC").Find(&resources).Error; err != nil {
			return err
		}
		if len(resources) != len(unique) {
			return errors.New("部分房源不存在")
		}
		for _, resource := range resources {
			if originalOwners[resource.ID] != resource.Owner || originalSources[resource.ID] != resource.SourceType {
				return errors.New("房源归属已变化，请重试")
			}
			if resource.SourceType == house.ResourceSourceInviteDraft {
				return errors.New("邀约房源需先由房东授权")
			}
			if resource.IsLandlordResource() && approval == nil && resource.ApprovalStatus != house.ResourceApprovalPassed {
				return errors.New("房东房源需要先通过审核")
			}
			if resource.IsAgentResource() {
				if resource.Status != house.ResourceStatusOnShelf {
					if err := ensurePublishQuotaTx(tx, resource.Owner, resource.ID); err != nil {
						return err
					}
				}

			}
			if resource.Status == house.ResourceStatusOnShelf {
				if approval != nil {
					updates := map[string]interface{}{"approval_status": *approval}
					if *approval == house.ResourceApprovalPassed {
						updates["approval_reject_reason_code"] = ""
						updates["approval_reject_reason_text"] = ""
					}
					if err := tx.Model(&house.Resource{}).Where("id = ?", resource.ID).Updates(updates).Error; err != nil {
						return err
					}
				}
				continue
			}
			updates := map[string]interface{}{"status": house.ResourceStatusOnShelf, "published_at": now, "updated_last_at": now, "off_shelf_reason": ""}
			if resource.IsAgentResource() {
				updates["expires_at"] = expiresAt
			} else {
				updates["expires_at"] = nil
			}
			if approval != nil {
				updates["approval_status"] = *approval
				if *approval == house.ResourceApprovalPassed {
					updates["approval_reject_reason_code"] = ""
					updates["approval_reject_reason_text"] = ""
				}
			}
			if err := tx.Model(&house.Resource{}).Where("id = ?", resource.ID).Updates(updates).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	service.recordStateAudit(ids, before, house.ResourceStatusOnShelf)
	if global.Gva_ResourceSearch != nil {
		_ = service.SyncIndexByIDs(ids)
	}
	return nil
}

func (service *ResourceService) GetInfo(id uint) (resource *house.Resource, err error) {
	err = global.GVA_DB.Model(&house.Resource{}).Where("id = ? ", id).First(&resource).Error

	return
}

func (service *ResourceService) SyncIndexByIDs(ids []uint) error {
	// 任何"先改 DB，再查 Zinc"的链路都可能遇到索引延迟。
	// 这里提供统一的按房源 ID 回写入口，确保状态/团队标识等关键字段能及时落到 Zinc。
	if len(ids) == 0 {
		return nil
	}
	var resources []house.Resource
	if err := global.GVA_DB.Where("id IN ?", ids).Find(&resources).Error; err != nil {
		return err
	}
	// 逐条同步，失败的入队后继续——不能第一条失败就 return。
	// 原来那样写的后果是：批量上架 50 套，第 3 套同步失败，
	// 后面 47 套连尝试都没尝试过，而且没有任何记录说它们被跳过了。
	indexSync := IndexSyncService{}
	var firstErr error
	for _, item := range resources {
		if e := global.Gva_ResourceSearch.Add(context.Background(), *search.FromDeviceDB(&item)); e != nil {
			indexSync.Enqueue(item.ID, search.IndexActionUpsert, e)
			if firstErr == nil {
				firstErr = e
			}
		}
	}
	// 仍然返回错误：调用方会记日志，运维据此知道 Zinc 出问题了。
	// 但房源已经全部入队，不返回也不影响最终一致。
	return firstErr
}

func (service *ResourceService) SyncIndexByOwner(owner uint) error {
	// 用户维度变更（例如找房超市标识）会影响其名下全部房源在地图中的可见性。
	// 该方法用于"按 owner 一次性全量回写索引"。
	if owner == 0 {
		return nil
	}
	var resources []house.Resource
	if err := global.GVA_DB.Where("owner = ?", owner).Find(&resources).Error; err != nil {
		return err
	}
	indexSync := IndexSyncService{}
	var firstErr error
	for _, item := range resources {
		if e := global.Gva_ResourceSearch.Add(context.Background(), *search.FromDeviceDB(&item)); e != nil {
			indexSync.Enqueue(item.ID, search.IndexActionUpsert, e)
			if firstErr == nil {
				firstErr = e
			}
		}
	}
	return firstErr
}

func (service *ResourceService) DelByUser(id, owner uint) (err error) {
	err = global.GVA_DB.Where("id = ? and owner = ?", id, owner).Delete(&house.Resource{}).Error
	if err == nil {

		// 删除是软删（GVA_MODEL 带 DeletedAt），但审计仍然要写：
		// 软删之后这套房源不出现在任何列表里，经纪人只会看到"房源不见了"。
		// 没有审计记录的话，没法回答"是谁删的、什么时候删的"。
		recorder := auditService.RecorderService{}
		recorder.RecordQuietly(auditService.Event{
			EventType:    auditModel.EventResourceDeleted,
			ObjectType:   auditModel.ObjectResource,
			ObjectID:     id,
			OperatorID:   owner,
			OperatorType: auditModel.OperatorAgent,
			Source:       auditModel.SourceAPI,
			AfterState:   "deleted",
			ReasonText:   "经纪人删除房源",
		})
	}
	if err == nil {
		// 删除索引失败要入队，动作是 delete 而不是 upsert——
		// 重试时拿不准该调哪个会把已删除的房源重新写回索引，
		// 搜索里就会出现点进去 404 的结果。
		if e := global.Gva_ResourceSearch.Del(context.Background(), strconv.Itoa(int(id))); e != nil {
			indexSync := IndexSyncService{}
			indexSync.Enqueue(id, search.IndexActionDelete, e)
			global.GVA_LOG.Error("删除房源后删除索引失败，已入补偿队列",
				zap.Uint("resourceID", id), zap.Error(e))
		}
	}

	return
}

func (service *ResourceService) FollowViewClickAdd(id uint, field string) (err error) {
	err = global.GVA_DB.Model(&house.Resource{}).Where("id = ? ", id).UpdateColumn(field, gorm.Expr(fmt.Sprintf("%s + ?", field), 1)).Error
	return
}

func (service *ResourceService) FollowViewClickSub(id uint, field string) (err error) {
	err = global.GVA_DB.Model(&house.Resource{}).Where("id = ? AND "+field+" > 0", id).UpdateColumn(field, gorm.Expr(fmt.Sprintf("%s - ?", field), 1)).Error
	return
}

// SetStateByOwner 是 SetState 的归属收紧版，给小程序端（经纪人/房东自己操作）用。
//
// 后台运营走 SetState：运营要能下架任何人的房源，不受归属限制。
// 这里刻意做成两个方法而不是给 SetState 加一个 userID 参数——
// 加参数的话「传 0 表示不限制」这种约定迟早有人漏掉，
// 而漏掉的后果是鉴权直接失效。
//
// 整批校验、整批执行：只要有一个 ID 不归本人，整批拒绝，不做部分成功。
// 批量上下架是用户的一次操作，部分生效会让前端列表和实际状态对不上。
func (service *ResourceService) SetStateByOwner(userID uint, ids []uint, value string) error {
	if userID == 0 {
		return errors.New("未登录")
	}
	if len(ids) == 0 {
		return errors.New("请选择房源")
	}

	var found []house.Resource
	if err := global.GVA_DB.Where("id in ?", ids).Find(&found).Error; err != nil {
		return err
	}
	allowed := make(map[uint]bool, len(found))
	for _, resource := range found {
		if resource.BelongsToAgent(userID) {
			allowed[resource.ID] = true
		}
	}
	for _, id := range ids {
		if !allowed[id] {
			return errors.New("存在无权操作的房源")
		}
	}

	return service.SetState(ids, value)
}

func (service *ResourceService) SetState(ids []uint, value string) error {
	switch value {
	case house.ResourceStatusOnShelf:
		return service.setOnShelfWithQuota(ids, nil)
	case house.ResourceStatusOffShelf:
		return service.setOffShelf(ids, nil)
	default:
		return errors.New("不支持的房源状态")
	}
}

// setOffShelf updates state and cancels promotion in one transaction.
// Provider unbinding happens after commit and can be retried.
func (service *ResourceService) setOffShelf(ids []uint, approval *string, rejection ...string) error {
	unique := make(map[uint]struct{}, len(ids))
	for _, id := range ids {
		if id != 0 {
			unique[id] = struct{}{}
		}
	}
	if len(unique) == 0 {
		return errors.New("请选择房源")
	}
	before := service.statusSnapshot(ids)
	err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var resources []house.Resource
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id IN ?", ids).Order("owner ASC, id ASC").Find(&resources).Error; err != nil {
			return err
		}
		if len(resources) != len(unique) {
			return errors.New("部分房源不存在")
		}
		for _, resource := range resources {
			updates := map[string]interface{}{"status": house.ResourceStatusOffShelf, "is_promoted": false}
			if approval != nil {
				updates["approval_status"] = *approval
				if *approval == house.ResourceApprovalRejected && len(rejection) == 2 {
					updates["approval_reject_reason_code"] = rejection[0]
					updates["approval_reject_reason_text"] = rejection[1]
				}
			}
			if err := tx.Model(&house.Resource{}).Where("id = ?", resource.ID).Updates(updates).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	virtual := &VirtualNumberService{}
	for _, id := range ids {
		if err := virtual.ReleaseByResource(nil, id, "房源下架"); err != nil {
			global.GVA_LOG.Error("房源下架后虚拟号解绑失败", zap.Error(err))
		}
	}
	service.recordStateAudit(ids, before, house.ResourceStatusOffShelf)
	if global.Gva_ResourceSearch != nil {
		_ = service.SyncIndexByIDs(ids)
	}
	return nil
}

func (service *ResourceService) SetApprovalStatus(ids []uint, approvalStatus string, status string) error {
	return service.SetApprovalStatusWithReason(ids, approvalStatus, status, "", "")
}

func (service *ResourceService) SetApprovalStatusWithReason(ids []uint, approvalStatus string, status string, reasonCode string, reasonText string) error {
	if approvalStatus == house.ResourceApprovalRejected {
		if !house.IsValidRejectReason(reasonCode) {
			return errors.New("请选择有效的驳回原因")
		}
		if reasonCode == house.RejectReasonOther && strings.TrimSpace(reasonText) == "" {
			return errors.New("选择其他原因时请填写补充说明")
		}
	}
	before := service.approvalSnapshot(ids)
	var err error
	switch status {
	case house.ResourceStatusOnShelf:
		err = service.setOnShelfWithQuota(ids, &approvalStatus)
	case house.ResourceStatusOffShelf:
		err = service.setOffShelf(ids, &approvalStatus, reasonCode, reasonText)
	case "":
		updates := map[string]interface{}{"approval_status": approvalStatus}
		if approvalStatus == house.ResourceApprovalRejected {
			updates["approval_reject_reason_code"] = reasonCode
			updates["approval_reject_reason_text"] = reasonText
		} else if approvalStatus == house.ResourceApprovalPassed {
			updates["approval_reject_reason_code"] = ""
			updates["approval_reject_reason_text"] = ""
		}
		err = global.GVA_DB.Model(&house.Resource{}).Where("id IN ?", ids).Updates(updates).Error
		if err == nil && global.Gva_ResourceSearch != nil {
			_ = service.SyncIndexByIDs(ids)
		}
	default:
		return errors.New("不支持的房源状态")
	}
	if err != nil {
		return err
	}
	service.recordApprovalAudit(ids, before, approvalStatus, reasonCode, reasonText)
	return nil
}

func (service *ResourceService) GetListByIds(ids []uint) (resources []*house.Resource, err error) {
	err = global.GVA_DB.Model(&house.Resource{}).Where("id in ?", ids).Order("updated_last_at desc").Find(&resources).Error
	return
}

func (service *ResourceService) GetListByIdsSafe(ids []uint, status string, allowTeam bool) (resources []*house.Resource, err error) {
	// 通过搜索引擎拿到 id 后，数据库层再做一次权限和状态兜底过滤，
	// 防止索引延迟导致"已下架/无权限团队房源"被错误返回到小程序。
	if len(ids) == 0 {
		return []*house.Resource{}, nil
	}
	db := global.GVA_DB.Model(&house.Resource{}).Where("id in ?", ids)
	if status != "" {
		db = db.Where("status = ?", status)
	}
	if !allowTeam {
		// 兼容历史数据：老数据可能没有回填 is_team_house，按空值视作非团队房源。
		db = db.Where("(is_team_house = ? OR is_team_house IS NULL)", false)
	}

	var rows []*house.Resource
	if err = db.Find(&rows).Error; err != nil {
		return
	}

	// 回表后按 Zinc 返回的 id 顺序还原，避免数据库 in 查询打乱展示顺序。
	rowMap := make(map[uint]*house.Resource, len(rows))
	for _, row := range rows {
		if row.ApprovalStatus == house.ResourceApprovalRejected || (row.IsLandlordResource() && row.ApprovalStatus != house.ResourceApprovalPassed) {
			continue
		}
		rowMap[row.ID] = row
	}
	resources = make([]*house.Resource, 0, len(rows))
	for _, id := range ids {
		if row, ok := rowMap[id]; ok {
			resources = append(resources, row)
		}
	}
	return
}

func (service *ResourceService) GetPage(xiaoquId, userId uint, appStatus string, status string, info request.PageInfo, order string, desc bool, Other request.SearchOther) (list interface{}, total int64, err error) {
	// 这里是后台和若干业务列表共用的数据库查询入口；
	// ES 地图检索走另一条链路，但"我的房源""后台审核列表"等仍然依赖这里的条件拼装。
	limit := info.PageSize
	offset := info.PageSize * (info.Page - 1)
	db := global.GVA_DB.Model(&house.Resource{})
	var apiList []house.Resource

	if xiaoquId != 0 {
		db = db.Where("xiaoqu_id = ?", xiaoquId)
	}

	if userId != 0 {
		db = db.Where("owner = ?", userId)
	}
	if Other.SourceType != "" {
		db = db.Where("source_type = ?", Other.SourceType)
	}

	switch appStatus {
	case "待审核", "未审核", "pending":
		// Unreviewed records are stored as an empty approval_status; accept
		// NULL as well for legacy rows created before the field was populated.
		db = db.Where("approval_status = ? OR approval_status IS NULL", house.ResourceApprovalNone)
	case "":
		// No approval filter.
	default:
		db = db.Where("approval_status = ?", appStatus)
	}

	if len(status) > 0 {
		db = db.Where("status = ?", status)
	}

	if len(info.Keyword) > 0 {
		db = db.Where("door_no like ?", "%"+info.Keyword+"%")
	}

	if Other.Phone != "" {
		db = db.Where("phone = ?", Other.Phone)
	}
	// 团队房源字段虽然来源于用户标识，但已经冗余到房源表，
	// 所以这里可以直接按房源维度过滤，不需要联表查用户。
	if Other.IsTeamHouse == "true" {
		db = db.Where("is_team_house = ?", true)
	}
	if Other.IsTeamHouse == "false" {
		db = db.Where("is_team_house = ?", false)
	}
	if Other.HouseType != "" {
		db = db.Where("house_type = ?", Other.HouseType)
	}
	if Other.HasCommission == "true" {
		db = db.Where("commission_price > 0")
	}
	switch Other.HasPic {
	case "true", "1":
		db = db.Where("has_pic = ?", true)
	case "false", "0":
		db = db.Where("has_pic = ?", false)
	}
	switch Other.IsPromoted {
	case "true", "1":
		db = db.Where("is_promoted = ?", true)
	case "false", "0":
		db = db.Where("is_promoted = ?", false)
	}

	if Other.RentType != "" {
		db = db.Where("rent_type = ?", Other.RentType)
	}

	if Other.UpdatedAtLast.IsZero() == false && Other.UpdatedAtStart.IsZero() == false {
		db = db.Where("updated_last_at >= ? and updated_last_at < ?", Other.UpdatedAtStart, Other.UpdatedAtLast)
	}

	if Other.Status != "" {
		db = db.Where("status = ?", Other.Status)
	}
	err = db.Count(&total).Error

	if err != nil {
		return apiList, total, err
	} else {
		db = db.Limit(limit).Offset(offset)
		if order != "" {
			OrderStr := order
			if desc {
				OrderStr = order + " desc"
			}
			// 追加 id 作为次级排序键，避免主排序值重复时分页顺序不稳定导致翻页结果重复/漏数据。
			err = db.Order(OrderStr).Order("id desc").Find(&apiList).Error
		} else {
			err = db.Order("id desc").Find(&apiList).Error
		}
	}
	return apiList, total, err
}

func (service *ResourceService) CountOnShelfByUser(userID uint, excludeIDs ...uint) (count int64, err error) {
	// 必须用 ScopeOwnedByAgent 而不是裸的 owner = ?：房东直租房源不占经纪人额度，
	// 只按 owner 过滤的话，一旦有房东直租房源被误写了 owner 就会混进来，
	// 而且不报错、只会让这个经纪人凭空少掉可用额度。
	db := global.GVA_DB.Model(&house.Resource{}).
		Scopes(house.ScopeOwnedByAgent(userID)).
		Where("status = ?", house.ResourceStatusOnShelf)
	if len(excludeIDs) > 0 {
		db = db.Where("id NOT IN ?", excludeIDs)
	}
	err = db.Count(&count).Error
	return
}

func (service *ResourceService) RefreshUserTeamHouses(userID uint, isTeam bool) error {
	// 团队房源虽然来源于用户的找房超市标识，
	// 但最终在房源表上做了冗余存储，方便地图、ES 和后台列表直接查询。
	// 限定经纪人房源：团队房源是经纪人的找房超市标识派生出来的，
	// 房东直租房源不该被打上这个标记。
	if err := global.GVA_DB.Model(&house.Resource{}).
		Scopes(house.ScopeOwnedByAgent(userID)).
		Update("is_team_house", isTeam).Error; err != nil {
		return err
	}
	// 关键修复：用户标识变更后，立即同步其名下全部房源到 Zinc，
	// 避免"DB 已改、索引未改"导致无权限用户仍看到团队房源。
	return service.SyncIndexByOwner(userID)
}

func (service *ResourceService) fillUserRelatedFields(resource *house.Resource) error {
	if resource.Owner == 0 {
		return nil
	}
	var user system.SysUser
	if err := global.GVA_DB.Where("id = ?", resource.Owner).First(&user).Error; err != nil {
		return err
	}
	// 团队房源标识始终以用户资料为准，不信任前端直接传的值。
	resource.IsTeamHouse = user.IsFindHouseSupermarket
	// 联系手机号默认跟随发布人账号，除非业务侧明确覆盖。
	if resource.Phone == "" {
		resource.Phone = user.Phone
	}
	return nil
}

// ensurePublishQuota 校验上架额度（原型 04e）。
//
// 上限来自权益批次（会员额度 + 录房包 + 存量迁移批次之和），
// 不再读 sys_users.publish_quota_total。
// 那个字段现在只剩两个用途：后台展示历史值，和启动时迁成 legacy 批次
// （initialize/migrate_membership_quota.go）。继续读它的话，
// 运营在后台开通会员不会生效，而手工改那个字段又能绕过会员体系。
//
// 判断方式保持不变：在架房源数 vs 总上限。
// 为什么不用批次的 remaining 判断，见 EntitlementService.TotalCapacity 的注释。
func (service *ResourceService) ensurePublishQuota(userID uint, resourceID uint) error {
	if userID == 0 {
		return nil
	}
	entitlement := membershipService.EntitlementService{}
	capacity, err := entitlement.TotalCapacity(userID, membership.EntitlementPublishSlot)
	if err != nil {
		return err
	}
	if capacity <= 0 {
		// 文案保持和切轨前一致：用户看到的原因没有变化——
		// 他确实没有可用的录入额度，不需要知道底层换了数据来源。
		return errors.New("当前账号未开通上架权限")
	}
	// 编辑已上架房源时需要把自己排除掉，否则会把"保存已有房源"误判成超额。
	count, err := service.CountOnShelfByUser(userID, resourceID)
	if err != nil {
		return err
	}
	if int(count) >= capacity {
		return fmt.Errorf("已达到最大上架数量：%d", capacity)
	}
	return nil
}

func (service *ResourceService) GetApprovalPage(xiaoquId, userId uint, appStatus string, info request.PageInfo, order string, desc bool) (list interface{}, total int64, err error) {

	limit := info.PageSize
	offset := info.PageSize * (info.Page - 1)
	db := global.GVA_DB.Model(&house.Resource{})
	var apiList []house.Resource

	if xiaoquId != 0 {
		db = db.Where("xiaoqu_id = ?", xiaoquId)
	}

	if userId != 0 {
		db = db.Where("user_id = ?", userId)
	}

	if len(appStatus) > 0 {
		db = db.Where("approval_status = ?", appStatus)
	}

	err = db.Count(&total).Error

	if err != nil {
		return apiList, total, err
	} else {
		db = db.Limit(limit).Offset(offset)
		if order != "" {
			OrderStr := order
			if desc {
				OrderStr = order + " desc"
			}
			// 追加 id 作为次级排序键，避免主排序值重复时分页顺序不稳定导致翻页结果重复/漏数据。
			err = db.Order(OrderStr).Order("id desc").Find(&apiList).Error
		} else {
			err = db.Order("id desc").Find(&apiList).Error
		}
	}
	return apiList, total, err
}

func (service *ResourceService) RebuildAllResourceIndex(pageSize int) (count int, err error) {
	// 一次性全量重建：用于清理历史脏索引。
	// 按主键分页扫描 DB 全量房源，再逐条 Add 到 Zinc 覆盖旧文档。
	if pageSize <= 0 {
		pageSize = 1000
	}
	var lastID uint
	var firstErr error
	for {
		var rows []house.Resource
		e := global.GVA_DB.
			Model(&house.Resource{}).
			Where("id > ?", lastID).
			Order("id asc").
			Limit(pageSize).
			Find(&rows).Error
		if e != nil {
			return count, e
		}
		if len(rows) == 0 {
			break
		}
		// 全量重建：单条失败入队后继续。中断整个重建代价太大——
		// 几万条房源重建到一半因为一条坏数据停下，前面的工作还得重做。
		indexSync := IndexSyncService{}
		for _, item := range rows {
			lastID = item.ID
			if e := global.Gva_ResourceSearch.Add(context.Background(), *search.FromDeviceDB(&item)); e != nil {
				indexSync.Enqueue(item.ID, search.IndexActionUpsert, e)
				if firstErr == nil {
					firstErr = e
				}
				continue
			}
			count++
		}
		if len(rows) < pageSize {
			break
		}
	}
	return count, firstErr
}
