package system

import (
	"errors"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/human"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	systemReq "github.com/flipped-aurora/gin-vue-admin/server/model/system/request"
	"github.com/flipped-aurora/gin-vue-admin/server/service/accountidentity"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/silenceper/wechat/v2"
	"github.com/silenceper/wechat/v2/cache"
	miniConfig "github.com/silenceper/wechat/v2/miniprogram/config"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var errLoginAccountNotFound = errors.New("该手机号没有账号，请核对")
var errLoginIdentityConflict = errors.New("手机号或微信已绑定其他账号，请联系客服处理")
var errLoginAccountDisabled = errors.New("您的帐户已冻结或令牌失效")
var errWxLoginTestOpenIDMissing = errors.New("测试账号没有已绑定的微信身份")

type wxLoginAccount struct {
	agent    *system.SysUser
	landlord *human.WxUser
}

// resolveWxOpenID exchanges the existing wx.login code for an OpenID.
var resolveWxOpenID = func(openidCode string) (string, error) {
	cfg := &miniConfig.Config{AppID: global.GVA_CONFIG.System.AppID, AppSecret: global.GVA_CONFIG.System.AppSecret, Cache: cache.NewMemory()}
	result, err := wechat.NewWechat().GetMiniProgram(cfg).GetAuth().Code2Session(openidCode)
	if err != nil || result.OpenID == "" {
		return "", errors.New("微信登录凭证无效")
	}
	return result.OpenID, nil
}

// The getMobile endpoint has always used these WeChat credentials.
var resolveWxMobileSession = func(code string) (string, string, error) {
	cfg := &miniConfig.Config{AppID: global.GVA_CONFIG.System.AppID, AppSecret: global.GVA_CONFIG.System.AppSecret, Cache: cache.NewMemory()}
	result, err := wechat.NewWechat().GetMiniProgram(cfg).GetAuth().Code2Session(code)
	if err != nil || result.OpenID == "" {
		return "", "", errors.New("微信登录凭证无效")
	}
	return result.OpenID, result.SessionKey, nil
}

var decodeWxMobileUserInfo = func(sessionKey, encryptedData, iv string) (*systemReq.UserInfo, error) {
	var info systemReq.UserInfo
	if err := utils.DecryptWXData(sessionKey, encryptedData, iv, &info); err != nil {
		return nil, err
	}
	return &info, nil
}

var resolveWxMobilePhone = func(code string) (string, error) {
	token, err := GetAccessToken(global.GVA_CONFIG.System.AppID, global.GVA_CONFIG.System.AppSecret)
	if err != nil || token == "" {
		return "", errors.New("获取微信凭证失败")
	}
	phone, err := GetPhoneNumber(token, code)
	if err != nil || phone == "" {
		return "", errors.New("获取微信手机号失败")
	}
	return phone, nil
}

// An existing OpenID login keeps the old shortcut that does not exchange a
// paid phone code. Conflicts across both account tables must still fail.
func findWxLoginAccountByOpenID(openid string) (*wxLoginAccount, error) {
	var agents []system.SysUser
	if err := global.GVA_DB.Where("openid = ?", openid).Limit(2).Find(&agents).Error; err != nil {
		return nil, err
	}
	var landlords []human.WxUser
	if err := global.GVA_DB.Where("openid = ?", openid).Limit(2).Find(&landlords).Error; err != nil {
		return nil, err
	}
	if len(agents) > 1 || len(landlords) > 1 || (len(agents) > 0 && len(landlords) > 0) {
		return nil, errLoginIdentityConflict
	}
	if len(agents) == 1 {
		if agents[0].Phone == "" {
			if agents[0].Openid != openid {
				return nil, errLoginIdentityConflict
			}
			if agents[0].Enable == 2 {
				return nil, errLoginAccountDisabled
			}
			return &wxLoginAccount{agent: &agents[0]}, nil
		}
		return resolveWxLoginAccount(openid, agents[0].Phone, false)
	}
	if len(landlords) == 1 {
		return resolveWxLoginAccount(openid, landlords[0].Mobile, false)
	}
	return nil, nil
}

// findWxLoginAccountByStoredMobile is used only by the local Apifox test-code
// path. It requires exactly one existing account with an already-bound OpenID,
// then delegates normal identity conflict and enabled checks to
// findWxLoginAccount. It never creates or binds a new identity.
func findWxLoginAccountByStoredMobile(mobile string) (*wxLoginAccount, error) {
	account, err := findWxLoginAccountByMobile(mobile)
	if err != nil {
		return nil, err
	}
	openid := ""
	if account.agent != nil {
		openid = account.agent.Openid
	} else {
		openid = account.landlord.Openid
	}
	if openid == "" {
		return nil, errWxLoginTestOpenIDMissing
	}
	return findWxLoginAccount(openid, mobile)
}

// SMS selects the agent account without changing its WeChat binding. A
// landlord account still requires its matching WeChat identity.
func findWxSMSLoginAccount(openid, mobile string) (*wxLoginAccount, error) {
	account, err := findWxLoginAccountByMobile(mobile)
	if err != nil {
		return nil, err
	}
	if account.landlord != nil {
		return findWxLoginAccount(openid, mobile)
	}
	if account.agent.Enable == 2 {
		return nil, errLoginAccountDisabled
	}
	return account, nil
}

func findWxLoginAccountByMobile(mobile string) (*wxLoginAccount, error) {
	var agents []system.SysUser
	if err := global.GVA_DB.Where("phone = ?", mobile).Limit(2).Find(&agents).Error; err != nil {
		return nil, err
	}
	var landlords []human.WxUser
	if err := global.GVA_DB.Where("mobile = ?", mobile).Limit(2).Find(&landlords).Error; err != nil {
		return nil, err
	}
	if len(agents) > 1 || len(landlords) > 1 || (len(agents) > 0 && len(landlords) > 0) {
		return nil, errLoginIdentityConflict
	}
	if len(agents) == 1 {
		return &wxLoginAccount{agent: &agents[0]}, nil
	}
	if len(landlords) == 1 {
		return &wxLoginAccount{landlord: &landlords[0]}, nil
	}
	return nil, errLoginAccountNotFound
}

// findWxLoginAccount checks both identifiers in both tables before changing a
// binding. It never creates an account; landlord creation is invite-only.
func findWxLoginAccount(openid, mobile string) (*wxLoginAccount, error) {
	return resolveWxLoginAccount(openid, mobile, true)
}

// OpenID-only login must recheck the existing binding without restoring it
// if it was removed between the lookup and the locked identity check.
func resolveWxLoginAccount(openid, mobile string, allowFirstBinding bool) (*wxLoginAccount, error) {
	if openid == "" || mobile == "" {
		return nil, errors.New("微信身份信息不完整")
	}
	var result wxLoginAccount
	err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		if err := accountidentity.Lock(tx, mobile, openid); err != nil {
			return err
		}
		var agents []system.SysUser
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("phone = ? OR (openid = ? AND openid <> '')", mobile, openid).Limit(2).Find(&agents).Error; err != nil {
			return err
		}
		var landlords []human.WxUser
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("mobile = ? OR (openid = ? AND openid <> '')", mobile, openid).Limit(2).Find(&landlords).Error; err != nil {
			return err
		}
		if len(agents) > 1 || len(landlords) > 1 || (len(agents) > 0 && len(landlords) > 0) {
			return errLoginIdentityConflict
		}
		if len(agents) == 1 {
			agent := agents[0]
			if agent.Phone != mobile {
				return errLoginIdentityConflict
			}
			if agent.Enable == 2 {
				return errLoginAccountDisabled
			}
			if agent.Openid != openid && (!allowFirstBinding || agent.Openid != "") {
				return errLoginIdentityConflict
			}
			if agent.Openid == "" {
				now := time.Now()
				if err := tx.Model(&agent).Updates(map[string]interface{}{"openid": openid, "bind_at": now}).Error; err != nil {
					return err
				}
				agent.Openid = openid
				agent.BindAt = &now
			}
			result.agent = &agent
			return nil
		}
		if len(landlords) == 1 {
			landlord := landlords[0]
			if landlord.Mobile != mobile || (landlord.Openid != openid && (!allowFirstBinding || landlord.Openid != "")) {
				return errLoginIdentityConflict
			}
			if landlord.Openid == "" {
				updated := tx.Model(&landlord).Where("(openid = ? OR openid IS NULL)", "").Update("openid", openid)
				if updated.Error != nil {
					return updated.Error
				}
				if updated.RowsAffected != 1 {
					return errLoginIdentityConflict
				}
				landlord.Openid = openid
			}
			result.landlord = &landlord
			return nil
		}
		return errLoginAccountNotFound
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}
