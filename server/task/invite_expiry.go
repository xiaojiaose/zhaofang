package task

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	houseService "github.com/flipped-aurora/gin-vue-admin/server/service/house"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// InviteExpiry 邀约 48 小时未授权自动过期（R-12）。
//
// 每分钟一次。比房源到期任务频繁，因为 48 小时的边界对房东是可感知的：
// 他点进授权页时如果状态还没翻过来，就会看到一个本该失效的页面还能提交。
//
// 幂等由 service 层的条件更新保证（只命中 pending_owner_auth 且已过期的行）。
// 参数 db 保留只为和 task 包其他任务签名一致。
func InviteExpiry(db *gorm.DB) error {
	service := houseService.LandlordInviteService{}
	count, err := service.ExpireOverdueInvites()
	if err != nil {
		global.GVA_LOG.Error("邀约过期任务失败", zap.Error(err))
		return err
	}
	if count > 0 {
		global.GVA_LOG.Info("邀约已过期", zap.Int64("count", count))
	}
	return nil
}
