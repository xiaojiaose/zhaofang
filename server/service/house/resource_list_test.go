package house

import (
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/request"
	houseModel "github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestGetPageFiltersUnreviewedApprovalStatus(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:house-list-approval-filter?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&houseModel.Resource{}); err != nil {
		t.Fatal(err)
	}
	previousDB := global.GVA_DB
	global.GVA_DB = db
	t.Cleanup(func() { global.GVA_DB = previousDB })

	resources := []houseModel.Resource{
		{DoorNo: "null-status", ApprovalStatus: houseModel.ResourceApprovalNone},
		{DoorNo: "empty-status", ApprovalStatus: houseModel.ResourceApprovalNone},
		{DoorNo: "passed", ApprovalStatus: houseModel.ResourceApprovalPassed},
		{DoorNo: "rejected", ApprovalStatus: houseModel.ResourceApprovalRejected},
	}
	for i := range resources {
		if err := db.Create(&resources[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Exec("UPDATE house_resources SET approval_status = NULL WHERE id = ?", resources[0].ID).Error; err != nil {
		t.Fatal(err)
	}

	service := &ResourceService{}
	for _, status := range []string{"待审核", "未审核", "pending"} {
		list, total, err := service.GetPage(0, 0, status, "", request.PageInfo{Page: 1, PageSize: 10}, "", false, request.SearchOther{})
		if err != nil {
			t.Fatalf("status %q: %v", status, err)
		}
		rows := list.([]houseModel.Resource)
		if total != 2 || len(rows) != 2 {
			t.Fatalf("status %q returned total=%d rows=%d, want both empty and NULL statuses", status, total, len(rows))
		}
	}
	for _, status := range []string{houseModel.ResourceApprovalPassed, houseModel.ResourceApprovalRejected} {
		list, total, err := service.GetPage(0, 0, status, "", request.PageInfo{Page: 1, PageSize: 10}, "", false, request.SearchOther{})
		if err != nil {
			t.Fatalf("status %q: %v", status, err)
		}
		rows := list.([]houseModel.Resource)
		if total != 1 || len(rows) != 1 || rows[0].ApprovalStatus != status {
			t.Fatalf("status %q returned total=%d rows=%+v", status, total, rows)
		}
	}
}

func TestGetPageFiltersPromotionAndPictures(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:house-list-promotion-picture-filter?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&houseModel.Resource{}); err != nil {
		t.Fatal(err)
	}
	previousDB := global.GVA_DB
	global.GVA_DB = db
	t.Cleanup(func() { global.GVA_DB = previousDB })

	resources := []houseModel.Resource{
		{DoorNo: "neither", IsPromoted: false, HasPic: false},
		{DoorNo: "promoted-only", IsPromoted: true, HasPic: false},
		{DoorNo: "picture-only", IsPromoted: false, HasPic: true},
		{DoorNo: "promoted-and-picture", IsPromoted: true, HasPic: true},
	}
	for i := range resources {
		if err := db.Create(&resources[i]).Error; err != nil {
			t.Fatal(err)
		}
	}

	service := &ResourceService{}
	for _, tc := range []struct {
		name        string
		isPromoted  string
		hasPic      string
		wantTotal   int64
		wantDoorNos map[string]bool
	}{
		{name: "promoted", isPromoted: "true", wantTotal: 2, wantDoorNos: map[string]bool{"promoted-only": true, "promoted-and-picture": true}},
		{name: "has picture", hasPic: "true", wantTotal: 2, wantDoorNos: map[string]bool{"picture-only": true, "promoted-and-picture": true}},
		{name: "promoted and has picture", isPromoted: "true", hasPic: "true", wantTotal: 1, wantDoorNos: map[string]bool{"promoted-and-picture": true}},
		{name: "not promoted and no picture", isPromoted: "false", hasPic: "false", wantTotal: 1, wantDoorNos: map[string]bool{"neither": true}},
	} {
		list, total, err := service.GetPage(0, 0, "", "", request.PageInfo{Page: 1, PageSize: 10}, "", false, request.SearchOther{IsPromoted: tc.isPromoted, HasPic: tc.hasPic})
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		rows := list.([]houseModel.Resource)
		if total != tc.wantTotal || int64(len(rows)) != tc.wantTotal {
			t.Fatalf("%s: total=%d rows=%d, want %d", tc.name, total, len(rows), tc.wantTotal)
		}
		for _, row := range rows {
			if !tc.wantDoorNos[row.DoorNo] {
				t.Errorf("%s returned unexpected resource %q", tc.name, row.DoorNo)
			}
		}
	}
}

func TestGetPageFiltersSourceTypeBeforePagination(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:house-list-source-filter?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&houseModel.Resource{}); err != nil {
		t.Fatal(err)
	}
	previousDB := global.GVA_DB
	global.GVA_DB = db
	t.Cleanup(func() { global.GVA_DB = previousDB })

	resources := []houseModel.Resource{
		{DoorNo: "agent-1", SourceType: houseModel.ResourceSourceAgent},
		{DoorNo: "landlord-1", SourceType: houseModel.ResourceSourceLandlordDirect},
		{DoorNo: "agent-2", SourceType: houseModel.ResourceSourceAgent},
		{DoorNo: "landlord-2", SourceType: houseModel.ResourceSourceLandlordDirect},
	}
	for i := range resources {
		if err := db.Create(&resources[i]).Error; err != nil {
			t.Fatal(err)
		}
	}

	service := &ResourceService{}
	for page, wantDoorNo := range []string{"landlord-1", "landlord-2"} {
		list, total, err := service.GetPage(0, 0, "", "", request.PageInfo{Page: page + 1, PageSize: 1}, "id", false, request.SearchOther{SourceType: houseModel.ResourceSourceLandlordDirect})
		if err != nil {
			t.Fatal(err)
		}
		rows := list.([]houseModel.Resource)
		if total != 2 || len(rows) != 1 || rows[0].DoorNo != wantDoorNo {
			t.Fatalf("page %d returned total=%d rows=%+v, want %q", page+1, total, rows, wantDoorNo)
		}
	}
}
