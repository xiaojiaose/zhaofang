package middleware

import (
	"bytes"
	"io"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// LandlordAuth 房东身份校验，挂在房东侧路由组上。
//
// 为什么要单独一个中间件，而不是在每个 handler 里判一次：
// 漏判一个 handler 的后果是经纪人 token 能调房东接口，
// 而 wx_users.id 和 sys_users.id 数值会撞——经纪人的 ID 恰好等于
// 某个房东的 ID 时，他就能操作那个房东的房源。
// 挂在路由组上，新增接口默认受保护，不依赖写接口的人记得加。
//
// 必须排在 JWTAuth 之后：它依赖 claims 已经解析好。
func LandlordAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		if utils.GetClaimType(c) != utils.ClaimTypeLandlord {
			// 不区分"没登录"和"身份不对"：
			// 经纪人拿自己的 token 探房东接口时，不该从错误信息里
			// 得知这个接口是给谁用的。
			response.NoAuth("请以业主身份登录", c)
			c.Abort()
			return
		}
		c.Next()
	}
}

// AgentAuth 经纪人身份校验，用于明确只给经纪人的新接口。
//
// 反向保护：房东 token 不该能调经纪人侧的额度、推广、邀约接口。
// 存量经纪人接口没挂这个也不要紧——房东走独立路由组，到不了那些路径。
// 新接口建议挂上。
func AgentAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		if utils.GetClaimType(c) != utils.ClaimTypeAgent {
			response.NoAuth("请以经纪人身份登录", c)
			c.Abort()
			return
		}
		c.Next()
	}
}

// AgentOrLandlordAuth allows the shared, identity-neutral mini-program
// lookups used by both agent and landlord flows.
func AgentOrLandlordAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		claimType := utils.GetClaimType(c)
		if claimType != utils.ClaimTypeAgent && claimType != utils.ClaimTypeLandlord {
			response.NoAuth("请先登录", c)
			c.Abort()
			return
		}
		c.Next()
	}
}

// AgentOrSystemAuth preserves existing system-user access while preventing
// landlord IDs from being interpreted as IDs from sys_users.
func AgentOrSystemAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		body, err := io.ReadAll(c.Request.Body)
		if err == nil {
			c.Request.Body = io.NopCloser(bytes.NewReader(body))
		}
		global.GVA_LOG.Info("agent/system request",
			zap.String("method", c.Request.Method),
			zap.String("path", c.Request.URL.Path),
			zap.String("query", c.Request.URL.RawQuery),
			zap.String("body", string(body)),
		)

		if utils.GetClaimType(c) == utils.ClaimTypeLandlord {
			response.NoAuth("请以经纪人身份登录", c)
			c.Abort()
			return
		}
		c.Next()
	}
}
