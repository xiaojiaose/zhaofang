package initialize

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"go.uber.org/zap"
)

// MigrateResourceFields 为缺少来源的存量房源补充经纪人来源。
func MigrateResourceFields() {
	db := global.GVA_DB
	if db == nil {
		return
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
