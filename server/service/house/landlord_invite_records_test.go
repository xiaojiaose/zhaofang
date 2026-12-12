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

func TestInviteRecordsAggregatesWithoutViewerIdentity(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:invite-records?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.LandlordInvite{}, &model.Resource{}, &model.ContactEvent{}, &model.CallRecord{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldLog := global.GVA_DB, global.GVA_LOG
	global.GVA_DB, global.GVA_LOG = db, zap.NewNop()
	t.Cleanup(func() { global.GVA_DB, global.GVA_LOG = oldDB, oldLog })

	now := time.Now()
	resource := model.Resource{Xiaoqu: "测试小区", HouseType: "2居", DoorNo: "1-1-101", Price: 1800, Status: model.ResourceStatusOnShelf, ApprovalStatus: model.ResourceApprovalPassed, View: 5}
	if err := db.Create(&resource).Error; err != nil {
		t.Fatal(err)
	}
	invite := model.LandlordInvite{InviteNo: "invite-record-test", ShareTokenHash: "hash-invite-record-test", ResourceID: resource.ID, InviterUserID: 7, Status: model.InviteStatusAuthorized, ExpiresAt: now.Add(time.Hour), AuthorizedAt: &now}
	if err := db.Create(&invite).Error; err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := db.Create(&model.ContactEvent{ResourceID: resource.ID, ViewerUserID: uint(i + 10), EventType: model.ContactEventReveal, DedupeUntilAt: now.Add(time.Hour)}).Error; err != nil {
			t.Fatal(err)
		}
	}
	for i, status := range []string{model.CallStatusCalling, model.CallStatusFinished, model.CallStatusFailed} {
		if err := db.Create(&model.CallRecord{CallTokenHash: string(rune('a' + i)), ResourceID: resource.ID, CallerUserID: 20, Status: status, ExpiresAt: now.Add(time.Hour)}).Error; err != nil {
			t.Fatal(err)
		}
	}
	list, total, summary, err := (&LandlordInviteService{}).InviteRecords(InviteRecordQuery{InviterUserID: 7})
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(list) != 1 {
		t.Fatalf("unexpected page: total=%d list=%d", total, len(list))
	}
	if list[0].ViewedCount != 5 || list[0].ContactViewedCount != 2 || list[0].ContactedCount != 2 || list[0].StatusLabel != "已上架" {
		t.Fatalf("unexpected record: %+v", list[0])
	}
	if summary.ViewedCount != 5 || summary.ContactViewedCount != 2 || summary.ContactedCount != 2 {
		t.Fatalf("unexpected summary: %+v", summary)
	}

	rejectedResource := model.Resource{
		Xiaoqu: "驳回测试小区", DoorNo: "1-2-301", SourceType: model.ResourceSourceLandlordDirect,
		LandlordUserID: 9, Status: model.ResourceStatusOffShelf, ApprovalStatus: model.ResourceApprovalRejected,
		ApprovalRejectReasonCode: model.RejectReasonDuplicate, ApprovalRejectReasonText: "同一套房源重复提交",
	}
	if err := db.Create(&rejectedResource).Error; err != nil {
		t.Fatal(err)
	}
	rejectedInvite := model.LandlordInvite{InviteNo: "invite-record-rejected", ShareTokenHash: "hash-invite-record-rejected", ResourceID: rejectedResource.ID, InviterUserID: 7, LandlordUserID: 9, Status: model.InviteStatusAuthorized, ExpiresAt: now.Add(time.Hour), AuthorizedAt: &now}
	if err := db.Create(&rejectedInvite).Error; err != nil {
		t.Fatal(err)
	}
	list, _, _, err = (&LandlordInviteService{}).InviteRecords(InviteRecordQuery{InviterUserID: 7})
	if err != nil {
		t.Fatal(err)
	}
	var rejected *InviteRecordView
	for i := range list {
		if list[i].ResourceID == rejectedResource.ID {
			rejected = &list[i]
			break
		}
	}
	if rejected == nil || rejected.StatusLabel != "未通过" || rejected.RejectReason != "重复房源" || rejected.RejectReasonText != "同一套房源重复提交" {
		t.Fatalf("unexpected rejected invite display: %+v", rejected)
	}
}

func TestAuthorizedInviteStatusUsesReviewStateBeforeOffShelfState(t *testing.T) {
	now := time.Now()
	invite := model.LandlordInvite{Status: model.InviteStatusAuthorized}
	cases := []struct {
		name     string
		resource model.Resource
		want     string
	}{
		{
			name:     "authorized but waiting for review",
			resource: model.Resource{Status: model.ResourceStatusOffShelf, ApprovalStatus: model.ResourceApprovalNone},
			want:     InviteRecordStatusPendingReview,
		},
		{
			name:     "reviewed and published",
			resource: model.Resource{Status: model.ResourceStatusOnShelf, ApprovalStatus: model.ResourceApprovalPassed},
			want:     InviteRecordStatusOnShelf,
		},
		{
			name:     "reviewed then taken off shelf",
			resource: model.Resource{Status: model.ResourceStatusOffShelf, ApprovalStatus: model.ResourceApprovalPassed},
			want:     InviteRecordStatusOffShelf,
		},
		{
			name:     "rejected review is shown as rejected",
			resource: model.Resource{Status: model.ResourceStatusOffShelf, ApprovalStatus: model.ResourceApprovalRejected},
			want:     InviteRecordStatusRejected,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := inviteRecordStatus(invite, tc.resource, true, now)
			if got != tc.want {
				t.Fatalf("status = %q, want %q", got, tc.want)
			}
		})
	}
}
