package house

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"github.com/flipped-aurora/gin-vue-admin/server/model/human"
	humanService "github.com/flipped-aurora/gin-vue-admin/server/service/human"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"gorm.io/gorm"
)

// R-10 / R-13：房东授权房源。
//
// 这是邀约流程的终点，也是全链路里最多环节的一个事务：
// 校验 token → 建房东账号（跨表拦冲突）→ 写授权快照 → 改房源归属
// → 转入待审核 → 绑虚拟号。
//
// 放在 service/house 而不是 service/human：它主要动房源和邀约，
// 账号那步委托给 humanService。反过来放会让 service/human 依赖 service/house，
// 而后者已经依赖前者，形成循环。

type LandlordAuthorizationService struct{}

// CanAuthorizeInvite 这条邀约现在能不能授权，给 API 层做展示判断用。
//
// 包了一层而不是让 API 直接调 model 的 CanAuthorize：
// 时间基准统一在服务层取，避免 API 层各自传 time.Now() 造成判断不一致。
func CanAuthorizeInvite(invite *house.LandlordInvite) bool {
	return house.CanAuthorize(invite, time.Now())
}

// AuthorizeRequest 房东在授权页提交的内容。
type AuthorizeRequest struct {
	ShareToken string // 分享 token 明文
	OpenidCode string `json:"openidCode"` // wx.login 返回的登录凭证
	MobileCode string `json:"mobileCode"` // 微信手机号授权凭证
	// 由服务端换取，禁止客户端直接指定身份。
	Openid     string `json:"-"`
	Mobile     string `json:"-"`
	Nickname   string
	Headimgurl string
	Sex        int
	// 房东可改的房源字段
	Price int // 月租金，0 表示不改
	// nil keeps the invited images; an empty map clears them.
	Attachments common.AttachmentMap `json:"attachments"`
	// PublicPhone 对外联系电话。可以和授权手机号不同——
	// 房东可能用自己微信授权，但留家人电话接看房咨询。
	PublicPhone string
	// 佣金（R-13）
	CommissionEnabled bool
	CommissionAmount  int
	// PromiseSnapshot 权利人和房源真实性承诺的快照
	PromiseAccepted bool
	PromiseVersion  string
	PromiseText     string
}

// AuthorizeResult 授权结果，返回给前端展示。
type AuthorizeResult struct {
	InviteNo      string `json:"inviteNo"`
	ResourceID    uint   `json:"resourceId"`
	AuthorizedAt  string `json:"authorizedAt"`
	MaskedPhone   string `json:"maskedPhone"`   // 脱敏后的授权手机号
	VirtualNumber string `json:"virtualNumber"` // 分配到的虚拟号，功能未开时为空
	// LandlordUserID 房东的 wx_users.id，调用方用它签发房东 token。
	LandlordUserID uint `json:"-"`
}

// Authorize 房东授权。
//
// 不可重复提交：授权成功后邀约转 authorized，旧 token 失效。
// 并发提交时第二个会在 CanAuthorize 判断处被挡住（事务里锁了邀约行）。
func (service *LandlordAuthorizationService) Authorize(req AuthorizeRequest) (*AuthorizeResult, error) {
	if req.PromiseAccepted == false {
		// 承诺是必勾项（原型 16c）。不在这里放过，
		// 否则后面没法证明房东确认过权利人身份。
		return nil, errors.New("请先勾选权利人和房源真实性承诺")
	}
	if req.Price < 0 || req.CommissionAmount < 0 || (req.CommissionEnabled && req.CommissionAmount == 0) {
		return nil, errors.New("租金或佣金不合法")
	}
	if req.Attachments != nil {
		count := 0
		for _, images := range req.Attachments {
			count += len(images)
		}
		if count > 9 {
			return nil, errors.New("最多上传 9 张图片")
		}
	}
	if req.PublicPhone == "" {
		req.PublicPhone = req.Mobile
	}

	inviteService := LandlordInviteService{}
	invite, err := inviteService.FindByShareToken(req.ShareToken)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	if !house.CanAuthorize(invite, now) {
		// 区分过期和其他终态，给的提示不一样。
		if invite.Status == house.InviteStatusPendingAuth {
			return nil, errors.New("该邀约已超过 48 小时，请联系经纪人重新发起")
		}
		return nil, errors.New("该邀约已失效")
	}

	// 建号在事务外：它自己有事务，而且角色冲突时要单独把邀约置为 failed，
	// 放在同一个事务里会被回滚掉。
	accountService := humanService.LandlordAccountService{}
	landlord, err := accountService.EnsureLandlord(req.Openid, req.Mobile, req.Nickname, req.Headimgurl, req.Sex)
	if err != nil {
		if errors.Is(err, humanService.ErrRoleConflictAgent) {
			// 角色冲突：邀约置为 failed 而不是 expired。
			// 数据中心统计「邀约已过期」不能把这种算进去（R-25）。
			if markErr := inviteService.MarkFailed(invite.ID, house.InviteFailRoleConflict); markErr != nil {
				global.GVA_LOG.Error("邀约置失败状态出错")
			}
		}
		return nil, err
	}

	result, err := service.commit(invite, landlord, req, now)
	if err != nil {
		return nil, err
	}

	// 绑虚拟号放在事务提交后：它要调外部供应商，
	// 放事务里会让数据库事务等在网络请求上。
	// 绑定失败不影响授权本身——授权已经生效，虚拟号可以后补。
	service.bindVirtualNumber(result, invite.ResourceID, landlord.ID, req.PublicPhone)
	return result, nil
}

