package system

import (
	cryptorand "crypto/rand"
	"errors"
	"fmt"
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/flipped-aurora/gin-vue-admin/server/model/human"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	systemReq "github.com/flipped-aurora/gin-vue-admin/server/model/system/request"
	systemRes "github.com/flipped-aurora/gin-vue-admin/server/model/system/response"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"github.com/goccy/go-json"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type WxUserApi struct{}

// wxLoginResponse documents the common envelope for agent and landlord login.
// The user object's concrete fields depend on role: system.SysUser for agents,
// human.WxUser for landlords.
type wxLoginResponse struct {
	// User 登录用户资料；字段结构由 role 决定，经纪人为 SysUser，房东为 WxUser。
	User interface{} `json:"user" swaggertype:"object"`
	// Token 登录凭证。
	Token string `json:"token"`
	// ExpiresAt 登录凭证过期时间戳，Unix 毫秒。
	ExpiresAt int64 `json:"expiresAt"`
	// Role 登录身份：agent 经纪人，landlord 房东。
	Role string `json:"role,omitempty"`
}

// SilentLogin
// @Tags Center
// @Summary [新增] 小程序微信静默登录
// @Description 通过 wx.login code 识别当前微信已绑定的经纪人或房东。未绑定返回 code=7、data.reason=WX_NOT_BOUND。不会创建账号或修改微信绑定。
// @Accept json
// @Produce json
// @Param data body systemReq.WxSilentLogin true "微信登录凭证"
// @Success 200 {object} response.Response{data=wxLoginResponse} "登录成功时返回用户、角色、token 和过期时间"
// @Failure 401 {object} response.Response "经纪人账号已冻结"
// @Router /wx/silentLogin [post]
func (wx *WxUserApi) SilentLogin(c *gin.Context) {
	var req systemReq.WxSilentLogin
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Code) == "" {
		response.FailWithMessage("请提供微信登录凭证", c)
		return
	}
	openid, err := resolveWxOpenID(req.Code)
	if err != nil || openid == "" {
		response.FailWithMessage("微信登录凭证无效", c)
		return
	}
	account, err := findWxLoginAccountByOpenID(openid)
	switch {
	case errors.Is(err, errLoginAccountDisabled):
		response.NoAuth(err.Error(), c)
	case errors.Is(err, errLoginIdentityConflict):
		response.FailWithMessage(err.Error(), c)
	case errors.Is(err, errLoginAccountNotFound), err == nil && account == nil:
		response.FailWithDetailed(gin.H{"reason": "WX_NOT_BOUND"}, "当前微信尚未绑定账号", c)
	case err != nil:
		global.GVA_LOG.Warn("微信静默登录失败", zap.Error(err))
		response.FailWithMessage("登录失败，请稍后重试", c)
	case account.landlord != nil:
		wx.landlordTokenNext(c, account.landlord)
	default:
		wx.TokenNext(c, account.agent)
	}
}

// GetWxMobile
// @Tags Center
// @Summary [本期变更] 微信手机号授权登录
// @Description 沿用微信登录与手机号授权参数，识别已有经纪人或房东并返回对应角色 token；普通登录不创建账号。user 的字段由 role 决定，经纪人为 SysUser，房东为 WxUser。
// @accept application/json
// @Produce application/json
// @Param data body systemReq.WxMobileLogin true "微信登录及手机号授权参数"
// @Success 200 {object} response.Response{data=wxLoginResponse} "用户、角色、token 和过期时间；user 字段根据 role 返回经纪人或房东资料"
// @Router /wx/getMobile [post]
func (wx *WxUserApi) GetWxMobile(c *gin.Context) {
	var req systemReq.WxMobileLogin
	if err := c.ShouldBindJSON(&req); err != nil || req.MobileCode == "" || req.OpenidCode == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "code required"})
		return
	}
	openid, sessionKey, err := resolveWxMobileSession(req.OpenidCode)
	if err != nil || openid == "" {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "微信登录凭证无效"})
		return
	}
	userInfo, err := decodeWxMobileUserInfo(sessionKey, req.EncryptedData, req.Iv)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "微信用户资料解密失败"})
		return
	}
	account, err := findWxLoginAccountByOpenID(openid)
	if err == nil && account == nil {
		var mobile string
		mobile, err = resolveWxMobilePhone(req.MobileCode)
		if err == nil {
			account, err = findWxLoginAccount(openid, mobile)
		}
	}
	if err != nil {
		if errors.Is(err, errLoginAccountDisabled) {
			response.NoAuth(err.Error(), c)
		} else if errors.Is(err, errLoginAccountNotFound) || errors.Is(err, errLoginIdentityConflict) {
			response.FailWithMessage(err.Error(), c)
		} else {
			global.GVA_LOG.Warn("微信手机号登录失败", zap.Error(err))
			response.FailWithMessage("登录失败，请稍后重试", c)
		}
		return
	}
	if account.landlord != nil {
		wx.landlordTokenNext(c, account.landlord)
		return
	}
	updateUserInfoIfChanged(account.agent, userInfo)
	wx.TokenNext(c, account.agent)
}

