package center

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"github.com/flipped-aurora/gin-vue-admin/server/model/search"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestPublicResourceDetailHidesPrivateFieldsAndOffShelf(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:public-resource?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&house.Resource{}, &house.Favorite{}, &system.XiaoQu{}, &search.VisitDaily{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldLog := global.GVA_DB, global.GVA_LOG
	global.GVA_DB, global.GVA_LOG = db, zap.NewNop()
	t.Cleanup(func() { global.GVA_DB, global.GVA_LOG = oldDB, oldLog })
	xq := system.XiaoQu{Name: "测试小区"}
	if err := db.Create(&xq).Error; err != nil {
		t.Fatal(err)
	}
	resource := house.Resource{XiaoquId: xq.ID, SourceType: house.ResourceSourceLandlordDirect, Status: house.ResourceStatusOnShelf, ApprovalStatus: house.ResourceApprovalPassed, Phone: "private-phone", DoorNo: "private-door", Remarks: "private-remark", RoomCode: "private-room"}
	if err := db.Create(&resource).Error; err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/view", (&HouseResourceApi{}).View)
	get := func() string {
		res := httptest.NewRecorder()
		router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/view?id="+strconv.Itoa(int(resource.ID)), nil))
		return res.Body.String()
	}
	body := get()
	for _, secret := range []string{"private-phone", "private-door", "private-remark", "private-room"} {
		if strings.Contains(body, secret) {
			t.Fatalf("public response leaked %s: %s", secret, body)
		}
	}
	if err := db.Model(&resource).Update("status", house.ResourceStatusOffShelf).Error; err != nil {
		t.Fatal(err)
	}
	if body := get(); !strings.Contains(body, "不可查看") {
		t.Fatalf("off-shelf resource was visible: %s", body)
	}
}
