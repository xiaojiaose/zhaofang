package human

import "github.com/flipped-aurora/gin-vue-admin/server/global"

// WxUser 普通用户（业主/房东）。
//
// 和 system.SysUser 的分界（重要）：
//
//	sys_users  系统用户表，经纪人和运营，带 authority_id，能登管理后台。
//	wx_users   普通用户表，业主/房东，没有角色字段也没有密码，进不了后台。
//
// 房东不进 sys_users 是刻意的：那张表的每一行天然是"系统用户"，
// 能不能进后台只靠 authority_id 和 Casbin 规则挡着，配错一个角色就是提权。
// 放在这张表里，这个风险从根上不存在。
//
// 两张表各自自增，所以 wx_users.id = 5 和 sys_users.id = 5 毫无关系。
// 不要把两边的 ID 放进同一个变量传递（见 model/house/resource.go 的
// Owner / LandlordUserID 注释）。
//
// 房东的扩展字段（授权手机号、对外电话密文、实名状态等）不往这里堆，
// 放 LandlordProfile，按 wx_user_id 关联。这张表只保留微信身份的最小集合。
type WxUser struct {
	global.GVA_MODEL
	// Mobile 微信授权拿到的手机号，房东的登录标识。
	// 唯一索引：一个手机号只能有一个房东账号。
	Mobile string `json:"mobile" gorm:"uniqueIndex;comment:手机号"`
	// Openid 微信 openid，唯一索引同理。
	//
	// 注意这一列的排序规则是 utf8mb4_general_ci（大小写不敏感），
	// 而微信 openid 是大小写敏感的。表是空的所以现在不会出问题，
	// 但如果以后出现只差大小写的两个 openid，唯一索引会把两个人判成一个。
	// 真遇到要把列改成 utf8mb4_bin。
	Openid     string `json:"openid" gorm:"uniqueIndex;comment:微信openid"`
	Headimgurl string `json:"headimgurl" gorm:"comment:头像"`
	Nickname   string `json:"nickname" gorm:"comment:昵称"`
	Sex        int    `json:"sex" gorm:"comment:性别"`
}

func (WxUser) TableName() string {
	return "wx_users"
}
