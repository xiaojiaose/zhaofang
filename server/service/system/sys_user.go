package system

import (
	"errors"
	"fmt"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/model/common"
	"github.com/flipped-aurora/gin-vue-admin/server/model/human"
	systemReq "github.com/flipped-aurora/gin-vue-admin/server/model/system/request"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/flipped-aurora/gin-vue-admin/server/service/accountidentity"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

//@author: [piexlmax](https://github.com/piexlmax)
//@function: Register
//@description: 用户注册
//@param: u model.SysUser
//@return: userInter system.SysUser, err error

type UserService struct{}

var UserServiceApp = new(UserService)

func (userService *UserService) Register(u system.SysUser) (userInter system.SysUser, err error) {
	u.Password = utils.BcryptHash(u.Password)
	u.UUID = uuid.New()
	err = global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		if err := accountidentity.Lock(tx, u.Phone, u.Openid); err != nil {
			return err
		}
		if err := rejectLandlordIdentity(tx, u.Phone, u.Openid); err != nil {
			return err
		}
		var user system.SysUser
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("username = ?", u.Username).First(&user).Error; err == nil {
			return errors.New("用户名已注册")
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("phone = ?", u.Phone).First(&user).Error; err == nil {
			return errors.New("手机号已注册")
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		return tx.Create(&u).Error
	})
	return u, err
}

func rejectLandlordIdentity(tx *gorm.DB, mobile, openid string) error {
	if mobile == "" && openid == "" {
		return nil
	}
	var matches []human.WxUser
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").
		Where("(mobile = ? AND mobile <> '') OR (openid = ? AND openid <> '')", mobile, openid).
		Limit(1).Find(&matches).Error; err != nil {
		return err
	}
	if len(matches) != 0 {
		return errors.New("手机号或微信已被房东账号使用")
	}
	return nil
}

func (userService *UserService) FindUserByOpenid(openid string) (userInter *system.SysUser) {
	var user system.SysUser
	if errors.Is(global.GVA_DB.Where("openid = ?", openid).First(&user).Error, gorm.ErrRecordNotFound) {
		return
	}
	return &user
}

func (userService *UserService) FindUserByMobile(mobile string) (userInter *system.SysUser) {

	var user system.SysUser
	if errors.Is(global.GVA_DB.Where("phone = ?", mobile).First(&user).Error, gorm.ErrRecordNotFound) {
		return
	}
	return &user
}
func (userService *UserService) FindUserByWxNo(wxNo string) (userInter *system.SysUser) {

	var user system.SysUser
	if errors.Is(global.GVA_DB.Where("wx_no = ?", wxNo).First(&user).Error, gorm.ErrRecordNotFound) {
		return
	}
	return &user
}

//@author: [piexlmax](https://github.com/piexlmax)
//@author: [SliverHorn](https://github.com/SliverHorn)
//@function: Login
//@description: 用户登录
//@param: u *model.SysUser
//@return: err error, userInter *model.SysUser

func (userService *UserService) Login(u *system.SysUser) (userInter *system.SysUser, err error) {
	if nil == global.GVA_DB {
		return nil, fmt.Errorf("db not init")
	}

	var user system.SysUser

	if u.Username != "" {
		err = global.GVA_DB.Where("username = ?", u.Username).Preload("Authorities").Preload("Authority").First(&user).Error
	} else {
		err = global.GVA_DB.Where("phone = ?", u.Phone).Preload("Authorities").Preload("Authority").First(&user).Error
	}

	if err == nil {
		if ok := utils.BcryptCheck(u.Password, user.Password); !ok {
			return nil, errors.New("密码错误")
		}
		MenuServiceApp.UserAuthorityDefaultRouter(&user)
	}
	return &user, err
}

//@author: [piexlmax](https://github.com/piexlmax)
//@function: ChangePassword
//@description: 修改用户密码
//@param: u *model.SysUser, newPassword string
//@return: err error

func (userService *UserService) ChangePassword(u *system.SysUser, newPassword string) (err error) {
	var user system.SysUser
	err = global.GVA_DB.Select("id, password").Where("id = ?", u.ID).First(&user).Error
	if err != nil {
		return err
	}
	if ok := utils.BcryptCheck(u.Password, user.Password); !ok {
		return errors.New("原密码错误")
	}
	pwd := utils.BcryptHash(newPassword)
	err = global.GVA_DB.Model(&user).Update("password", pwd).Error
	return err
}

//@author: [piexlmax](https://github.com/piexlmax)
//@function: GetUserInfoList
//@description: 分页获取数据
//@param: info request.PageInfo
//@return: err error, list interface{}, total int64

func (userService *UserService) GetUserInfoList(info systemReq.GetUserList) (list interface{}, total int64, err error) {
	limit := info.PageSize
	offset := info.PageSize * (info.Page - 1)
	db := global.GVA_DB.Model(&system.SysUser{})
	var userList []system.SysUser

	if info.NickName != "" {
		db = db.Where("nick_name LIKE ?", "%"+info.NickName+"%")
	}
	if info.Phone != "" {
		db = db.Where("phone LIKE ?", "%"+info.Phone+"%")
	}
	if info.Username != "" {
		db = db.Where("username LIKE ?", "%"+info.Username+"%")
	}
	if info.Email != "" {
		db = db.Where("email LIKE ?", "%"+info.Email+"%")
	}

	switch info.Bind {
	case 1: // 已绑定
		db = db.Where("openid != ''")
	case 2: // 未绑定
		db = db.Where("openid == ''")
	}
	switch info.IsPublish {
	case 1:
		db = db.Where("is_publish = ?", true)
	case 2:
		db = db.Where("is_publish = ?", false)
	}
	switch info.IsFindHouseSupermarket {
	case 1:
		db = db.Where("is_find_house_supermarket = ?", true)
	case 2:
		db = db.Where("is_find_house_supermarket = ?", false)
	}

	if info.AuthorityId > 0 {
		db = db.Where("authority_id = ?", info.AuthorityId)
	}
	if info.AuthorityId == 555 {
		// getSaler 这条列表按创建时间、删除时间、绑定时间倒序，
		// 这样后台看到的顺序和业务筛选优先级保持一致。
		db = db.Order("created_at desc").Order("bind_at desc")
	}

	err = db.Count(&total).Error
	if err != nil {
		return
	}
	err = db.Limit(limit).Offset(offset).Preload("Authorities").Preload("Authority").Find(&userList).Error
	return userList, total, err
}

func (userService *UserService) GetUsersByIds(ids []uint) (list []system.SysUser, err error) {
	err = global.GVA_DB.Model(&system.SysUser{}).Where("id IN ?", ids).Find(&list).Error
	return
}

//@author: [piexlmax](https://github.com/piexlmax)
//@function: SetUserAuthority
//@description: 设置一个用户的权限
//@param: uuid uuid.UUID, authorityId string
//@return: err error

func (userService *UserService) SetUserAuthority(id uint, authorityId uint) (err error) {

	assignErr := global.GVA_DB.Where("sys_user_id = ? AND sys_authority_authority_id = ?", id, authorityId).First(&system.SysUserAuthority{}).Error
	if errors.Is(assignErr, gorm.ErrRecordNotFound) {
		return errors.New("该用户无此角色")
	}

	var authority system.SysAuthority
	err = global.GVA_DB.Where("authority_id = ?", authorityId).First(&authority).Error
	if err != nil {
		return err
	}
	var authorityMenu []system.SysAuthorityMenu
	var authorityMenuIDs []string
	err = global.GVA_DB.Where("sys_authority_authority_id = ?", authorityId).Find(&authorityMenu).Error
	if err != nil {
		return err
	}

	for i := range authorityMenu {
		authorityMenuIDs = append(authorityMenuIDs, authorityMenu[i].MenuId)
	}

	var authorityMenus []system.SysBaseMenu
	err = global.GVA_DB.Preload("Parameters").Where("id in (?)", authorityMenuIDs).Find(&authorityMenus).Error
	if err != nil {
		return err
	}
	hasMenu := false
	for i := range authorityMenus {
		if authorityMenus[i].Name == authority.DefaultRouter {
			hasMenu = true
			break
		}
	}
	if !hasMenu {
		return errors.New("找不到默认路由,无法切换本角色")
	}

	err = global.GVA_DB.Model(&system.SysUser{}).Where("id = ?", id).Update("authority_id", authorityId).Error
	return err
}

//@author: [piexlmax](https://github.com/piexlmax)
//@function: SetUserAuthorities
//@description: 设置一个用户的权限
//@param: id uint, authorityIds []string
//@return: err error

func (userService *UserService) SetUserAuthorities(adminAuthorityID, id uint, authorityIds []uint) (err error) {
	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var user system.SysUser
		TxErr := tx.Where("id = ?", id).First(&user).Error
		if TxErr != nil {
			global.GVA_LOG.Debug(TxErr.Error())
			return errors.New("查询用户数据失败")
		}
		TxErr = tx.Delete(&[]system.SysUserAuthority{}, "sys_user_id = ?", id).Error
		if TxErr != nil {
			return TxErr
		}
		var useAuthority []system.SysUserAuthority
		for _, v := range authorityIds {
			e := AuthorityServiceApp.CheckAuthorityIDAuth(adminAuthorityID, v)
			if e != nil {
				return e
			}
			useAuthority = append(useAuthority, system.SysUserAuthority{
				SysUserId: id, SysAuthorityAuthorityId: v,
			})
		}
		TxErr = tx.Create(&useAuthority).Error
		if TxErr != nil {
			return TxErr
		}
		TxErr = tx.Model(&user).Update("authority_id", authorityIds[0]).Error
		if TxErr != nil {
			return TxErr
		}
		// 返回 nil 提交事务
		return nil
	})
}

