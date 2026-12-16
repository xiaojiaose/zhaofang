package house

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common"
	"github.com/flipped-aurora/gin-vue-admin/server/model/feature"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"github.com/flipped-aurora/gin-vue-admin/server/model/human"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	featureService "github.com/flipped-aurora/gin-vue-admin/server/service/feature"
	humanService "github.com/flipped-aurora/gin-vue-admin/server/service/human"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// R-10 / R-12：邀约的创建和过期。
//
// 授权那半边（房东侧）单独放 landlord_authorization.go，
// 因为它要动 wx_users 和房东档案，关注点不同。

type LandlordInviteService struct{}

func (service *LandlordInviteService) checkEligibility(userID uint) error {
	if userID == 0 {
		return errors.New("未登录")
	}
	if err := (&featureService.SwitchService{}).EnsureEnabled(feature.KeyInviteEnabled); err != nil {
		return err
	}
	var user system.SysUser
	if err := global.GVA_DB.First(&user, userID).Error; err != nil {
		return err
	}
	if !user.CanInviteLandlord {
		return errors.New("未开通邀约资格")
	}
	verified, err := (&humanService.IdentityService{}).IsVerified(userID, human.IdentityTypeAgent)
	if err != nil {
		return err
	}
	if !verified {
		return errors.New("请先完成实名认证")
	}
	return nil
}

type InviteDraftRequest struct {
	XiaoquID        uint                 `json:"xiaoquId"`
	DoorNo          string               `json:"doorNo"`
	HouseType       string               `json:"houseType"`
	RentType        string               `json:"rentType"`
	Price           int                  `json:"price"`
	Attachments     common.AttachmentMap `json:"attachments"`
	PromiseAccepted bool                 `json:"promiseAccepted"`
}

// CreateDraftInvite saves the invited property on the invitation until authorization.
func (service *LandlordInviteService) CreateDraftInvite(userID uint, req InviteDraftRequest) (*house.LandlordInvite, string, error) {
	if err := service.checkEligibility(userID); err != nil {
		return nil, "", err
	}
	if !req.PromiseAccepted {
		return nil, "", errors.New("请先确认真房源承诺")
	}
	if req.XiaoquID == 0 || strings.TrimSpace(req.DoorNo) == "" || strings.TrimSpace(req.HouseType) == "" || req.Price <= 0 {
		return nil, "", errors.New("请填写完整房源信息")
	}
	count := 0
	for _, images := range req.Attachments {
		count += len(images)
	}
	if count > 9 {
		return nil, "", errors.New("邀约房源最多上传9张图片")
	}
	var xiaoqu system.XiaoQu
	if err := global.GVA_DB.First(&xiaoqu, req.XiaoquID).Error; err != nil {
		return nil, "", err
	}
	rentType := strings.TrimSpace(req.RentType)
	if rentType == "" {
		rentType = "整租"
	}
	draft := house.Resource{XiaoquId: xiaoqu.ID, Xiaoqu: xiaoqu.Name, City: xiaoqu.City, Region: xiaoqu.Area, Districts: xiaoqu.Districts, DistrictIds: xiaoqu.DistrictIds, DoorNo: strings.TrimSpace(req.DoorNo), HouseType: strings.TrimSpace(req.HouseType), RentType: rentType, Price: req.Price, Attachments: req.Attachments, HasPic: count > 0}
	snapshot, err := json.Marshal(draft)
	if err != nil {
		return nil, "", err
	}
	var invite *house.LandlordInvite
	var token string
	err = global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var err error
		invite, token, err = createInviteTx(tx, userID, string(snapshot), 0)
		if err != nil {
			return err
		}
		invite.InviteGroupID = invite.ID
		return tx.Model(invite).Update("invite_group_id", invite.ID).Error
	})
	return invite, token, err
}

// Reinvite creates a new link for the same property and invalidates the previous pending link.
func (service *LandlordInviteService) Reinvite(userID, inviteID uint, promiseAccepted bool) (*house.LandlordInvite, string, error) {
	if err := service.checkEligibility(userID); err != nil {
		return nil, "", err
	}
	if !promiseAccepted {
		return nil, "", errors.New("请先确认真房源承诺")
	}
	var invite *house.LandlordInvite
	var token string
	err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var previous house.LandlordInvite
		if err := tx.Where("id = ? AND inviter_user_id = ?", inviteID, userID).First(&previous).Error; err != nil {
			return errors.New("邀约不存在或无权操作")
		}
		groupID := previous.InviteGroupID
		if groupID == 0 {
			groupID = previous.ID
		}
		var root house.LandlordInvite
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND inviter_user_id = ?", groupID, userID).First(&root).Error; err != nil {
			return err
		}
		var authorized house.LandlordInvite
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("(invite_group_id = ? OR id = ?) AND status = ?", groupID, groupID, house.InviteStatusAuthorized).First(&authorized).Error
		if err == nil {
			return errors.New("该邀约已授权，不能重新发起")
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if previous.DraftResource == "" {
			return errors.New("邀约房源信息不存在")
		}
		if err := tx.Model(&house.LandlordInvite{}).Where("(invite_group_id = ? OR id = ?) AND status = ?", groupID, groupID, house.InviteStatusPendingAuth).Update("status", house.InviteStatusCancelled).Error; err != nil {
			return err
		}
		invite, token, err = createInviteTx(tx, userID, previous.DraftResource, groupID)
		return err
	})
	return invite, token, err
}