// commit 把授权结果落库，一个事务里完成邀约、房源、档案三处写入。
func (service *LandlordAuthorizationService) commit(
	invite *house.LandlordInvite,
	landlord *human.WxUser,
	req AuthorizeRequest,
	now time.Time,
) (*AuthorizeResult, error) {
	key, keyErr := encryptKey()
	// 密钥没配好时不写明文：授权手机号宁可不存，也不能明文落库。
	// 这不阻断授权——授权事实靠邀约状态和时间记录，密文只是留档。
	var authorizedCipher, publicCipher string
	if keyErr == nil {
		if c, err := utils.EncryptPhone(key, req.Mobile); err == nil {
			authorizedCipher = c
		}
		if req.PublicPhone != "" {
			if c, err := utils.EncryptPhone(key, req.PublicPhone); err == nil {
				publicCipher = c
			}
		}
	} else {
		global.GVA_LOG.Error("虚拟号加密密钥未配置，授权手机号不落密文")
	}

	promise, _ := json.Marshal(map[string]interface{}{
		"accepted":   req.PromiseAccepted,
		"version":    req.PromiseVersion,
		"text":       req.PromiseText,
		"acceptedAt": now.Format(time.RFC3339),
	})

	result := &AuthorizeResult{
		InviteNo:       invite.InviteNo,
		ResourceID:     invite.ResourceID,
		AuthorizedAt:   now.Format(time.DateTime),
		MaskedPhone:    house.MaskPhone(req.Mobile),
		LandlordUserID: landlord.ID,
	}

	err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		if req.Attachments != nil {
			var existing house.Resource
			if err := tx.First(&existing, invite.ResourceID).Error; err != nil {
				return err
			}
			allowed := make(map[string]bool)
			for _, images := range existing.Attachments {
				for _, image := range images {
					allowed[image.Url] = true
				}
			}
			var uploads []house.InviteImage
			if err := tx.Where("invite_id = ?", invite.ID).Find(&uploads).Error; err != nil {
				return err
			}
			for _, image := range uploads {
				allowed[image.URL] = true
			}
			for _, images := range req.Attachments {
				for _, image := range images {
					if image.Url == "" || !allowed[image.Url] {
						return errors.New("图片不属于该邀约")
					}
				}
			}
		}
		// 邀约转 authorized。带 status 条件，挡住并发重复提交。
		inviteUpdate := tx.Model(&house.LandlordInvite{}).
			Where("id = ? AND status = ? AND expires_at > ?", invite.ID, house.InviteStatusPendingAuth, time.Now()).
			Updates(map[string]interface{}{
				"status":                  house.InviteStatusAuthorized,
				"landlord_user_id":        landlord.ID,
				"authorized_at":           now,
				"authorized_phone_cipher": authorizedCipher,
				"public_phone_cipher":     publicCipher,
				"commission_enabled":      req.CommissionEnabled,
				"commission_amount":       req.CommissionAmount,
				"promise_snapshot":        string(promise),
			})
		if inviteUpdate.Error != nil {
			return inviteUpdate.Error
		}
		if inviteUpdate.RowsAffected == 0 {
			return errors.New("该邀约已被处理，请勿重复提交")
		}

		// 房源改归属并转入待审核。
		//
		// source_type 置 landlord_direct 是关键：它决定这套房源
		// 不参与 15 天过期、不占邀约经纪人的任何额度。
		// expires_at 置空同理。
		resourceUpdates := map[string]interface{}{
			"source_type":      house.ResourceSourceLandlordDirect,
			"landlord_user_id": landlord.ID,
			// owner 清零：房东提交的房源跟邀约人没有归属关系。
			"owner": 0,
			// 转入待审核：approval_status 空串 + 已下架。
			// 不能直接上架——所有进入公开状态的动作都要过审核（R-06）。
			"approval_status":  house.ResourceApprovalNone,
			"status":           house.ResourceStatusOffShelf,
			"expires_at":       nil,
			"updated_last_at":  now,
			"commission_price": 0,
		}
		if req.CommissionEnabled {
			resourceUpdates["commission_price"] = req.CommissionAmount
		}
		if req.Price > 0 {
			resourceUpdates["price"] = req.Price
		}
		if req.Attachments != nil {
			count := 0
			for _, images := range req.Attachments {
				count += len(images)
			}
			resourceUpdates["attachments"] = req.Attachments
			resourceUpdates["has_pic"] = count > 0
		}
		if err := tx.Model(&house.Resource{}).
			Where("id = ?", invite.ResourceID).
			Updates(resourceUpdates).Error; err != nil {
			return err
		}
		var snapshotResource house.Resource
		if err := tx.First(&snapshotResource, invite.ResourceID).Error; err != nil {
			return err
		}
		snapshot, err := json.Marshal(map[string]interface{}{"price": snapshotResource.Price, "attachments": snapshotResource.Attachments, "commissionEnabled": req.CommissionEnabled, "commissionAmount": req.CommissionAmount})
		if err != nil {
			return err
		}
		if err := tx.Model(&house.LandlordInvite{}).Where("id = ?", invite.ID).Update("authorization_resource_snapshot", string(snapshot)).Error; err != nil {
			return err
		}

		// 房东档案：首次授权时建，之后只补对外电话。
		return service.upsertProfile(tx, landlord.ID, publicCipher, req.PublicPhone, now)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// upsertProfile 建或更新房东档案。
func (service *LandlordAuthorizationService) upsertProfile(
	tx *gorm.DB, wxUserID uint, publicCipher, publicPhone string, now time.Time,
) error {
	var profile human.LandlordProfile
	err := tx.Where("wx_user_id = ?", wxUserID).First(&profile).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return tx.Create(&human.LandlordProfile{
			WxUserID:          wxUserID,
			PublicPhoneCipher: publicCipher,
			PublicPhoneMasked: house.MaskPhone(publicPhone),
			IdentityStatus:    human.IdentityNone,
			FirstAuthorizedAt: &now,
		}).Error
	}
	if err != nil {
		return err
	}
	// 已有档案：只在这次填了对外电话时更新，不要用空值覆盖掉上次填的。
	if publicPhone == "" {
		return nil
	}
	return tx.Model(&human.LandlordProfile{}).
		Where("id = ?", profile.ID).
		Updates(map[string]interface{}{
			"public_phone_cipher": publicCipher,
			"public_phone_masked": house.MaskPhone(publicPhone),
		}).Error
}

// bindVirtualNumber 绑虚拟号，失败只记日志。
//
// 产品口径是"授权后为房源分配虚拟号"，但本期没有供应商，
// 所以这里预期会拿到 ErrProviderNotConfigured——那是正常状态，不记 error。
func (service *LandlordAuthorizationService) bindVirtualNumber(
	result *AuthorizeResult, resourceID, landlordUserID uint, publicPhone string,
) {
	if publicPhone == "" {
		// 没填对外电话就没号可绑。房东可以之后在房源管理里补填。
		return
	}
	virtual := VirtualNumberService{}
	binding, err := virtual.BindResource(resourceID, landlordUserID, publicPhone)
	if err != nil {
		if !errors.Is(err, ErrProviderNotConfigured) {
			global.GVA_LOG.Error("授权后虚拟号绑定失败，可后续补绑")
		}
		return
	}
	result.VirtualNumber = binding.VirtualNumber
}
