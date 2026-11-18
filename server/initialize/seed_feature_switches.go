package initialize

import (
	featureService "github.com/flipped-aurora/gin-vue-admin/server/service/feature"
)

// SeedFeatureSwitches 写入功能开关的默认配置（R-22）。
//
// 只插缺失的键，已存在的一律不动。
// 覆盖的话，运营刻意关停的功能会在下次重启时自己重新上线——
// 而重启通常发生在发版时，没人会想到去检查开关状态。
//
// 为什么需要种子数据而不是只靠代码里的默认值：
// 后台页面要展示全部开关让运营操作。表是空的时候页面也能显示
// （List 会用默认值补齐），但运营改了之后才会产生行，
// 这中间"没有行"和"有行且值等于默认值"对运营是一样的，
// 先插进去能让后台列表和数据库状态一致。
func SeedFeatureSwitches() {
	switchService := featureService.SwitchService{}
	switchService.Seed()
}
