package center

import (
	"fmt"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	systemReq "github.com/flipped-aurora/gin-vue-admin/server/model/system/request"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/google/uuid"
)

// issueLandlordToken 给房东签发 JWT。
//
// 和经纪人 token 的唯一区别是 Type 和 ID 的来源，但这个区别是关键：
//
//	Type = landlord，ID = wx_users.id
//	Type = wx，      ID = sys_users.id
//
// 两张表各自自增，ID 数值会撞。所以 Type 不是装饰字段——
// 房东侧接口用 utils.GetLandlordUserID 取 ID，它会检查 Type，
// 经纪人 token 进来拿到的是 0 而不是某个房东的 ID。
//
// AuthorityId 刻意留 0：房东没有后台角色，Casbin 规则匹配不到任何权限。
// 即使有人把房东 token 送到后台路由上，鉴权也会拒绝。
func issueLandlordToken(wxUserID uint, openid, mobile, nickname string) (string, error) {
	j := &utils.JWT{SigningKey: []byte(global.GVA_CONFIG.JWT.SigningKey)}
	claims := j.CreateClaims(systemReq.BaseClaims{
		// wx_users 没有 uuid 字段，这里生成一个随机值填充。
		// 多点登录控制按它区分会话，不影响身份判断。
		UUID:     uuid.New(),
		ID:       wxUserID,
		Type:     utils.ClaimTypeLandlord,
		Openid:   openid,
		Mobile:   mobile,
		NickName: nickname,
		Username: fmt.Sprintf("landlord:%d", wxUserID),
		// AuthorityId 为 0：无后台角色。
	})
	token, err := j.CreateToken(claims)
	if err != nil {
		return "", err
	}
	if err := utils.RegisterWxSession(utils.WxSessionKey(utils.ClaimTypeLandlord, wxUserID, uuid.Nil), token); err != nil {
		return "", err
	}
	return token, nil
}
