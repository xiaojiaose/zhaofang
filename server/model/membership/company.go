package membership

import (
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"gorm.io/gorm"
)

// 公司与成员（原型 11 / 12，R-27）。
//
// 放在 membership 包而不是单独一个包：公司成员和会员权益都是
// "经纪人账号的业务属性"，与会员权益使用共同的账号体系。
// 分两个包会让这两张表的联查跨包，import 关系反而更乱。

// 公司状态。R-27：公司停用后不能选择但不影响成员。
const (
	CompanyActive   = "active"
	CompanyDisabled = "disabled"
)

// Company 公司。
type Company struct {
	ID        uint `gorm:"primarykey" json:"ID"`
	CreatedAt time.Time
	UpdatedAt time.Time
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`

	// Name 公司名称。
	//
	// 同名校验由创建事务中的名称锁和查询完成。MySQL 对 NULL 的唯一
	// 索引语义不能用 (name, deleted_at) 保证未删除记录名称唯一。
	Name string `json:"name" gorm:"size:128;index:idx_company_name;comment:公司名称"`

	Status string `json:"status" gorm:"size:32;index;comment:状态"`

	// OwnerUserID 公司管理员（sys_users.id）。
	// 建公司时指定的管理员。
	OwnerUserID uint   `json:"ownerUserId" gorm:"index;comment:管理员用户ID"`
	Contact     string `json:"contact" gorm:"size:64;comment:联系人"`
	Phone       string `json:"phone" gorm:"size:32;comment:联系电话"`
	Address     string `json:"address" gorm:"size:255;comment:地址"`
	Remark      string `json:"remark" gorm:"size:255;comment:备注"`
}

func (Company) TableName() string {
	return "companies"
}

// IsSelectable 公司是否可被选择加入（R-27）。
//
// 停用的公司不出现在选择列表里，也不允许新增成员，
// 但已经在公司里的成员不受影响——他们的权限不自动删除。
func (c Company) IsSelectable() bool {
	return c.Status == CompanyActive
}

// 成员角色。
const (
	CompanyRoleAdmin  = "admin"  // 公司管理员
	CompanyRoleMember = "member" // 普通成员
)

// CompanyMember 公司成员。
//
// 「一个用户只能同时属于一家公司」这个约束，原型 11 明确要求
// 由数据库唯一索引和事务同时保证，所以 UserID 上是一个裸的唯一索引。
//
// 这张表故意不用 GVA_MODEL、不做软删除。
//
// 原因：软删除和「UserID 唯一」是冲突的。软删除之后那条记录还在表里，
// 要么它继续占着 user_id（用户再也加不进任何公司），
// 要么把 deleted_at 加进唯一索引——而那样唯一索引就不再保证
// 「一个用户只有一家公司」，只保证「同一删除时刻不重复」，
// 等于把原型要求的数据库级约束降级成了摆设。
//
// 退出公司是硬删除；移除操作由 OperationRecord 中间件留审计。
type CompanyMember struct {
	ID        uint      `gorm:"primarykey" json:"ID"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`

	CompanyID uint `json:"companyId" gorm:"index;comment:公司ID"`
	// UserID 唯一索引：一个用户同时只能属于一家公司。
	UserID uint `json:"userId" gorm:"uniqueIndex;comment:用户ID(sys_users.id)"`

	Role     string     `json:"role" gorm:"size:32;comment:角色"`
	JoinedAt *time.Time `json:"joinedAt" gorm:"comment:加入时间"`
}

func (CompanyMember) TableName() string {
	return "company_members"
}

// IsAdmin 是否为公司管理员。
func (m CompanyMember) IsAdmin() bool {
	return m.Role == CompanyRoleAdmin
}

// 加入申请状态。
const (
	JoinPending  = "pending"  // 待审核
	JoinApproved = "approved" // 已通过
	JoinRejected = "rejected" // 已拒绝
)

// CompanyJoinRequest 保存经纪人申请和后台发起的公司邀请。
type CompanyJoinRequest struct {
	global.GVA_MODEL

	CompanyID uint `json:"companyId" gorm:"index:idx_join_company_status,priority:1;comment:公司ID"`
	UserID    uint `json:"userId" gorm:"index;comment:申请人ID(sys_users.id)"`
	// CompanyName 保存提交申请或邀请时已有公司的名称。
	CompanyName    string `json:"companyName" gorm:"size:128;comment:申请的公司名称"`
	ApplicantName  string `json:"applicantName" gorm:"size:64;comment:申请人姓名"`
	ApplicantPhone string `json:"applicantPhone" gorm:"size:32;comment:申请人手机号"`
	Source         string `json:"source" gorm:"size:32;index;comment:申请来源"`
	InviterID      uint   `json:"inviterId" gorm:"index;comment:后台发起人ID"`

	Status string `json:"status" gorm:"size:32;index:idx_join_company_status,priority:2;comment:状态"`
	// ReviewerID 审批人（sys_users.id）。
	ReviewerID uint       `json:"reviewerId" gorm:"comment:审批人ID"`
	ReviewedAt *time.Time `json:"reviewedAt" gorm:"comment:审批时间"`
	// RejectReason 拒绝原因，给申请人看。
	RejectReason string `json:"rejectReason" gorm:"size:255;comment:拒绝原因"`
	Remark       string `json:"remark" gorm:"size:255;comment:申请备注"`
}

func (CompanyJoinRequest) TableName() string {
	return "company_join_requests"
}

// IsJoinRequestFinal 申请是否已有最终结论。
// 已经处理过的申请不能再次审批——重复审批会让成员记录建两条。
func IsJoinRequestFinal(status string) bool {
	return status == JoinApproved || status == JoinRejected
}