//@author: [piexlmax](https://github.com/piexlmax)
//@function: DeleteUser
//@description: 删除用户
//@param: id float64
//@return: err error

func (userService *UserService) DeleteUser(id int) (err error) {
	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("id = ?", id).Delete(&system.SysUser{}).Error; err != nil {
			return err
		}
		if err := tx.Delete(&[]system.SysUserAuthority{}, "sys_user_id = ?", id).Error; err != nil {
			return err
		}
		return nil
	})
}

//@author: [piexlmax](https://github.com/piexlmax)
//@function: SetUserInfo
//@description: 设置用户信息
//@param: reqUser model.SysUser
//@return: err error, user model.SysUser

func (userService *UserService) SetUserInfo(req system.SysUser) error {
	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		if err := accountidentity.Lock(tx, req.Phone, req.Openid); err != nil {
			return err
		}
		var current system.SysUser
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, req.ID).Error; err != nil {
			return err
		}
		if req.Phone != current.Phone || req.Openid != current.Openid {
			if err := rejectLandlordIdentity(tx, req.Phone, req.Openid); err != nil {
				return err
			}
		}
		return tx.Model(&system.SysUser{}).
			Select("updated_at", "nick_name", "header_img", "phone", "email", "enable", "openid", "wx_nick_name", "wx_no", "is_publish", "is_find_house_supermarket", "publish_quota_total", "contact_view_quota_total").
			Where("id=?", req.ID).
			Updates(map[string]interface{}{
				"updated_at":                time.Now(),
				"nick_name":                 req.NickName,
				"header_img":                req.HeaderImg,
				"phone":                     req.Phone,
				"email":                     req.Email,
				"enable":                    req.Enable,
				"openid":                    req.Openid,
				"wx_nick_name":              req.WxNickName,
				"wx_no":                     req.WxNo,
				"is_publish":                req.IsPublish,
				"is_find_house_supermarket": req.IsFindHouseSupermarket,
				"publish_quota_total":       req.PublishQuotaTotal,
				"contact_view_quota_total":  req.ContactViewQuotaTotal,
			}).Error
	})
}

