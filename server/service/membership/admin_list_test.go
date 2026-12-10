package membership

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	houseModel "github.com/flipped-aurora/gin-vue-admin/server/model/house"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestAdminGrantListShowsActualCustomizedMembershipBenefits(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:membership-admin-grant-list?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&system.SysUser{}, &houseModel.Resource{}, &model.OfflinePayment{}, &model.MembershipLevelPackage{}, &model.MembershipBenefitPackage{}, &model.MembershipUserLevelPackage{}, &model.MembershipUserBenefit{}); err != nil {
		t.Fatal(err)
	}
	previousDB := global.GVA_DB
	global.GVA_DB = db
	t.Cleanup(func() { global.GVA_DB = previousDB })

	user := system.SysUser{UUID: uuid.New(), Username: "grant-list-agent", NickName: "测试经纪人", Phone: "13000000009"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	plan := model.MembershipLevelPackage{Code: "basic", Name: "初级会员", PlanType: model.PlanTypePaid, Enabled: true}
	if err := db.Create(&plan).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	expiresAt := now.Add(30 * 24 * time.Hour)
	customSnapshot, err := json.Marshal(model.MembershipLevelPackage{Code: "basic", Name: "初级会员", RentContactQuota: 3, PublishQuota: 3, PromotionQuota: 3})
	if err != nil {
		t.Fatal(err)
	}
	payment := model.OfflinePayment{UserID: user.ID, UserPhone: user.Phone, ProductType: model.ProductTypeMembership, ProductID: plan.ID, ProductCode: plan.Code, Amount: 1980, PaymentDate: now, StartsAt: now, DurationDays: 30, Status: model.PaymentActive, IdempotencyKey: "admin-list-membership"}
	if err := db.Create(&payment).Error; err != nil {
		t.Fatal(err)
	}
	instance := model.MembershipUserLevelPackage{UserID: user.ID, PlanID: plan.ID, PlanCode: plan.Code, StartsAt: now, ExpiresAt: &expiresAt, Status: model.MembershipActive, PlanSnapshot: string(customSnapshot), PaymentID: payment.ID}
	if err := db.Create(&instance).Error; err != nil {
		t.Fatal(err)
	}
	for _, entitlementType := range []string{model.EntitlementLandlordContact, model.EntitlementPublishSlot, model.EntitlementPromotionSlot} {
		lot := model.MembershipUserBenefit{UserID: user.ID, EntitlementType: entitlementType, SourceKind: model.SourceKindMembership, SourceProductCode: plan.Code, SourcePaymentID: payment.ID, SourceMembershipID: instance.ID, TotalAmount: 3, StartsAt: now, ExpiresAt: &expiresAt, Status: model.LotStatusActive}
		if err := db.Create(&lot).Error; err != nil {
			t.Fatal(err)
		}
	}
	benefitPackage := model.MembershipBenefitPackage{Code: "landlord_contact_5", Name: "直租查看包", PackageType: model.PackageContact, EntitlementType: model.EntitlementLandlordContact, Quantity: 5}
	if err := db.Create(&benefitPackage).Error; err != nil {
		t.Fatal(err)
	}
	packagePayment := model.OfflinePayment{UserID: user.ID, UserPhone: user.Phone, ProductType: model.ProductTypePackage, ProductID: benefitPackage.ID, ProductCode: benefitPackage.Code, Amount: 1000, PaymentDate: now, StartsAt: now, DurationDays: 30, Status: model.PaymentActive, IdempotencyKey: "admin-list-package"}
	if err := db.Create(&packagePayment).Error; err != nil {
		t.Fatal(err)
	}
	packageSnapshot, err := json.Marshal(model.MembershipBenefitPackage{Code: benefitPackage.Code, Name: benefitPackage.Name, PackageType: model.PackageContact, EntitlementType: model.EntitlementLandlordContact, Quantity: 10})
	if err != nil {
		t.Fatal(err)
	}
	packageLot := model.MembershipUserBenefit{UserID: user.ID, EntitlementType: model.EntitlementLandlordContact, SourceKind: model.SourceKindPackage, SourceProductCode: benefitPackage.Code, SourcePaymentID: packagePayment.ID, TotalAmount: 10, UsedAmount: 4, StartsAt: now, ExpiresAt: &expiresAt, Status: model.LotStatusActive, ProductSnapshot: string(packageSnapshot)}
	if err := db.Create(&packageLot).Error; err != nil {
		t.Fatal(err)
	}

	list, total, page, pageSize, err := (&AdminGrantListService{}).List(AdminGrantListQuery{Phone: "13000000009", Status: AdminGrantStatusActive, Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(list) != 2 || page != 1 || pageSize != 10 {
		t.Fatalf("unexpected page: total=%d list=%d page=%d pageSize=%d", total, len(list), page, pageSize)
	}
	var row, packageRow AdminGrantListItem
	for _, item := range list {
		if item.ProductType == model.ProductTypeMembership {
			row = item
		} else {
			packageRow = item
		}
	}
	if row.UserName != user.NickName || row.ProductName != "初级会员" || row.Amount != 1980 || row.Status != AdminGrantStatusActive || len(row.Benefits) != 3 {
		t.Fatalf("unexpected membership row: %+v", row)
	}
	for _, benefit := range row.Benefits {
		if benefit.Total != 3 || benefit.Remaining != 3 {
			t.Errorf("benefit %s should show the actual custom quantity 3: %+v", benefit.EntitlementType, benefit)
		}
	}
	if packageRow.ProductName != benefitPackage.Name || len(packageRow.Benefits) != 1 || packageRow.Benefits[0].Total != 10 || packageRow.Benefits[0].Remaining != 6 {
		t.Fatalf("unexpected package row: %+v", packageRow)
	}
}

func TestAdminGrantListShowsFutureMembershipAsPending(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:membership-admin-grant-list-pending?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&system.SysUser{}, &houseModel.Resource{}, &model.OfflinePayment{}, &model.MembershipLevelPackage{}, &model.MembershipUserLevelPackage{}, &model.MembershipUserBenefit{}); err != nil {
		t.Fatal(err)
	}
	previousDB := global.GVA_DB
	global.GVA_DB = db
	t.Cleanup(func() { global.GVA_DB = previousDB })

	user := system.SysUser{UUID: uuid.New(), Username: "pending-grant-agent", Phone: "13000000010"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	plan := model.MembershipLevelPackage{Code: "premium", Name: "高级会员", PlanType: model.PlanTypePaid}
	if err := db.Create(&plan).Error; err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(24 * time.Hour)
	expires := future.Add(30 * 24 * time.Hour)
	payment := model.OfflinePayment{UserID: user.ID, UserPhone: user.Phone, ProductType: model.ProductTypeMembership, ProductID: plan.ID, ProductCode: plan.Code, PaymentDate: time.Now(), StartsAt: future, Status: model.PaymentActive, IdempotencyKey: "admin-list-pending"}
	if err := db.Create(&payment).Error; err != nil {
		t.Fatal(err)
	}
	instance := model.MembershipUserLevelPackage{UserID: user.ID, PlanID: plan.ID, PlanCode: plan.Code, StartsAt: future, ExpiresAt: &expires, Status: model.MembershipPending, PaymentID: payment.ID}
	if err := db.Create(&instance).Error; err != nil {
		t.Fatal(err)
	}
	list, total, _, _, err := (&AdminGrantListService{}).List(AdminGrantListQuery{Phone: user.Phone, Status: AdminGrantStatusPending, Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(list) != 1 || list[0].Status != AdminGrantStatusPending {
		t.Fatalf("future membership should appear as pending: total=%d list=%+v", total, list)
	}
}
