package center

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/account"
	"github.com/flipped-aurora/gin-vue-admin/server/model/human"
	"github.com/flipped-aurora/gin-vue-admin/server/model/membership"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	systemReq "github.com/flipped-aurora/gin-vue-admin/server/model/system/request"
	membershipService "github.com/flipped-aurora/gin-vue-admin/server/service/membership"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestCenterCompanyMembershipAndRemoval(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:center-company-membership?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&system.SysUser{}, &account.IdentityLock{}, &human.IdentityVerification{}, &membership.Company{}, &membership.CompanyMember{}, &membership.CompanyJoinRequest{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldLog := global.GVA_DB, global.GVA_LOG
	global.GVA_DB, global.GVA_LOG = db, zap.NewNop()
	t.Cleanup(func() { global.GVA_DB, global.GVA_LOG = oldDB, oldLog })
	users := make([]system.SysUser, 5)
	for i := range users {
		users[i] = system.SysUser{UUID: uuid.New(), Username: fmt.Sprintf("company-center-%d", i)}
		if err := db.Create(&users[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Create(&human.IdentityVerification{UserID: users[4].ID, IdentityType: human.IdentityTypeAgent, Result: human.IdentityVerified}).Error; err != nil {
		t.Fatal(err)
	}
	service := &membershipService.CompanyService{}
	company := membership.Company{Name: "测试公司", OwnerUserID: users[0].ID}
	if err := service.SaveCompany(&company); err != nil {
		t.Fatal(err)
	}
	invitation, err := service.CreateCompanyInvitation(company.ID, users[1].ID, users[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	otherCompany := membership.Company{Name: "另一家公司", OwnerUserID: users[3].ID}
	if err := service.SaveCompany(&otherCompany); err != nil {
		t.Fatal(err)
	}
	otherInvitation, err := service.CreateCompanyInvitation(otherCompany.ID, users[1].ID, users[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	legacy := membership.CompanyJoinRequest{CompanyID: company.ID, UserID: users[2].ID, Status: membership.JoinPending}
	if err := db.Create(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	call := func(userID uint, method, path, body string) map[string]json.RawMessage {
		t.Helper()
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set("claims", &systemReq.CustomClaims{BaseClaims: systemReq.BaseClaims{ID: userID, Type: utils.ClaimTypeAgent}})
			c.Next()
		})
		api := &CompanyApi{}
		r.GET("/list", api.SelectableList)
		r.GET("/my", api.My)
		r.GET("/members", api.Members)
		r.POST("/remove", api.RemoveMember)
		r.POST("/requests", api.JoinRequests)
		r.POST("/review", api.Review)
		r.POST("/apply", api.Apply)
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		var out map[string]json.RawMessage
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatalf("response: %s: %v", w.Body.String(), err)
		}
		return out
	}
	expect := func(out map[string]json.RawMessage, code int) {
		t.Helper()
		var got int
		if err := json.Unmarshal(out["code"], &got); err != nil || got != code {
			t.Fatalf("unexpected response %+v: want %d", out, code)
		}
	}
	expect(call(users[2].ID, http.MethodPost, "/requests", `{}`), 7)
	expect(call(users[2].ID, http.MethodPost, "/review", fmt.Sprintf(`{"requestId":%d,"approve":true}`, invitation.ID)), 7)
	expect(call(users[3].ID, http.MethodPost, "/review", fmt.Sprintf(`{"requestId":%d,"approve":true}`, invitation.ID)), 7)
	expect(call(users[0].ID, http.MethodPost, "/review", fmt.Sprintf(`{"requestId":%d,"approve":true}`, legacy.ID)), 7)
	expect(call(users[0].ID, http.MethodPost, "/review", fmt.Sprintf(`{"requestId":%d}`, invitation.ID)), 7)
	requests := call(users[0].ID, http.MethodPost, "/requests", `{}`)
	expect(requests, 0)
	var page struct {
		List  []membershipService.CompanyInvitationView `json:"list"`
		Total int                                       `json:"total"`
	}
	if err := json.Unmarshal(requests["data"], &page); err != nil || page.Total != 1 || len(page.List) != 1 || page.List[0].UserID != users[1].ID {
		t.Fatalf("bad invitations: %s %v", requests["data"], err)
	}
	search := call(users[4].ID, http.MethodGet, "/list?keyword=%E6%B5%8B%E8%AF%95", "")
	var matches []membership.Company
	if err := json.Unmarshal(search["data"], &matches); err != nil || len(matches) != 1 || matches[0].ID != company.ID {
		t.Fatalf("模糊搜索错误: %s %v", search["data"], err)
	}
	myNone := call(users[2].ID, http.MethodGet, "/my", "")
	expect(myNone, 0)
	var noneStatus struct {
		Company     *membership.Company `json:"company"`
		JoinStatus  string              `json:"joinStatus"`
		Application any                 `json:"application"`
	}
	if err := json.Unmarshal(myNone["data"], &noneStatus); err != nil || noneStatus.Company != nil || noneStatus.JoinStatus != "none" || noneStatus.Application != nil {
		t.Fatalf("未申请状态错误: %s %v", myNone["data"], err)
	}
	apply := call(users[4].ID, http.MethodPost, "/apply", fmt.Sprintf(`{"companyId":%d,"name":"申请人","phone":"13800000008"}`, company.ID))
	expect(apply, 0)
	var application struct {
		RequestID uint   `json:"requestId"`
		Status    string `json:"status"`
	}
	if err := json.Unmarshal(apply["data"], &application); err != nil || application.RequestID == 0 || application.Status != membership.JoinPending {
		t.Fatalf("申请响应错误: %s %v", apply["data"], err)
	}
	myPending := call(users[4].ID, http.MethodGet, "/my", "")
	expect(myPending, 0)
	var pendingStatus struct {
		Company     *membership.Company `json:"company"`
		JoinStatus  string              `json:"joinStatus"`
		Application *struct {
			ID        uint   `json:"ID"`
			CompanyID uint   `json:"companyId"`
			Status    string `json:"status"`
		} `json:"application"`
	}
	if err := json.Unmarshal(myPending["data"], &pendingStatus); err != nil || pendingStatus.Company == nil || pendingStatus.Company.ID != company.ID || pendingStatus.JoinStatus != "pending" || pendingStatus.Application == nil || pendingStatus.Application.ID != application.RequestID || pendingStatus.Application.CompanyID != company.ID || pendingStatus.Application.Status != membership.JoinPending {
		t.Fatalf("待审核申请状态错误: %s %v", myPending["data"], err)
	}
	expect(call(users[4].ID, http.MethodPost, "/apply", fmt.Sprintf(`{"companyId":%d,"name":"申请人","phone":"13800000008"}`, company.ID)), 7)
	page = struct {
		List  []membershipService.CompanyInvitationView `json:"list"`
		Total int                                       `json:"total"`
	}{}
	requests = call(users[0].ID, http.MethodPost, "/requests", `{}`)
	if err := json.Unmarshal(requests["data"], &page); err != nil || page.Total != 2 || page.List[0].ApplicantName != "申请人" || page.List[0].ApplicantPhone != "13800000008" || !page.List[0].IsVerified {
		t.Fatalf("申请未进入审核列表: %s %v", requests["data"], err)
	}
	expect(call(users[3].ID, http.MethodPost, "/review", fmt.Sprintf(`{"requestId":%d,"approve":true}`, application.RequestID)), 7)
	expect(call(users[0].ID, http.MethodPost, "/review", fmt.Sprintf(`{"requestId":%d,"approve":true}`, application.RequestID)), 0)
	expect(call(users[4].ID, http.MethodPost, "/apply", fmt.Sprintf(`{"companyId":%d,"name":"申请人","phone":"13800000008"}`, otherCompany.ID)), 7)
	expect(call(users[0].ID, http.MethodPost, "/review", fmt.Sprintf(`{"requestId":%d,"approve":true}`, invitation.ID)), 0)
	expect(call(users[0].ID, http.MethodPost, "/review", fmt.Sprintf(`{"requestId":%d,"approve":true}`, invitation.ID)), 7)
	expect(call(users[3].ID, http.MethodPost, "/review", fmt.Sprintf(`{"requestId":%d,"approve":true}`, otherInvitation.ID)), 7)
	expect(call(users[3].ID, http.MethodPost, "/review", fmt.Sprintf(`{"requestId":%d,"approve":false,"reason":"已有公司"}`, otherInvitation.ID)), 0)
	my := call(users[1].ID, http.MethodGet, "/my", "")
	expect(my, 0)
	var current struct {
		Company *membership.Company `json:"company"`
		IsAdmin bool                `json:"isAdmin"`
	}
	if err := json.Unmarshal(my["data"], &current); err != nil || current.Company == nil || current.Company.ID != company.ID || current.IsAdmin {
		t.Fatalf("incorrect membership: %s %v", my["data"], err)
	}
	expect(call(users[2].ID, http.MethodGet, "/members", ""), 7)
	expect(call(users[1].ID, http.MethodPost, "/remove", fmt.Sprintf(`{"userId":%d}`, users[0].ID)), 7)
	expect(call(users[0].ID, http.MethodPost, "/remove", fmt.Sprintf(`{"userId":%d}`, users[0].ID)), 7)
	disabledInvitation, err := service.CreateCompanyInvitation(company.ID, users[2].ID, users[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.SetCompanyStatus(company.ID, membership.CompanyDisabled); err != nil {
		t.Fatal(err)
	}
	expect(call(users[0].ID, http.MethodPost, "/review", fmt.Sprintf(`{"requestId":%d,"approve":true}`, disabledInvitation.ID)), 7)
	expect(call(users[0].ID, http.MethodPost, "/review", fmt.Sprintf(`{"requestId":%d,"approve":false}`, disabledInvitation.ID)), 0)
	expect(call(users[1].ID, http.MethodGet, "/members", ""), 0)
	list := call(users[2].ID, http.MethodGet, "/list", "")
	expect(list, 0)
	var companies []membership.Company
	if err := json.Unmarshal(list["data"], &companies); err != nil || len(companies) != 1 || companies[0].ID != otherCompany.ID {
		t.Fatalf("disabled company selectable: %s %v", list["data"], err)
	}
	expect(call(users[0].ID, http.MethodPost, "/remove", fmt.Sprintf(`{"userId":%d}`, users[1].ID)), 0)
}
