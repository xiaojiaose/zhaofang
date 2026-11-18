package human

import (
	"errors"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/human"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"gorm.io/gorm"
)

// 实名认证服务（原型 10a / 10b，R-17 / R-18）。
//
// 四条硬约束，顺序就是代码里的顺序：
//  1. 格式校验不过不调第三方（原型 10a 明确要求）。
//  2. 第三方核验失败不能变成已实名。
//  3. 不保存身份证原文——只存脱敏值，连密文都不存。
//  4. 档案不可由用户编辑。

type IdentityService struct{}

// identityEncryptKey 姓名密文的加密密钥。
//
// 复用虚拟号那把密钥（config: virtual-call.phone-encrypt-key）。
// 配置段的名字比实际用途窄了，这是个已知的命名问题，但没有改：
// config.yaml 不在 git 里，改 key 名会让所有已部署环境在运维手动改配置前
// 静默取不到密钥。要改的话得连发布流程一起安排，不能顺手改。
//
// 共用一把密钥的后果是密钥轮换的影响面变大（虚拟号和实名的密文一起失效），
// 但轮换本来就会让已有密文全部解不开，多一个使用方不改变这个事实，
// 只会多一个需要重新采集的字段。
func identityEncryptKey() (string, error) {
	key := global.GVA_CONFIG.VirtualCall.PhoneEncryptKey
	if len(key) != 32 {
		return "", errors.New("敏感信息加密密钥未配置或长度不是32字节")
	}
	return key, nil
}

// SubmitRequest 用户提交实名核验。
//
// IDNumber 是明文证件号，只在这个结构体的生命周期内存在：
// 不落库、不打日志、不进响应。方法返回后就该被 GC。
type SubmitRequest struct {
	UserID       uint
	IdentityType string // human.IdentityTypeAgent / IdentityTypeLandlord
	RealName     string
	IDNumber     string
}

// Submit 提交实名核验。
//
// 返回的 *human.IdentityVerification 里不含证件号原文，可以直接给上层。
func (service *IdentityService) Submit(req SubmitRequest) (*human.IdentityVerification, error) {
	if req.UserID == 0 {
		return nil, errors.New("请先登录")
	}
	if !human.IsValidIdentityType(req.IdentityType) {
		return nil, errors.New("身份类型不合法")
	}

	// ===== 约束 1：格式校验不过，不调第三方 =====
	// 这道校验在最前面，而且在任何网络调用之前。
	name := strings.TrimSpace(req.RealName)
	if name == "" {
		return nil, errors.New("请填写真实姓名")
	}
	// 姓名长度上限防脏数据，不做字符集校验：
	// 少数民族姓名带点、外籍姓名带空格和字母，都是合法的。
	if len([]rune(name)) > 32 {
		return nil, errors.New("姓名长度不合法")
	}
	idNumber := human.NormalizeIDCard(req.IDNumber)
	if !human.IsValidIDCard(idNumber) {
		return nil, errors.New("身份证号格式不正确")
	}

	// 已经实名通过的不再重复核验：第三方核验是按次计费的，
	// 重复提交同一个人等于白花钱。
	existing, err := service.activeRecord(req.UserID, req.IdentityType)
	if err != nil {
		return nil, err
	}
	if existing != nil && existing.IsVerified() {
		return existing, nil
	}

	key, err := identityEncryptKey()
	if err != nil {
		return nil, err
	}
	nameCipher, err := utils.EncryptSensitive(key, name)
	if err != nil {
		return nil, errors.New("姓名加密失败")
	}

	// ===== 调用第三方 =====
	provider := currentIdentityProvider()
	requestID, passed, failReason, err := provider.Verify(name, idNumber)
	if err != nil {
		// 没拿到结论（网络、限流、供应商未对接）：什么都不记。
		//
		// 不记 failed：那会让用户看到"实名失败"，但其实只是没调通，
		// 而且 failed 记录会被 activeRecord 当成"核验过了"，挡住重试。
		// 不记 pending：本期是同步核验，没有回调来推进状态，
		// pending 记录会永远停在那里。
		return nil, err
	}

	now := time.Now()
	record := human.IdentityVerification{
		UserID:            req.UserID,
		IdentityType:      req.IdentityType,
		RealNameCipher:    nameCipher,
		RealNameMasked:    human.MaskRealName(name),
		MaskedIDNumber:    human.MaskIDNumber(idNumber),
		Provider:          provider.Name(),
		ProviderRequestID: requestID,
	}

	// ===== 约束 2：核验失败不能变成已实名 =====
	if passed {
		record.Result = human.IdentityVerified
		record.VerifiedAt = &now
	} else {
		record.Result = human.IdentityFailed
		// 只记供应商给的结论文本，不记原始报文——那里可能带证件号。
		record.FailReason = failReason
	}

	err = global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&record).Error; err != nil {
			return err
		}
		return service.syncProfile(tx, record)
	})
	if err != nil {
		return nil, err
	}

	if !passed {
		if record.FailReason != "" {
			return &record, errors.New("实名核验未通过：" + record.FailReason)
		}
		return &record, errors.New("实名核验未通过")
	}
	return &record, nil
}

