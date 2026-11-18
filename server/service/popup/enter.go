package popup

// ServiceGroup 弹窗服务组（原型 01b，R-23）。
//
// 只有一个服务。单独成组而不是挂到 house 或 system 下：
// 弹窗和房源业务没有任何数据关联，放进 house 包会让那个包
// 继续膨胀，而它已经是整个项目里最大的 service 包了。
type ServiceGroup struct {
	AdService
}
