package audit

// ServiceGroup 审计服务组（§8.2 操作记录、§10.3 授权与下架留痕）。
//
// 写和读分成两个服务：写在业务路径上，失败不该影响业务；
// 读是后台排查工具，失败就该报错让人看到。
// 合成一个服务会让这两种错误处理策略混在同一个类型上。
type ServiceGroup struct {
	RecorderService
	QueryService
}
