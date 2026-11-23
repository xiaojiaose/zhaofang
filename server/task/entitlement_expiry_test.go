package task

import (
	"context"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/audit"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	searchModel "github.com/flipped-aurora/gin-vue-admin/server/model/search"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	appSearch "github.com/flipped-aurora/gin-vue-admin/server/search"
	membershipService "github.com/flipped-aurora/gin-vue-admin/server/service/membership"
	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"github.com/linxdeep/linxdeep-framework/pkg/searchx"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type expirySearcher struct{ searchx.Searcher }

func (expirySearcher) Add(context.Context, string, string, map[string]interface{}) error { return nil }
func (expirySearcher) Delete(context.Context, string, string) error                      { return nil }

func TestExpiryReconcilesTotalCapacityNewestFirst(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:expiry-capacity?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&system.SysUser{}, &membership.MembershipUserLevelPackage{}, &membership.MembershipUserBenefit{}, &membership.MembershipUserBenefitRecord{}, &house.Resource{}, &house.VirtualNumberBinding{}, &house.CallRecord{}, &audit.AuditEvent{}, &searchModel.ResourceIndexSync{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldIndex, oldLog := global.GVA_DB, global.Gva_ResourceSearch, global.GVA_LOG
	global.GVA_DB, global.Gva_ResourceSearch, global.GVA_LOG = db, appSearch.NewResource(expirySearcher{}, "test"), zap.NewNop()
	t.Cleanup(func() { global.GVA_DB, global.Gva_ResourceSearch, global.GVA_LOG = oldDB, oldIndex, oldLog })
	user := system.SysUser{UUID: uuid.New(), Username: "expiry-agent"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	past, future := now.Add(-time.Hour), now.Add(time.Hour)
	old, middle, newest := now.Add(-3*time.Hour), now.Add(-2*time.Hour), now.Add(-time.Hour)
	resources := []house.Resource{
		{Owner: user.ID, SourceType: house.ResourceSourceAgent, Status: house.ResourceStatusOnShelf, PublishedAt: &old, IsPromoted: true, PromotedAt: &middle},
		{Owner: user.ID, SourceType: house.ResourceSourceAgent, Status: house.ResourceStatusOnShelf, PublishedAt: &middle, IsPromoted: true, PromotedAt: &newest},
		{Owner: user.ID, SourceType: house.ResourceSourceAgent, Status: house.ResourceStatusOnShelf, PublishedAt: &newest, IsPromoted: true, PromotedAt: &old},
	}
	for i := range resources {
		if err := db.Create(&resources[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	lots := []membership.MembershipUserBenefit{
		{UserID: user.ID, EntitlementType: membership.EntitlementPublishSlot, TotalAmount: 1, AllocatedAmount: 1, StartsAt: old, ExpiresAt: &past, Status: membership.LotStatusActive},
		{UserID: user.ID, EntitlementType: membership.EntitlementPublishSlot, TotalAmount: 2, AllocatedAmount: 2, StartsAt: old, ExpiresAt: &future, Status: membership.LotStatusActive},
		{UserID: user.ID, EntitlementType: membership.EntitlementPromotionSlot, TotalAmount: 2, AllocatedAmount: 2, StartsAt: old, ExpiresAt: &past, Status: membership.LotStatusActive},
		{UserID: user.ID, EntitlementType: membership.EntitlementPromotionSlot, TotalAmount: 1, AllocatedAmount: 1, StartsAt: old, ExpiresAt: &future, Status: membership.LotStatusActive},
		{UserID: user.ID, EntitlementType: membership.EntitlementPublishSlot, TotalAmount: 10, StartsAt: future, Status: membership.LotStatusActive},
	}
	for i := range lots {
		if err := db.Create(&lots[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := EntitlementExpiry(db); err != nil {
		t.Fatal(err)
	}
	for i := range resources {
		if err := db.First(&resources[i], resources[i].ID).Error; err != nil {
			t.Fatal(err)
		}
	}
	if resources[0].Status != house.ResourceStatusOnShelf || !resources[0].IsPromoted {
		t.Fatalf("oldest should remain: %+v", resources[0])
	}
	if resources[1].Status != house.ResourceStatusOnShelf || resources[1].IsPromoted {
		t.Fatalf("latest promotion should be cancelled: %+v", resources[1])
	}
	if resources[2].Status != house.ResourceStatusOffShelf || resources[2].IsPromoted {
		t.Fatalf("latest publication should be off shelf: %+v", resources[2])
	}
	var queued int64
	if err := db.Model(&searchModel.ResourceIndexSync{}).Where("status = ?", searchModel.IndexSyncPending).Count(&queued).Error; err != nil || queued != 2 {
		t.Fatalf("resource changes must be queued transactionally: %d %v", queued, err)
	}
	summary, err := (&membershipService.EntitlementService{}).Summary(user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := summary[membership.EntitlementPublishSlot]; got.Total != 2 || got.Allocated != 2 || got.Remaining != 0 {
		t.Fatalf("summary must count on-shelf resources: %+v", got)
	}
	if err := EntitlementExpiry(db); err != nil {
		t.Fatal(err)
	}
	var events int64
	if err := db.Model(&audit.AuditEvent{}).Count(&events).Error; err != nil || events != 2 {
		t.Fatalf("expected two audit events after retry: %d %v", events, err)
	}
}

func TestExpiryRetriesAfterTransactionFailure(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:expiry-retry?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&system.SysUser{}, &membership.MembershipUserLevelPackage{}, &membership.MembershipUserBenefit{}, &membership.MembershipUserBenefitRecord{}, &house.Resource{}, &house.VirtualNumberBinding{}, &house.CallRecord{}, &searchModel.ResourceIndexSync{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldIndex, oldLog := global.GVA_DB, global.Gva_ResourceSearch, global.GVA_LOG
	global.GVA_DB, global.Gva_ResourceSearch, global.GVA_LOG = db, nil, zap.NewNop()
	t.Cleanup(func() { global.GVA_DB, global.Gva_ResourceSearch, global.GVA_LOG = oldDB, oldIndex, oldLog })
	user := system.SysUser{UUID: uuid.New(), Username: "expiry-retry"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Hour)
	resource := house.Resource{Owner: user.ID, SourceType: house.ResourceSourceAgent, Status: house.ResourceStatusOnShelf, PublishedAt: &past}
	if err := db.Create(&resource).Error; err != nil {
		t.Fatal(err)
	}
	lot := membership.MembershipUserBenefit{UserID: user.ID, EntitlementType: membership.EntitlementPublishSlot, TotalAmount: 1, StartsAt: past.Add(-time.Hour), ExpiresAt: &past, Status: membership.LotStatusActive}
	if err := db.Create(&lot).Error; err != nil {
		t.Fatal(err)
	}
	// Missing audit table forces the action to fail after the resource update.
	if err := EntitlementExpiry(db); err == nil {
		t.Fatal("expected audit write failure")
	}
	if err := db.First(&resource, resource.ID).Error; err != nil || resource.Status != house.ResourceStatusOnShelf {
		t.Fatalf("transaction did not roll back: %+v %v", resource, err)
	}
	if err := db.AutoMigrate(&audit.AuditEvent{}); err != nil {
		t.Fatal(err)
	}
	if err := EntitlementExpiry(db); err != nil {
		t.Fatal(err)
	}
	if err := db.First(&resource, resource.ID).Error; err != nil || resource.Status != house.ResourceStatusOffShelf {
		t.Fatalf("retry did not reconcile: %+v %v", resource, err)
	}
}

func TestCancelPaymentCannotRemoveCapacityBackingExpiredAllocation(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:capacity-cancel?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&system.SysUser{}, &membership.MembershipUserBenefit{}, &membership.OfflinePayment{}, &house.Resource{}); err != nil {
		t.Fatal(err)
	}
	oldDB := global.GVA_DB
	global.GVA_DB = db
	t.Cleanup(func() { global.GVA_DB = oldDB })
	user := system.SysUser{UUID: uuid.New(), Username: "cancel-capacity"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	payment := membership.OfflinePayment{UserID: user.ID, Status: membership.PaymentActive, IdempotencyKey: "cancel-capacity"}
	if err := db.Create(&payment).Error; err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Hour)
	lot := membership.MembershipUserBenefit{UserID: user.ID, EntitlementType: membership.EntitlementPublishSlot, SourcePaymentID: payment.ID, TotalAmount: 1, StartsAt: past, Status: membership.LotStatusActive}
	if err := db.Create(&lot).Error; err != nil {
		t.Fatal(err)
	}
	resource := house.Resource{Owner: user.ID, SourceType: house.ResourceSourceAgent, Status: house.ResourceStatusOnShelf}
	if err := db.Create(&resource).Error; err != nil {
		t.Fatal(err)
	}
	if err := (&membershipService.GrantService{}).CancelPayment(payment.ID, 1, "test"); err == nil {
		t.Fatal("cancel removed capacity needed by on-shelf resource")
	}
	if err := db.First(&lot, lot.ID).Error; err != nil || lot.Status != membership.LotStatusActive {
		t.Fatalf("lot changed after rejected cancellation: %+v %v", lot, err)
	}
}
