package house

import (
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	auditModel "github.com/flipped-aurora/gin-vue-admin/server/model/audit"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"github.com/glebarez/sqlite"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// R-09：签约周期必选。只靠 binding:"required" 不够——
// 那只拦空串，拦不住乱传的字符串。判松了这条规则就形同虚设。
func TestIsValidRentalPeriod(t *testing.T) {
	valid := []string{
		house.RentalPeriodNone,
		house.RentalPeriodOneMonth,
		house.RentalPeriodTwoMonths,
		house.RentalPeriodThreeMonths,
		house.RentalPeriodFourMonths,
		house.RentalPeriodFiveMonths,
		house.RentalPeriodSixMonths,
		house.RentalPeriodSevenMonths,
		house.RentalPeriodEightMonths,
		house.RentalPeriodNineMonths,
		house.RentalPeriodTenMonths,
		house.RentalPeriodElevenMonths,
		house.RentalPeriodUnderYear,
		house.RentalPeriodOneYear,
		house.RentalPeriodOverYear,
	}
	for _, period := range valid {
		if !IsValidRentalPeriod(period) {
			t.Errorf("IsValidRentalPeriod(%q) = false, 期望 true", period)
		}
	}

	invalid := []string{
		"",              // 空串
		"1year",         // 近似但不匹配
		"ONE_YEAR",      // 大小写不同
		"一年",            // 中文
		"not_rent ",     // 带尾随空格
		"under_1_years", // 多个 s
	}
	for _, period := range invalid {
		if IsValidRentalPeriod(period) {
			t.Errorf("IsValidRentalPeriod(%q) = true, 期望 false", period)
		}
	}
}

// 房东列表的状态标签是从 status + approval_status 两个字段推导的，
// 房源表上没有单一字段能表达。推导错会让房东看到错误的状态——
// 比如把"未通过"显示成"待审核"，房东会一直等审核结果。
func TestDeriveStateLabel(t *testing.T) {
	cases := []struct {
		name           string
		status         string
		approvalStatus string
		want           string
	}{
		{
			// 在架就是已上架，审核状态无关——能上架说明早就审过了。
			name:           "在架且审核通过",
			status:         house.ResourceStatusOnShelf,
			approvalStatus: house.ResourceApprovalPassed,
			want:           "已上架",
		},
		{
			// 刚授权完的状态：下架 + 审核状态空。
			name:           "下架且未审核",
			status:         house.ResourceStatusOffShelf,
			approvalStatus: house.ResourceApprovalNone,
			want:           "待审核",
		},
		{
			name:           "审核未通过",
			status:         house.ResourceStatusOffShelf,
			approvalStatus: house.ResourceApprovalRejected,
			want:           "未通过",
		},
		{
			// 审核通过过但现在下架 = 房东或后台主动下架了。
			name:           "通过后被下架",
			status:         house.ResourceStatusOffShelf,
			approvalStatus: house.ResourceApprovalPassed,
			want:           "已下架",
		},
		{
			// 编辑打回后的状态和刚授权一样，都是待审核。
			name:           "编辑打回待审核",
			status:         house.ResourceStatusOffShelf,
			approvalStatus: "",
			want:           "待审核",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := deriveStateLabel(c.status, c.approvalStatus); got != c.want {
				t.Errorf("deriveStateLabel(%q, %q) = %q, 期望 %q",
					c.status, c.approvalStatus, got, c.want)
			}
		})
	}
}

// 图片上限是 6 张（原型 17c）。
func TestMaxLandlordImages(t *testing.T) {
	if MaxLandlordImages != 6 {
		t.Errorf("MaxLandlordImages = %d, 期望 6", MaxLandlordImages)
	}
}

// 下架来源的两个取值不能相同，否则客服代办和业主自助在记录里分不开，
// 出纠纷时查不到是谁操作的。
func TestOffShelfSourcesAreDistinct(t *testing.T) {
	if OffShelfSourceSelf == OffShelfSourceSupport {
		t.Error("业主自助和客服代办的取值不能相同")
	}
}

func TestLandlordOnShelfRestoresApprovedOwnResource(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:landlord-on-shelf?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&house.Resource{}, &auditModel.AuditEvent{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldSearch, oldLog := global.GVA_DB, global.Gva_ResourceSearch, global.GVA_LOG
	global.GVA_DB, global.Gva_ResourceSearch, global.GVA_LOG = db, nil, zap.NewNop()
	t.Cleanup(func() { global.GVA_DB, global.Gva_ResourceSearch, global.GVA_LOG = oldDB, oldSearch, oldLog })

	resource := house.Resource{
		SourceType:     house.ResourceSourceLandlordDirect,
		LandlordUserID: 7,
		Status:         house.ResourceStatusOffShelf,
		ApprovalStatus: house.ResourceApprovalPassed,
		RentalPeriod:   house.RentalPeriodOneYear,
	}
	if err := db.Create(&resource).Error; err != nil {
		t.Fatal(err)
	}
	service := &LandlordResourceService{}
	if err := service.OnShelf(8, LandlordOnShelfRequest{ID: resource.ID}); err == nil {
		t.Fatal("another landlord must not re-publish this resource")
	}
	if err := service.OnShelf(7, LandlordOnShelfRequest{ID: resource.ID}); err != nil {
		t.Fatal(err)
	}
	var updated house.Resource
	if err := db.First(&updated, resource.ID).Error; err != nil {
		t.Fatal(err)
	}
	if updated.Status != house.ResourceStatusOnShelf || updated.ApprovalStatus != house.ResourceApprovalPassed {
		t.Fatalf("resource was not restored: %+v", updated)
	}

	rejected := house.Resource{SourceType: house.ResourceSourceLandlordDirect, LandlordUserID: 7, Status: house.ResourceStatusOffShelf, ApprovalStatus: house.ResourceApprovalRejected}
	if err := db.Create(&rejected).Error; err != nil {
		t.Fatal(err)
	}
	if err := service.OnShelf(7, LandlordOnShelfRequest{ID: rejected.ID}); err == nil {
		t.Fatal("rejected resource must not bypass review")
	}
}
