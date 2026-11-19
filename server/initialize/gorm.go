package initialize

import (
	"os"

	"github.com/flipped-aurora/gin-vue-admin/server/model/account"
	"github.com/flipped-aurora/gin-vue-admin/server/model/audit"
	"github.com/flipped-aurora/gin-vue-admin/server/model/feature"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"github.com/flipped-aurora/gin-vue-admin/server/model/human"
	"github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	"github.com/flipped-aurora/gin-vue-admin/server/model/popup"
	"github.com/flipped-aurora/gin-vue-admin/server/model/search"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/example"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

func Gorm() *gorm.DB {
	switch global.GVA_CONFIG.System.DbType {
	case "mysql":
		global.GVA_ACTIVE_DBNAME = &global.GVA_CONFIG.Mysql.Dbname
		return GormMysql()
	case "pgsql":
		global.GVA_ACTIVE_DBNAME = &global.GVA_CONFIG.Pgsql.Dbname
		return GormPgSql()
	case "oracle":
		global.GVA_ACTIVE_DBNAME = &global.GVA_CONFIG.Oracle.Dbname
		return GormOracle()
	case "mssql":
		global.GVA_ACTIVE_DBNAME = &global.GVA_CONFIG.Mssql.Dbname
		return GormMssql()
	case "sqlite":
		global.GVA_ACTIVE_DBNAME = &global.GVA_CONFIG.Sqlite.Dbname
		return GormSqlite()
	default:
		global.GVA_ACTIVE_DBNAME = &global.GVA_CONFIG.Mysql.Dbname
		return GormMysql()
	}
}

func RegisterTables() {
	db := global.GVA_DB
	if err := renameBenefitTables(db); err != nil {
		global.GVA_LOG.Error("权益表改名失败", zap.Error(err))
		os.Exit(1)
	}
	err := db.AutoMigrate(

		system.SysApi{},
		system.SysIgnoreApi{},
		system.SysUser{},
		system.SysBaseMenu{},
		system.JwtBlacklist{},
		system.SysAuthority{},
		system.SysDictionary{},
		system.SysOperationRecord{},
		system.SysAutoCodeHistory{},
		system.SysDictionaryDetail{},
		system.SysBaseMenuParameter{},
		system.SysBaseMenuBtn{},
		system.SysAuthorityBtn{},
		system.SysAutoCodePackage{},
		system.SysExportTemplate{},
		system.Condition{},
		system.JoinTemplate{},
		system.SysParams{},
		system.SysVersion{},
		system.XiaoQu{},
		system.Area{},
		system.District{},

		example.ExaFile{},
		example.ExaCustomer{},
		example.ExaFileChunk{},
		example.ExaFileUploadAndDownload{},
		example.ExaAttachmentCategory{},

		audit.AuditEvent{},
		search.ResourceIndexSync{},
		feature.FeatureSwitch{},
		popup.PopupAd{},
		popup.PopupAdDelivery{},
		account.IdentityLock{},
		human.WxUser{},
		human.Human{},
		human.LandlordProfile{},
		human.IdentityVerification{},
		membership.MembershipPlan{},
		membership.MembershipBenefitPackage{},
		membership.MembershipUserPlan{},
		membership.MembershipUserBenefit{},
		membership.MembershipUserBenefitRecord{},
		membership.OfflinePayment{},
		membership.Company{},
		membership.CompanyMember{},
		membership.CompanyJoinRequest{},
		house.Resource{},
		search.StatisData{},
		house.Favorite{},
		house.RewardApplication{},
		house.ContactQuotaLog{},
		house.ContactEvent{},
		house.VirtualNumberBinding{},
		house.LandlordInvite{},
		house.InviteImage{},
		house.CallRecord{},
		house.LandlordContactView{},
		house.ShareToken{},
		house.BatchUploadRecord{},
		house.DictHouse{},
		house.DictBuilding{},
		house.DictUnit{},
		search.VisitRecord{},
		search.VisitDaily{},
	)
	if err != nil {
		global.GVA_LOG.Error("register table failed", zap.Error(err))
		os.Exit(0)
	}

	err = bizModel()

	if err != nil {
		global.GVA_LOG.Error("register biz_table failed", zap.Error(err))
		os.Exit(0)
	}
	global.GVA_LOG.Info("register table success")

	// 建表完成后回填本期新增字段的存量数据，幂等、可重复执行。
	MigrateResourceFields()
	// 商品配置种子数据：不存在才插入，不覆盖后台改过的配置。
	SeedMembershipProducts()
	// 存量额度迁成权益批次。必须排在服务接请求之前——
	// 额度判断已经切到批次，没迁的用户额度会是 0。
	MigrateMembershipQuota()
	// R-22：功能开关的默认配置。只插缺失的键，不覆盖运营改过的状态。
	SeedFeatureSwitches()
}
