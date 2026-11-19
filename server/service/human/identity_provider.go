package human

import (
	"errors"
	"os"
	"strings"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
)

// IdentityProvider 实名核验供应商的抽象（R-17）。
//
// 接口只有一个方法。各家实名接口的差异（二要素/三要素、是否带人脸）
// 不往抽象里塞——真需要时再加，而不是现在猜一个大接口。
type IdentityProvider interface {
	// Name 供应商标识，落库到 verification.provider，用于对账和排查。
	Name() string

	// Verify 核验姓名和证件号是否一致。
	//
	// idNumber 是明文，只在这次调用的生命周期内存在：
	// 不得落盘、不得打日志、不得放进返回值。
	//
	// 返回值的三种组合，调用方必须区分对待：
	//   passed=true,  err=nil   核验通过
	//   passed=false, err=nil   供应商给出了明确的「不一致」结论 → 记一条 failed
	//   err!=nil                没拿到结论（网络、限流、欠费）→ 什么都不记
	//
	// 第二种和第三种混在一起是最容易写错的地方：把调用失败记成 failed，
	// 用户会看到"实名失败"，但其实只是供应商超时，重试就能过。
	Verify(realName, idNumber string) (providerRequestID string, passed bool, failReason string, err error)
}

// ErrIdentityProviderNotConfigured 没有配置供应商时返回这个。
//
// 可判定的错误而不是裸 errors.New：上层要能区分「没对接供应商」
// 和「供应商调用失败」——前者是预期状态，不该记 error 日志刷屏。
var ErrIdentityProviderNotConfigured = errors.New("实名核验暂未开放，请联系客服人工核验")

// noopIdentityProvider 空实现。供应商到位前的占位。
//
// 返回 err 而不是 passed=false：没对接供应商时拿不到任何结论，
// 记一条 failed 会让用户以为自己填错了，还会挡住后续重试
// （已失败的记录会被当成"核验过了"）。
type noopIdentityProvider struct{}

func (noopIdentityProvider) Name() string { return "noop" }

func (noopIdentityProvider) Verify(string, string) (string, bool, string, error) {
	return "", false, "", ErrIdentityProviderNotConfigured
}

// currentIdentityProvider 返回当前生效的供应商。
func currentIdentityProvider() IdentityProvider {
	// Read directly from Viper so the AppCode is absent from config.Server,
	// which is returned by the system configuration API.
	var appCode string
	if global.GVA_VP != nil {
		appCode = strings.TrimSpace(global.GVA_VP.GetString("identity.app-code"))
	}
	if appCode == "" {
		appCode = strings.TrimSpace(os.Getenv("ALIYUN_IDENTITY_APPCODE"))
	}
	if appCode != "" {
		return newAliyunIdentityProvider(appCode)
	}
	return noopIdentityProvider{}
}
