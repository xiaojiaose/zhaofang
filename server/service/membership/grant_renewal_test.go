package membership

import (
	"encoding/json"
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

func TestPromotionPackagesGrantSeparateStackableBenefits(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:promotion-packages?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&system.SysUser{}, &model.MembershipLevelPackage{}, &model.MembershipBenefitPackage{}, &model.MembershipUserLevelPackage{}, &model.MembershipUserBenefit{}, &model.OfflinePayment{}, &model.MembershipUserBenefitRecord{}); err != nil {
		t.Fatal(err)
	}
	old := global.GVA_DB
	global.GVA_DB = db
	t.Cleanup(func() { global.GVA_DB = old })
	user := system.SysUser{UUID: uuid.New(), Username: "promotion-package"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	plan := model.MembershipLevelPackage{Code: "paid-promotion", Name: "会员", PlanType: model.PlanTypePaid, Enabled: true}
	if err := db.Create(&plan).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	member := model.MembershipUserLevelPackage{UserID: user.ID, PlanID: plan.ID, StartsAt: now.Add(-time.Hour), Status: model.MembershipActive}
	if err := db.Create(&member).Error; err != nil {
		t.Fatal(err)
	}
	pkg := model.MembershipBenefitPackage{Code: "test-promotion", Name: "推广包", PackageType: model.PackagePromotion, EntitlementType: model.EntitlementPromotionSlot, Quantity: 3, DurationDays: 30, Enabled: true}
	if err := (&ProductService{}).SavePackage(&pkg); err != nil {
		t.Fatal(err)
	}
	var firstID uint
	for i, key := range []string{"promotion-1", "promotion-2"} {
		quantity, expected := 5, 3
		req := GrantRequest{UserID: user.ID, ProductType: model.ProductTypePackage, ProductCode: pkg.Code, PaymentDate: now, OperatorID: 1, IdempotencyKey: key}
		if i == 1 {
			req.Quantity, expected = &quantity, quantity
		}
		result, err := (&GrantService{}).Grant(req)
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Lots) != 1 || result.Lots[0].TotalAmount != expected || result.Lots[0].EntitlementType != model.EntitlementPromotionSlot || result.Lots[0].ExpiresAt == nil {
			t.Fatalf("incorrect benefit: %+v", result.Lots)
		}
		var snapshot model.MembershipBenefitPackage
		if err := json.Unmarshal([]byte(result.Lots[0].ProductSnapshot), &snapshot); err != nil || snapshot.Quantity != expected {
			t.Fatalf("incorrect snapshot: %+v %v", snapshot, err)
		}
		if i == 0 {
			firstID = result.Lots[0].ID
		} else if result.Lots[0].ID == firstID {
			t.Fatal("purchases must create distinct benefits")
		}
	}
	capacity, err := (&EntitlementService{}).TotalCapacity(user.ID, model.EntitlementPromotionSlot)
	if err != nil || capacity != 8 {
		t.Fatalf("promotion capacity = %d, error = %v", capacity, err)
	}
	var saved model.MembershipBenefitPackage
	if err := db.First(&saved, pkg.ID).Error; err != nil || saved.Quantity != 3 {
		t.Fatalf("product configuration changed: %+v %v", saved, err)
	}
	zero := 0
	if _, err := (&GrantService{}).Grant(GrantRequest{UserID: user.ID, ProductType: model.ProductTypePackage, ProductCode: pkg.Code, PaymentDate: now, OperatorID: 1, IdempotencyKey: "zero", Quantity: &zero}); err == nil {
		t.Fatal("zero package quantity accepted")
	}
	invalid := pkg
	invalid.Code = "invalid-promotion"
	invalid.EntitlementType = model.EntitlementPublishSlot
	if err := (&ProductService{}).SavePackage(&invalid); err == nil {
		t.Fatal("promotion package accepted wrong entitlement type")
	}
}

func TestMembershipGrantQuotaOverrides(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:grant-quota-overrides?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&system.SysUser{}, &model.MembershipLevelPackage{}, &model.MembershipUserLevelPackage{}, &model.MembershipUserBenefit{}, &model.OfflinePayment{}, &model.MembershipUserBenefitRecord{}); err != nil {
		t.Fatal(err)
	}
	old := global.GVA_DB
	global.GVA_DB = db
	t.Cleanup(func() { global.GVA_DB = old })
	user := system.SysUser{UUID: uuid.New(), Username: "quota-override"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	plan := model.MembershipLevelPackage{Code: "override", Name: "会员", PlanType: model.PlanTypePaid, DurationDays: 30, RentContactQuota: 10, PublishQuota: 20, PromotionQuota: 2, Enabled: true}
	if err := db.Create(&plan).Error; err != nil {
		t.Fatal(err)
	}
	zero, thirty := 0, 30
	req := GrantRequest{UserID: user.ID, ProductType: model.ProductTypeMembership, ProductCode: plan.Code, PaymentDate: time.Now(), OperatorID: 1, IdempotencyKey: "override", RentContactQuota: &zero, PublishQuota: &thirty}
	result, err := (&GrantService{}).Grant(req)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, lot := range result.Lots {
		got[lot.EntitlementType] = lot.TotalAmount
	}
	if len(got) != 2 || got[model.EntitlementPublishSlot] != 30 || got[model.EntitlementPromotionSlot] != 2 {
		t.Fatalf("incorrect grants: %+v", got)
	}
	var snapshot model.MembershipLevelPackage
	if err := json.Unmarshal([]byte(result.Membership.PlanSnapshot), &snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot.RentContactQuota != 0 || snapshot.PublishQuota != 30 || snapshot.PromotionQuota != 2 {
		t.Fatalf("incorrect snapshot: %+v", snapshot)
	}
	var saved model.MembershipLevelPackage
	if err := db.First(&saved, plan.ID).Error; err != nil {
		t.Fatal(err)
	}
	if saved.RentContactQuota != 10 || saved.PublishQuota != 20 {
		t.Fatalf("product configuration changed: %+v", saved)
	}
	replayed, err := (&GrantService{}).Grant(req)
	if err != nil || !replayed.Replayed || len(replayed.Lots) != 2 {
		t.Fatalf("incorrect replay: %+v %v", replayed, err)
	}
	negative := -1
	req.PublishQuota = &negative
	if _, err := (&GrantService{}).Grant(req); err == nil {
		t.Fatal("negative quota accepted")
	}
	req.PublishQuota = &thirty
	req.ProductType = model.ProductTypePackage
	if _, err := (&GrantService{}).Grant(req); err == nil {
		t.Fatal("package accepted membership quota overrides")
	}
}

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
