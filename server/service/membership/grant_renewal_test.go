package membership

import (
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestRenewalDoesNotExpireCurrentMembership(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:renewal?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&system.SysUser{}, &model.MembershipLevelPackage{}, &model.MembershipUserLevelPackage{}, &model.MembershipUserBenefit{}, &model.OfflinePayment{}, &model.MembershipUserBenefitRecord{}); err != nil {
		t.Fatal(err)
	}
	old := global.GVA_DB
	global.GVA_DB = db
	t.Cleanup(func() { global.GVA_DB = old })
	user := system.SysUser{UUID: uuid.New(), Username: "renewal-agent"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	plan := model.MembershipLevelPackage{Code: "basic-renew", Name: "basic", PlanType: model.PlanTypePaid, DurationDays: 30, PublishQuota: 20, Enabled: true}
	if err := db.Create(&plan).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	end := now.Add(7 * 24 * time.Hour)
	current := model.MembershipUserLevelPackage{UserID: user.ID, PlanID: plan.ID, PlanCode: plan.Code, StartsAt: now.Add(-time.Hour), ExpiresAt: &end, Status: model.MembershipActive}
	if err := db.Create(&current).Error; err != nil {
		t.Fatal(err)
	}
	result, err := (&GrantService{}).Grant(GrantRequest{UserID: user.ID, ProductType: model.ProductTypeMembership, ProductCode: plan.Code, PaymentDate: now, OperatorID: 1, IdempotencyKey: "renewal-test"})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.First(&current, current.ID).Error; err != nil {
		t.Fatal(err)
	}
	if !current.IsActive(now) || result.Membership.Status != model.MembershipPending || !result.Membership.StartsAt.Equal(end) || result.Membership.IsActive(now) {
		t.Fatalf("renewal interrupted current membership: current=%+v renewed=%+v", current, result.Membership)
	}
}

func TestCancelUnusedContactPackageWritesUnifiedLedger(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:cancel-contact-ledger?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&system.SysUser{}, &model.MembershipUserBenefit{}, &model.OfflinePayment{}, &model.MembershipUserBenefitRecord{}, &model.MembershipUserLevelPackage{}); err != nil {
		t.Fatal(err)
	}
	old := global.GVA_DB
	global.GVA_DB = db
	t.Cleanup(func() { global.GVA_DB = old })
	user := system.SysUser{UUID: uuid.New(), Username: "cancel-contact-ledger"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	payment := model.OfflinePayment{UserID: user.ID, Status: model.PaymentActive, IdempotencyKey: "cancel-contact-ledger"}
	if err := db.Create(&payment).Error; err != nil {
		t.Fatal(err)
	}
	lot := model.MembershipUserBenefit{UserID: user.ID, EntitlementType: model.EntitlementLandlordContact, SourceKind: model.SourceKindPackage, SourcePaymentID: payment.ID, TotalAmount: 5, StartsAt: time.Now().Add(-time.Hour), Status: model.LotStatusActive}
	if err := db.Create(&lot).Error; err != nil {
		t.Fatal(err)
	}
	if err := (&GrantService{}).CancelPayment(payment.ID, 1, "测试作废"); err != nil {
		t.Fatal(err)
	}
	var record model.MembershipUserBenefitRecord
	if err := db.Where("action = ? AND entitlement_lot_id = ?", "reverse", lot.ID).First(&record).Error; err != nil || record.ChangeAmount != -5 || record.SourceID != payment.ID {
		t.Fatalf("incorrect reversal: %+v %v", record, err)
	}
	if err := db.First(&lot, lot.ID).Error; err != nil || lot.Status != model.LotStatusCancelled {
		t.Fatalf("lot not cancelled: %+v %v", lot, err)
	}
}
