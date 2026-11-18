package initialize

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"go.uber.org/zap"
)

// MigrateResourceFields 回填本期新增的房源字段。
//
// AutoMigrate 只能靠列默认值回填，没有默认值的字段存量行会是零值，
// 所以长短租价格必须单独回填一次。
//
// 本函数每次启动都会执行，必须保持幂等：所有 UPDATE 都带条件，
// 只碰还没回填过的行，不覆盖已经有值的数据。
// 存量回填完成后可以删除本文件，删除前确认线上已执行过一次。
func MigrateResourceFields() {
	db := global.GVA_DB
	if db == nil {
		return
	}

	// 长租价格来自原来的单一价格字段。
	// 条件 long_price = 0 AND price > 0 保证只回填没迁移过的行。
	if err := db.Exec(
		"UPDATE house_resources SET long_price = price WHERE long_price = 0 AND price > 0",
	).Error; err != nil {
		global.GVA_LOG.Error("回填 long_price 失败", zap.Error(err))
	}

	if err := db.Exec(
		"UPDATE house_resources SET long_commission = commission_price WHERE long_commission = 0 AND commission_price > 0",
	).Error; err != nil {
		global.GVA_LOG.Error("回填 long_commission 失败", zap.Error(err))
	}

	// source_type 的列默认值是 agent，但如果列是在没有默认值的情况下先建出来的，
	// 存量行会是空串，这里补一次兜底。
	if err := db.Exec(
		"UPDATE house_resources SET source_type = ? WHERE source_type = '' OR source_type IS NULL",
		house.ResourceSourceAgent,
	).Error; err != nil {
		global.GVA_LOG.Error("回填 source_type 失败", zap.Error(err))
	}

	// landlord_user_id 不需要回填：存量房源全是经纪人录入的，没有房东来源。

	global.GVA_LOG.Info("房源新增字段回填完成")
}
