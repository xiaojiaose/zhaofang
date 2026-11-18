package task

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	houseService "github.com/flipped-aurora/gin-vue-admin/server/service/house"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// VirtualNumberExpiry 到期虚拟号解绑 + 过期 token 清理（R-11）。
//
// 这个任务同时是下架路径的补偿：下架时解绑失败（供应商超时等）的绑定
// 会留在 active，由这里重试。所以它必须幂等——service 层用状态条件更新保证。
//
// 和 ResourceExpiry 一样不写 SQL，全部委托 service 层。
// 参数 db 保留只为和 task 包其他任务签名一致。
func VirtualNumberExpiry(db *gorm.DB) error {
	service := houseService.VirtualNumberService{}

	released, err := service.ReleaseExpiredBindings()
	if err != nil {
		global.GVA_LOG.Error("虚拟号到期解绑任务失败", zap.Error(err))
		return err
	}
	if released > 0 {
		global.GVA_LOG.Info("虚拟号已到期解绑", zap.Int("count", released))
	}

	// token 清理失败不影响解绑结果，单独记日志。
	// 过期 token 本身已经拨不通（IsCallTokenValid 按时间拒绝），
	// 这里只是把状态落到 expired，让统计口径准确。
	expired, err := service.ExpireStaleCallTokens()
	if err != nil {
		global.GVA_LOG.Error("过期呼叫token清理失败", zap.Error(err))
		return err
	}
	if expired > 0 {
		global.GVA_LOG.Info("过期呼叫token已清理", zap.Int64("count", expired))
	}
	return nil
}
