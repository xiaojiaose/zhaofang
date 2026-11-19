package house

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"gorm.io/gorm"
)

// R-11 虚拟号外呼的完整调用链：绑定 → 发 token → 解绑。
//
// 本期没有供应商，走空实现，但数据落库和状态流转全部是真的。
// 供应商到位后只需填 VirtualCallProvider 的方法体。

type VirtualNumberService struct{}

// parseFeatureEnabled 解析功能开关。
//
// 默认关闭，而且只认明确的开启值。这个方向是故意的：
// 配置写错（空值、拼错、脏数据）时应当保持关闭——
// 供应商没到位就打开，用户点拨打只会拿到报错。
func parseFeatureEnabled(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "on", "yes", "enabled":
		return true
	default:
		return false
	}
}

// IsEnabled 虚拟号功能是否对外开放。
func (service *VirtualNumberService) IsEnabled() bool {
	if global.GVA_DB == nil {
		return false
	}
	var param system.SysParams
	if err := global.GVA_DB.Where("`key` = ?", house.VirtualNumberParamKey).First(&param).Error; err != nil {
		// 配置项不存在就是没开过，保持关闭。
		return false
	}
	return parseFeatureEnabled(param.Value)
}

// encryptKey 取加密密钥，顺带校验长度。
// 密钥不合法时不降级成明文存储，直接拒绝绑定。
func encryptKey() (string, error) {
	key := global.GVA_CONFIG.VirtualCall.PhoneEncryptKey
	if len(key) != 32 {
		return "", errors.New("虚拟号加密密钥未配置或长度不是32字节")
	}
	return key, nil
}

// BindResource 为房源绑定虚拟号。房东授权完成后调用。
//
// 幂等：已有 active 绑定时直接返回它，不会重复向供应商申请号码——
// 重复申请既浪费号池，也会让旧号码失去对应关系。
func (service *VirtualNumberService) BindResource(resourceID, landlordUserID uint, realPhone string) (*house.VirtualNumberBinding, error) {
	if resourceID == 0 || realPhone == "" {
		return nil, errors.New("参数不完整")
	}

	// 先查有没有生效中的绑定。
	var existing house.VirtualNumberBinding
	err := global.GVA_DB.Where("resource_id = ? AND status = ?", resourceID, house.VirtualBindingActive).
		First(&existing).Error
	if err == nil {
		return &existing, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	key, err := encryptKey()
	if err != nil {
		return nil, err
	}
	cipherText, err := utils.EncryptPhone(key, realPhone)
	if err != nil {
		return nil, err
	}

	// 向供应商申请号码。失败就不写绑定记录——
	// 写一条没有虚拟号的 active 绑定会让后续发 token 以为能拨。
	provider := currentProvider()
	providerBindingID, virtualNumber, err := provider.Bind(realPhone)
	if err != nil {
		return nil, err
	}

	binding := house.VirtualNumberBinding{
		ResourceID:        resourceID,
		LandlordUserID:    landlordUserID,
		RealPhoneCipher:   cipherText,
		MaskedPhone:       house.MaskPhone(realPhone),
		VirtualNumber:     virtualNumber,
		Provider:          provider.Name(),
		ProviderBindingID: providerBindingID,
		Status:            house.VirtualBindingActive,
	}
	if err := global.GVA_DB.Create(&binding).Error; err != nil {
		return nil, err
	}
	return &binding, nil
}

// IssueCallToken 发放呼叫 token。经纪人点「拨打」时调用。
//
// 返回的是 token 明文，只在这一次响应里给前端。库里只存哈希，
// 所以 token 丢了只能重新发，不能找回。
//
// contactEventID 传扣次产生的事件 ID，用于把「花了一次额度」和
// 「打了这个电话」串起来，对账时能对上。
func (service *VirtualNumberService) IssueCallToken(callerUserID, resourceID, contactEventID uint) (string, *house.CallRecord, error) {
	if !service.IsEnabled() {
		return "", nil, ErrProviderNotConfigured
	}
	if callerUserID == 0 {
		return "", nil, errors.New("未登录")
	}
	if err := ensureCallableResource(resourceID); err != nil {
		return "", nil, err
	}

	var binding house.VirtualNumberBinding
	err := global.GVA_DB.Where("resource_id = ? AND status = ?", resourceID, house.VirtualBindingActive).
		First(&binding).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", nil, errors.New("该房源暂不支持虚拟号拨打")
	}
	if err != nil {
		return "", nil, err
	}

	now := time.Now()
	if !house.IsBindingUsable(&binding, now) {
		// 已解绑或已过期。房源下架后走到这里，提示要和「不支持」区分开：
		// 用户看到的应当是房源不可用，而不是功能不支持。
		return "", nil, errors.New("该房源联系方式已失效")
	}

	token, hash, err := newCallToken()
	if err != nil {
		return "", nil, err
	}

	record := house.CallRecord{
		CallTokenHash:  hash,
		ResourceID:     resourceID,
		CallerUserID:   callerUserID,
		BindingID:      binding.ID,
		ContactEventID: contactEventID,
		Provider:       binding.Provider,
		Status:         house.CallStatusPending,
		ExpiresAt:      house.CalcCallTokenExpiry(now),
	}
	if err := global.GVA_DB.Create(&record).Error; err != nil {
		return "", nil, err
	}
	return token, &record, nil
}