//@author: [piexlmax](https://github.com/piexlmax)
//@function: SetSelfInfo
//@description: 设置用户信息
//@param: reqUser model.SysUser
//@return: err error, user model.SysUser

func (userService *UserService) SetSelfInfo(req system.SysUser) error {
	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		if err := accountidentity.Lock(tx, req.Phone, req.Openid); err != nil {
			return err
		}
		var current system.SysUser
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, req.ID).Error; err != nil {
			return err
		}
		if (req.Phone != "" && req.Phone != current.Phone) || (req.Openid != "" && req.Openid != current.Openid) {
			if err := rejectLandlordIdentity(tx, req.Phone, req.Openid); err != nil {
				return err
			}
		}
		return tx.Model(&system.SysUser{}).Where("id=?", req.ID).Updates(req).Error
	})
}

func (userService *UserService) SetWxProfile(id uint, profile systemReq.WxProfileSync) error {
	updates := map[string]interface{}{
		"updated_at": time.Now(),
	}
	if profile.WxNickName != "" {
		updates["wx_nick_name"] = profile.WxNickName
	}
	if profile.HeaderImg != "" {
		updates["header_img"] = profile.HeaderImg
	}
	if profile.WxNo != "" {
		updates["wx_no"] = profile.WxNo
	}

	return global.GVA_DB.Model(&system.SysUser{}).Where("id = ?", id).Updates(updates).Error
}

