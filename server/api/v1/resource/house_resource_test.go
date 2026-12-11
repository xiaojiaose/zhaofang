package resource

import (
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
)

func TestLandlordDirectReviewStatus(t *testing.T) {
	cases := []struct {
		name           string
		status         string
		approvalStatus string
		want           string
	}{
		{name: "new authorization is pending", status: house.ResourceStatusOffShelf, approvalStatus: house.ResourceApprovalNone, want: "待审核"},
		{name: "resubmission is pending", status: house.ResourceStatusOnShelf, approvalStatus: house.ResourceApprovalNone, want: "待审核"},
		{name: "approved off shelf remains off shelf", status: house.ResourceStatusOffShelf, approvalStatus: house.ResourceApprovalPassed, want: house.ResourceStatusOffShelf},
		{name: "rejected remains off shelf", status: house.ResourceStatusOffShelf, approvalStatus: house.ResourceApprovalRejected, want: house.ResourceStatusOffShelf},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := landlordDirectReviewStatus(tc.status, tc.approvalStatus); got != tc.want {
				t.Fatalf("landlordDirectReviewStatus(%q, %q) = %q, want %q", tc.status, tc.approvalStatus, got, tc.want)
			}
		})
	}
}
