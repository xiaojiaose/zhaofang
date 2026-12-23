package house

import (
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"github.com/glebarez/sqlite"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestListLandlordDirectOnlyReturnsPublishedLandlordResources(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:landlord-direct-list?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Resource{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldLog := global.GVA_DB, global.GVA_LOG
	global.GVA_DB, global.GVA_LOG = db, zap.NewNop()
	t.Cleanup(func() { global.GVA_DB, global.GVA_LOG = oldDB, oldLog })

	resources := []model.Resource{
		{Xiaoqu: "直租小区", HouseType: "2居", Price: 1500, Status: model.ResourceStatusOnShelf, ApprovalStatus: model.ResourceApprovalPassed, SourceType: model.ResourceSourceLandlordDirect, PublishedAt: ptrTime(time.Now()), Phone: "private", LandlordUserID: 999},
		{Xiaoqu: "经纪人房源", Status: model.ResourceStatusOnShelf, ApprovalStatus: model.ResourceApprovalPassed, SourceType: model.ResourceSourceAgent},
		{Xiaoqu: "未审核直租", Status: model.ResourceStatusOnShelf, ApprovalStatus: model.ResourceApprovalNone, SourceType: model.ResourceSourceLandlordDirect},
		{Xiaoqu: "下架直租", Status: model.ResourceStatusOffShelf, ApprovalStatus: model.ResourceApprovalPassed, SourceType: model.ResourceSourceLandlordDirect},
	}
	for i := range resources {
		if err := db.Create(&resources[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	list, total, err := (&ResourceService{}).ListLandlordDirect(1, 10, nil, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(list) != 1 || list[0].ID != resources[0].ID || list[0].Xiaoqu != "直租小区" {
		t.Fatalf("unexpected landlord-direct list: total=%d list=%+v", total, list)
	}
}

func TestListLandlordDirectFilters(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:landlord-direct-list-filters?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Resource{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldLog := global.GVA_DB, global.GVA_LOG
	global.GVA_DB, global.GVA_LOG = db, zap.NewNop()
	t.Cleanup(func() { global.GVA_DB, global.GVA_LOG = oldDB, oldLog })
	rows := []model.Resource{
		{XiaoquId: 1, Xiaoqu: "同样城", Districts: "裕华区", HouseType: "2居", Status: model.ResourceStatusOnShelf, ApprovalStatus: model.ResourceApprovalPassed, SourceType: model.ResourceSourceLandlordDirect},
		{XiaoquId: 2, Xiaoqu: "白佛小区", Districts: "长安区", HouseType: "3居", Status: model.ResourceStatusOnShelf, ApprovalStatus: model.ResourceApprovalPassed, SourceType: model.ResourceSourceLandlordDirect},
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	list, total, err := (&ResourceService{}).ListLandlordDirect(1, 10, []int{1}, "同样", "裕华", "2居")
	if err != nil || total != 1 || len(list) != 1 || list[0].ID != rows[0].ID {
		t.Fatalf("filters failed: total=%d list=%+v err=%v", total, list, err)
	}
}

func ptrTime(value time.Time) *time.Time { return &value }
