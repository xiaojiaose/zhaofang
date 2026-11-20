package center

import (
	"crypto/rand"
	"encoding/hex"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	exampleService "github.com/flipped-aurora/gin-vue-admin/server/service/example"
	houseService "github.com/flipped-aurora/gin-vue-admin/server/service/house"
	"github.com/flipped-aurora/gin-vue-admin/server/utils/upload"
	"github.com/gin-gonic/gin"
)

// UploadImage
// @Tags Center
// @Summary [本期新增] 房东通过有效邀约上传房源图片
// @Accept multipart/form-data
// @Produce json
// @Param token formData string true "邀约 token"
// @Param file formData file true "图片"
// @Success 200 {object} response.Response
// @Router /center/invite/image [post]
func (a *LandlordInviteApi) UploadImage(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 11<<20)
	invite, err := InviteService.FindByShareToken(c.PostForm("token"))
	if err != nil || !houseService.CanAuthorizeInvite(invite) {
		response.FailWithMessage("邀约已失效", c)
		return
	}
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		response.FailWithMessage("请选择图片", c)
		return
	}
	defer file.Close()
	if header.Size > 10<<20 {
		response.FailWithMessage("图片不能超过 10MB", c)
		return
	}
	buf := make([]byte, 512)
	n, err := io.ReadFull(file, buf)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		response.FailWithMessage("图片读取失败", c)
		return
	}
	mime := http.DetectContentType(buf[:n])
	ext := strings.ToLower(filepath.Ext(header.Filename))
	if !((mime == "image/jpeg" && (ext == ".jpg" || ext == ".jpeg")) || (mime == "image/png" && ext == ".png") || (mime == "image/webp" && ext == ".webp")) {
		response.FailWithMessage("仅支持 JPEG、PNG 或 WebP 图片", c)
		return
	}
	// Storage backends may derive their key from the file name. Give each
	// upload a random name so repeated names cannot overwrite another image.
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		response.FailWithMessage("图片上传失败", c)
		return
	}
	header.Filename = hex.EncodeToString(nonce[:]) + ext
	fileInfo, err := (&exampleService.FileUploadAndDownloadService{}).UploadFile(header, "1", 0)
	if err != nil {
		response.FailWithMessage("图片上传失败", c)
		return
	}
	if err := InviteService.RecordUploadedImage(invite.ID, fileInfo.Url); err != nil {
		_ = upload.NewOss().DeleteFile(fileInfo.Key)
		response.FailWithMessage("图片上传失败", c)
		return
	}
	response.OkWithDetailed(gin.H{"url": fileInfo.Url}, "上传成功", c)
}