// VerifyManuallyRequest 后台人工核验。
type VerifyManuallyRequest struct {
	UserID       uint
	IdentityType string
	RealName     string
	IDNumber     string
	OperatorID   uint
	Remark       string
}

// VerifyManually 后台人工置为已实名。
//
// 为什么要有这条路径：本期没有实名供应商，Submit 走到 noop 实现一定返回错误，
// 也就是说没有这个方法，实名功能在供应商到位之前完全不可用——
// 而实名是经纪人录入房源的前置条件（原型 04e 第 1 条）。
//
// 运营拿到用户线下提供的证件照片，核对后在后台录入。
// 和 Submit 的区别只有「结论由谁给」：格式校验、脱敏、不存原文完全一致。
func (service *IdentityService) VerifyManually(req VerifyManuallyRequest) (*human.IdentityVerification, error) {
	if req.UserID == 0 {
		return nil, errors.New("请指定用户")
	}
	if !human.IsValidIdentityType(req.IdentityType) {
		return nil, errors.New("身份类型不合法")
	}
	if req.OperatorID == 0 {
		// 人工核验必须留操作人：这是唯一不经第三方就能变成已实名的入口，
		// 查不到是谁操作的话，出问题没法追责。
		return nil, errors.New("缺少操作人")
	}
	name := strings.TrimSpace(req.RealName)
	if name == "" {
		return nil, errors.New("请填写真实姓名")
	}
	idNumber := human.NormalizeIDCard(req.IDNumber)
	if !human.IsValidIDCard(idNumber) {
		return nil, errors.New("身份证号格式不正确")
	}

	key, err := identityEncryptKey()
	if err != nil {
		return nil, err
	}
	nameCipher, err := utils.EncryptSensitive(key, name)
	if err != nil {
		return nil, errors.New("姓名加密失败")
	}

	now := time.Now()
	record := human.IdentityVerification{
		UserID:         req.UserID,
		IdentityType:   req.IdentityType,
		RealNameCipher: nameCipher,
		RealNameMasked: human.MaskRealName(name),
		MaskedIDNumber: human.MaskIDNumber(idNumber),
		Result:         human.IdentityVerified,
		Provider:       human.IdentityProviderManual,
		VerifiedAt:     &now,
		OperatorID:     req.OperatorID,
		FailReason:     req.Remark,
	}

	err = global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&record).Error; err != nil {
			return err
		}
		return service.syncProfile(tx, record)
	})
	if err != nil {
		return nil, err
	}
	return &record, nil
}

// IdentityProfile 实名档案，对外展示用（原型 10b）。
//
// 不直接返回 human.IdentityVerification：那个结构体带 RealNameCipher，
// 虽然打了 json:"-"，但依赖一个 tag 来保证不泄露太脆弱——
// 这里显式挑字段，多一道保险。
type IdentityProfile struct {
	Verified bool `json:"verified"`
	// Status 取值同 human.Identity*，前端按它决定展示实名入口还是档案。
	Status         string     `json:"status"`
	RealNameMasked string     `json:"realNameMasked"`
	MaskedIDNumber string     `json:"maskedIdNumber"`
	Provider       string     `json:"provider"`
	VerifiedAt     *time.Time `json:"verifiedAt"`
	FailReason     string     `json:"failReason"`
}

