package popup

import (
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	auditModel "github.com/flipped-aurora/gin-vue-admin/server/model/audit"
	popupModel "github.com/flipped-aurora/gin-vue-admin/server/model/popup"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestMaxShowCountZeroShowsOnEveryAppEntry(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:popup-unlimited-show-count?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&popupModel.PopupAd{}, &popupModel.PopupAdDelivery{}, &auditModel.AuditEvent{}); err != nil {
		t.Fatal(err)
	}
	previousDB := global.GVA_DB
	global.GVA_DB = db
	t.Cleanup(func() { global.GVA_DB = previousDB })

	ad, err := (&AdService{}).Save(SaveRequest{Title: "每次展示", Audience: popupModel.AudienceAgent, Enabled: true, MaxShowCount: 0})
	if err != nil {
		t.Fatal(err)
	}
	var saved popupModel.PopupAd
	if err := db.First(&saved, ad.ID).Error; err != nil {
		t.Fatal(err)
	}
	if saved.MaxShowCount != 0 {
		t.Fatalf("maxShowCount saved as %d, want 0", saved.MaxShowCount)
	}

	service := &AdService{}
	for i, sessionID := range []string{"app-entry-1", "app-entry-2"} {
		got, err := service.Active(10, popupModel.AudienceAgent, sessionID)
		if err != nil {
			t.Fatal(err)
		}
		if got == nil || got.ID != ad.ID {
			t.Fatalf("entry %d returned no popup: %+v", i+1, got)
		}
	}
}
