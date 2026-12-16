package utils

import (
	"go.uber.org/zap"
	"net"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	systemReq "github.com/flipped-aurora/gin-vue-admin/server/model/system/request"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func ClearToken(c *gin.Context) {
	// 增加cookie x-token 向来源的web添加
	host, _, err := net.SplitHostPort(c.Request.Host)
	if err != nil {
		host = c.Request.Host
	}

	if net.ParseIP(host) != nil {
		c.SetCookie("x-token", "", -1, "/", "", false, false)
	} else {
		c.SetCookie("x-token", "", -1, "/", host, false, false)
	}
}

func SetToken(c *gin.Context, token string, maxAge int) {
	// 增加cookie x-token 向来源的web添加
	host, _, err := net.SplitHostPort(c.Request.Host)
	if err != nil {
		host = c.Request.Host
	}

	if net.ParseIP(host) != nil {
		c.SetCookie("x-token", token, maxAge, "/", "", false, false)
	} else {
		c.SetCookie("x-token", token, maxAge, "/", host, false, false)
	}
}

func GetToken(c *gin.Context) string {
	token := c.Request.Header.Get("x-token")
	if token == "" {
		j := NewJWT()
		token, _ = c.Cookie("x-token")
		claims, err := j.ParseToken(token)
		if err != nil {
			global.GVA_LOG.Error("重新写入cookie token失败,未能成功解析token,请检查请求头是否存在x-token且claims是否为规定结构", zap.Any("token", token), zap.Error(err), zap.Stack("stack"))
			return token
		}
		SetToken(c, token, int((claims.ExpiresAt.Unix()-time.Now().Unix())/60))
	}
	return token
}

func GetClaims(c *gin.Context) (*systemReq.CustomClaims, error) {
	token := GetToken(c)
	j := NewJWT()
	claims, err := j.ParseToken(token)
	if err != nil {
		global.GVA_LOG.Error("从Gin的Context中获取从jwt解析信息失败, 请检查请求头是否存在x-token且claims是否为规定结构", zap.Any("token", token), zap.Error(err), zap.Stack("stack"))
	}
	return claims, err
}

// GetUserID 从Gin的Context中获取从jwt解析出来的用户ID
// BaseClaims.Type 的取值。
//
// 这个字段原来只有 "wx" 一个值，而且没人读。房东上线后它变成关键字段：
// 两种身份的 ID 来自不同的表（sys_users / wx_users），各自自增，
// 数值会撞。不看 Type 就用 ID 等于把两张表的主键混在一起用。
const (
	// ClaimTypeAgent 经纪人/运营，ID 指向 sys_users.id。
	// 值保持 "wx" 不变——线上已签发的 token 里是这个值，改了会让所有人掉线。
	ClaimTypeAgent = "wx"
	// ClaimTypeLandlord 房东，ID 指向 wx_users.id。
	ClaimTypeLandlord = "landlord"
)

// claimsFromContext 取 claims，优先用中间件已经放进 context 的那份。
//
// 不能直接调 GetClaims：它每次都从请求头重新解析 token，
// 而 JWTAuth 中间件早就解析好放进 context 了。重复解析一是浪费，
// 二是在中间件已经放好 claims 但请求头里没有 token 的场景下会解析失败。
//
// 这是 GetUserID 的既有做法，这里保持一致。
func claimsFromContext(c *gin.Context) *systemReq.CustomClaims {
	if claims, exists := c.Get("claims"); exists {
		if waitUse, ok := claims.(*systemReq.CustomClaims); ok {
			return waitUse
		}
		return nil
	}
	claims, err := GetClaims(c)
	if err != nil {
		return nil
	}
	return claims
}

// GetClaimType 取当前登录身份的类型。
// 拿不到 claims 时返回空串，调用方应当按"未登录"处理。
func GetClaimType(c *gin.Context) string {
	if claims := claimsFromContext(c); claims != nil {
		return claims.BaseClaims.Type
	}
	return ""
}

// GetLandlordUserID 取房东的 wx_users.id。
//
// 和 GetUserID 分开是刻意的：GetUserID 不检查 Type，
// 房东 token 传进经纪人侧的代码时它会把 wx_users.id 当成 sys_users.id 返回，
// 而那个 ID 在 sys_users 里可能正好是另一个人。
//
// 这个函数只在身份确实是房东时返回 ID，否则返回 0。
// 房东侧的所有接口用它，不要用 GetUserID。
func GetLandlordUserID(c *gin.Context) uint {
	claims := claimsFromContext(c)
	if claims == nil || claims.BaseClaims.Type != ClaimTypeLandlord {
		return 0
	}
	return claims.BaseClaims.ID
}

// GetAgentUserID 取经纪人的 sys_users.id，身份不是经纪人时返回 0。
//
// 和 GetUserID 的区别：这个会挡住房东 token。
// 新写的经纪人侧接口用它；存量代码仍用 GetUserID，
// 因为房东 token 本来就到不了那些路由（房东走独立路由组）。
func GetAgentUserID(c *gin.Context) uint {
	claims := claimsFromContext(c)
	if claims == nil || claims.BaseClaims.Type != ClaimTypeAgent {
		return 0
	}
	return claims.BaseClaims.ID
}

func GetUserID(c *gin.Context) uint {
	if claims, exists := c.Get("claims"); !exists {
		if cl, err := GetClaims(c); err != nil {
			return 0
		} else {
			return cl.BaseClaims.ID
		}
	} else {
		waitUse := claims.(*systemReq.CustomClaims)
		return waitUse.BaseClaims.ID
	}
}

// GetUserUuid 从Gin的Context中获取从jwt解析出来的用户UUID
func GetUserUuid(c *gin.Context) uuid.UUID {
	if claims, exists := c.Get("claims"); !exists {
		if cl, err := GetClaims(c); err != nil {
			return uuid.UUID{}
		} else {
			return cl.UUID
		}
	} else {
		waitUse := claims.(*systemReq.CustomClaims)
		return waitUse.UUID
	}
}

// GetUserAuthorityId 从Gin的Context中获取从jwt解析出来的用户角色id
func GetUserAuthorityId(c *gin.Context) uint {
	if claims, exists := c.Get("claims"); !exists {
		if cl, err := GetClaims(c); err != nil {
			return 0
		} else {
			return cl.AuthorityId
		}
	} else {
		waitUse := claims.(*systemReq.CustomClaims)
		return waitUse.AuthorityId
	}
}

// GetUserInfo 从Gin的Context中获取从jwt解析出来的用户角色id
func GetUserInfo(c *gin.Context) *systemReq.CustomClaims {
	if claims, exists := c.Get("claims"); !exists {
		if cl, err := GetClaims(c); err != nil {
			return nil
		} else {
			return cl
		}
	} else {
		waitUse := claims.(*systemReq.CustomClaims)
		return waitUse
	}
}

// GetUserName 从Gin的Context中获取从jwt解析出来的用户名
func GetUserName(c *gin.Context) string {
	if claims, exists := c.Get("claims"); !exists {
		if cl, err := GetClaims(c); err != nil {
			return ""
		} else {
			return cl.Username
		}
	} else {
		waitUse := claims.(*systemReq.CustomClaims)
		return waitUse.Username
	}
}

func LoginToken(user system.Login) (token string, claims systemReq.CustomClaims, err error) {
	j := NewJWT()
	claims = j.CreateClaims(systemReq.BaseClaims{
		UUID:        user.GetUUID(),
		ID:          user.GetUserId(),
		NickName:    user.GetNickname(),
		Username:    user.GetUsername(),
		AuthorityId: user.GetAuthorityId(),
	})
	token, err = j.CreateToken(claims)
	return
}
