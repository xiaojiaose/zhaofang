package middleware

import (
	"errors"
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/human"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
	"strconv"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/gin-gonic/gin"
)

func JWTAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 我们这里jwt鉴权取头部信息 x-token 登录时回返回token信息 这里前端需要把token存储到cookie或者本地localStorage中 不过需要跟后端协商过期时间 可以约定刷新令牌或者重新登录
		token := utils.GetToken(c)
		if token == "" {
			response.NoAuth("未登录或非法访问，请登录", c)
			c.Abort()
			return
		}
		j := utils.NewJWT()
		// parseToken 解析token包含的信息
		claims, err := j.ParseToken(token)
		if err != nil {
			if errors.Is(err, utils.TokenExpired) {
				response.NoAuth("登录已过期，请重新登录", c)
				utils.ClearToken(c)
				c.Abort()
				return
			}
			response.NoAuth(err.Error(), c)
			utils.ClearToken(c)
			c.Abort()
			return
		}
		blacklisted, err := isBlacklist(token)
		if err != nil {
			c.JSON(503, response.Response{Code: response.ERROR, Msg: "登录验证暂不可用"})
			c.Abort()
			return
		}
		if blacklisted {
			response.NoAuth("您的帐户异地登陆或令牌失效", c)
			utils.ClearToken(c)
			c.Abort()
			return
		}
		wxSession := claims.BaseClaims.Type == utils.ClaimTypeAgent || claims.BaseClaims.Type == utils.ClaimTypeLandlord
		wxSessionKey := utils.WxSessionKey(claims.Type, claims.BaseClaims.ID, claims.BaseClaims.UUID)
		if wxSession && global.GVA_CONFIG.System.UseMultipoint {
			current, err := utils.IsCurrentWxSession(wxSessionKey, token)
			if err != nil {
				c.JSON(503, response.Response{Code: response.ERROR, Msg: "登录验证暂不可用"})
				c.Abort()
				return
			}
			if !current {
				response.NoAuth("您的帐户异地登陆或令牌失效", c)
				utils.ClearToken(c)
				c.Abort()
				return
			}
		}

		// 已登录用户被管理员禁用 需要使该用户的jwt失效 此处比较消耗性能 如果需要 请自行打开
		// 用户被删除的逻辑 需要优化 此处比较消耗性能 如果需要 请自行打开
		valid := false
		var lookupErr error
		if claims.BaseClaims.Type == utils.ClaimTypeLandlord {
			var landlord human.WxUser
			if global.GVA_DB != nil && claims.BaseClaims.ID != 0 && claims.BaseClaims.Openid != "" && claims.BaseClaims.Mobile != "" {
				lookupErr = global.GVA_DB.Where("id = ? AND openid = ? AND mobile = ?", claims.BaseClaims.ID, claims.BaseClaims.Openid, claims.BaseClaims.Mobile).First(&landlord).Error
				valid = lookupErr == nil
			}
		} else {
			var user system.SysUser
			if global.GVA_DB == nil {
				lookupErr = errors.New("database unavailable")
			} else {
				lookupErr = global.GVA_DB.Where("uuid = ?", claims.UUID.String()).First(&user).Error
				valid = lookupErr == nil && user.Enable != 2
			}
		}
		if lookupErr != nil && !errors.Is(lookupErr, gorm.ErrRecordNotFound) {
			c.JSON(503, response.Response{Code: response.ERROR, Msg: "登录验证暂不可用"})
			c.Abort()
			return
		}
		if !valid {
			response.NoAuth("您的帐户已冻结或令牌失效", c)
			utils.ClearToken(c)
			c.Abort()
			return
			//
			//response.FailWithDetailed(gin.H{"reload": true}, err.Error(), c)
			//c.Abort()
		}
		c.Set("claims", claims)
		isLogout := strings.HasSuffix(c.FullPath(), "/landlord/logout") || strings.HasSuffix(c.FullPath(), "/jwt/jsonInBlacklist")
		if !isLogout && claims.ExpiresAt.Unix()-time.Now().Unix() < claims.BufferTime {
			dr, err := utils.ParseDuration(global.GVA_CONFIG.JWT.ExpiresTime)
			if err != nil || dr <= 0 {
				c.JSON(503, response.Response{Code: response.ERROR, Msg: "登录验证暂不可用"})
				c.Abort()
				return
			}
			claims.ExpiresAt = jwt.NewNumericDate(time.Now().Add(dr))
			newToken, err := j.CreateTokenByOldToken(token, *claims)
			if err != nil {
				c.JSON(503, response.Response{Code: response.ERROR, Msg: "登录验证暂不可用"})
				c.Abort()
				return
			}
			newClaims, err := j.ParseToken(newToken)
			if err != nil {
				c.JSON(503, response.Response{Code: response.ERROR, Msg: "登录验证暂不可用"})
				c.Abort()
				return
			}
			if wxSession && global.GVA_CONFIG.System.UseMultipoint {
				current, err := utils.RefreshWxSession(wxSessionKey, token, newToken, dr)
				if err != nil {
					c.JSON(503, response.Response{Code: response.ERROR, Msg: "登录验证暂不可用"})
					c.Abort()
					return
				}
				if !current {
					response.NoAuth("您的帐户异地登陆或令牌失效", c)
					c.Abort()
					return
				}
			}
			c.Header("new-token", newToken)
			c.Header("new-expires-at", strconv.FormatInt(newClaims.ExpiresAt.Unix(), 10))
			utils.SetToken(c, newToken, int(dr.Seconds()))
			if global.GVA_CONFIG.System.UseMultipoint && !wxSession {
				// 记录新的活跃jwt
				_ = utils.SetRedisJWT(newToken, newClaims.Username)
			}
		}
		c.Next()

		if newToken, exists := c.Get("new-token"); exists {
			c.Header("new-token", newToken.(string))
		}
		if newExpiresAt, exists := c.Get("new-expires-at"); exists {
			c.Header("new-expires-at", newExpiresAt.(string))
		}
	}
}

//@author: [piexlmax](https://github.com/piexlmax)
//@function: IsBlacklist
//@description: 判断JWT是否在黑名单内部
//@param: jwt string
//@return: bool

func isBlacklist(token string) (bool, error) {
	if _, ok := global.BlackCache.Get(token); ok {
		return true, nil
	}
	if global.GVA_DB == nil {
		return false, errors.New("database unavailable")
	}
	var count int64
	if err := global.GVA_DB.Model(&system.JwtBlacklist{}).Where("jwt = ?", token).Count(&count).Error; err != nil {
		return false, err
	}
	if count > 0 {
		global.BlackCache.SetDefault(token, struct{}{})
	}
	return count > 0, nil
}