// GetProfile 取实名档案。
//
// 没有记录时返回未实名的零值档案而不是报错：前端要据此展示实名入口，
// 报错会让它没法区分"没实名"和"查询失败"。
// 这和 LandlordResourceService.GetProfile 是同一个口径。
func (service *IdentityService) GetProfile(userID uint, identityType string) (*IdentityProfile, error) {
	if userID == 0 {
		return nil, errors.New("请先登录")
	}
	if !human.IsValidIdentityType(identityType) {
		return nil, errors.New("身份类型不合法")
	}

	record, err := service.activeRecord(userID, identityType)
	if err != nil {
		return nil, err
	}
	if record == nil {
		return &IdentityProfile{Verified: false, Status: human.IdentityNone}, nil
	}
	return &IdentityProfile{
		Verified:       record.IsVerified(),
		Status:         record.Result,
		RealNameMasked: record.RealNameMasked,
		MaskedIDNumber: record.MaskedIDNumber,
		Provider:       record.Provider,
		VerifiedAt:     record.VerifiedAt,
		FailReason:     record.FailReason,
	}, nil
}

// IsVerified 用户是否已实名。
//
// 录入房源、发起邀约这类前置校验用这个，不要去读
// LandlordProfile.IdentityStatus：那个字段是缓存（为了列表不用联表），
// identity_verifications 才是唯一事实来源。
func (service *IdentityService) IsVerified(userID uint, identityType string) (bool, error) {
	if userID == 0 || !human.IsValidIdentityType(identityType) {
		return false, nil
	}
	var count int64
	err := global.GVA_DB.Model(&human.IdentityVerification{}).
		Where("user_id = ? AND identity_type = ? AND result = ?",
			userID, identityType, human.IdentityVerified).
		Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// DeleteRecord 后台删除实名记录并把用户状态回退为未实名（R-18）。
//
// 软删除：GVA_MODEL 带 DeletedAt，Delete 走的是软删。
// 不能硬删——实名记录是合规留痕，删了之后出纠纷没法证明平台核验过。
func (service *IdentityService) DeleteRecord(recordID, operatorID uint) error {
	if recordID == 0 {
		return errors.New("请指定实名记录")
	}
	if operatorID == 0 {
		return errors.New("缺少操作人")
	}

	var record human.IdentityVerification
	if err := global.GVA_DB.Where("id = ?", recordID).First(&record).Error; err != nil {
		return err
	}

	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		// 先记操作人再删：软删之后再 Updates 会被 DeletedAt 条件挡掉。
		if err := tx.Model(&human.IdentityVerification{}).
			Where("id = ?", recordID).
			Update("operator_id", operatorID).Error; err != nil {
			return err
		}
		if err := tx.Delete(&human.IdentityVerification{}, recordID).Error; err != nil {
			return err
		}
		// 状态回退：房东档案上的缓存字段要跟着清，
		// 否则记录删了但房东端还显示"已实名"。
		if record.IdentityType == human.IdentityTypeLandlord {
			return tx.Model(&human.LandlordProfile{}).
				Where("wx_user_id = ?", record.UserID).
				Updates(map[string]interface{}{
					"identity_status":          human.IdentityNone,
					"identity_verification_id": 0,
				}).Error
		}
		return nil
	})
}

// activeRecord 取用户当前生效的实名记录。
//
// 一个用户可能有多条记录（失败后重试会各记一条），取最新那条。
// 但「通过」优先于「最新」：如果有通过记录，它才是当前状态——
// 已实名的人再提交一次失败的核验，不该把他变成未实名。
func (service *IdentityService) activeRecord(userID uint, identityType string) (*human.IdentityVerification, error) {
	var verified human.IdentityVerification
	err := global.GVA_DB.
		Where("user_id = ? AND identity_type = ? AND result = ?",
			userID, identityType, human.IdentityVerified).
		Order("id desc").
		First(&verified).Error
	if err == nil {
		return &verified, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	var latest human.IdentityVerification
	err = global.GVA_DB.
		Where("user_id = ? AND identity_type = ?", userID, identityType).
		Order("id desc").
		First(&latest).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &latest, nil
}

// syncProfile 把实名结论同步到房东档案的缓存字段。
//
// 只有房东有档案表。经纪人的实名状态没有缓存字段，
// 一律从 identity_verifications 实时查（IsVerified）。
//
// 用 Updates 而不是 Save：房东可能还没有档案记录（没授权过房源），
// 这时什么都不更新是对的——等他授权时 upsertProfile 会建档，
// 那边会读 identity_verifications 补上状态。
func (service *IdentityService) syncProfile(tx *gorm.DB, record human.IdentityVerification) error {
	if record.IdentityType != human.IdentityTypeLandlord {
		return nil
	}
	return tx.Model(&human.LandlordProfile{}).
		Where("wx_user_id = ?", record.UserID).
		Updates(map[string]interface{}{
			"identity_status":          record.Result,
			"identity_verification_id": record.ID,
		}).Error
}
