package center

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestInviteImageUploadRecordsURLOnInvite(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:invite-upload?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&house.LandlordInvite{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldLog, oldLocal, oldOSS := global.GVA_DB, global.GVA_LOG, global.GVA_CONFIG.Local, global.GVA_CONFIG.System.OssType
	global.GVA_DB, global.GVA_LOG = db, zap.NewNop()
	global.GVA_CONFIG.System.OssType = "local"
	global.GVA_CONFIG.Local.StorePath = t.TempDir()
	global.GVA_CONFIG.Local.Path = "uploads"
	t.Cleanup(func() {
		global.GVA_DB, global.GVA_LOG, global.GVA_CONFIG.Local, global.GVA_CONFIG.System.OssType = oldDB, oldLog, oldLocal, oldOSS
	})
	hash := sha256.Sum256([]byte("invite-test-token"))
	invite := house.LandlordInvite{InviteNo: "upload-test", ShareTokenHash: hex.EncodeToString(hash[:]), Status: house.InviteStatusPendingAuth, ExpiresAt: time.Now().Add(time.Hour)}
	if err := db.Create(&invite).Error; err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("token", "invite-test-token"); err != nil {
		t.Fatal(err)
	}
	part, err := writer.CreateFormFile("file", "house.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("\x89PNG\r\n\x1a\n")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/image", (&LandlordInviteApi{}).UploadImage)
	req := httptest.NewRequest(http.MethodPost, "/image", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var response struct {
		Code int `json:"code"`
		Data struct {
			URL string `json:"url"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || response.Code != 0 || response.Data.URL == "" {
		t.Fatalf("上传失败：%s %v", w.Body.String(), err)
	}
	if err := db.First(&invite, invite.ID).Error; err != nil {
		t.Fatal(err)
	}
	var urls []string
	if err := json.Unmarshal([]byte(invite.UploadedImages), &urls); err != nil || len(urls) != 1 || urls[0] != response.Data.URL {
		t.Fatalf("图片归属错误: %q %v", invite.UploadedImages, err)
	}

	rejected := func(token, filename string, content []byte) {
		t.Helper()
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		if err := writer.WriteField("token", token); err != nil {
			t.Fatal(err)
		}
		part, err := writer.CreateFormFile("file", filename)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(content); err != nil {
			t.Fatal(err)
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/image", &body)
		req.Header.Set("Content-Type", writer.FormDataContentType())
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		var result struct {
			Code int `json:"code"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Code == 0 {
			t.Fatalf("无效上传被接受: %s %v", w.Body.String(), err)
		}
	}
	rejected("wrong-token", "house.png", []byte("\x89PNG\r\n\x1a\n"))
	rejected("invite-test-token", "house.png", []byte("not-an-image"))
	if err := db.Model(&invite).Update("status", house.InviteStatusCancelled).Error; err != nil {
		t.Fatal(err)
	}
	rejected("invite-test-token", "house.png", []byte("\x89PNG\r\n\x1a\n"))
	if err := db.First(&invite, invite.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(invite.UploadedImages), &urls); err != nil || len(urls) != 1 {
		t.Fatalf("拒绝上传后记录被改变: %q %v", invite.UploadedImages, err)
	}
}
