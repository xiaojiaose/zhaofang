package config

// VirtualCall 虚拟号外呼配置（R-11）。
//
// 本期没有确定供应商，Provider 留空即走空实现。
// 密钥放配置而不是 sys_params：它是机密，不该让后台参数页能读到。
// 功能开关则放 sys_params（key: virtual_number_enabled），运营可随时关停。
type VirtualCall struct {
	// Provider 供应商标识，空值表示未对接，走空实现。
	Provider string `mapstructure:"provider" json:"provider" yaml:"provider"`
	// AppKey / AppSecret 供应商凭证，到位后填。
	AppKey    string `mapstructure:"app-key" json:"app-key" yaml:"app-key"`
	AppSecret string `mapstructure:"app-secret" json:"app-secret" yaml:"app-secret"`
}
