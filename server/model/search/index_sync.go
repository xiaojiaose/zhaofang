package search

import "time"

// 搜索索引同步的补偿队列（规格 §10.1）。
//
// 规格的要求有三条，这张表对应后两条：
//  1. 索引失败不能让接口返回成功。
//  2. 可以先提交数据库事务，再通过可靠重试队列补偿。
//  3. 最终必须能查询到索引同步状态。
//
// 为什么需要这张表：现在 7 处索引同步调用里，失败处理分两种——
// 要么把 error 往上抛（让整个接口失败，但数据库已经提交了，
// 用户看到"保存失败"而房源其实已经存在），要么只记一行日志
// （房源永远不进索引，搜索里查不到，而没有任何地方能看出这件事）。
// 两种都不满足规格。
//
// 入队策略是「失败才入队」，不是每次同步都先写一行。
// 原因是成功是绝对多数路径：每次保存都多写一行会让这张表的写入量
// 和房源保存量相同，而其中 99% 的行在几毫秒后就变成垃圾。
//
// 代价要说清楚：如果进程在"数据库提交成功"和"入队"之间崩溃，
// 这次同步就丢了。这个窗口只有几微秒，而且房源下次被编辑时会重新同步。
// 真正要堵住它得在业务事务里写入队行（队列和数据同生共死），
// 那就回到了每次保存多写一行的方案。本期选前者。
type ResourceIndexSync struct {
	// 这个包里的模型都手写主键和时间戳，不用 global.GVA_MODEL——
	// global 包 import 了顶层 search 包，而那个包 import 本包，
	// 用 GVA_MODEL 会形成 import 环。同包的 StatisData 和 VisitDaily 同理。
	//
	// 顺带的好处是没有 DeletedAt：这是张队列表，软删除对它没有意义，
	// 而带上软删除会让 resource_id 的唯一索引失效
	//（已删除的行仍然占着 resource_id）。
	ID        uint      `gorm:"primarykey" json:"ID"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`

	// ResourceID 待同步的房源。唯一索引：同一套房源只保留一条待办，
	// 重复失败时更新这一行而不是堆积几十行。
	//
	// 唯一索引是必须的，不能靠服务层"先查再写"：
	// 并发的两次保存都失败时，先查再写会插出两行，
	// 重试任务会对同一套房源同步两次（无害但浪费），
	// 而且 status 的更新会互相覆盖，看不出真实重试次数。
	ResourceID uint `json:"resourceId" gorm:"uniqueIndex;comment:房源ID"`

	// Action 同步动作，取值见 IndexAction*。
	//
	// 必须记下来：删除和更新是两个不同的 Zinc 调用，
	// 重试时拿不准该调哪个会把已删除的房源重新写回索引。
	Action string `json:"action" gorm:"size:16;comment:同步动作"`

	// Status 取值见 IndexSyncStatus*。
	Status string `json:"status" gorm:"size:16;index:idx_index_sync_retry,priority:1;comment:状态"`

	// AttemptCount 已尝试次数。用于退避和放弃判断。
	AttemptCount int `json:"attemptCount" gorm:"default:0;comment:已尝试次数"`
	// Generation changes whenever a newer sync request is queued. A worker
	// must not complete an older request over a newer pending change.
	Generation int64 `json:"generation" gorm:"not null;default:0;comment:同步请求版本"`
	// LastError 最后一次失败原因。排查时要看它——
	// 不存的话只知道"同步失败了"，不知道是 Zinc 挂了还是字段格式不对。
	LastError string `json:"lastError" gorm:"size:512;comment:最后错误"`

	LastAttemptAt *time.Time `json:"lastAttemptAt" gorm:"comment:最后尝试时间"`
	// NextAttemptAt 下次尝试时间，退避用。
	//
	// 有退避是因为失败原因通常是 Zinc 整体不可用。
	// 不退避的话任务每分钟对几百条记录各打一次失败请求，
	// 既拖慢任务又在 Zinc 恢复时给它一波尖峰。
	NextAttemptAt time.Time `json:"nextAttemptAt" gorm:"index:idx_index_sync_retry,priority:2;comment:下次尝试时间"`
}

func (ResourceIndexSync) TableName() string {
	return "resource_index_syncs"
}

// 同步动作。
const (
	// IndexActionUpsert 写入或更新索引。
	IndexActionUpsert = "upsert"
	// IndexActionDelete 从索引删除。
	IndexActionDelete = "delete"
)

// 同步状态。
const (
	// IndexSyncPending 待重试。
	IndexSyncPending = "pending"
	// IndexSyncSucceeded 重试成功。
	//
	// 成功后保留记录而不是删除：规格要求"最终必须能查询到索引同步状态"，
	// 删掉的话查不出"这套房源曾经同步失败过、后来补上了"。
	// 过期记录由清理任务按保留期删。
	IndexSyncSucceeded = "succeeded"
	// IndexSyncAbandoned 超过最大重试次数，放弃。
	//
	// 必须有这个状态：无限重试会让一条永远失败的记录
	//（比如房源数据本身有问题导致 Zinc 拒绝）每轮都占用任务配额，
	// 把后面正常的记录挤掉。放弃之后它仍然留在表里等人处理。
	IndexSyncAbandoned = "abandoned"
)