func createInviteTx(tx *gorm.DB, userID uint, draft string, groupID uint) (*house.LandlordInvite, string, error) {
	token, hash, err := newShareToken()
	if err != nil {
		return nil, "", err
	}
	now := time.Now()
	invite := &house.LandlordInvite{InviteNo: newInviteNo(now), InviteGroupID: groupID, DraftResource: draft, InviterUserID: userID, AgentPromiseAt: &now, Status: house.InviteStatusPendingAuth, ExpiresAt: house.CalcInviteExpiry(now), ShareTokenHash: hash}
	if err := tx.Create(invite).Error; err != nil {
		return nil, "", err
	}
	return invite, token, nil
}

// FindByShareToken 按分享 token 查邀约，用于授权页回显。
//
// 不校验有效期：授权页需要区分「过期了」和「token 不存在」，
// 给用户的提示不一样。有效期判断交给调用方用 CanAuthorize 做。
func (service *LandlordInviteService) FindByShareToken(token string) (*house.LandlordInvite, error) {
	if token == "" {
		return nil, errors.New("邀约链接无效")
	}
	var invite house.LandlordInvite
	err := global.GVA_DB.Where("share_token_hash = ?", hashShareToken(token)).First(&invite).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errors.New("邀约链接无效")
	}
	if err != nil {
		return nil, err
	}
	return &invite, nil
}

// RecordUploadedImage associates an uploaded URL with a still-valid invite.
func (service *LandlordInviteService) RecordUploadedImage(inviteID uint, url string) error {
	if inviteID == 0 || url == "" {
		return errors.New("图片信息无效")
	}
	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var invite house.LandlordInvite
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&invite, inviteID).Error; err != nil {
			return err
		}
		if !house.CanAuthorize(&invite, time.Now()) {
			return errors.New("邀约已失效")
		}
		var urls []string
		if invite.UploadedImages != "" {
			if err := json.Unmarshal([]byte(invite.UploadedImages), &urls); err != nil {
				return err
			}
		}
		urls = append(urls, url)
		data, err := json.Marshal(urls)
		if err != nil {
			return err
		}
		return tx.Model(&invite).Update("uploaded_images", string(data)).Error
	})
}

// CancelInvite 经纪人取消邀约。
func (service *LandlordInviteService) CancelInvite(inviterUserID, inviteID uint) error {
	result := global.GVA_DB.Model(&house.LandlordInvite{}).
		// 带上 inviter 和 status 条件：既做归属校验，
		// 也避免取消已经授权完成的邀约。
		Where("id = ? AND inviter_user_id = ? AND status = ?",
			inviteID, inviterUserID, house.InviteStatusPendingAuth).
		Updates(map[string]interface{}{"status": house.InviteStatusCancelled})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return errors.New("邀约不存在或已不可取消")
	}
	return nil
}

// MarkFailed 把邀约置为失败（角色冲突时用）。
//
// 和 expired 分开是硬要求：数据中心统计「邀约已过期」只算 expired（R-25）。
func (service *LandlordInviteService) MarkFailed(inviteID uint, reason string) error {
	return global.GVA_DB.Model(&house.LandlordInvite{}).
		Where("id = ? AND status = ?", inviteID, house.InviteStatusPendingAuth).
		Updates(map[string]interface{}{
			"status":      house.InviteStatusFailed,
			"fail_reason": reason,
		}).Error
}

// ExpireOverdueInvites 把过期未授权的邀约置为 expired，返回处理条数。
//
// 幂等：条件更新只命中 pending_owner_auth 且已过期的行，
// 重复执行第二次这些行已经是 expired，条件不再匹配。
//
// 注意只改 pending_owner_auth：已授权的邀约即使 expires_at 过了也不能动，
// 它已经是终态，改掉会让房东的授权凭空消失。
func (service *LandlordInviteService) ExpireOverdueInvites() (int64, error) {
	result := global.GVA_DB.Model(&house.LandlordInvite{}).
		Where("status = ?", house.InviteStatusPendingAuth).
		Where("expires_at <= ?", time.Now()).
		Updates(map[string]interface{}{"status": house.InviteStatusExpired})
	return result.RowsAffected, result.Error
}

// newInviteNo 生成对外的邀约编号：INV + 年月日 + 8 位随机。
//
// 不用自增 ID 对外：ID 连续可枚举，别人能从编号推出平台的邀约总量。
// 带日期是为了客服报单号时能快速定位时间范围。
func newInviteNo(now time.Time) string {
	buf := make([]byte, 4)
	if _, err := rand.Read(buf); err != nil {
		// 随机数读取失败时退化成纳秒时间戳，保证编号仍然唯一。
		// 唯一索引会兜住真的撞号。
		return fmt.Sprintf("INV%s%d", now.Format("20060102"), now.UnixNano()%100000000)
	}
	return fmt.Sprintf("INV%s%s", now.Format("20060102"), hex.EncodeToString(buf))
}

// newShareToken 生成分享 token，返回明文和哈希。
func newShareToken() (token, hash string, err error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	token = base64.RawURLEncoding.EncodeToString(buf)
	return token, hashShareToken(token), nil
}

// hashShareToken 对分享 token 取 SHA-256。
// 同 call_token 的理由：token 是 32 字节随机数，不存在字典攻击，
// 用慢哈希只会让每次打开授权页多花时间。
func hashShareToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
