package house

import (
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/audit"
	houseModel "github.com/flipped-aurora/gin-vue-admin/server/model/house"
	appSearch "github.com/flipped-aurora/gin-vue-admin/server/search"
	"github.com/glebarez/sqlite"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestResourceExpiryReleasesBothSlotsAndSkipsOtherListings(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:resource-expiry-flow?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&houseModel.Resource{}, &houseModel.VirtualNumberBinding{}, &houseModel.CallRecord{}, &audit.AuditEvent{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldIndex, oldLog := global.GVA_DB, global.Gva_ResourceSearch, global.GVA_LOG
	global.GVA_DB, global.Gva_ResourceSearch, global.GVA_LOG = db, appSearch.NewResource(&fakeIndexSearcher{}, "test"), zap.NewNop()
	t.Cleanup(func() { global.GVA_DB, global.Gva_ResourceSearch, global.GVA_LOG = oldDB, oldIndex, oldLog })
	now := time.Now()
	past, future := now.Add(-time.Hour), now.Add(time.Hour)
	expired := houseModel.Resource{Owner: 12, SourceType: houseModel.ResourceSourceAgent, Status: houseModel.ResourceStatusOnShelf, IsPromoted: true, ExpiresAt: &past}
	refreshed := houseModel.Resource{Owner: 12, SourceType: houseModel.ResourceSourceAgent, Status: houseModel.ResourceStatusOnShelf, ExpiresAt: &future}
	landlord := houseModel.Resource{SourceType: houseModel.ResourceSourceLandlordDirect, Status: houseModel.ResourceStatusOnShelf, ExpiresAt: &past}
	for _, resource := range []*houseModel.Resource{&expired, &refreshed, &landlord} {
		if err := db.Create(resource).Error; err != nil {
			t.Fatal(err)
		}
	}
	count, err := (&ResourceExpiryService{}).ExpireOverdueResources()
	if err != nil || count != 1 {
		t.Fatalf("expiry count=%d err=%v", count, err)
	}
	for _, resource := range []*houseModel.Resource{&expired, &refreshed, &landlord} {
		if err := db.First(resource, resource.ID).Error; err != nil {
			t.Fatal(err)
		}
	}
	if expired.Status != houseModel.ResourceStatusOffShelf || expired.IsPromoted || refreshed.Status != houseModel.ResourceStatusOnShelf || landlord.Status != houseModel.ResourceStatusOnShelf {
		t.Fatalf("wrong expiry statuses: %+v %+v %+v", expired, refreshed, landlord)
	}
}
