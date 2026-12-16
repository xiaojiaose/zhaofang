package resource

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/account"
	"github.com/flipped-aurora/gin-vue-admin/server/model/human"
	"github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	systemReq "github.com/flipped-aurora/gin-vue-admin/server/model/system/request"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestCompanyAdminWorkflow(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open("file:company-admin-workflow?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&system.SysUser{}, &human.IdentityVerification{}, &membership.Company{}, &membership.CompanyMember{}, &membership.CompanyJoinRequest{}, &account.IdentityLock{}); err != nil {
		t.Fatal(err)
	}
	previousDB, previousLog := global.GVA_DB, global.GVA_LOG
	global.GVA_DB, global.GVA_LOG = db, zap.NewNop()
	t.Cleanup(func() { global.GVA_DB, global.GVA_LOG = previousDB, previousLog })
	users := []system.SysUser{
		{UUID: uuid.New(), Username: "company-owner", NickName: "管理员", Phone: "13800000001"},
		{UUID: uuid.New(), Username: "company-member", NickName: "成员", Phone: "13800000002"},
		{UUID: uuid.New(), Username: "company-applicant", Phone: "13800000003"},
	}
	for i := range users {
		if err := db.Create(&users[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	api := &CompanyAdminApi{}
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("claims", &systemReq.CustomClaims{BaseClaims: systemReq.BaseClaims{ID: users[0].ID}})
		c.Next()
	})
	router.POST("/create", api.CompanyCreate)
	router.POST("/status", api.CompanyStatus)
	router.GET("/list", api.CompanyList)
	router.GET("/members", api.CompanyMembers)
	router.POST("/add", api.CompanyInviteMember)
	router.POST("/remove", api.CompanyRemoveMember)
	router.POST("/requests", api.CompanyJoinRequests)
	router.POST("/review", api.CompanyReviewRequest)
	call := func(method, path, body string) map[string]json.RawMessage {
		t.Helper()
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)
		var out map[string]json.RawMessage
		if err := json.Unmarshal(recorder.Body.Bytes(), &out); err != nil {
			t.Fatalf("invalid response: %s: %v", recorder.Body.String(), err)
		}
		return out
	}
	expectCode := func(out map[string]json.RawMessage, want int) {
		t.Helper()
		var code int
		if err := json.Unmarshal(out["code"], &code); err != nil || code != want {
			t.Fatalf("response %s, expected code %d", out, want)
		}
	}
	created := call(http.MethodPost, "/create", `{"name":"测试公司","ownerPhone":"13800000001"}`)
	expectCode(created, 0)
	var result struct {
		CompanyID uint `json:"companyId"`
	}
	if err := json.Unmarshal(created["data"], &result); err != nil || result.CompanyID == 0 {
		t.Fatalf("create: %s %v", created["data"], err)
	}
	id := result.CompanyID
	expectCode(call(http.MethodPost, "/create", `{"name":"测试公司","ownerPhone":"13800000002"}`), 7)
	list := call(http.MethodGet, "/list", "")
	expectCode(list, 0)
	var page struct {
		List []struct {
			ID          uint   `json:"ID"`
			OwnerName   string `json:"ownerName"`
			OwnerPhone  string `json:"ownerPhone"`
			MemberCount int    `json:"memberCount"`
		} `json:"list"`
	}
	if err := json.Unmarshal(list["data"], &page); err != nil || len(page.List) != 1 || page.List[0].OwnerName != "管理员" || page.List[0].OwnerPhone != users[0].Phone || page.List[0].MemberCount != 1 {
		t.Fatalf("list: %s %v", list["data"], err)
	}
	invited := call(http.MethodPost, "/add", fmt.Sprintf(`{"companyId":%d,"phone":"13800000002"}`, id))
	expectCode(invited, 0)
	var invitation struct {
		ID     uint   `json:"invitationId"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(invited["data"], &invitation); err != nil || invitation.ID == 0 || invitation.Status != membership.JoinPending {
		t.Fatalf("invite: %s %v", invited["data"], err)
	}
	var before int64
	if err := db.Model(&membership.CompanyMember{}).Where("user_id = ?", users[1].ID).Count(&before).Error; err != nil || before != 0 {
		t.Fatalf("invitation created member before approval: %d %v", before, err)
	}
	expectCode(call(http.MethodPost, "/add", fmt.Sprintf(`{"companyId":%d,"userId":%d}`, id, users[1].ID)), 7)
	application, err := CompanyService.ApplyToCompany(id, users[2].ID, "申请人", "13800000003", "")
	if err != nil {
		t.Fatal(err)
	}
	requests := call(http.MethodPost, "/requests", `{"status":"pending"}`)
	expectCode(requests, 0)
	var requestPage struct {
		Total int `json:"total"`
		List  []struct {
			ID             uint   `json:"ID"`
			ApplicantName  string `json:"applicantName"`
			ApplicantPhone string `json:"applicantPhone"`
		} `json:"list"`
	}
	if err := json.Unmarshal(requests["data"], &requestPage); err != nil || requestPage.Total != 2 {
		t.Fatalf("后台审核列表错误: %s %v", requests["data"], err)
	}
	foundApplication := false
	for _, row := range requestPage.List {
		if row.ID == application.ID && row.ApplicantName == "申请人" && row.ApplicantPhone == "13800000003" {
			foundApplication = true
		}
	}
	if !foundApplication {
		t.Fatalf("后台审核列表缺少申请人填写的信息: %s", requests["data"])
	}
	expectCode(call(http.MethodPost, "/review", fmt.Sprintf(`{"requestId":%d,"approve":false}`, application.ID)), 0)
	expectCode(call(http.MethodPost, "/review", fmt.Sprintf(`{"requestId":%d,"approve":true}`, invitation.ID)), 0)
	members := call(http.MethodGet, fmt.Sprintf("/members?companyId=%d", id), "")
	expectCode(members, 0)
	var rows []struct {
		UserID uint   `json:"userId"`
		Role   string `json:"role"`
		Phone  string `json:"phone"`
	}
	if err := json.Unmarshal(members["data"], &rows); err != nil || len(rows) != 2 {
		t.Fatalf("members: %s %v", members["data"], err)
	}
	expectCode(call(http.MethodPost, "/remove", fmt.Sprintf(`{"companyId":%d,"userId":%d}`, id, users[0].ID)), 7)
	expectCode(call(http.MethodPost, "/status", fmt.Sprintf(`{"companyId":%d,"status":"disabled"}`, id)), 0)
	expectCode(call(http.MethodPost, "/remove", fmt.Sprintf(`{"companyId":%d,"userId":%d}`, id, users[1].ID)), 0)
	expectCode(call(http.MethodPost, "/add", fmt.Sprintf(`{"companyId":%d,"userId":%d}`, id, users[1].ID)), 7)
	expectCode(call(http.MethodPost, "/status", fmt.Sprintf(`{"companyId":%d,"status":"active"}`, id)), 0)
	expectCode(call(http.MethodPost, "/add", fmt.Sprintf(`{"companyId":%d,"userId":%d}`, id, users[1].ID)), 0)
	expectCode(call(http.MethodPost, "/status", `{"companyId":9999,"status":"active"}`), 7)
}
