package house

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	houseModel "github.com/flipped-aurora/gin-vue-admin/server/model/house"
	searchModel "github.com/flipped-aurora/gin-vue-admin/server/model/search"
	appSearch "github.com/flipped-aurora/gin-vue-admin/server/search"
	"github.com/glebarez/sqlite"
	"github.com/linxdeep/linxdeep-framework/pkg/searchx"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type fakeIndexSearcher struct {
	searchx.Searcher
	onAdd         func(map[string]interface{})
	adds, deletes int
	failID        string
}

func (f *fakeIndexSearcher) Add(_ context.Context, _, id string, data map[string]interface{}) error {
	f.adds++
	if id == f.failID {
		return errors.New("index unavailable")
	}
	if f.onAdd != nil {
		f.onAdd(data)
	}
	return nil
}

func TestRebuildReportsFailuresAndContinues(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:index-rebuild?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&houseModel.Resource{}, &searchModel.ResourceIndexSync{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldIndex, oldLog := global.GVA_DB, global.Gva_ResourceSearch, global.GVA_LOG
	fake := &fakeIndexSearcher{failID: "2"}
	global.GVA_DB, global.Gva_ResourceSearch, global.GVA_LOG = db, appSearch.NewResource(fake, "test"), zap.NewNop()
	t.Cleanup(func() { global.GVA_DB, global.Gva_ResourceSearch, global.GVA_LOG = oldDB, oldIndex, oldLog })
	for i := 0; i < 3; i++ {
		if err := db.Create(&houseModel.Resource{}).Error; err != nil {
			t.Fatal(err)
		}
	}
	count, err := (&ResourceService{}).RebuildAllResourceIndex(1)
	if err == nil || count != 2 || fake.adds != 3 {
		t.Fatalf("rebuild did not report and continue: count=%d calls=%d err=%v", count, fake.adds, err)
	}
	var queued searchModel.ResourceIndexSync
	if err := db.Where("resource_id = ?", 2).First(&queued).Error; err != nil || queued.Status != searchModel.IndexSyncPending {
		t.Fatalf("failed resource was not queued: %+v, %v", queued, err)
	}
}
func (f *fakeIndexSearcher) Delete(_ context.Context, _, _ string) error {
	f.deletes++
	return nil
}

func TestIndexRetryKeepsNewerChangePending(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:index-sync-revision?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&houseModel.Resource{}, &searchModel.ResourceIndexSync{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldIndex, oldLog := global.GVA_DB, global.Gva_ResourceSearch, global.GVA_LOG
	fake := &fakeIndexSearcher{}
	global.GVA_DB, global.Gva_ResourceSearch, global.GVA_LOG = db, appSearch.NewResource(fake, "test"), zap.NewNop()
	t.Cleanup(func() { global.GVA_DB, global.Gva_ResourceSearch, global.GVA_LOG = oldDB, oldIndex, oldLog })

	resource := houseModel.Resource{IsPromoted: true}
	if err := db.Create(&resource).Error; err != nil {
		t.Fatal(err)
	}
	service := &IndexSyncService{}
	// An older queued delete must inspect current DB state and upsert instead.
	service.Enqueue(resource.ID, searchModel.IndexActionDelete, errors.New("first failure"))
	if err := db.Model(&searchModel.ResourceIndexSync{}).Where("resource_id = ?", resource.ID).Update("next_attempt_at", time.Now().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	fake.onAdd = func(data map[string]interface{}) {
		if data["is_promoted"] != "1" {
			t.Errorf("promotion missing from index: %v", data["is_promoted"])
		}
		// Simulate a newer failed write arriving while the previous retry runs.
		service.Enqueue(resource.ID, searchModel.IndexActionUpsert, errors.New("newer failure"))
	}
	if _, _, err := service.RetryPending(10); err != nil {
		t.Fatal(err)
	}
	var queued searchModel.ResourceIndexSync
	if err := db.Where("resource_id = ?", resource.ID).First(&queued).Error; err != nil {
		t.Fatal(err)
	}
	if queued.Status != searchModel.IndexSyncPending || queued.Generation != 2 || queued.AttemptCount != 0 {
		t.Fatalf("newer request was overwritten: %+v", queued)
	}
	if fake.adds != 1 || fake.deletes != 0 {
		t.Fatalf("stale delete: adds=%d deletes=%d", fake.adds, fake.deletes)
	}

	fake.onAdd = nil
	if err := db.Model(&queued).Update("next_attempt_at", time.Now().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	if succeeded, _, err := service.RetryPending(10); err != nil || succeeded != 1 {
		t.Fatalf("retry failed: succeeded=%d err=%v", succeeded, err)
	}
	if err := db.First(&queued, queued.ID).Error; err != nil || queued.Status != searchModel.IndexSyncSucceeded {
		t.Fatalf("not completed: %+v, %v", queued, err)
	}
}
