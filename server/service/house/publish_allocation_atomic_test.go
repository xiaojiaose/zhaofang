package house

import (
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/audit"
	houseModel "github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"github.com/flipped-aurora/gin-vue-admin/server/model/human"
	"github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	appSearch "github.com/flipped-aurora/gin-vue-admin/server/search"
	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestCreateResourceRollsBackWhenSlotUnavailable(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:atomic-publish?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&system.SysUser{}, &houseModel.Resource{}, &membership.MembershipUserBenefit{}, &membership.MembershipUserBenefitRecord{}, &houseModel.VirtualNumberBinding{}, &houseModel.CallRecord{}, &audit.AuditEvent{}, &human.IdentityVerification{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldIndex, oldLog := global.GVA_DB, global.Gva_ResourceSearch, global.GVA_LOG
	var indexed map[string]interface{}
	fake := &fakeIndexSearcher{onAdd: func(data map[string]interface{}) { indexed = data }}
	global.GVA_DB, global.Gva_ResourceSearch, global.GVA_LOG = db, appSearch.NewResource(fake, "test"), zap.NewNop()
	t.Cleanup(func() { global.GVA_DB, global.Gva_ResourceSearch, global.GVA_LOG = oldDB, oldIndex, oldLog })
	user := system.SysUser{UUID: uuid.New(), Username: "atomic-agent"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	lot := membership.MembershipUserBenefit{UserID: user.ID, EntitlementType: membership.EntitlementPublishSlot, SourceKind: membership.SourceKindMembership, TotalAmount: 0, Status: membership.LotStatusActive, StartsAt: time.Now().Add(-time.Hour)}
	if err := db.Create(&lot).Error; err != nil {
		t.Fatal(err)
	}
	resource := houseModel.Resource{Owner: user.ID, Status: houseModel.ResourceStatusOnShelf, SourceType: houseModel.ResourceSourceAgent}
	if err := (&ResourceService{}).CreateOrUpdate(&resource); err == nil {
		t.Fatal("expected allocation failure")
	}
	var count int64
	if err := db.Model(&houseModel.Resource{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("failed create leaked resource: count=%d err=%v", count, err)
	}
	if err := db.Model(&lot).Update("total_amount", 1).Error; err != nil {
		t.Fatal(err)
	}
	resource.ID = 0
	if err := (&ResourceService{}).CreateOrUpdate(&resource); err != nil {
		t.Fatal(err)
	}
	// New listings do not require identity verification. Re-publication still does.
	if err := db.Create(&human.IdentityVerification{UserID: user.ID, IdentityType: human.IdentityTypeAgent, Result: human.IdentityVerified}).Error; err != nil {
		t.Fatal(err)
	}
	originalPublished := *resource.PublishedAt
	if err := (&ResourceService{}).SetState([]uint{resource.ID}, houseModel.ResourceStatusOnShelf); err != nil {
		t.Fatal(err)
	}
	var alreadyOnShelf houseModel.Resource
	if err := db.First(&alreadyOnShelf, resource.ID).Error; err != nil || alreadyOnShelf.PublishedAt == nil || !alreadyOnShelf.PublishedAt.Equal(originalPublished) {
		t.Fatalf("repeated on-shelf changed publication order: %+v %v", alreadyOnShelf, err)
	}
	oldUpdate := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := db.Model(&houseModel.Resource{}).Where("id = ?", resource.ID).Update("updated_last_at", oldUpdate).Error; err != nil {
		t.Fatal(err)
	}
	expiresAt, err := (&ResourceExpiryService{}).RefreshResource(user.ID, resource.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.First(&alreadyOnShelf, resource.ID).Error; err != nil || !alreadyOnShelf.UpdatedLastAt.After(oldUpdate) || alreadyOnShelf.ExpiresAt == nil || !alreadyOnShelf.ExpiresAt.Equal(*expiresAt) {
		t.Fatalf("refresh did not update sorting and expiry timestamps: %+v %v", alreadyOnShelf, err)
	}
	if indexed["last_update"] != alreadyOnShelf.UpdatedLastAt.Format(time.RFC3339) {
		t.Fatalf("index did not use updated timestamp: %v", indexed)
	}
	if err := (&ResourceService{}).SetState([]uint{resource.ID}, houseModel.ResourceStatusOffShelf); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&houseModel.Resource{}).Where("id = ?", resource.ID).Update("updated_last_at", oldUpdate).Error; err != nil {
		t.Fatal(err)
	}
	if err := (&ResourceService{}).SetState([]uint{resource.ID}, houseModel.ResourceStatusOnShelf); err != nil {
		t.Fatal(err)
	}
	if err := db.First(&alreadyOnShelf, resource.ID).Error; err != nil || !alreadyOnShelf.UpdatedLastAt.After(oldUpdate) {
		t.Fatalf("republication did not update sorting timestamp: %+v %v", alreadyOnShelf, err)
	}
	second := houseModel.Resource{Owner: user.ID, Status: houseModel.ResourceStatusOffShelf, SourceType: houseModel.ResourceSourceAgent}
	if err := db.Create(&second).Error; err != nil {
		t.Fatal(err)
	}
	if err := (&ResourceService{}).SetState([]uint{resource.ID, second.ID}, houseModel.ResourceStatusOnShelf); err == nil {
		t.Fatal("expected bulk quota failure")
	}
	var stored houseModel.Resource
	if err := db.First(&stored, second.ID).Error; err != nil || stored.Status != houseModel.ResourceStatusOffShelf {
		t.Fatalf("bulk update must roll back: %+v %v", stored, err)
	}
	// A stale edit loaded before an expiry must not restore the old state.
	if err := db.Model(&houseModel.Resource{}).Where("id = ?", resource.ID).Updates(map[string]interface{}{"status": houseModel.ResourceStatusOffShelf, "is_promoted": false}).Error; err != nil {
		t.Fatal(err)
	}
	resource.IsPromoted = true
	if err := (&ResourceService{}).CreateOrUpdate(&resource); err != nil {
		t.Fatal(err)
	}
	stored = houseModel.Resource{}
	if err := db.First(&stored, resource.ID).Error; err != nil || stored.Status != houseModel.ResourceStatusOffShelf || stored.IsPromoted {
		t.Fatalf("stale edit restored expiry state: %+v %v", stored, err)
	}
	if indexed["status"] != houseModel.ResourceStatusOffShelf || indexed["is_promoted"] != "0" {
		t.Fatalf("index used stale edit state: %v", indexed)
	}
}

func TestPromotionSlotCanBeReplacedWithoutExceedingQuota(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:promotion-slot?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&system.SysUser{}, &houseModel.Resource{}, &membership.MembershipUserBenefit{}, &membership.MembershipUserBenefitRecord{}, &houseModel.VirtualNumberBinding{}, &houseModel.CallRecord{}, &audit.AuditEvent{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldIndex, oldLog := global.GVA_DB, global.Gva_ResourceSearch, global.GVA_LOG
	global.GVA_DB, global.Gva_ResourceSearch, global.GVA_LOG = db, appSearch.NewResource(&fakeIndexSearcher{}, "test"), zap.NewNop()
	t.Cleanup(func() { global.GVA_DB, global.Gva_ResourceSearch, global.GVA_LOG = oldDB, oldIndex, oldLog })
	user := system.SysUser{UUID: uuid.New(), Username: "promotion-agent"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	lot := membership.MembershipUserBenefit{UserID: user.ID, EntitlementType: membership.EntitlementPromotionSlot, SourceKind: membership.SourceKindMembership, TotalAmount: 1, Status: membership.LotStatusActive, StartsAt: time.Now().Add(-time.Hour)}
	if err := db.Create(&lot).Error; err != nil {
		t.Fatal(err)
	}
	a := houseModel.Resource{Owner: user.ID, Status: houseModel.ResourceStatusOnShelf, ApprovalStatus: houseModel.ResourceApprovalPassed, SourceType: houseModel.ResourceSourceAgent}
	b := a
	if err := db.Create(&a).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&b).Error; err != nil {
		t.Fatal(err)
	}
	service := &ResourceService{}
	if err := service.SetPromotion(user.ID, a.ID, true, 0); err != nil {
		t.Fatal(err)
	}
	if err := service.SetPromotion(user.ID, a.ID, true, 0); err != nil {
		t.Fatal(err)
	}
	if err := service.SetPromotion(user.ID, b.ID, true, 0); err == nil {
		t.Fatal("promotion exceeded quota")
	}
	if err := service.SetPromotion(user.ID, b.ID, true, a.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.First(&a, a.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.First(&b, b.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.First(&lot, lot.ID).Error; err != nil {
		t.Fatal(err)
	}
	if a.IsPromoted || !b.IsPromoted {
		t.Fatalf("incorrect replacement: a=%v b=%v", a.IsPromoted, b.IsPromoted)
	}
	if err := service.SetState([]uint{b.ID}, houseModel.ResourceStatusOffShelf); err != nil {
		t.Fatal(err)
	}
	if err := service.SetPromotion(user.ID, a.ID, true, 0); err != nil {
		t.Fatalf("released promotion capacity cannot be reused: %v", err)
	}
}