// PlaceCall 用 token 真正发起外呼。
//
// 把发 token 和发起呼叫分成两步，是因为 token 要先给到前端，
// 用户点了才拨。同一个 token 只能用一次：用过就离开 pending 状态。
func (service *VirtualNumberService) PlaceCall(callerUserID uint, token string) error {
	if !service.IsEnabled() {
		return ErrProviderNotConfigured
	}

	hash := hashCallToken(token)
	var record house.CallRecord
	err := global.GVA_DB.Where("call_token_hash = ?", hash).First(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return errors.New("呼叫凭证无效")
	}
	if err != nil {
		return err
	}
	// token 只能本人用：拿到别人的 token 也不能借他的额度拨号。
	if record.CallerUserID != callerUserID {
		return errors.New("呼叫凭证无效")
	}
	if !house.IsCallTokenValid(&record, time.Now()) {
		return errors.New("呼叫凭证已失效，请重新获取")
	}
	if err := ensureCallableResource(record.ResourceID); err != nil {
		return err
	}

	var binding house.VirtualNumberBinding
	if err := global.GVA_DB.Where("id = ?", record.BindingID).First(&binding).Error; err != nil {
		return err
	}
	// 再查一次绑定：发 token 到真正拨打之间房源可能已经下架。
	if !house.IsBindingUsable(&binding, time.Now()) {
		return errors.New("该房源联系方式已失效")
	}

	var caller system.SysUser
	if err := global.GVA_DB.Where("id = ?", callerUserID).First(&caller).Error; err != nil {
		return err
	}
	// Claim before calling the provider: checking the token and changing its
	// state after the network call would allow concurrent duplicate calls.
	claim := global.GVA_DB.Model(&house.CallRecord{}).
		Where("id = ? AND status = ? AND expires_at > ?", record.ID, house.CallStatusPending, time.Now()).
		Updates(map[string]interface{}{"status": house.CallStatusCalling, "started_at": time.Now()})
	if claim.Error != nil { return claim.Error }
	if claim.RowsAffected != 1 { return errors.New("呼叫凭证已失效，请重新获取") }

	// 外拨单向：经纪人经虚拟号呼房东，房东侧看到经纪人真实号码。
	providerRequestID, callErr := currentProvider().PlaceCall(binding.VirtualNumber, caller.Phone)

	updates := map[string]interface{}{
		"provider_request_id": providerRequestID,
	}
	if callErr != nil {
		// 失败也落库：产品要求「呼叫失败可查」。
		updates["status"] = house.CallStatusFailed
		updates["fail_reason"] = callErr.Error()
	}
	if err := global.GVA_DB.Model(&house.CallRecord{}).
		Where("id = ?", record.ID).
		// 带状态条件，避免并发重复拨打同一个 token。
		Where("status = ?", house.CallStatusCalling).
		Updates(updates).Error; err != nil {
		return err
	}
	return callErr
}

func ensureCallableResource(resourceID uint) error {
	var resource house.Resource
	if err := global.GVA_DB.Select("id", "status", "approval_status", "source_type").First(&resource, resourceID).Error; err != nil {
		return errors.New("该房源联系方式已失效")
	}
	if resource.Status != house.ResourceStatusOnShelf || (resource.IsLandlordResource() && resource.ApprovalStatus != house.ResourceApprovalPassed) || resource.ApprovalStatus == house.ResourceApprovalRejected {
		return errors.New("该房源联系方式已失效")
	}
	return nil
}

