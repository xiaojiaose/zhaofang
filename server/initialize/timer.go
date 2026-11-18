package initialize

import (
	"fmt"
	"github.com/flipped-aurora/gin-vue-admin/server/task"

	"github.com/robfig/cron/v3"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
)

func Timer() {
	go func() {
		var option []cron.Option
		option = append(option, cron.WithSeconds())
		// 清理DB定时任务
		_, err := global.GVA_Timer.AddTaskByFunc("ClearDB", "@daily", func() {
			err := task.ClearTable(global.GVA_DB) // 定时任务方法定在task文件包中
			if err != nil {
				fmt.Println("timer error:", err)
			}
		}, "定时清理数据库【日志，黑名单】内容", option...)
		if err != nil {
			fmt.Println("add timer error:", err)
		}

		// 其他定时任务定在这里 参考上方使用方法

		_, err = global.GVA_Timer.AddTaskByFunc("StatistVisits", "0 0 2 * * *", func() {
			err = task.StatisticVisits(global.GVA_DB) // 定时任务方法定在task文件包中
			if err != nil {
				fmt.Println("timer StatistVisits error:", err)
			}
		}, "", option...)
		if err != nil {
			fmt.Println("add StatistVisits error:", err)
		}

		_, err = global.GVA_Timer.AddTaskByFunc("StatisticSalerVisit", "0 0 1 * * *", func() {
			err = task.StatisticSalerVisit(global.GVA_DB) // 定时任务方法定在task文件包中
			if err != nil {
				fmt.Println("timer StatisticSalerVisit error:", err)
			}
		}, "", option...)
		if err != nil {
			fmt.Println("add StatisticSalerVisit error:", err)
		}

		_, err = global.GVA_Timer.AddTaskByFunc("RewardAutoApprove", "0 0 * * * *", func() {
			err = task.RewardAutoApprove(global.GVA_DB)
			if err != nil {
				fmt.Println("timer RewardAutoApprove error:", err)
			}
		}, "", option...)
		if err != nil {
			fmt.Println("add RewardAutoApprove error:", err)
		}

		// R-12：邀约 48 小时未授权自动过期。每分钟一次。
		// 48 小时的边界对房东可感知：他点进授权页时状态没翻过来，
		// 就会看到一个本该失效的页面还能提交。
		_, err = global.GVA_Timer.AddTaskByFunc("InviteExpiry", "0 * * * * *", func() {
			if err := task.InviteExpiry(global.GVA_DB); err != nil {
				fmt.Println("timer InviteExpiry error:", err)
			}
		}, "邀约超时过期", option...)
		if err != nil {
			fmt.Println("add InviteExpiry error:", err)
		}

		// R-11：到期虚拟号解绑 + 过期呼叫 token 清理。每分钟一次。
		// 比房源到期任务频繁，因为它还承担下架解绑失败的补偿：
		// 房源下架后虚拟号必须尽快失效，拖久了等于联系方式还能用。
		_, err = global.GVA_Timer.AddTaskByFunc("VirtualNumberExpiry", "0 * * * * *", func() {
			if err := task.VirtualNumberExpiry(global.GVA_DB); err != nil {
				fmt.Println("timer VirtualNumberExpiry error:", err)
			}
		}, "到期虚拟号解绑", option...)
		if err != nil {
			fmt.Println("add VirtualNumberExpiry error:", err)
		}

		// 权益批次到期：标记批次、尝试迁移占用的房源、迁不动的下架或取消推广。
		// 每 5 分钟一次。和房源到期同一个量级的频率——批次到期是按天算的，
		// 几分钟延迟对业务无影响，但这个任务要逐套房源处理，跑太频繁会叠加。
		_, err = global.GVA_Timer.AddTaskByFunc("EntitlementExpiry", "0 */5 * * * *", func() {
			if err := task.EntitlementExpiry(global.GVA_DB); err != nil {
				fmt.Println("timer EntitlementExpiry error:", err)
			}
		}, "权益批次到期处理", option...)
		if err != nil {
			fmt.Println("add EntitlementExpiry error:", err)
		}

		// R-01：到期房源自动下架。每 5 分钟一次。
		// 频率不需要更高——窗口是按天算的，5 分钟的延迟对业务无影响，
		// 但每分钟跑一次会在房源量大时反复扫表。
		_, err = global.GVA_Timer.AddTaskByFunc("ResourceExpiry", "0 */5 * * * *", func() {
			if err := task.ResourceExpiry(global.GVA_DB); err != nil {
				fmt.Println("timer ResourceExpiry error:", err)
			}
		}, "到期房源自动下架", option...)
		if err != nil {
			fmt.Println("add ResourceExpiry error:", err)
		}

		// §10.1：索引同步失败的补偿重试。每分钟一次。
		//
		// 频率比其他任务高是刻意的：房源保存后搜不到自己的房源，
		// 是用户立刻能感知的问题，拖 5 分钟会被当成功能坏了。
		// 队列平时是空的，空跑一次查询的代价可以忽略。
		_, err = global.GVA_Timer.AddTaskByFunc("IndexSyncRetry", "0 * * * * *", func() {
			if err := task.IndexSyncRetry(global.GVA_DB); err != nil {
				fmt.Println("timer IndexSyncRetry error:", err)
			}
		}, "搜索索引同步补偿重试", option...)
		if err != nil {
			fmt.Println("add IndexSyncRetry error:", err)
		}

		// §9 的 PopupCleanup：清理过期的弹窗展示记录。每天凌晨 3 点。
		//
		// 挑凌晨是因为这是个删除任务，会扫 shown_at 索引。
		// 白天跑会和首页弹窗投放的写入抢锁，而那条路径是用户打开 App
		// 第一眼就要等的接口。
		_, err = global.GVA_Timer.AddTaskByFunc("PopupCleanup", "0 0 3 * * *", func() {
			if err := task.PopupCleanup(global.GVA_DB); err != nil {
				fmt.Println("timer PopupCleanup error:", err)
			}
		}, "清理过期弹窗展示记录", option...)
		if err != nil {
			fmt.Println("add PopupCleanup error:", err)
		}

	}()
}