//@author: [piexlmax](https://github.com/piexlmax)
//@function: SetSelfSetting
//@description: 设置用户配置
//@param: req datatypes.JSON, uid uint
//@return: err error

func (userService *UserService) SetSelfSetting(req common.JSONMap, uid uint) error {
	return global.GVA_DB.Model(&system.SysUser{}).Where("id = ?", uid).Update("origin_setting", req).Error
}

//@author: [piexlmax](https://github.com/piexlmax)
//@author: [SliverHorn](https://github.com/SliverHorn)
//@function: GetUserInfo
//@description: 获取用户信息
//@param: uuid uuid.UUID
//@return: err error, user system.SysUser

func (userService *UserService) GetUserInfo(uuid uuid.UUID) (user system.SysUser, err error) {
	var reqUser system.SysUser
	err = global.GVA_DB.Preload("Authorities").Preload("Authority").First(&reqUser, "uuid = ?", uuid).Error
	if err != nil {
		return reqUser, err
	}
	MenuServiceApp.UserAuthorityDefaultRouter(&reqUser)
	return reqUser, err
}

//@author: [SliverHorn](https://github.com/SliverHorn)
//@function: FindUserById
//@description: 通过id获取用户信息
//@param: id int
//@return: err error, user *model.SysUser

func (userService *UserService) FindUserById(id int) (user *system.SysUser, err error) {
	var u system.SysUser
	err = global.GVA_DB.Where("id = ?", id).First(&u).Error
	return &u, err
}

//@author: [SliverHorn](https://github.com/SliverHorn)
//@function: FindUserByUuid
//@description: 通过uuid获取用户信息
//@param: uuid string
//@return: err error, user *model.SysUser

func (userService *UserService) FindUserByUuid(uuid string) (user *system.SysUser, err error) {
	var u system.SysUser
	if err = global.GVA_DB.Where("uuid = ?", uuid).First(&u).Error; err != nil {
		return &u, errors.New("用户不存在")
	}
	return &u, nil
}

//@author: [piexlmax](https://github.com/piexlmax)
//@function: ResetPassword
//@description: 修改用户密码
//@param: ID uint
//@return: err error

func (userService *UserService) ResetPassword(ID uint, password string) (err error) {
	err = global.GVA_DB.Model(&system.SysUser{}).Where("id = ?", ID).Update("password", utils.BcryptHash(password)).Error
	return err
}
