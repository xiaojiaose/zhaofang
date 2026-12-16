package config

type System struct {
	Env               string `mapstructure:"env" json:"env" yaml:"env"`
	WxLoginTestMobile string `mapstructure:"wx-login-test-mobile" json:"-" yaml:"wx-login-test-mobile"`
	WxLoginTestCode   string `mapstructure:"wx-login-test-code" json:"-" yaml:"wx-login-test-code"`
	DbType            string `mapstructure:"db-type" json:"db-type" yaml:"db-type"`    // 数据库类型:mysql(默认)|sqlite|sqlserver|postgresql
	OssType           string `mapstructure:"oss-type" json:"oss-type" yaml:"oss-type"` // Oss类型
	RouterPrefix      string `mapstructure:"router-prefix" json:"router-prefix" yaml:"router-prefix"`
	Addr              int    `mapstructure:"addr" json:"addr" yaml:"addr"` // 端口值
	LimitCountIP      int    `mapstructure:"iplimit-count" json:"iplimit-count" yaml:"iplimit-count"`
	LimitTimeIP       int    `mapstructure:"iplimit-time" json:"iplimit-time" yaml:"iplimit-time"`
	UseMultipoint     bool   `mapstructure:"use-multipoint" json:"use-multipoint" yaml:"use-multipoint"`    // 多点登录拦截
	UseRedis          bool   `mapstructure:"use-redis" json:"use-redis" yaml:"use-redis"`                   // 使用redis
	UseMongo          bool   `mapstructure:"use-mongo" json:"use-mongo" yaml:"use-mongo"`                   // 使用mongo
	UseStrictAuth     bool   `mapstructure:"use-strict-auth" json:"use-strict-auth" yaml:"use-strict-auth"` // 使用树形角色分配模式
	AppID             string `mapstructure:"app-id" json:"app-id" yaml:"app-ido"`                           // 小程序AppID
	AppSecret         string `mapstructure:"app-secret" json:"app-secret" yaml:"app-secret"`                // 小程序AppSecret
	Default           string `mapstructure:"default" json:"default" yaml:"default"`
}
