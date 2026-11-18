package membership

import (
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"gorm.io/gorm"
)

// 公司与成员（原型 11 / 12，R-27）。
//
// 放在 membership 包而不是单独一个包：公司成员和会员权益都是
// "经纪人账号的业务属性"，而且公司管理员审批成员时要看成员的会员状态。
// 分两个包会让这两张表的联查跨包，import 关系反而更乱。

// 公司状态。R-27：公司停用后不能选择但不影响成员。
const (
	CompanyActive   = "active"
	CompanyDisabled = "disabled"
)

// Company 公司。
type Company struct {
	global.GVA_MODEL

	// Name 公司名称。
	//
	// 唯一索引建在 (name, deleted_at) 上，不是单独的 name：
	// GVA_MODEL 是软删除，只在 name 上建唯一索引的话，
	// 删掉的公司名会永久占位，同名公司再也建不了。
	// MySQL 的唯一索引把 NULL 当成互不相同的值，所以多条软删除记录
	// 可以共存，但同时只能有一条未删除的同名公司。
	Name string `json:"name" gorm:"size:128;uniqueIndex:idx_company_name,priority:1;comment:公司名称"`
	// DeletedAt 覆盖 GVA_MODEL 的同名字段，只为把它拉进上面那个唯一索引。
	// 行为和 GVA_MODEL 的完全一致（同是 gorm.DeletedAt，GORM 照常维护），
	// 这里只是多给了一个 uniqueIndex tag。
	DeletedAt gorm.DeletedAt `json:"-" gorm:"index;uniqueIndex:idx_company_name,priority:2"`

	Status string `json:"status" gorm:"size:32;index;comment:状态"`

	// OwnerUserID 公司管理员（sys_users.id）。
	// 建公司的人默认是管理员，可以审批加入申请。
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
// 停用的公司不出现在选择列表里，也不接受新的加入申请，
// 但已经在公司里的成员不受影响——他们的权限不自动删除。
func (c Company) IsSelectable() bool {
	return c.Status == CompanyActive
}

// 成员角色。
const (
	CompanyRoleAdmin  = "admin"  // 管理员，可审批和添加成员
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
// 退出公司是硬删除。历史不会丢：加入申请记录（company_join_requests）
// 保留了完整的申请和审批轨迹，移除操作本身由 OperationRecord 中间件留审计。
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

// CompanyJoinRequest 加入公司申请（原型 12）。
//
// 拒绝后可以再次申请，所以这张表不能在 user_id 上建唯一索引——
// 一个用户会有多条历史申请记录。
// 「同时只能有一条待审核申请」由服务层保证。
type CompanyJoinRequest struct {
	global.GVA_MODEL

	CompanyID uint `json:"companyId" gorm:"index:idx_join_company_status,priority:1;comment:公司ID"`
	UserID    uint `json:"userId" gorm:"index;comment:申请人ID(sys_users.id)"`
	// CompanyName 申请时填写的公司名称。
	//
	// 为什么要存：原型 12 允许"填写公司名称或选择公司"。
	// 填写的名称可能还不存在于 companies 表里（新公司），
	// 这时 CompanyID 为 0，靠这个字段让运营知道他想加入哪家。
	CompanyName string `json:"companyName" gorm:"size:128;comment:申请的公司名称"`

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