// updateUserInfoIfChanged 仅在 openid 命中老用户时, 按需更新头像/昵称
func updateUserInfoIfChanged(h *system.SysUser, userInfo *systemReq.UserInfo) {
	if userInfo == nil {
		return
	}
	updated := false
	if userInfo.AvatarURL != "" && h.HeaderImg != userInfo.AvatarURL {
		h.HeaderImg = userInfo.AvatarURL
		updated = true
	}
	if userInfo.NickName != "" && h.WxNickName != userInfo.NickName {
		h.WxNickName = userInfo.NickName
		updated = true
	}
	if updated {
		_ = userService.SetWxProfile(h.ID, systemReq.WxProfileSync{WxNickName: userInfo.NickName, HeaderImg: userInfo.AvatarURL})
	}
}

// WxLogin
// @Tags Center
// @Summary [本期变更] 经纪人和房东统一微信登录
// @Description 经纪人使用目标手机号、该手机号的短信验证码和当前微信的有效 wx.login code 登录，不写入微信绑定。房东仍须校验手机号和微信身份。仅登录已有账号；本地 Apifox 测试码场景可省略 code。user 的字段由 role 决定。
// @accept application/json
// @Produce application/json
// @Param data body systemReq.WxLogin true "登录参数"
// @Success 200 {object} response.Response{data=wxLoginResponse} "用户、角色、token 和过期时间；user 字段根据 role 返回经纪人或房东资料"
// @Router /wx/login [post]
func (wx *WxUserApi) WxLogin(c *gin.Context) {
	var req systemReq.WxLogin
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("登录参数不完整", c)
		return
	}
	testLogin := isWxLoginTestCode(req.Mobile, req.Smn)
	if err := utils.Verify(req, utils.WxLoginVerify); err != nil || (!testLogin && req.Code == "") {
		response.FailWithMessage("登录参数不完整", c)
		return
	}
	if !testLogin {
		verified, err := utils.ConsumeSMSCode(req.Mobile, req.Smn)
		if err != nil {
			response.FailWithMessage("验证码服务暂不可用", c)
			return
		}
		if !verified {
			response.FailWithMessage("验证码不正确或已过期", c)
			return
		}
	}
	var account *wxLoginAccount
	var err error
	if testLogin {
		account, err = findWxLoginAccountByStoredMobile(req.Mobile)
	} else {
		openid, resolveErr := resolveWxOpenID(req.Code)
		if resolveErr != nil || openid == "" {
			response.FailWithMessage("微信登录凭证无效", c)
			return
		}
		account, err = findWxSMSLoginAccount(openid, req.Mobile)
	}
	if err != nil {
		if errors.Is(err, errLoginAccountDisabled) {
			response.NoAuth(err.Error(), c)
		} else if errors.Is(err, errLoginAccountNotFound) || errors.Is(err, errLoginIdentityConflict) {
			response.FailWithMessage(err.Error(), c)
		} else if errors.Is(err, errWxLoginTestOpenIDMissing) {
			response.FailWithMessage("测试账号尚未绑定微信，请先在小程序使用微信手机号授权登录", c)
		} else {
			global.GVA_LOG.Warn("微信登录失败", zap.Error(err))
			response.FailWithMessage("登录失败，请稍后重试", c)
		}
		return
	}
	if account.landlord != nil {
		wx.landlordTokenNext(c, account.landlord)
		return
	}
	wx.TokenNext(c, account.agent)
}

// isWxLoginTestCode allows API-client testing without an SMS only when the
// server is explicitly in local mode and both a test mobile and code are set.
// Restricting the code to one account avoids turning it into a universal login
// bypass for every user in the database.
func isWxLoginTestCode(mobile, code string) bool {
	cfg := global.GVA_CONFIG.System
	return cfg.Env == "local" && cfg.WxLoginTestMobile != "" && cfg.WxLoginTestCode != "" &&
		mobile == cfg.WxLoginTestMobile && code == cfg.WxLoginTestCode
}

func (wx *WxUserApi) landlordTokenNext(c *gin.Context, user *human.WxUser) {
	j := utils.NewJWT()
	username := fmt.Sprintf("landlord:%d", user.ID)
	claims := j.CreateClaims(systemReq.BaseClaims{UUID: uuid.New(), ID: user.ID, Type: utils.ClaimTypeLandlord, Openid: user.Openid, Mobile: user.Mobile, NickName: user.Nickname, Username: username})
	token, err := j.CreateToken(claims)
	if err != nil {
		response.FailWithMessage("获取token失败", c)
		return
	}
	if err := utils.RegisterWxSession(utils.WxSessionKey(utils.ClaimTypeLandlord, user.ID, uuid.Nil), token); err != nil {
		response.FailWithMessage("登录会话服务暂不可用", c)
		return
	}
	response.OkWithDetailed(systemRes.WxLoginResponse{User: *user, Token: token, ExpiresAt: claims.ExpiresAt.Unix() * 1000, Role: "landlord"}, "登录成功", c)
}

