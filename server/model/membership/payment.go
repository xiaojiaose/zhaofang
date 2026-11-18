package membership

import (
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
)

// 线下收款（R-19 / R-21 / R-26）。
//
// R-19：收款是微信线下收款，后台登记金额、套餐、时长、日期和操作人，
// 不接线上支付。所以这张表是收款的唯一事实来源——
// R-26 要求数据中心只汇总这张表的有效记录。

// OfflinePayment 线下收款单。
//
// 和权益发放是一个事务（R-21）：收款登记成功但权益没开通，
// 用户付了钱用不了；权益开通但收款没记，对账时查不到来源。
type OfflinePayment struct {
	global.GVA_MODEL

	UserID uint `json:"userId" gorm:"index;comment:用户ID(sys_users.id)"`
	// UserPhone 冗余收款时的用户手机号。
	// 用户后来改手机号不影响这条收款记录——对账要的是"当时付钱的是谁"。
	UserPhone string `json:"userPhone" gorm:"size:32;index;comment:收款时用户手机号"`

	// ProductType membership 或 package，决定 ProductID 指向哪张表。
	ProductType string `json:"productType" gorm:"size:32;comment:商品类型"`
	ProductID   uint   `json:"productId" gorm:"comment:商品ID"`
	ProductCode string `json:"productCode" gorm:"size:64;index;comment:商品编码"`

	// Amount 收款金额，单位分。
	// 不用 float：按元存浮点数，一万条记录求和就会出现几分钱的误差，
	// 和运营手里的流水对不上，没法解释。
	Amount int `json:"amount" gorm:"comment:收款金额，单位分"`
	// PaymentDate 实际收款日期。和 CreatedAt 不同：
	// 运营可能隔几天才补录，统计口径要用实际收款日（R-26）。
	PaymentDate time.Time `json:"paymentDate" gorm:"index;comment:实际收款日期"`

	// StartsAt 权益生效时间。允许和收款日期不同（预付下个月）。
	StartsAt time.Time `json:"startsAt" gorm:"comment:权益生效时间"`
	// DurationDays 本次开通的天数。从商品快照来，但允许运营覆盖
	//（比如补偿多给几天），所以单独存一份而不是每次从商品读。
	DurationDays int `json:"durationDays" gorm:"comment:开通天数"`

	Status string `json:"status" gorm:"size:32;index;comment:状态"`

	OperatorID uint   `json:"operatorId" gorm:"index;comment:操作人ID"`
	Remark     string `json:"remark" gorm:"size:255;comment:备注"`
	// VoucherURL 收款凭证截图地址，可选。
	VoucherURL string `json:"voucherUrl" gorm:"size:512;comment:收款凭证"`

	// IdempotencyKey 幂等键（R-21）。
	//
	// 唯一索引是幂等的真正保障。只在服务层"先查再写"挡不住并发：
	// 两个请求同时查到"没有记录"，然后都写，用户的额度会翻倍。
	IdempotencyKey string `json:"idempotencyKey" gorm:"size:128;uniqueIndex;comment:幂等键"`

	// CancelledAt / CancelOperatorID 作废信息（R-19）。
	// 作废不删记录——删了就没法解释为什么用户的额度被收回了。
	CancelledAt      *time.Time `json:"cancelledAt" gorm:"comment:作废时间"`
	CancelOperatorID uint       `json:"cancelOperatorId" gorm:"comment:作废操作人"`
	CancelReason     string     `json:"cancelReason" gorm:"size:255;comment:作废原因"`
}

func (OfflinePayment) TableName() string {
	return "offline_payments"
}

// IsEffective 这笔收款是否计入统计（R-26 只统计有效记录）。
func (p OfflinePayment) IsEffective() bool {
	return p.Status == PaymentActive
}
