package center

import (
	"strings"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
)

type privateLandlordPhoneRequest struct {
	// ResourceID 房源 ID；必须属于当前经纪人。
	ResourceID uint `json:"resourceId" binding:"required"`
	// Phone 房东手机号；传空字符串清除已保存的手机号。
	Phone *string `json:"phone" binding:"required"`
}

type privateLandlordPhoneResponse struct {
	// Phone 当前经纪人录入的完整手机号。
	Phone string `json:"phone"`
	// MaskedPhone 脱敏手机号，供页面展示。
	MaskedPhone string `json:"maskedPhone"`
}

// SetPrivateLandlordPhone
// @Tags Center
// @Summary [本期新增] 保存找房超市私有房东电话
// @Description 仅有找房超市权限的录入人可以保存或清除；空字符串表示清除。
// @Accept json
// @Produce json
// @Param data body privateLandlordPhoneRequest true "房源和电话"
// @Success 200 {object} response.Response{data=privateLandlordPhoneResponse} "本人录入的私有电话"
// @Router /center/house/private-phone [post]
func (h *HouseResourceApi) SetPrivateLandlordPhone(c *gin.Context) {
	var req privateLandlordPhoneRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("参数不完整", c)
		return
	}
	userID := utils.GetAgentUserID(c)
	if userID == 0 || !userHasTeamPermission(userID) {
		response.FailWithMessage("无权操作", c)
		return
	}
	var resource house.Resource
	if err := global.GVA_DB.First(&resource, req.ResourceID).Error; err != nil || !resource.BelongsToAgent(userID) {
		response.FailWithMessage("房源不存在或无权操作", c)
		return
	}
	phone := strings.TrimSpace(*req.Phone)
	if phone != "" {
		if len(phone) != 11 || phone[0] != '1' {
			response.FailWithMessage("手机号格式不正确", c)
			return
		}
		for _, digit := range phone {
			if digit < '0' || digit > '9' {
				response.FailWithMessage("手机号格式不正确", c)
				return
			}
		}
	}
	result := global.GVA_DB.Model(&house.Resource{}).Where("id = ? AND owner = ? AND source_type IN ?", req.ResourceID, userID, []string{house.ResourceSourceAgent, ""}).Update("landlord_private_phone", phone)
	if result.Error != nil {
		response.FailWithMessage("保存失败", c)
		return
	}
	if result.RowsAffected == 0 {
		// MySQL can report zero changed rows for an idempotent update.
		var current house.Resource
		if err := global.GVA_DB.First(&current, req.ResourceID).Error; err != nil || !current.BelongsToAgent(userID) || (current.SourceType != "" && current.SourceType != house.ResourceSourceAgent) || current.LandlordPrivatePhone != phone {
			response.FailWithMessage("房源不存在或无权操作", c)
			return
		}
	}
	response.Ok(c)
}

// GetPrivateLandlordPhone
// @Tags Center
// @Summary [本期新增] 获取本人录入的私有房东电话
// @Produce json
// @Param id query int true "房源 ID"
// @Success 200 {object} response.Response
// @Router /center/house/private-phone [get]
func (h *HouseResourceApi) GetPrivateLandlordPhone(c *gin.Context) {
	var req struct {
		ID uint `form:"id" binding:"required"`
	}
	if err := c.ShouldBindQuery(&req); err != nil {
		response.FailWithMessage("参数不完整", c)
		return
	}
	userID := utils.GetAgentUserID(c)
	if userID == 0 || !userHasTeamPermission(userID) {
		response.FailWithMessage("无权操作", c)
		return
	}
	var resource house.Resource
	if err := global.GVA_DB.First(&resource, req.ID).Error; err != nil || !resource.BelongsToAgent(userID) {
		response.FailWithMessage("房源不存在或无权操作", c)
		return
	}
	phone := resource.LandlordPrivatePhone
	c.Header("Cache-Control", "no-store")
	response.OkWithDetailed(privateLandlordPhoneResponse{Phone: phone, MaskedPhone: house.MaskPhone(phone)}, "获取成功", c)
}
