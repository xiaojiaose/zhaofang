package response

import (
	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
)

type ResourceResponse struct {
	house.Resource
	Follow    bool   `json:"follow"`    // 关注是否
	Latitude  string `json:"latitude"`  // latitude
	Longitude string `json:"longitude"` // longitude
}

type ResourceVisitResponse struct {
	house.Resource
	WxNo       string `json:"wxNo"`       // 微信号
	WxNickName string `json:"wxNickName"` // 微信昵称
	HeaderImg  string `json:"headerImg"`  // 头像
	Phone      string `json:"phone"`      // 手机号
}

// LandlordDirectReviewResponse is the admin-only projection for the landlord-direct review page.
type LandlordDirectReviewResponse struct {
	ResourceVisitResponse
	LandlordName            string `json:"landlordName"`
	LandlordVerified        bool   `json:"landlordVerified"`
	LandlordAuthorizedPhone string `json:"landlordAuthorizedPhone"`
	LandlordPublicPhone     string `json:"landlordPublicPhone"`
	SubmitterUserID         uint   `json:"submitterUserId"`
	SubmitterName           string `json:"submitterName"`
	SubmitterPhone          string `json:"submitterPhone"`
	SubmitterCompany        string `json:"submitterCompany"`
	SubmitterSource         string `json:"submitterSource"`
	PromiseSnapshot         string `json:"promiseSnapshot"`
	WechatAdded             bool   `json:"wechatAdded"`
}

type MyResourceResponse struct {
	house.Resource
	WxNo               string `json:"wxNo"`               // 微信号
	WxNickName         string `json:"wxNickName"`         // 微信昵称
	HeaderImg          string `json:"headerImg"`          // 头像
	PublishQuotaTotal  int    `json:"publishQuotaTotal"`  // 可上架总数
	PublishQuotaUsed   int    `json:"publishQuotaUsed"`   // 已上架数量
	PublishQuotaRemain int    `json:"publishQuotaRemain"` // 剩余可上架数量
}

type DictBuildingResponse struct {
	Id   string `json:"id"`
	Name string `json:"name"`
}