// ReleaseByResource 解绑某套房源的虚拟号，并让未使用的 token 立即失效。
//
// 房源下架、到期、授权失效都走这里。产品要求下架后虚拟号和旧 token 立即失效。
//
// tx 传 nil 时自己开事务；传了就挂在调用方的事务上——
// 下架房源是一个整体操作，解绑不该单独提交。
func (service *VirtualNumberService) ReleaseByResource(tx *gorm.DB, resourceID uint, reason string) error {
	db := tx
	if db == nil {
		db = global.GVA_DB
	}

	var bindings []house.VirtualNumberBinding
	if err := db.Where("resource_id = ? AND status = ?", resourceID, house.VirtualBindingActive).
		Find(&bindings).Error; err != nil {
		return err
	}
	if len(bindings) == 0 {
		// 没有生效绑定就是已经解过或从没绑过，当成功返回。
		// 定时任务会反复调用这里，报错会让它一直重试。
		return nil
	}

	now := time.Now()
	for _, binding := range bindings {
		// 先通知供应商释放号码，再改本地状态。
		//
		// 顺序刻意是这个：供应商失败时本地保持 active，下一轮任务会重试。
		// 反过来先改本地状态的话，供应商那边的号码就永远漏在外面了，
		// 而本地已经没有记录能让任务找到它。
		if err := currentProvider().Unbind(binding.ProviderBindingID); err != nil {
			global.GVA_LOG.Error("虚拟号解绑失败，下一轮任务重试")
			return err
		}

		if err := db.Model(&house.VirtualNumberBinding{}).
			Where("id = ? AND status = ?", binding.ID, house.VirtualBindingActive).
			Updates(map[string]interface{}{
				"status":         house.VirtualBindingReleased,
				"released_at":    now,
				"release_reason": reason,
			}).Error; err != nil {
			return err
		}
	}

	// 让该房源未使用的 token 立即失效。
	// 只动 pending：已完成或已失败的记录是历史，不能改。
	return db.Model(&house.CallRecord{}).
		Where("resource_id = ? AND status = ?", resourceID, house.CallStatusPending).
		Updates(map[string]interface{}{"status": house.CallStatusExpired}).Error
}

// ReleaseExpiredBindings 解绑已过期的绑定，返回处理条数。
// 供 VirtualNumberExpiry 定时任务调用，幂等。
func (service *VirtualNumberService) ReleaseExpiredBindings() (int, error) {
	var bindings []house.VirtualNumberBinding
	err := global.GVA_DB.
		Where("status = ?", house.VirtualBindingActive).
		Where("(expires_at IS NOT NULL AND expires_at <= ?) OR NOT EXISTS (SELECT 1 FROM house_resources r WHERE r.id = house_virtual_number_bindings.resource_id AND r.deleted_at IS NULL AND r.status = ?)", time.Now(), house.ResourceStatusOnShelf).
		Find(&bindings).Error
	if err != nil {
		return 0, err
	}

	released := 0
	for _, binding := range bindings {
		// 逐条解绑，一条失败不影响其余——每套房源的解绑彼此独立，
		// 失败的下一轮会被重新捞出来。
		if err := service.ReleaseByResource(nil, binding.ResourceID, "绑定到期"); err != nil {
			global.GVA_LOG.Error("虚拟号到期解绑失败")
			continue
		}
		released++
	}
	return released, nil
}

// ExpireStaleCallTokens 把过期未使用的 token 标记为失效，返回处理条数。
//
// 不标记也不影响安全（IsCallTokenValid 会按时间拒绝），
// 但状态留在 pending 会让「有多少 token 发出去没用」这类统计失真。
func (service *VirtualNumberService) ExpireStaleCallTokens() (int64, error) {
	result := global.GVA_DB.Model(&house.CallRecord{}).
		Where("status = ? AND expires_at <= ?", house.CallStatusPending, time.Now()).
		Updates(map[string]interface{}{"status": house.CallStatusExpired})
	return result.RowsAffected, result.Error
}

// newCallToken 生成呼叫 token，返回明文和哈希。
//
// 32 字节随机数，足够抗猜测。库里只存哈希：
// 库被读走时拿不到能直接拨号的凭证。
func newCallToken() (token, hash string, err error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	token = base64.RawURLEncoding.EncodeToString(buf)
	return token, hashCallToken(token), nil
}

// hashCallToken 对 token 取 SHA-256。
//
// 这里用 SHA-256 而不是 bcrypt：token 是 32 字节随机数，不存在字典攻击，
// 而 bcrypt 的慢哈希特性在这里只会让每次拨打都多花几十毫秒。
func hashCallToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
