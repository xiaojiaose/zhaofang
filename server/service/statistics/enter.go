package statistics

// ServiceGroup 数据中心统计服务组（§10.2，R-25/R-26）。
//
// 只读服务。单独成包是因为它要跨 house、membership、system 三个域取数——
// 放进任何一个 service 包都会让那个包依赖另外两个域的模型。
type ServiceGroup struct {
	DashboardService
}
