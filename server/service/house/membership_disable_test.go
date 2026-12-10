package house

import (
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/audit"
	houseModel "github.com/flipped-aurora/gin-vue-admin/server/model/house"
	membershipModel "github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	searchModel "github.com/flipped-aurora/gin-vue-admin/server/model/search"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestDisableMembershipPaymentRevokesCapacityAndPreservesPayment(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:disable-membership-grant?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&system.SysUser{}, &houseModel.Resource{}, &houseModel.VirtualNumberBinding{}, &houseModel.CallRecord{}, &membershipModel.OfflinePayment{}, &membershipModel.MembershipLevelPackage{}, &membershipModel.MembershipUserLevelPackage{}, &membershipModel.MembershipUserBenefit{}, &membershipModel.MembershipUserBenefitRecord{}, &audit.AuditEvent{}, &searchModel.ResourceIndexSync{}); err != nil {
		t.Fatal(err)
	}
	previousDB, previousLog, previousSearch := global.GVA_DB, global.GVA_LOG, global.Gva_ResourceSearch
	global.GVA_DB, global.GVA_LOG, global.Gva_ResourceSearch = db, zap.NewNop(), nil
	t.Cleanup(func() {
		global.GVA_DB, global.GVA_LOG, global.Gva_ResourceSearch = previousDB, previousLog, previousSearch
	})

	user := system.SysUser{UUID: uuid.New(), Username: "disable-grant-agent"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	expiresAt := now.Add(24 * time.Hour)
	plan := membershipModel.MembershipLevelPackage{Code: "disable-plan", Name: "test"}
	if err := db.Create(&plan).Error; err != nil {
		t.Fatal(err)
	}
	toDisablePayment := membershipModel.OfflinePayment{UserID: user.ID, Status: membershipModel.PaymentActive, ProductType: membershipModel.ProductTypeMembership, IdempotencyKey: "disable-this-grant"}
	otherPayment := membershipModel.OfflinePayment{UserID: user.ID, Status: membershipModel.PaymentActive, ProductType: membershipModel.ProductTypeMembership, IdempotencyKey: "keep-this-grant"}
	if err := db.Create(&toDisablePayment).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&otherPayment).Error; err != nil {
		t.Fatal(err)
	}
	instance := membershipModel.MembershipUserLevelPackage{UserID: user.ID, PlanID: plan.ID, PlanCode: plan.Code, StartsAt: now.Add(-time.Hour), ExpiresAt: &expiresAt, Status: membershipModel.MembershipActive, PaymentID: toDisablePayment.ID}
	if err := db.Create(&instance).Error; err != nil {
		t.Fatal(err)
	}
	lots := []membershipModel.MembershipUserBenefit{
		{UserID: user.ID, EntitlementType: membershipModel.EntitlementPublishSlot, SourceKind: membershipModel.SourceKindMembership, SourcePaymentID: toDisablePayment.ID, SourceMembershipID: instance.ID, TotalAmount: 1, StartsAt: now.Add(-time.Hour), ExpiresAt: &expiresAt, Status: membershipModel.LotStatusActive},
		{UserID: user.ID, EntitlementType: membershipModel.EntitlementPromotionSlot, SourceKind: membershipModel.SourceKindMembership, SourcePaymentID: toDisablePayment.ID, SourceMembershipID: instance.ID, TotalAmount: 1, StartsAt: now.Add(-time.Hour), ExpiresAt: &expiresAt, Status: membershipModel.LotStatusActive},
		{UserID: user.ID, EntitlementType: membershipModel.EntitlementPublishSlot, SourceKind: membershipModel.SourceKindMembership, SourcePaymentID: otherPayment.ID, TotalAmount: 1, StartsAt: now.Add(-time.Hour), ExpiresAt: &expiresAt, Status: membershipModel.LotStatusActive},
	}
	for i := range lots {
		if err := db.Create(&lots[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	older, newer := now.Add(-2*time.Hour), now.Add(-time.Hour)
	resources := []houseModel.Resource{
		{Owner: user.ID, SourceType: houseModel.ResourceSourceAgent, Status: houseModel.ResourceStatusOnShelf, ApprovalStatus: houseModel.ResourceApprovalPassed, IsPromoted: true, PublishedAt: &older, PromotedAt: &older},
		{Owner: user.ID, SourceType: houseModel.ResourceSourceAgent, Status: houseModel.ResourceStatusOnShelf, ApprovalStatus: houseModel.ResourceApprovalPassed, IsPromoted: true, PublishedAt: &newer, PromotedAt: &newer},
	}
	for i := range resources {
		if err := db.Create(&resources[i]).Error; err != nil {
			t.Fatal(err)
		}
	}

	if err := (&ResourceService{}).DisableMembershipPayment(toDisablePayment.ID, 99, "后台停用测试"); err != nil {
		t.Fatal(err)
	}
	if err := db.First(&toDisablePayment, toDisablePayment.ID).Error; err != nil || toDisablePayment.Status != membershipModel.PaymentActive {
		t.Fatalf("revenue payment must remain active: %+v, %v", toDisablePayment, err)
	}
	if err := db.First(&instance, instance.ID).Error; err != nil || instance.Status != membershipModel.MembershipCancelled {
		t.Fatalf("membership instance was not disabled: %+v, %v", instance, err)
	}
	for i := range lots {
		if err := db.First(&lots[i], lots[i].ID).Error; err != nil {
			t.Fatal(err)
		}
	}
	if lots[0].Status != membershipModel.LotStatusCancelled || lots[1].Status != membershipModel.LotStatusCancelled || lots[2].Status != membershipModel.LotStatusActive {
		t.Fatalf("unexpected benefit statuses after disable: %+v", lots)
	}
	for i := range resources {
		if err := db.First(&resources[i], resources[i].ID).Error; err != nil {
			t.Fatal(err)
		}
	}
	if resources[0].Status != houseModel.ResourceStatusOnShelf || resources[0].IsPromoted {
		t.Fatalf("remaining publish quota should keep the older house and remove over-quota promotion: %+v", resources[0])
	}
	if resources[1].Status != houseModel.ResourceStatusOffShelf || resources[1].IsPromoted || resources[1].OffShelfReason != houseModel.OffShelfReasonMembershipDisabled {
		t.Fatalf("newest house should be taken off shelf after capacity reduction: %+v", resources[1])
	}
	var reverseCount int64
	if err := db.Model(&membershipModel.MembershipUserBenefitRecord{}).Where("action = ? AND source_type = ?", "reverse", "disable").Count(&reverseCount).Error; err != nil || reverseCount != 2 {
		t.Fatalf("expected reverse ledgers for two disabled benefits, count=%d err=%v", reverseCount, err)
	}
	var queued int64
	if err := db.Model(&searchModel.ResourceIndexSync{}).Where("resource_id IN ? AND status = ?", []uint{resources[0].ID, resources[1].ID}, searchModel.IndexSyncPending).Count(&queued).Error; err != nil || queued != 2 {
		t.Fatalf("changed houses should be queued for index sync, count=%d err=%v", queued, err)
	}
}