// TokenNext signs the existing agent response and applies multi-point policy.
func (wx *WxUserApi) TokenNext(c *gin.Context, user *system.SysUser) {
	j := utils.NewJWT()
	username := user.Username
	if username == "" {
		username = "agent:" + user.UUID.String()
	}
	claims := j.CreateClaims(systemReq.BaseClaims{UUID: user.UUID, ID: user.ID, Type: utils.ClaimTypeAgent, Openid: user.Openid, Mobile: user.Phone, Username: username})
	// Distinguish two logins issued in the same second for multi-point control.
	claims.RegisteredClaims.ID = uuid.NewString()
	token, err := j.CreateToken(claims)
	if err != nil {
		response.FailWithMessage("获取token失败", c)
		return
	}
	if err := utils.RegisterWxSession(utils.WxSessionKey(utils.ClaimTypeAgent, user.ID, user.UUID), token); err != nil {
		response.FailWithMessage("登录会话服务暂不可用", c)
		return
	}
	response.OkWithDetailed(systemRes.LoginResponse{User: *user, Role: "agent", Token: token, ExpiresAt: claims.ExpiresAt.Unix() * 1000}, "登录成功", c)
}

func GetAccessToken(appID, appSecret string) (string, error) {
	url := fmt.Sprintf(
		"https://api.weixin.qq.com/cgi-bin/token?grant_type=client_credential&appid=%s&secret=%s",
		appID, appSecret,
	)
	resp, err := http.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var result struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}
	return result.AccessToken, nil
}

func GetPhoneNumber(accessToken, code string) (string, error) {
	url := "https://api.weixin.qq.com/wxa/business/getuserphonenumber?access_token=" + accessToken
	reqBody := fmt.Sprintf(`{"code": "%s"}`, code)

	resp, err := http.Post(url, "application/json", strings.NewReader(reqBody))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var result struct {
		PhoneInfo struct {
			PhoneNumber string `json:"phoneNumber"`
		} `json:"phone_info"`
	}
	if err = json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}
	return result.PhoneInfo.PhoneNumber, nil
}

// SendSms
// @Tags     Center
// @Summary   获取验证码
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param    data  body      systemReq.WxLogin                                             true  "手机号"
// @Success   200  {object}  response.Response{data=systemRes.SysCaptchaResponse,msg=string}  "生成验证码"
// @Router    /base/sendSms [post]
func (b *BaseApi) SendSms(c *gin.Context) {
	// 判断验证码是否开启
	openCaptcha := 100       // 是否开启防爆次数
	openOnceCaptcha := 20    // 是否开启防爆次数
	openCaptchaTimeOut := 24 // 缓存超时时间
	openSmsTimeOut := 120    // 缓存超时时间
	key := c.ClientIP() + "sms"

	v, ok := global.BlackCache.Get(key)
	if !ok {
		global.BlackCache.Set(key, 1, time.Hour*time.Duration(openCaptchaTimeOut))
	} else {
		if openCaptcha < interfaceToInt(v) {
			response.FailWithMessage("一个IP每天 最多获取 100 次", c)
			return
		}
		global.BlackCache.Increment(key, 1)
	}

	var l systemReq.WxLogin
	err := c.ShouldBindJSON(&l)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	if l.Mobile == "" {
		response.FailWithMessage("手机号不能为空", c)
		return
	}

	vv, ok := global.BlackCache.Get(l.Mobile)
	if !ok {
		global.BlackCache.Set(l.Mobile, 1, time.Hour*time.Duration(openCaptchaTimeOut))
	} else {
		if openOnceCaptcha < interfaceToInt(vv) {
			response.FailWithMessage("一个手机号每天 最多获取 20 次", c)
			return
		}
		global.BlackCache.Increment(l.Mobile, 1)
	}

	// 先完成短信发送，再保存一次性验证码。
	number, err := cryptorand.Int(cryptorand.Reader, big.NewInt(9000))
	if err != nil {
		response.FailWithMessage("验证码生成失败", c)
		return
	}
	code := int(number.Int64()) + 1000
	if err := aliSmsService.SendAliSms([]string{l.Mobile}, "SMS_276406431", strconv.Itoa(code)); err != nil {
		response.FailWithMessage("验证码发送失败", c)
		return
	}
	if err := utils.StoreSMSCode(l.Mobile, code, time.Second*time.Duration(openSmsTimeOut)); err != nil {
		response.FailWithMessage("验证码服务暂不可用", c)
		return
	}

	response.OkWithMessage("验证码获取成功", c)
	return
}
