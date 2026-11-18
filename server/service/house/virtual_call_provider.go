package house

import (
	"errors"
)

// VirtualCallProvider 虚拟号供应商的抽象。
//
// 本期没有确定对接方，所以这里只定接口和空实现。供应商到位后：
// 新建一个实现这个接口的类型（比如 aliyunAXBProvider），填上三个方法体，
// 在 currentProvider() 里按配置返回它。调用方和数据落库都不用改。
//
// 接口刻意定得小：只有绑定、解绑、发起呼叫三件事。供应商各家的号池管理、
// 计费、录音接口差异很大，不往抽象里塞——真需要时再加方法，
// 而不是现在猜一个大接口出来。
type VirtualCallProvider interface {
	// Name 供应商标识，落库到 binding.provider，用于对账和多供应商共存。
	Name() string

	// Bind 为一个真实号码申请虚拟号。
	// realPhone 是解密后的明文，只在这次调用的生命周期内存在，不得落盘或打日志。
	// 返回供应商侧的绑定ID和分配到的虚拟号。
	Bind(realPhone string) (providerBindingID, virtualNumber string, err error)

	// Unbind 释放虚拟号。providerBindingID 是 Bind 时拿到的。
	// 实现必须对「已经解绑过」的输入返回 nil：解绑会被定时任务重试，
	// 第二次调用报错会让记录永远停在解绑中。
	Unbind(providerBindingID string) error

	// PlaceCall 发起一次外呼。单向：caller 呼 virtualNumber 背后的房东。
	// 返回供应商请求号，落库用于对账和排查。
	PlaceCall(virtualNumber, callerPhone string) (providerRequestID string, err error)
}

// ErrProviderNotConfigured 没有配置供应商时所有调用返回这个。
//
// 用一个可判定的错误而不是裸 errors.New：上层要能区分
// 「功能没开/没供应商」和「供应商调用失败」——前者是预期状态，
// 不该记 error 日志刷屏。
var ErrProviderNotConfigured = errors.New("虚拟号功能暂未开放")

// noopProvider 空实现。供应商到位前的占位。
//
// 三个方法的返回值不是随便填的：
//   - Bind 返回错误，因为拿不到虚拟号就不该写出一条 active 绑定；
//   - Unbind 返回 nil，因为没有外部资源需要释放，解绑在本地标记就完整了，
//     报错反而会让定时任务反复重试一件已经做完的事；
//   - PlaceCall 返回错误，让前端拿到明确的「功能未开放」。
type noopProvider struct{}

func (noopProvider) Name() string { return "noop" }

func (noopProvider) Bind(string) (string, string, error) {
	return "", "", ErrProviderNotConfigured
}

func (noopProvider) Unbind(string) error { return nil }

func (noopProvider) PlaceCall(string, string) (string, error) {
	return "", ErrProviderNotConfigured
}

// currentProvider 返回当前生效的供应商。
//
// 供应商到位后在这里按配置分发，例如：
//
//	switch global.GVA_CONFIG.VirtualCall.Provider {
//	case "aliyun":
//	    return aliyunAXBProvider{}
//	}
//
// 现在只有空实现。
func currentProvider() VirtualCallProvider {
	return noopProvider{}
}
