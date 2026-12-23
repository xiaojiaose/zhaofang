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
	// Phone 兼容旧客户端的单个手机号字段。
	Phone string `json:"phone"`
	// Phones 房东手机号列表，至少一个，优先使用此字段。
	Phones []string `json:"phones"`
}

type privateLandlordPhoneResponse struct {
	// Phone 当前经纪人录入的完整手机号。
	Phone string `json:"phone"`
	// Phones 当前经纪人录入的手机号列表。
	Phones []string `json:"phones"`
	// MaskedPhone 脱敏手机号，供页面展示。
	MaskedPhone string `json:"maskedPhone"`
	// MaskedPhones 脱敏手机号列表。
	MaskedPhones []string `json:"maskedPhones"`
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
	phones := req.Phones
	if len(phones) == 0 && strings.TrimSpace(req.Phone) != "" {
		phones = strings.FieldsFunc(req.Phone, func(r rune) bool { return r == ',' || r == '，' || r == ' ' || r == '\n' })
	}
	if len(phones) == 0 {
		response.FailWithMessage("至少填写一个房东电话", c)
		return
	}
	normalized := make([]string, 0, len(phones))
	seen := make(map[string]struct{}, len(phones))
	for _, raw := range phones {
		phone := strings.TrimSpace(raw)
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
		if _, ok := seen[phone]; !ok {
			normalized = append(normalized, phone)
			seen[phone] = struct{}{}
		}
	}
	if len(normalized) == 0 {
		response.FailWithMessage("至少填写一个房东电话", c)
		return
	}
	phone := strings.Join(normalized, ",")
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
	response.OkWithDetailed(privateLandlordPhoneResponse{Phone: phone, Phones: normalized, MaskedPhone: house.MaskPhone(normalized[0]), MaskedPhones: maskPhones(normalized)}, "保存成功", c)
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
	phones := splitPrivatePhones(phone)
	c.Header("Cache-Control", "no-store")
	maskedPhone := ""
	if len(phones) > 0 {
		maskedPhone = house.MaskPhone(phones[0])
	}
	response.OkWithDetailed(privateLandlordPhoneResponse{Phone: phone, Phones: phones, MaskedPhone: maskedPhone, MaskedPhones: maskPhones(phones)}, "获取成功", c)
}

func splitPrivatePhones(value string) []string {
	if strings.TrimSpace(value) == "" {
		return []string{}
	}
	return strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == '，' })
}

func maskPhones(phones []string) []string {
	masked := make([]string, 0, len(phones))
	for _, phone := range phones {
		masked = append(masked, house.MaskPhone(phone))
	}
	return masked
}
