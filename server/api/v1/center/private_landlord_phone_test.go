package center

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	systemReq "github.com/flipped-aurora/gin-vue-admin/server/model/system/request"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestPrivatePhoneOnlyOwnerWithPermission(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:private-phone-fix?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&system.SysUser{}, &house.Resource{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldLog := global.GVA_DB, global.GVA_LOG
	global.GVA_DB, global.GVA_LOG = db, zap.NewNop()
	t.Cleanup(func() {
		global.GVA_DB, global.GVA_LOG = oldDB, oldLog
	})
	owner := system.SysUser{UUID: uuid.New(), Username: "phone-owner", IsFindHouseSupermarket: true}
	other := system.SysUser{UUID: uuid.New(), Username: "phone-other", IsFindHouseSupermarket: true}
	if err = db.Create(&owner).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	resource := house.Resource{Owner: owner.ID, SourceType: house.ResourceSourceAgent}
	if err = db.Create(&resource).Error; err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	call := func(userID uint, method, path, body string) string {
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set("claims", &systemReq.CustomClaims{BaseClaims: systemReq.BaseClaims{ID: userID, Type: utils.ClaimTypeAgent}})
			c.Next()
		})
		api := &HouseResourceApi{}
		r.POST("/phone", api.SetPrivateLandlordPhone)
		r.GET("/phone", api.GetPrivateLandlordPhone)
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		return w.Body.String()
	}
	phone := "13800001234"
	body := fmt.Sprintf(`{"resourceId":%d,"phone":"%s"}`, resource.ID, phone)
	if result := call(owner.ID, http.MethodPost, "/phone", body); !strings.Contains(result, `"code":0`) {
		t.Fatal(result)
	}
	if err = db.First(&resource, resource.ID).Error; err != nil {
		t.Fatal(err)
	}
	if resource.LandlordPrivatePhone != phone {
		t.Fatal("phone was not stored")
	}
	multipleBody := fmt.Sprintf(`{"resourceId":%d,"phones":["%s","13900001234"]}`, resource.ID, phone)
	if result := call(owner.ID, http.MethodPost, "/phone", multipleBody); !strings.Contains(result, `"code":0`) {
		t.Fatal(result)
	}
	if err = db.First(&resource, resource.ID).Error; err != nil {
		t.Fatal(err)
	}
	if resource.LandlordPrivatePhone != phone+",13900001234" {
		t.Fatalf("multiple phones were not stored: %q", resource.LandlordPrivatePhone)
	}
	path := fmt.Sprintf("/phone?id=%d", resource.ID)
	if result := call(other.ID, http.MethodGet, path, ""); strings.Contains(result, phone) {
		t.Fatal("another agent could see phone")
	}
	if result := call(owner.ID, http.MethodGet, path, ""); !strings.Contains(result, "13900001234") {
		t.Fatalf("owner cannot see phone: %s", result)
	}
	if err = db.Model(&owner).Update("is_find_house_supermarket", false).Error; err != nil {
		t.Fatal(err)
	}
	if result := call(owner.ID, http.MethodGet, path, ""); strings.Contains(result, phone) {
		t.Fatal("revoked owner could see phone")
	}
}
