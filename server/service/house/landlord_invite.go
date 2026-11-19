package house

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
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

// CreateInvite 经纪人为一套房源草稿创建邀约，返回邀约和分享 token 明文。
//
// token 只在这次返回里给出，库里存哈希，所以经纪人重新打开页面
// 拿不到旧 token，只能重新发起。这是刻意的：旧 token 不能复用（R-10）。
//
// 允许对同一套房源重复发起（R-14 口径：未过期也可以重新发起），
// 所以这里不做「已有未过期邀约」的拦截。但旧邀约会被置为 cancelled——
// 否则同一套房源会有两个有效 token，房东从哪个进都能授权，
// 而佣金归属要认哪一条就说不清了。
func (service *LandlordInviteService) CreateInvite(inviterUserID, resourceID uint, promiseAccepted bool) (*house.LandlordInvite, string, error) {
	if err := service.checkEligibility(inviterUserID); err != nil {
		return nil, "", err
	}
	if !promiseAccepted {
		return nil, "", errors.New("请先确认真房源承诺")
	}

	var resource house.Resource
	if err := global.GVA_DB.Where("id = ?", resourceID).First(&resource).Error; err != nil {
		return nil, "", err
	}
	// 只能给自己录入的房源发邀约。
	if !resource.BelongsToAgent(inviterUserID) {
		return nil, "", errors.New("无权操作该房源")
	}
	if resource.Status != house.ResourceStatusOffShelf {
		return nil, "", errors.New("只能邀约未上架的房源草稿")
	}

	var invite *house.LandlordInvite
	var token string
	err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var current house.Resource
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, resourceID).Error; err != nil {
			return err
		}
		if !current.BelongsToAgent(inviterUserID) || current.Status != house.ResourceStatusOffShelf {
			return errors.New("只能邀约本人未上架的房源草稿")
		}
		if err := tx.Model(&current).Update("source_type", house.ResourceSourceInviteDraft).Error; err != nil {
			return err
		}
		var err error
		invite, token, err = createInviteTx(tx, inviterUserID, resourceID)
		return err
	})
	if err != nil {
		return nil, "", err
	}
	return invite, token, nil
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

// CreateDraftInvite creates a private draft and its invite in one transaction.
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
	var invite *house.LandlordInvite
	var token string
	err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var xiaoqu system.XiaoQu
		if err := tx.First(&xiaoqu, req.XiaoquID).Error; err != nil {
			return err
		}
		rentType := strings.TrimSpace(req.RentType)
		if rentType == "" {
			rentType = "整租"
		}
		draft := house.Resource{Owner: userID, SourceType: house.ResourceSourceInviteDraft, Status: house.ResourceStatusOffShelf, XiaoquId: xiaoqu.ID, Xiaoqu: xiaoqu.Name, City: xiaoqu.City, Region: xiaoqu.Area, Districts: xiaoqu.Districts, DistrictIds: xiaoqu.DistrictIds, DoorNo: strings.TrimSpace(req.DoorNo), HouseType: strings.TrimSpace(req.HouseType), RentType: rentType, Price: req.Price, Attachments: req.Attachments, HasPic: count > 0}
		if err := tx.Create(&draft).Error; err != nil {
			return err
		}
		var err error
		invite, token, err = createInviteTx(tx, userID, draft.ID)
		return err
	})
	return invite, token, err
}

func createInviteTx(tx *gorm.DB, userID, resourceID uint) (*house.LandlordInvite, string, error) {
	token, hash, err := newShareToken()
	if err != nil {
		return nil, "", err
	}
	now := time.Now()
	invite := &house.LandlordInvite{InviteNo: newInviteNo(now), ResourceID: resourceID, InviterUserID: userID, AgentPromiseAt: &now, Status: house.InviteStatusPendingAuth, ExpiresAt: house.CalcInviteExpiry(now), ShareTokenHash: hash}
	if err := tx.Model(&house.LandlordInvite{}).Where("resource_id = ? AND status = ?", resourceID, house.InviteStatusPendingAuth).Update("status", house.InviteStatusCancelled).Error; err != nil {
		return nil, "", err
	}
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
