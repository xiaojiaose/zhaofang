package human

import (
	"errors"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/human"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/flipped-aurora/gin-vue-admin/server/service/accountidentity"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 房东账号的创建和查找。
//
// 房东落 wx_users，经纪人落 sys_users，两张表分开（见需求文档 2.3）。
// 「一个手机号只允许一个角色」跨两张表，唯一索引表达不了，
// 只能在建号时双向查——这个文件就是那个保障点。

type LandlordAccountService struct{}

// ErrRoleConflictAgent 该手机号或 openid 已是经纪人账号。
//
// 用可判定的错误而不是裸 errors.New：调用方要据此把邀约置为 failed
// 而不是 expired，两者在数据中心的统计里不能混（R-25）。
var ErrRoleConflictAgent = errors.New("该手机号已是经纪人账号，无法作为业主授权")

// EnsureLandlord 按微信授权信息找到或创建房东账号。
//
// 返回的 WxUser.ID 是 wx_users.id，不是 sys_users.id。
// 调用方拿它存进 resource.landlord_user_id 或签发房东 token。
//
// 四种情况：
//  1. 手机号或 openid 已是经纪人 → 返回 ErrRoleConflictAgent，不建号。
//  2. openid 已有房东账号 → 直接返回，顺带更新昵称头像。
//  3. 手机号有账号但 openid 为空 → 补绑 openid（换设备登录的正常情况）。
//  4. 都没有 → 新建。
//
// 整个过程在一个事务里：跨表检查和建号之间如果有并发，
// 两个请求可能都通过检查然后都建号。wx_users 的唯一索引会让第二个失败，
// 所以最坏结果是报错重试，不会产生重复账号。
func (s *LandlordAccountService) EnsureLandlord(openid, mobile, nickname, headimgurl string, sex int) (*human.WxUser, error) {
	if openid == "" || mobile == "" {
		return nil, errors.New("微信授权信息不完整")
	}

	var result human.WxUser
	err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		if err := accountidentity.Lock(tx, mobile, openid); err != nil {
			return err
		}
		// 第一步：跨表检查。这一步必须在任何写操作之前。
		if err := s.assertNotAgent(tx, openid, mobile); err != nil {
			return err
		}

		// 第二步：按 openid 找现有房东账号。
		var byOpenid human.WxUser
		err := tx.Where("openid = ?", openid).First(&byOpenid).Error
		if err == nil {
			// 已有账号。同一个微信换了手机号的情况这里不处理——
			// 手机号是登录标识，换绑要走运营后台，不能静默改写
			// （和 openid 换绑同一个口径）。
			if byOpenid.Mobile != mobile {
				return errors.New("该微信已绑定其他手机号，请联系客服处理")
			}
			s.refreshProfileFields(tx, &byOpenid, nickname, headimgurl, sex)
			result = byOpenid
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		// 第三步：按手机号找。可能是换了微信号重新登录。
		var byMobile human.WxUser
		err = tx.Where("mobile = ?", mobile).First(&byMobile).Error
		if err == nil {
			if byMobile.Openid != "" {
				// 手机号已绑了别的 openid，不允许静默覆盖。
				// 这是刻意和经纪人侧现有行为不同的地方——
				// wx_user_loggin.go:239 会直接改写 openid，那是个已知问题。
				return errors.New("该手机号已绑定其他微信，请联系客服处理")
			}
			byMobile.Openid = openid
			s.refreshProfileFields(tx, &byMobile, nickname, headimgurl, sex)
			if err := tx.Model(&human.WxUser{}).Where("id = ?", byMobile.ID).
				Update("openid", openid).Error; err != nil {
				return err
			}
			result = byMobile
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		// 第四步：新建。
		created := human.WxUser{
			Mobile:     mobile,
			Openid:     openid,
			Nickname:   nickname,
			Headimgurl: headimgurl,
			Sex:        sex,
		}
		if err := tx.Create(&created).Error; err != nil {
			return err
		}
		result = created
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// assertNotAgent 确认这个手机号和 openid 都不是经纪人账号。
//
// 两个字段都查：有人可能用经纪人的微信去授权别人的手机号，
// 或者反过来。任一命中都算冲突。
//
// 软删的经纪人账号不算冲突：已注销的经纪人，他的手机号可以作为房东重新注册。
// 所以这里依赖 GORM 的软删过滤（默认行为），不显式带 deleted_at 条件。
func (s *LandlordAccountService) assertNotAgent(tx *gorm.DB, openid, mobile string) error {
	var users []system.SysUser
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").
		Where("phone = ? OR (openid = ? AND openid <> '')", mobile, openid).
		Limit(1).Find(&users).Error
	if err != nil {
		return err
	}
	if len(users) > 0 {
		return ErrRoleConflictAgent
	}
	return nil
}

// refreshProfileFields 更新昵称头像这类展示字段。
//
// 失败不阻断授权：这些字段不影响业务判断，
// 为了刷新一个头像让房东授权失败不值得。
func (s *LandlordAccountService) refreshProfileFields(tx *gorm.DB, user *human.WxUser, nickname, headimgurl string, sex int) {
	updates := map[string]interface{}{}
	if nickname != "" && nickname != user.Nickname {
		updates["nickname"] = nickname
	}
	if headimgurl != "" && headimgurl != user.Headimgurl {
		updates["headimgurl"] = headimgurl
	}
	if sex != 0 && sex != user.Sex {
		updates["sex"] = sex
	}
	if len(updates) == 0 {
		return
	}
	if err := tx.Model(&human.WxUser{}).Where("id = ?", user.ID).Updates(updates).Error; err != nil {
		global.GVA_LOG.Error("更新房东展示字段失败，不影响授权")
	}
}

// AssertMobileNotLandlord 反向检查：这个手机号是不是已经是房东账号。
//
// 运营后台添加经纪人时调用。和 assertNotAgent 构成双向保障——
// 只做一个方向等于只拦了一半。
func (s *LandlordAccountService) AssertMobileNotLandlord(mobile string) error {
	if mobile == "" {
		return nil
	}
	var count int64
	if err := global.GVA_DB.Model(&human.WxUser{}).
		Where("mobile = ?", mobile).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return errors.New("该手机号已是业主账号，无法添加为经纪人")
	}
	return nil
}

// FindLandlordByID 按 wx_users.id 查房东。
func (s *LandlordAccountService) FindLandlordByID(id uint) (*human.WxUser, error) {
	if id == 0 {
		return nil, errors.New("参数无效")
	}
	var user human.WxUser
	if err := global.GVA_DB.Where("id = ?", id).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}
