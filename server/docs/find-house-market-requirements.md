# 找房集市本期需求详细规格

> 本文是本期需求的后端规格和验收基线。它整理原型中的页面、字段、操作和状态，并把业务规则转换成可落地的数据、接口和定时任务要求。前端视觉实现不在本文范围内，但前端必须以本文定义的权限、状态和错误码为准。
>
> 文档版本：v1.2
>
> 整理日期：2026-11-17（v1.2 修正房东账号落表：`wx_users` 而非 `sys_users`，详见 2.3；实施顺序第 3 步取消）
>
> **口径优先级**：本文与 `product-open-questions.md` 冲突时，以后者为准——那份文档跟着产品确认在更新。本文是全量规格（数据模型、接口草案、验收点），那份是最新口径和待确认项。

## 1. 需求来源和范围

需求来自以下两个页面：

- [找房集市平面原型总览](https://zhaofang-prototype.app.workbuddy.host/?sharecode=JMA2SP3SK3)
- [找房集市后台需求及规则](https://www.workbuddy.link/p/TAfKgoPBdShfYdInNVOGxJ?source=2)

原型包含 32 个页面状态（原型 SCREENS 数据实际条目数，分 9 个模块），后台规则页面包含 27 条规则，另有「其他规则」4 条（找房超市权限和邀约资格）。本期后端范围包括：

1. 经纪人找房、房源详情、我的房源、房源推广。
2. 普通房源、房东直租房源、房东授权房源。
3. 房东邀约、微信手机号授权、房东端房源管理。
4. 实名认证、公司和成员、会员和线下收款。
5. 找房超市权限、联系方式次数、虚拟号外呼。
6. 房源审核、过期下架、弹窗广告、数据中心。
7. 权限、审计、定时任务、搜索索引和数据迁移。

以下能力必须由后端强制执行：登录身份、角色权限、会员权益、额度扣减、房源可见性、联系方式脱敏、授权有效期、审核状态和虚拟号失效。

### 1.1 已确认口径（优先于本文其他章节）

以下是产品已明确确认的口径。本文其他章节与此冲突时，以本节为准。

| 项 | 确认口径 | 影响 |
| --- | --- | --- |
| 到期窗口 | 普通房源 **15 天**。原型标题的「7天自动下架」是残留文案 | 窗口值做成可配置参数，不写死常量 |
| 置顶与推广 | **是同一件事**，只有「是否推广」一个概念 | 只加 `is_promoted` + `promoted_at`，不要 `is_top`；额度统一走会员推广权益；ZincSearch 必须索引 `is_promoted` |
| 房东授权房源过期 | 审核通过上架后**不自动下架**，只有业主申请或后台手动下架。**不**按房东实名状态分档 | 过期任务按 `source_type` 跳过 `landlord_direct`；不需要为房东实名加独立到期时间 |
| 到期后重新上架 | **不需要**重新人工审核 | 直接回在架并重算 15 天窗口。仅限「原样重新上架」；改过内容是否重审见第 13 章 |
| 业主授权与登录 | 业主登录和经纪人登录是**同一个页面**，但账号落不同的表 | 不做两个登录入口；登录时两张表都查，按查到的那一边分流，角色不由用户在登录页选择。「共用一套登录」指共用登录页和微信授权流程，不是共用用户表。详见 2.3 |
| 房东账号落哪张表 | **`wx_users`**（普通用户表），不进 `sys_users` | `sys_users` 是系统用户表，里面的账号能登管理后台，房东不允许。两端物理隔开。详见 2.3 |
| 一账号一角色 | 一个手机号或一个 openid **只允许一个角色**，业主或经纪人，不能兼具 | 角色分两张表，唯一索引表达不了跨表约束，只能在建号代码里双向查（建房东查 `sys_users`，建经纪人查 `wx_users`）。`sys_users` 本期不加索引。详见 2.3 |
| 邀请场景的授权+登录 | 那套组合接口**仅用于邀请场景**，不是通用登录 | 通用登录页保留「手机号无账号就拒绝」的现有行为；授权场景走独立路径，可自动创建房东账号 |
| 虚拟号 | **暂无对接方**，先预留 | 定义 `VirtualCallProvider` 接口 + 空实现，表照建，挂功能开关默认关闭 |
| 同门牌重复房源 | 允许，**不做查重**。同一房东授权多个经纪人各自独立上架 | 不建小区+门牌唯一索引；查重由审核时人工判断（驳回原因含「重复房源」） |
| 邀约重复发起 | 未过期也可以重新发起 | 邀约不能按资源做唯一约束 |
| 会员到期 | 普通房源**立即下架** | MembershipExpiry 任务要联动下架在架房源，不只是改会员状态 |
| 会员功能上线 | 带开关上线且**默认关闭**，小程序「我的」里会员中心入口先不展示 | 功能开关要能控制前端入口可见性 |
| 房源亮点 | 录入页和编辑页**都去掉** | 不保留该字段的写入口 |
| 编辑是否触发重审 | **不触发**，保持现有代码行为 | 创建/编辑路径不碰 `approval_status`，只有后台 `SetApprovalStatus` 能改。R-06 里「敏感编辑生成 pending_review」本期不实现 |
| 房源「清除」 | **软删** | 复用 `gorm.DeletedAt`，后台仍可查；清除时同步从 ZincSearch 移除。审核历史、联系方式事件、承诺存证不跟删 |
| 门牌号可见性 | 扣次拿联系方式时**一起解锁** | 未扣次的经纪人，门牌号不得进入响应体（不靠前端隐藏）。24 小时内重复查看返回同样内容、不重复扣次 |
| 房东佣金展示 | 随房源审核通过即展示，**不单独确认** | 审核详情接口要把佣金和「是否有佣金」一并返回给运营；佣金快照仍按 R-13 保存历史版本 |
| 虚拟号实现 | **本期就把流程写完**，供应商定了直接填方法体 | 完整实现绑定/解绑/发 token/下架失效的调用链和数据落库，`VirtualCallProvider` 留空实现。挂功能开关，供应商到位前不对外开 |
| 已出租 24 小时下架 | 只作**义务条款**，不做系统强制 | 不实现检测和提醒，违规由运营手工处理 |
| 承诺存证版本号 | **不做** | 只存勾选记录和时间，不存文案版本号 |
| 出房有礼 | 后端**全部保留不动** | 不删表、不停自动审批任务、存量按原流程走完，详见 1.2 |
| 房东房源查看电话 | 所有经纪人**统一标准**，邀约人不豁免 | 一律扣次，只受 R-24 的 24 小时去重约束。现有 `Owner == userID` 豁免要按 `source_type` 限定为仅经纪人自录房源（找房超市场景），扣次逻辑不查邀约记录 |
| 待审核房源占配额 | **不预占**，按现有代码行为 | `ensurePublishQuota` 只在新建且要上架时校验（`service/house/resource.go:128`）。本文 04e 第 4 条和 3.4.1 的「提交审核时预占」不实现，`publish_quota_reserved` 字段不要加 |
| 下架释放配额 | **立即释放** | 配额只统计在架房源，与原型「已上架 7/80」一致 |
| 录房包 10 套 | **并发槽位** | 初级 20 + 录房包 10 = 同时在架 30 套；下架后槽位还回来。批次用 `allocated_amount` 记录，不用 `used_amount` |
| 消费顺序 | **会员额度优先**，用完再用独立包 | 不按 FEFO、不按独立包优先。3.4.1「批次消费顺序」一节按此改：先会员包，再独立包；同类型内部按最早到期优先 |
| 房东直租与经纪人额度 | 房东直租是房东自己发的，**不占用经纪人的任何额度** | 既不占推广位，也不占录入/上架配额。配额统计必须按 `source_type` 排除 `landlord_direct`，只统计 `agent` 来源 |
| 会员到期与推广房源 | 在推广的房源**跟着一起下架** | 会员到期任务一次做完：下架普通房源 + 释放推广位 + 同步索引，不保留推广状态等续费恢复 |
| 独立包有效期 | **支持自定义**：开始时间 + 开通天数 | 后台登记时填 `starts_at` 和 `duration_days`（可填任意天数，如 40/45/50），到期日 = 开始日期 + 开通天数。到期后剩余额度作废 |
| 独立包退款 | **禁止退款** | 已消费的独立包不提供退款和收款作废入口，避免算不清已用额度 |
| 账号处置分级 | 本期**不做**（协议文案保留），违规由运营手工处理 | 不做封禁状态、自动解封和申诉流程 |

### 1.2 出房有礼：后端全部保留不动

原型公告写了「关闭原「出房有礼」频道，未提交的可在公告发出后 3 天内联系客服申请」。**产品已确认：后端全部保留不动。**

涉及的现有代码（本期不改）：

- `server/model/house/reward_application.go`：`RewardApplication` 实体，含发布人确认状态和后台审核状态两套状态机。
- `server/service/house/reward.go`、`server/api/v1/resource/reward_api.go`、`server/api/v1/center/reward_api.go`。
- `server/task/reward_auto_approve.go`：自动审批定时任务，**继续运行**。

本期处理要求：

1. 悬赏相关的模型、服务、接口和定时任务全部保留，不删表、不删字段、不停任务。
2. 存量的待审核和待发放记录按原流程走完。
3. 数据中心的「申请出房有礼次数」统计保留。
4. 频道关闭是产品侧的前端下线动作，后端不配合做任何改造。
5. **本期改状态枚举时要注意一处交叉点**：`service/house/reward.go:87` 读 `resource.ApprovalStatus`，为空时回退到 `resource.Status`，作为 `RewardRecentContact.Status` 直接展示给前端。它只是展示字段、不参与流程判断，所以风险有限；但状态枚举收敛（见第 14 章第 1 步）如果改了取值字面量，这里展示出去的文案会跟着变，需要同步确认。

## 2. 角色、身份和权限

### 2.1 角色

| 角色 | 身份来源 | 主要能力 |
| --- | --- | --- |
| 经纪人 | sys_users，运营后台预先创建 | 找房、录入房源、刷新、推广、查看联系方式、发起邀约、加入公司 |
| 房东 | **wx_users**，业主授权时自动创建；不能登管理后台 | 确认房源、修改租金和图片、填写对外电话、实名、编辑或下架自己的房源 |
| 公司管理员 | 公司成员角色 | 审批加入申请、查看成员、直接添加经纪人 |
| 运营管理员 | 后台角色和 Casbin 权限 | 审核房源、处理邀约、管理实名、收款、公司、弹窗和统计 |

**经纪人和房东互斥**：一个手机号或一个 openid 只能是其中一个角色，不能兼具。约束细节和待定的冲突场景见 2.3。公司管理员和运营管理员是在经纪人角色之上叠加的后台权限，不受这条互斥约束限制。

### 2.2 权限计算

建议不要把所有业务权限都硬编码在 authority_id 中，而是将角色权限和业务权益分开：

~~~text
hasRole(user, role)                 后台/基础角色权限
hasRealName(user)                   是否实名
hasInviteQualification(user)       是否有邀约资格
hasFindHouseSupermarket(user)      是否有找房超市权限
hasMembershipEntitlement(user, x)  会员或独立套餐是否有权益
featureEnabled(feature)             全局功能开关
~~~

必须满足的前置条件：

- 未实名经纪人不能发布普通房源，不能发起房东邀约。
- 邀约资格单独开通；实名和会员不自动开通邀约资格。
- 找房超市权限只控制找房超市区块、备注和私有房东电话能力。
- 会员额度是消费权益，不等同于后台操作权限。
- 一个用户最多属于一家公司。

### 2.3 房东账号：落 wx_users，不进 sys_users

产品已确认（2026-11-17）：**业主/房东用 `wx_users` 表，不进 `sys_users`。**

两张表的性质不同，这是分表的理由：

| | `sys_users` | `wx_users` |
| --- | --- | --- |
| 定位 | 系统用户表 | 普通用户表 |
| 谁在里面 | 经纪人、运营 | 业主/房东 |
| 能否登录管理后台 | 能 | **不能** |
| 有 `authority_id` | 有 | 无 |

`sys_users` 的每一行天然是"系统用户"，能不能进管理后台只靠 `authority_id` 和 Casbin 规则挡着。房东放进去的话，配错一个角色就是提权——而这个风险用"根本不在那张表里"就能消除。`wx_users` 没有 `authority_id` 也没有密码字段，天然进不了后台。

现有代码情况（已查证）：

- 经纪人微信登录走 `system.SysUser`（`api/v1/system/wx_user_loggin.go:216` 的 `findUser` 返回 `*system.SysUser`）。
- `wx_users` 是**空的新表**（产品已确认），只在 `initialize/gorm.go` 的 `AutoMigrate` 里注册，没有任何读写代码。房东功能从零开始用它，不存在历史数据包袱。
- `humans` 表是业主**资料/实名**表（`name`、`id_type`、`id_number`、`attachments` 证件照），不是登录表。R-16 实名认证可以用它，但和登录无关。
- `service/human/human.go` 153 行里 63 行是注释，唯一存活的 `GetUserPage` 零调用方。这个包要重写，不是复用。

落地要求：

1. `wx_users` 现有字段只有 `mobile`、`openid`、`nickname`、`headimgurl`、`sex`，房东功能需要补的字段（授权手机号、对外电话密文、实名状态、虚拟号绑定引用等）放独立的房东档案表，按 `wx_user_id` 关联，不要堆在 `wx_users` 上。
2. `wx_users` 的 `mobile` 和 `openid` 要加唯一索引。表是空的，不需要排重和并账。
3. 房东端的所有接口都不挂在后台路由组上，和经纪人端物理隔开。

#### 三条硬约束（产品已确认）

**约束一：业主登录和经纪人登录是同一个页面。**

不做两个登录入口。同一个登录页，微信手机号授权成功后按账号已有的角色决定进哪一端：经纪人进找房首页，房东进「我的房源」。角色不是用户在登录页上选的，是账号本身带的。

**约束二：一个手机号（或一个微信 openid）只允许有一个角色，业主或经纪人，不能兼具两个身份。**

角色分两张表之后，这条**只能在代码里保障，唯一索引表达不了**——`wx_users` 的唯一索引只管房东之间不重复，拦不住"这个手机号已经是经纪人了"。跨表约束没有数据库机制可用。

落地要求：

1. **建号时做跨表检查**，这是唯一的保障点：
   - 业主授权自动创建房东前，先查 `sys_users.phone`，已存在就拒绝（`ROLE_CONFLICT_AGENT_EXISTS`）。
   - 运营后台添加经纪人前，先查 `wx_users.mobile`，已存在就拒绝。
   - openid 同理，两个方向都查。
2. `wx_users.mobile` 和 `openid` 加唯一索引，保证房东之间不重复。表是空的，直接建。
3. 房东角色不需要 `authority_id`——在 `wx_users` 里就等于是房东，表本身表达了角色。
4. 经纪人侧的 `sys_users` **本期不加唯一索引**（产品已确认：目前能用就行）。代价要知道：`FindUserByMobile` 和 `FindUserByOpenid`（`service/system/sys_user.go:44`、`:52`）都用 `First()`，如果存量里有同手机号的多个经纪人账号，登录会返回不确定的那一条，并且 `wx_user_loggin.go:238` 会把 openid 写到这条记录上。这是现存风险，不是本期引入的，留作已知问题。

**约束三：经纪人邀请业主那套授权+登录流程，只用于邀请场景。**

业主授权页里那个「授权 + 登录」的组合接口是邀请场景专用的，不是通用登录入口。两者的区别：

| | 通用登录页 | 业主授权页（邀请场景） |
| --- | --- | --- |
| 入口 | 小程序登录 | 微信分享卡片 |
| 已有账号 | 必须已存在 | 不要求，可自动创建 |
| 额外校验 | 无 | 分享 token 的有效期和状态 |
| 登录后去向 | 按角色分流 | 回到该套房源的授权页 |

所以 `findUser`（`api/v1/system/wx_user_loggin.go:222`）在手机号查不到账号时返回「该手机号没有账号，请核对」这个行为**是对的，通用登录页要保留**。需要新增的是授权场景的独立路径：校验 token → 手机号授权 → 先查 `sys_users` 确认该手机号不是经纪人 → 在 `wx_users` 建房东记录 → 绑定到该套房源。

两点注意：

- 这条路径**不碰 `sys_users`**，也不走 `findUser`。通用登录的分支一行都不要改。
- 房东登录签发的 token 不能带后台权限。`utils.GetUserID(c)` 现在取的是 `sys_users.id`，房东侧需要独立的身份载荷，不能和经纪人的 user_id 混在同一个字段里——两张表的自增 ID 会撞。

#### 两个冲突场景的处理（已确认）

**经纪人自己的手机号被邀请成业主**：拒绝授权。

- 授权接口校验到手机号已是经纪人账号时返回 `ROLE_CONFLICT_AGENT_EXISTS`，前端提示「该手机号已是经纪人账号，无法作为业主授权」。
- 邀约置为**失败**状态，与「过期」分开。数据中心统计「邀约已过期」时不能把失败的算进去（影响 R-25 的统计口径）。
- 经纪人要挂自己的房子，走普通房源录入，不走邀约。
- 反向同理：运营后台添加经纪人时，先查 `wx_users.mobile`，已是房东账号也要拒绝。

**openid 换绑手机号**：不允许静默覆盖。

- 手机号已绑定其他 openid 时拒绝登录，返回 `OPENID_CONFLICT`，并记录日志（原 openid、新 openid、手机号、时间）。
- 换绑走运营后台人工操作，要有操作人和审计记录。
- **这要改现有行为**：`api/v1/system/wx_user_loggin.go:239` 现在会把找到的账号的 openid 直接改成当前登录的 openid。改之前要确认一件事——如果线上有用户换了微信号重新登录的正常情况，改成拒绝后这些人会登不进去，需要运营侧先有换绑入口兜住。
- 账号本身没有 openid（空值）时首次绑定仍然允许，这是正常绑定流程，不算冲突。

#### 其他落地要求

1. 房东在 `wx_users`，经纪人在 `sys_users`，分表即分角色，不需要在房东侧做角色字段。
2. 房东特有字段（授权手机号、对外电话密文、实名状态、虚拟号绑定引用）放在独立的房东档案表，按 `wx_user_id` 关联，不要堆在 `wx_users` 上——那张表保持"微信身份"的最小集合。
3. `wx_users` 不是死代码，是房东功能的落地表。要清理的是 `service/human/human.go`（153 行里 63 行是注释，唯一存活的 `GetUserPage` 零调用方）和 `model/human/request/` 下那两个无人引用的结构体，这些要重写而不是复用。
4. 房源表的 `landlord_user_id` 指向 `wx_users.id`，不是 `sys_users.id`。`model/house/resource.go` 的字段注释要同步改掉，`resource_ownership.go` 里 `BelongsToLandlord` 的语义也要相应说明——它比较的是房东侧的 ID，和 `Owner`（经纪人，`sys_users.id`）来自不同的表，两者数值可能相同但含义无关。

## 3. 原型逐屏说明

以下页面编号沿用原型编号。页面文案不是接口合同，字段、状态和动作才是后端合同。

### 3.1 找房和房源详情

#### 01 找房首页

展示入口：

- 我的房源列表。
- 地图找房。
- 房东直租房源。
- 录入房源。
- 邀约房东。

后端要求：

- 邀约房东入口根据 hasInviteQualification 返回。
- 房东直租入口根据全局开关和用户直租查看权益返回。
- 首页弹窗在页面打开时调用弹窗投放接口。

#### 01b 找房首页升级弹窗

弹窗由后台配置，字段：

- title：标题。
- content_lines：多行文本。
- images：图片列表。
- enabled：是否开启。
- audience：经纪人端、房东端或全部。
- max_show_count：每个用户最多展示次数，0 表示每次打开都展示。
- version：配置版本。

用户点击关闭或“我知道了”后，本次打开不重复展示。投放需要按“用户 + 弹窗版本 + 打开会话”幂等。

#### 02 地图找房

筛选：

- 位置、小区或区域。
- 户型。
- 价格。
- 房源来源。

地图和列表返回：

- 小区聚合数量。
- 推广房源数量。
- 房东直租数量。
- 房源卡片的户型、租金、返佣、亮点标签。
- 推广房源排序和“急租”标识。

后端要求：

- 地图聚合和列表使用同一套来源、状态和权限过滤条件。
- 普通用户不能通过伪造参数看到无权限的团队房源或找房超市内容。
- 已下架、未审核、未授权房源不得进入地图索引和聚合。
- 推广房源优先排序；同小区多套推广房源按 last_refresh_at 降序。

#### 03 房源详情·普通经纪人房源

展示：

- 房源图片。
- 小区 + 户型标题。
- 房源地址行。
- 月租金和返佣。
- 房源标签和风险提示。
- 投诉入口。
- 查看经纪人电话，普通经纪人房源不限次数。

不展示：

- 列表和详情中的更新时间。
- 标题中的具体门牌号。

#### 03c 房源详情·房东直租

展示：

- 房东直租标签和说明。
- 不展示具体门牌号。
- 月租金，不展示返佣。
- 查看房东电话和剩余次数。
- 房东联系电话必须通过虚拟号外呼。

查看号码前后：

- 查看前校验用户、房源状态、直租次数和 24 小时去重记录。
- 首次查看扣 1 次，生成联系方式事件。
- 24 小时内重复查看不扣次，返回同一授权结果。
- 房源下架后旧号码不可继续使用。

#### 03d 房源详情·已获取电话

按钮变为“拨打脱敏号码”。后端返回：

- 脱敏展示号码。
- call_token 或虚拟号绑定标识。
- 绑定失效时间。
- 当前房源是否仍可拨打。

不能把房东真实号码直接返回给前端长期保存。

#### 03e 房源详情·找房超市

仅 hasFindHouseSupermarket 的经纪人返回：

- 找房超市备注：所有有权限的经纪人可见。
- 房东电话：仅录入人本人可见。
- 一键拨打：使用虚拟号。

无权限用户应收到统一的“无该区块”响应，不要返回空字段中的真实电话。

#### 07 房东直租房源频道

只展示房东本人发布的房源：

- 房东直租标签。
- 房东直租说明。
- 租金和房源标签。
- 查看房东电话按钮。
- 剩余直租次数；不限次时返回 unlimited。

列表不展示更新时间，点击查看电话走统一的 24 小时去重和虚拟号流程。

### 3.2 我的房源和推广

#### 04 我的房源·全部

返回顶部配额：

- published_used / published_total。
- promoted_used / promoted_total。
- 即将下架数量。

筛选：

- 全部、在租、即将下架、已下架。
- 区域。
- 户型。
- 推广中。

每张卡片支持：

- 编辑。
- 刷新并续 15 天。
- 下架。
- 推广或取消推广。
- 已下架后重新上架或清除。

#### 04b 即将下架

只返回剩余 3 天及以内的普通房源。接口应提供：

- expires_at。
- remaining_seconds 或 remaining_days。
- 刷新后的新到期时间。

#### 04c 已下架

下架房源：

- 不对经纪人公开。
- 不进入地图和搜索。
- 不占用推广位。
- 可重新上架。
- 可清除，但清除应走可审计的软删除或受控删除。

#### 04d 推广中

只返回当前推广房源。推广变更必须在事务中完成，防止并发请求突破推广数量上限。


#### 04e 录入和推广的配额约束

录入和推广是两套独立的并发配额，不能共用一个数字，也不能只依赖前端按钮禁用：

| 配额 | 含义 | 典型来源 | 占用时机 | 释放时机 |
| --- | --- | --- | --- | --- |
| 录入/上架配额 | 用户同时维护的在架房源数量 | 初级 20 套、高级 80 套 | 新建房源且要上架时校验并占用，**不预占** | 驳回、删除、下架或房源失效后立即释放 |
| 推广位配额 | 用户同时处于推广中的房源数量 | 初级 2 套、高级 8 套 | 推广操作成功时占用 | 取消推广、房源下架、删除、会员权益失效时释放 |

录入房源的约束：

1. 必须登录；经纪人必须实名；功能开关必须开启。
2. 必须有可用录入/上架配额。注册会员没有录入额度时，接口返回 PUBLISH_QUOTA_INSUFFICIENT。
3. 普通经纪人只能录入普通房源，不能通过请求参数创建房东直租来源。
4. **不预占配额**，按现有代码行为：只在新建房源且状态为待出租时校验一次（`service/house/resource.go:128` 的 `ensurePublishQuota`）。已知副作用：用户可以一次提交多套待审房源，全部通过后在架数会超出会员上限。产品已确认接受这个口径，如果以后要堵，再加提交时预占。
5. 编辑已有房源不重复占用配额；保存失败不能消耗配额。
6. 审核驳回、主动删除、下架和系统过期都释放配额；是否允许下架后保留配额需按最终产品规则确认，原型的“已上架 7/80”表示下架后不再计入。
7. 重新上架必须再次检查并占用配额；没有配额时只能保留已下架状态。
8. 批量上传逐条执行配额检查，不能因为 Excel 中有多条记录而绕过额度。
9. 会员到期后，普通房源按本期确认规则下架并释放配额；房东授权房源不受 15 天规则影响，但会员是否影响其展示需单独确认。

推广房源的约束：

1. 必须是当前用户有权限管理的、审核通过且已上架的普通房源；待审核、已下架、已删除房源不能推广。
2. 必须有可用推广位。注册会员推广额度为 0；初级、高级的推广位以套餐配置为准。
3. 同一房源重复推广是幂等成功，不能重复扣位；取消推广后才可释放并复用推广位。
4. 推广位按用户维度统计，不按小区统计；同一用户不能让同一房源占用多个推广位。
5. 推广状态只表示当前占位，不是永久购买记录；应另写权益流水记录来源和释放原因。
6. 房源下架、删除、审核驳回、会员权益失效时自动取消推广并释放位。
7. 推广房源展示在地图和列表前部，并带“急租”标签；推广状态变化必须同步 ZincSearch。
8. 推广额度不足时不能自动挤掉其他房源；如需替换，必须使用“取消旧房源 + 推广新房源”的同一事务接口。
9. **房东直租房源不占用经纪人的任何额度**（已确认）。房东直租是房东自己发的，和经纪人无关：既不占推广位，也不占录入/上架配额。因此只有 `source_type=agent` 的房源能推广，配额统计也必须按 `source_type` 排除 `landlord_direct`。

配额接口至少返回：

- 录入/上架总额度、已占用额度、剩余额度（不返回预占额度，本期不做预占）。
- 推广总额度、已占用推广位、剩余推广位。
- 即将因会员到期失效的额度。
- 当前房源是否已占用录入配额和推广位。


#### 05 录入房源

必填或可选字段：

| 字段 | 必填 | 规则 |
| --- | --- | --- |
| 房屋类型 | 是 | 后端校验合法枚举 |
| 小区 | 是 | 必须存在于小区字典 |
| 门牌号 | 是 | 允许中文和特殊符号 |
| 户型 | 是 | 后端校验合法枚举 |
| 租金 | 是 | 大于 0，单位元/月 |
| 返佣 | 否 | 大于等于 0，单位元/年 |
| 图片 | 否 | 真实房源图片 |
| 房源亮点 | 以产品最终规则为准 | 可为空 |
| 真实性承诺 | 是 | 保存存证 |

经纪人录入不能选择“房东房源”类型；房东房源只能由房东直租或授权流程产生。

#### 05d 录入房源·找房超市权限

仅有找房超市权限时增加：

- market_remark：展示给有权限经纪人。
- landlord_private_phone：仅录入人本人可见。

两项字段必须与公共房源响应分开返回，并保存录入人 ID。

#### 06 编辑房源

可编辑：小区、门牌号、区域、户型、出租方式、租金、返佣、亮点和图片。编辑保存：

- 更新 last_edit_at 和 last_refresh_at 的业务时间规则。
- 普通房源重新计算 15 天到期时间。
- 已审核房源如果修改了影响真实性的字段，应重新进入审核，具体字段由产品确认。
- 房东授权房源修改后仍保留授权关系和房东来源。

### 3.3 邀约房东

#### 08 邀约业主发布

页面顶部显示当前经纪人：

- 姓名。
- 所属公司。
- 实名状态。

表单字段：

- 小区。
- 门牌号。
- 户型。
- 月租金。
- 0～9 张房源照片。
- 真房源承诺复选框。

系统生成不可编辑的邀约留言，必须保存留言快照。提交条件：

- 已实名。
- 有邀约资格。
- 功能开关已开启。
- 会员或邀约权益满足要求。
- 真房源承诺已勾选。
- 房源字段校验通过。

提交只创建邀约，不创建可公开上架的房源，或创建为 pending_owner_auth 的私有草稿。

#### 08b 分享给业主弹层

分享卡片包含：

- 经纪人姓名。
- 小区、门牌、户型、月租金。
- 房东授权页地址和一次性或可撤销 token。

分享记录必须绑定邀约 ID。业主授权前：

- 不上架。
- 对全部经纪人不可见。
- 不允许查看或拨打联系方式。

#### 09 邀请记录

每套邀约显示：

- 房源摘要。
- 当前状态：待授权、已上架、已过期、已下架。
- 被查看次数。
- 被联系次数。

只返回聚合数量，不返回查看人的姓名、手机号或微信号。

### 3.4 实名认证、公司和会员

#### 10a 实名认证·未实名

输入真实姓名和 18 位身份证号。后端：

- 校验身份证格式和校验位。
- 校验失败不调用第三方。
- 第三方核验失败不能变成已实名。
- 不保存身份证号原文。

#### 10b 实名认证·已实名

返回实名档案：

- 姓名。
- 脱敏证件号。
- 核验方式。
- 核验时间。

档案不可由用户编辑。

#### 11 公司与成员

公司管理员可：

- 查看当前成员。
- 审批加入申请。
- 拒绝申请。
- 直接添加经纪人。

一个用户只能同时属于一家公司的约束必须由数据库唯一索引和事务同时保证。

#### 12 申请加入公司

用户填写公司名称或选择公司，提交后状态为待审核。管理员通过后成为普通成员；拒绝后可以再次申请。

#### 13 会员中心

返回：

- 当前等级。
- 开始和到期时间。
- 直租剩余次数。
- 可录入房源剩余量。
- 推广剩余量。
- 套餐权益对比。
- 独立购买包。

原型示例套餐：

| 套餐 | 周期 | 直租次数 | 录入额度 | 推广额度 |
| --- | --- | ---: | ---: | ---: |
| 注册会员 | 永久 | 不可用 | 不可用 | 不可用 |
| 初级会员 | 30 天 | 10 | 20 | 2 |
| 高级会员 | 30 天 | 25 | 80 | 8 |

这些数量和价格必须是后台配置。录房包和直租包为独立权益包，只能由满足购买条件的会员购买。


### 3.4.1 权益包定义和消费规则

权益包不是一个简单的用户字段，而是“商品配置 + 用户已购买实例 + 可消费额度 + 消费流水”四层数据。

#### 权益包类型

| 类型 | 示例 | 是否有期限 | 消费方式 | 是否影响会员等级 |
| --- | --- | --- | --- | --- |
| 会员包 | 初级会员、高级会员 | 有，示例 30 天 | 同时提供多个权益 | 是 |
| 录房包 | 录入房源 10 套 | 以产品配置为准 | 增加录入/上架配额 | 否 |
| 直租查看包 | 查看房东直租 5 次 | 以产品配置为准 | 每次成功查看扣 1 次，24 小时重复不扣 | 否 |
| 邀约资格 | 平台审核开通 | 通常按权限有效期 | 发起邀约时校验，不按次数扣减 | 否 |
| 功能开关 | 直租、推广、邀约开关 | 配置有效期可选 | 入口和服务层统一校验 | 否 |

原型中的示例配置：

| 商品编码 | 名称 | 周期 | 直租次数 | 录入/上架额度 | 推广位 | 参考价格 |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| free | 注册会员 | 永久 | 不可用 | 不可用 | 不可用 | 0 |
| basic | 初级会员 | 30 天 | 10 次 | 20 套 | 2 套 | 19.8 |
| premium | 高级会员 | 30 天 | 25 次 | 80 套 | 8 套 | 59.8 |
| publish_pack_10 | 录房包 | 配置 | 0 | 10 套 | 0 | 10 |
| landlord_contact_5 | 直租查看包 | 配置 | 5 次 | 0 | 0 | 10 |

价格、周期和额度只能作为后台初始配置，不能写死在 API 或前端。后台修改套餐只影响新购买实例，历史实例必须保留购买时的额度快照。

#### 权益包发放

后台登记线下收款时提交：

- 用户 ID。
- 商品编码。
- 收款金额和收款日期。
- 生效时间和周期。
- 幂等键。
- 操作人和备注。
- 可选凭证地址。

服务端在一个事务中完成：

1. 校验商品存在、已启用、用户满足购买条件。
2. 创建 offline_payment。
3. 创建 user_membership 或 user_entitlement。
4. 按商品快照发放 publish、promotion、landlord_contact 等额度。
5. 写 entitlement_grant 流水。
6. 更新用户当前权益汇总。
7. 提交后刷新缓存并记录操作审计。

重复幂等键必须返回原发放结果，不能重复增加额度。

#### 权益消费优先级

按「会员额度优先、用完再用独立包」消费（产品已确认，详见「批次消费顺序」），并在每次消费流水中记录来源：

- 录入/上架配额：先消费即将到期的额度；该额度以并发占用方式记录 used 和 reserved。
- 推广位：只占用当前有效套餐或权益包的推广额度，不按房源永久扣除。
- 直租查看次数：首次查看扣 1 次；24 小时内同一经纪人查看同一房源使用原事件，不重复扣次。
- 录房包：新建并上架房源时占用 1 个槽位（不预占）；驳回、下架、删除时立即释放。
- 邀约资格：只做资格校验，不从直租次数或录房额度中扣减。

每次消费必须写：

~~~text
membership_usage_logs
  user_id
  entitlement_type
  source_entitlement_id
  change_amount
  balance_after
  related_resource_id
  idempotency_key
  operator_id
  created_at
~~~



#### 多个录房包和直租查看包的叠加方案

采用“权益批次”模型。每次购买一个录房包或直租查看包都生成一个独立批次，不覆盖用户已有权益。

每个批次保存：

| 字段 | 说明 |
| --- | --- |
| entitlement_lot_id | 权益批次 ID |
| user_id | 用户 ID |
| entitlement_type | publish_slot 或 landlord_contact |
| source_product_id | 来源商品 |
| source_payment_id | 来源收款 |
| total_amount | 本批次总额度 |
| used_amount | 已永久消费额度，直租查看使用 |
| reserved_amount | 已预占但尚未最终确认的额度。**本期不使用**（产品确认不做预占），建表时保留字段备用 |
| allocated_amount | 已分配给当前房源的额度，录房位使用 |
| starts_at | 生效时间 |
| expires_at | 到期时间 |
| status | active、expired、cancelled、refunding |
| priority | 消费优先级 |
| expire_action | 到期动作：off_shelf、release_promotion、disable_consume |
| snapshot_json | 购买时的商品快照 |

#### 录房包叠加

推荐把“录房包 10 套”定义为 10 个并发录入/上架槽位，而不是永久新增 10 条历史记录：

- 会员初级 20 套 + 录房包 10 套 + 录房包 10 套 = 同时最多 40 套。
- 新建并上架房源时，从一个批次中占用 1 个槽位并记为 allocated（不预占、不走 reserved 中间态）。会员包槽位优先，用尽后才用独立录房包。
- 审核驳回、房源删除、房源下架或系统过期时，释放对应批次的 allocated。
- 编辑已有房源不再次占槽位。
- 重新上架重新分配槽位；没有可用槽位时拒绝。
- 每个房源保存自己的 slot allocation，记录实际由哪个批次提供额度。
- 一个房源只能有一个有效录房额度分配，避免同一房源重复占用。

如果产品确认“录房包 10 套”是一次性允许新增 10 套、下架后不返还，则只需要把批次策略改为永久消费：创建成功后 used_amount 增加，释放时不回退。批次模型和接口不需要改变。

#### 直租查看包叠加

直租查看包是可消耗次数：

- 初级会员 10 次 + 直租查看包 5 次 + 直租查看包 5 次 = 共 20 次。
- 首次查看房东直租房源消耗 1 次。
- 24 小时内同一经纪人查看同一房源命中原联系方式事件，不消耗次数。
- 每次真实扣减只从一个批次扣 1 次，写入 source_entitlement_lot_id。
- 余额不足时不能跨批次产生负数，也不能先返回号码再补扣。
- 房源下架不返还已经使用的查看次数；重复查看不产生新的扣减流水。

#### 批次消费顺序

**产品已确认：会员额度优先，用完再用独立包。** 顺序如下：

1. 先消费会员包自带额度。
2. 会员额度用尽后再消费独立购买包（录房包、直租查看包）。
3. 同一类型内部有多个批次时，按最早到期优先（FEFO）。
4. 到期时间相同时，按 created_at 较早、id 较小。

注意这与「独立包优先、避免用户付费包闲置」的思路相反，是产品明确选择的口径。副作用是用户买的独立包可能在会员额度没用完时闲置到过期，前端应当把「会员额度剩余」和「独立包剩余」分开展示，让用户自己判断什么时候买包。

录房槽位和直租次数都必须在事务中锁定候选批次。不要先汇总所有批次再在事务外扣减，否则并发请求会出现超卖。

#### 批次分配和消费表

录房槽位使用分配表：

~~~text
entitlement_allocations
  id
  entitlement_lot_id
  user_id
  entitlement_type
  resource_id
  amount
  allocation_status       reserved/allocated/released
  reserved_at
  allocated_at
  released_at
  release_reason
  idempotency_key
~~~

直租查看使用流水：

~~~text
entitlement_usage_logs
  id
  entitlement_lot_id
  user_id
  entitlement_type
  amount
  resource_id
  dedupe_key
  idempotency_key
  balance_after
  created_at
~~~

汇总余额可以放在 user_entitlement_snapshots 中用于快速展示，但只能作为缓存或读模型，最终以批次和流水重算。

#### 权益批次到期与关联房源下架

权益批次必须配置到期动作，不同权益不能使用同一种处理：

| entitlement_type | 到期动作 | 是否关联房源 |
| --- | --- | --- |
| publish_slot | 关联房源同步下架，原因 entitlement_expired | 是，通过 entitlement_allocations 关联 |
| promotion_slot | 取消推广、释放推广位；房源是否下架由产品配置决定 | 是，可通过推广分配记录关联 |
| landlord_contact | 禁止新的联系方式查看；已经授权的联系方式按授权有效期处理 | 否 |
| invite_qualification | 禁止新建邀约；历史邀约按自身 expires_at 处理 | 否 |

录房包或会员包提供的 publish_slot 到期时，执行以下流程：

1. 定时任务扫描 expires_at 小于当前时间且状态为 active 的权益批次。
2. 将批次加行锁，更新为 expired，避免多个实例重复处理。
3. 查询该批次 allocation_status=allocated 的房源。
4. 对每个房源加锁，确认仍是公开状态且当前分配确实来自该批次。
5. 调用统一的房源下架服务，写 off_shelf_reason=entitlement_expired、operator_source=system。
6. 同时取消该房源的推广状态，释放推广位，解绑虚拟号。
7. 将 allocation 更新为 released，记录 release_reason=entitlement_expired。
8. 写权益过期事件和房源下架审计记录。
9. 事务提交后同步 ZincSearch；索引失败写入可靠重试任务。

这个任务不能只执行一条批量 SQL，因为每套房源都需要产生下架记录、推广释放、虚拟号解绑和审计事件。建议采用批量领取、逐批次事务处理：

- 每次领取固定数量的过期批次。
- 一批一个事务，设置最大处理数量和超时。
- 失败事务回滚，下一轮重试。
- 已处理的批次通过状态条件保证幂等。

待审核房源本期不占用权益批次（不预占），所以批次到期时不需要处理待审核房源。但审核通过要上架那一刻必须重新校验配额：

- 如果此时已无可用槽位（批次到期或额度被其他房源占满），审核通过不能直接上架。
- 这种情况返回明确错误码，房源留在待审核或驳回状态，由运营告知经纪人。
- 不产生公开房源下架事件，因为它本来没有公开。

如果一个房源允许由多个有效权益批次共同覆盖，过期时先重新计算有效覆盖额度；只有没有其他有效分配时才下架。当前推荐一个房源只绑定一个 publish_slot 批次，减少迁移和并发复杂度。

直租查看包到期不下架房源，因为它不拥有房源槽位；它只影响后续查看电话的额度。已经成功授权的联系方式是否在查看包到期后继续有效，按 call_token 的独立有效期判断。

#### 批次到期、续费和作废

- 某个批次到期后不再参与新消费，其他未到期批次继续可用。
- 一个会员到期不应删除用户的独立录房包或直租查看包；每个批次按自己的 expires_at 判断。
- 录房批次到期时，如果仍有房源占用其槽位：先尝试迁移到该用户其他有效批次（按会员额度优先的顺序找），迁移不成功的房源跟着下架并释放推广位。口径与「会员到期普通房源立即下架」一致。
- 直租查看批次到期后，只影响剩余次数，不影响已经产生的联系方式授权在其有效期内使用。
- **独立包已消费后禁止退款**（已确认）：后台不提供独立包的退款和收款作废入口，`used_amount > 0` 的批次不可作废。
- 完全未消费的独立包批次如需作废，生成反向批次/反向流水，不能直接把 used_amount 改成负数。
- 会员包的作废和退款仍按 R-19 的收款作废状态处理，与独立包规则分开。

#### 叠加示例

| 用户状态 | 录入/上架总量 | 直租查看总量 | 推广位 |
| --- | ---: | ---: | ---: |
| 初级会员 | 20 | 10 | 2 |
| 初级会员 + 1 个录房包 | 30 | 10 | 2 |
| 初级会员 + 2 个录房包 | 40 | 10 | 2 |
| 初级会员 + 2 个直租查看包 | 20 | 20 | 2 |
| 高级会员 + 1 个录房包 + 1 个直租查看包 | 90 | 30 | 8 |

接口返回时既返回聚合结果，也可以在后台返回批次明细：

- 聚合：total、used、reserved、remaining。
- 批次：商品名称、来源收款、到期时间、总量、已用、可用。
- 消费记录：关联房源、扣减批次、扣减时间和幂等键。

#### 会员续费、到期和退款

- 续费是否顺延原到期日必须由后台配置；默认顺延，避免用户购买后损失剩余时间。
- 会员到期后不能继续产生新的录入、推广和直租查看消费。
- 已经占用的录入配额和推广位如何处理必须有明确策略；建议先冻结新增操作，再由到期任务取消推广并按产品规则处理房源。
- 收款作废或退款时不能删除流水，应生成反向权益流水。
- 反向流水不得让已使用额度变成负数；如额度已消费，后台应进入人工处理状态。
- 套餐配置变更不追溯修改历史购买实例。

#### 权益接口返回

会员中心和我的房源接口需要同时返回：

- 当前会员实例及到期时间。
- 每个权益的总量、已使用、剩余。
- 每个权益的来源商品和到期时间。
- 即将到期提醒。
- 当前房源占用的录入配额来源。
- 当前房源占用的推广位来源。


#### 14 我的·已实名 / 14b 我的·未实名

个人中心返回：

- 用户姓名和区域。
- 实名状态。
- 会员等级、到期日和剩余权益。
- 公司和成员角色。
- 邀约资格状态。

未实名用户显示注册会员，不能发布或邀约；邀约资格单独显示已开通或未开通。

### 3.5 房东端

#### 16 / 16b / 16c 业主授权页

授权页回显经纪人填写的房源信息，房东可以：

- 修改月租金。
- 更换图片。
- 选择是否给经纪人佣金。
- 自定义佣金金额。
- 手机号微信一键授权。
- 授权后填写对外联系电话。
- 可选实名。
- 勾选权利人和房源真实性承诺。

授权前只显示待验证，授权后显示授权时间和脱敏手机号。授权后为房源分配虚拟号，真实手机号不对外展示。

#### 17 房东·我的房源

房东看到自己名下房源及状态：

- 待授权。
- 已过期。
- 待审核。
- 已上架。
- 已下架。

房东可以编辑自己的租金、图片和佣金，也可以下架。下架必须选择签约周期，保存操作来源为业主自助或客服代办。

#### 17b 实名认证弹层

未实名房东进入房源管理时可以看到实名弹层。实名不是授权发布的必填条件，但提交后仍按统一实名规则处理。

#### 17c 编辑房源弹层

可编辑租金、佣金和最多 6 张图片。保存后对经纪人看到的房源信息立即更新；如果修改字段影响审核结论，后台应重新审核。

#### 17d 下架房源弹层

签约周期必须选择：不租了、1～11 个月、1 年、1 年以上。确认下架后：

- 房源立即从直租池移除。
- 虚拟号立即失效。
- 联系方式不再可用。
- 下架记录保存 3 年。

## 4. 27 条业务规则

每条规则都需要有对应的服务层校验、数据字段和验收用例。

| 编号 | 规则 | 后端实现要求 |
| --- | --- | --- |
| R-01 | 普通房源 15 天未更新自动下架 | 取上架、编辑、刷新三者最新时间；定时任务下架并记录 expired |
| R-02 | 平台推广展示长租和短租价格 | 使用长租/短租独立价格和返佣字段；空短租不返回 |
| R-03 | 房东授权房源审核后上架且不自动下架 | 来源为授权房源时跳过 15 天过期任务 |
| R-04 | 推广房源在小区内排前 | 查询排序先 is_promoted，再按刷新时间和 ID。原规则文案里的「置顶」与「推广」是同一件事，统一按推广实现 |
| R-05 | 房源支持多图 | 附件保存顺序、数量和删除操作可审计 |
| R-06 | 所有上架需要人工审核 | 所有进入公开状态的动作经过审核服务，不能直接改状态 |
| R-07 | 审核详情一次看全 | 审核详情接口一次返回图片、价格、授权、承诺和提交人快照 |
| R-08 | 驳回必须选择原因 | 固定原因码 + 可选说明，驳回请求缺原因直接拒绝 |
| R-09 | 已出租下架必须选出租周期 | 下架事务中强制写入 rental_period |
| R-10 | 授权由房东端完成 | 经纪人只能创建邀约，不能替房东写授权结果 |
| R-11 | 房东可填写对外联系电话并虚拟号外拨 | 真实号码只在授权域内保存，外部只能拿到呼叫 token。外拨单向：经纪人经虚拟号呼房东，房东侧看到经纪人真实号码，来电显示「找房集市」。本期无供应商，先做接口抽象和空实现 |
| R-12 | 邀约 48 小时未授权自动过期 | 以 expires_at 判断，定时任务补偿，过期后不可授权 |
| R-13 | 房东可填写佣金，归最终成交经纪人 | 保存佣金快照和邀约经纪人，不由平台自动结算 |
| R-14 | 同一门牌允许重复房源 | 不在小区、门牌、户型上建立业务唯一索引 |
| R-15 | 房东直租频道只展示房东本人发布 | 使用 source_type=landlord_direct 或对应房东来源过滤 |
| R-16 | 加房东微信只做线下记录 | 保存操作人、时间和房源，不模拟线上成交 |
| R-17 | 实名只核验一致性 | 保存核验结果和脱敏信息，不保存身份证原文 |
| R-18 | 后台可删除实名记录 | 软删除实名记录并将用户状态回退为未实名 |
| R-19 | 收款为微信线下收款 | 后台登记金额、套餐、时长、日期和操作人，不接线上支付 |
| R-20 | 到期日自动计算 | 按生效日和套餐周期计算，统一使用服务端时区 |
| R-21 | 收款后线上开通权限 | 收款和权益授予必须在一个事务中完成，支持幂等 |
| R-22 | 功能需要开关控制 | 全局开关关闭时拒绝新操作，历史记录保留 |
| R-23 | 首页弹窗后台配置 | 版本化配置、受众和每人展示次数，展示记录幂等 |
| R-24 | 24 小时内重复查看不扣次数 | 联系事件事务内检查有效窗口，重复请求返回原授权 |
| R-25 | 48 小时未授权计为过期 | 数据中心按邀约 expires_at 和最终状态统计 |
| R-26 | 收款统计只统计后台登记金额 | 数据中心只汇总 offline_payments 的有效记录 |
| R-27 | 公司停用后不能选择但不影响成员 | 新加入和选择接口过滤停用公司，成员既有权限不自动删除 |

## 5. 每条需求的后端实现梳理

下面按规则编号说明具体实现。开发任务可以直接按 R-01 至 R-27 拆分；API 层只负责参数和权限入口，状态变更统一放在 service 层，定时任务只调用 service 层，不直接改表。

| 编号 | 入口/触发 | 数据和服务实现 | 事务、任务和一致性 | 验收点 |
| --- | --- | --- | --- | --- |
| R-01 | 创建、编辑、刷新、重新上架、后台定时任务 | 在 house_resources 增加 published_at、last_refresh_at、expires_at、off_shelf_reason；新增 ResourceExpiryService | 创建和上架时计算 expires_at；每分钟条件更新 expires_at 已到期且 status=待出租的普通房源；下架后释放推广位并同步索引 | 15 天从最新上架/编辑/刷新时间起算；重复任务无副作用；房东授权房源跳过 |
| R-02 | 录入、编辑、房源详情、地图和后台列表 | 增加 long_price、long_commission、short_price、short_commission；统一 PriceDisplayService | 写入时校验长租必填、短租字段成组；迁移旧 price 和 commission_price；ZincSearch 同步四个字段 | 无短租不返回短租；直租不显示经纪人返佣；所有列表价格一致 |
| R-03 | 房东授权、后台审核、房源公开查询 | 增加 source_type、landlord_user_id（不加 publisher_user_id，owner 已是该含义）；新增 LandlordResourceService | 授权只进入 pending_review；审核通过才设置公开状态；过期任务过滤 landlord_direct | 授权后经纪人不可见；审核通过后可见；15 天任务不下架 |
| R-04 | 推广、取消推广、地图列表 | 增加 promotion_quota_total、promotion_quota_used 或独立推广权益流水；新增 PromotionService | 事务锁用户权益行，校验房源已审核上架且推广位有余量；重复推广幂等；取消、下架、删除、到期释放；查询排序 is_promoted、last_refresh_at、id | 同小区推广房源排前；并发不能超额；下架立即释放；额度不足返回明确错误码 |
| R-05 | 普通录入、邀约图片、房东编辑 | 使用现有 attachments，增加图片顺序和审核快照；新增 AttachmentService | 按场景限制数量：普通配置上限、邀约 9 张、房东编辑 6 张；删除图片不删除历史快照 | 图片顺序稳定；审核详情一次返回；无权限不能改私有图片 |
| R-06 | 所有上架和重新上架动作 | 新增 ResourceReviewService，禁止 API 直接写公开状态 | 创建、重新上架、房东授权和敏感编辑都生成 pending_review；审核通过写 review record 和索引任务 | 绕过审核的状态修改无效；批量审核逐条返回结果 |
| R-07 | 后台审核详情 | 新增 ReviewDetailService，一次批量查询房源、图片、邀约、授权、房东、经纪人、公司和承诺快照 | 使用预加载/批量查询避免 N+1；审核详情查看写审计但不计公开浏览 | 一次接口包含全部审核材料和提交快照；手机号和证件脱敏 |
| R-08 | 后台驳回 | 固定 reason_code 字典和 reason_text；新增 RejectResource 方法 | 校验待审核状态、原因码和 other 的说明；写审核历史后更新状态；历史保存文本快照 | 缺原因或非法原因拒绝；经纪人可看到驳回原因 |
| R-09 | 经纪人、房东、后台下架 | 增加 rental_period、off_shelf_reason；统一 OffShelfResourceService | rented 原因必须带签约周期；写操作人、来源、时间和手机号快照；保留 3 年 | 缺周期不能下架；周期不对外返回；后台可统计 |
| R-10 | 经纪人创建邀约、房东授权页 | 增加 invite token hash、授权人和授权快照；新增 InviteAuthorizationService | 经纪人只建邀约和私有草稿；授权接口校验 token、状态、有效期和微信手机号；客服代办单独记录来源 | 经纪人不能替授权；旧 token 不能复用；授权前不可见 |
| R-11 | 授权完成、点击拨打、房源下架 | 增加 public_phone 密文、virtual_number_bindings、call_records；抽象 VirtualCallProvider | 授权后分配虚拟号；发放短期 call_token；下架/到期解绑；保存供应商请求号和重试 | 不返回真实号码；下架后 token 失效；呼叫失败可查 |
| R-12 | 邀约创建、授权、每分钟过期任务 | 增加 expires_at 和 invite status；新增 InviteExpiryTask | 创建时加 48 小时；授权前条件判断；任务只更新 pending_owner_auth 且过期记录；关闭分享 token | 边界时间正确；任务幂等；重新发起产生新邀约 |
| R-13 | 房东授权和房东编辑 | 增加 commission_enabled、commission_amount、commission_snapshot | 金额校验非负；授权时保存经纪人和佣金快照；修改生成新版本；平台不自动结算 | 无佣金不展示金额；佣金归邀约经纪人；历史快照不被覆盖 |
| R-14 | 邀约、录入、导入和查询 | 不建立小区+门牌唯一索引；所有关系使用资源 ID | 重复门牌只提示不阻断；额度、联系方式和上下架均按资源 ID；后台支持重复门牌查询 | 同门牌多条房源可并存；一条下架不影响其他条 |
| R-15 | 房东直租频道、详情和搜索 | 按 source_type 和审核状态过滤；隐藏门牌、经纪人内部字段 | 公开条件统一检查 status、approval_status 和 deleted_at；房东管理按 landlord_user_id | 普通经纪人房源不进入直租频道；待审不展示 |
| R-16 | 点击加微信或后台登记 | 新增 landlord_contact_actions 或业务事件 | 以用户+房源+动作幂等；只写记录和统计，不改成交、会员和支付 | 重复点击不重复计数；不保存房东真实微信号 |
| R-17 | 经纪人或房东提交实名 | 新增 IdentityVerificationService 和 identity_verifications | 本地身份证校验通过后才调用供应商；只存脱敏号、结果、供应商请求号和时间；成功写实名事件 | 校验位错误不调用；核验失败不实名；日志无原文 |
| R-18 | 后台删除实名 | 新增软删除、删除原因和管理员审计 | 事务内软删实名记录、回退用户实名状态、撤销依赖权限；历史房源快照保留脱敏数据 | 删除后未实名；旧记录不参与权限；可重新认证 |
| R-19 | 后台线下收款登记 | 新增 offline_payments；金额用 decimal 或分 | 不接线上支付回调；作废采用状态和原因；统计只读有效记录 | 金额精度正确；作废不计入；重复登记有幂等键 |
| R-20 | 收款开通和续费 | 套餐保存 duration_days；会员保存 starts_at、expires_at | 统一 Asia/Shanghai；明确顺延或从当天生效；判断 now >= expires_at | 跨月跨年正确；任务和接口到期判断一致 |
| R-21 | 收款完成后开通权益 | 新增 MembershipService 和 membership_usage_logs | 一个事务写收款、会员、权益和授予流水；幂等键防重复；失败全部回滚 | 收款成功立即可用；重复不重复加额度；失败无半开通 |
| R-21A | 后台登记会员包或独立权益包 | 新增商品配置、user_memberships、user_entitlements、entitlement_grant_logs；按购买时保存商品快照 | 收款、发放、流水和汇总在一个事务；幂等键防重复；配置修改不影响历史实例 | 初级/高级会员、录房包、直租查看包额度分别准确到账；重复登记不重复发放 |
| R-21B | 多个权益包叠加和消费 | 增加 entitlement_lots、entitlement_allocations、entitlement_usage_logs；按批次选择可用额度 | 会员包额度优先，用尽后再用独立包；同类型内部按最早到期优先；录房槽位占用/释放（不预占）；直租查看单次扣 1；事务锁批次行，防止超卖 | 会员包和多个独立包聚合正确；消费来源可追溯；到期、退款和释放不影响其他批次 |
| R-21C | 权益批次到期联动房源 | 增加 expire_action 和 EntitlementResourceExpiryTask；通过 entitlement_allocations 找关联房源 | 批次过期加锁后逐房源调用统一下架服务，释放推广位、解绑虚拟号、写审计，提交后同步索引 | 录房权益到期关联房源同步下架；直租查看包只禁用新消费；任务可重试且不重复下架 |

| R-22 | 邀约、直租、推广、授权等功能入口 | 新增 feature_switches 和 FeatureSwitchService | 所有写入口统一检查；关闭只拒绝新动作，不删历史；缓存带失效机制 | 伪造前端请求仍被拒绝；后台修改有审计 |
| R-23 | 小程序打开首页、后台发布弹窗 | 新增 popup_ads、popup_ad_deliveries | 发布生成版本；按用户端和时间筛选；展示次数按用户+版本+会话幂等；0 表示每次会话 | 受众隔离；关闭不重复；新版本立即生效 |
| R-24 | 查看房东联系方式 | 新增 house_contact_events；改造 ContactQuotaService | 事务锁用户额度；先查 24 小时有效事件；命中直接返回；未命中扣次并写 dedupe_until_at | 双击、重试、并发只扣一次；额度不足无事件 |
| R-25 | 数据中心邀约统计、过期任务 | 使用邀约状态事件和 expires_at；新增统计聚合服务 | 先过期再统计；授权/驳回/取消/角色冲突失败都不计过期；日期按半开区间 | 每条邀约只计一个最终状态；跨日统计正确；failed 不混入 expired |
| R-26 | 数据中心收款统计 | 查询 offline_payments 有效状态；新增 PaymentStatisticsService | 按收款日期汇总；作废/冲正排除；金额使用整数分或 decimal | 只统计后台登记；重复请求不重复累计 |
| R-27 | 公司搜索、申请、审批和停用 | 新增 companies、company_members、company_join_requests | 选择和申请只查 active；有效成员唯一索引；停用不删成员；加入用事务锁 | 停用公司不可选择；已有成员不受影响；用户不能加入两家公司 |

### 5.1 各需求对应代码落点

| 需求组 | 建议新增/修改位置 |
| --- | --- |
| R-01、R-02、R-03、R-04、R-05、R-06、R-07、R-08、R-09、R-14、R-15 | server/model/house、server/service/house、server/api/v1/center、server/api/v1/resource |
| R-10、R-11、R-12、R-13 | 新增 server/model/landlord、server/service/landlord、center 和后台 landlord 路由 |
| R-17、R-18 | 新增 server/model/identity、server/service/identity、system 和 center 路由 |
| R-19、R-20、R-21 | 新增 server/model/membership、server/service/membership、后台 membership 路由 |
| R-22、R-23 | server/model/system 或新增 config service、后台配置路由、center 弹窗接口 |
| R-24、R-25、R-26 | server/model/house、server/model/search、server/service/statistics、server/task |
| R-27 | 新增 server/model/company、server/service/company、center 和后台 company 路由 |
| 所有新表 | server/initialize/gorm.go 的 RegisterTables |
| 所有状态和操作 | server/model/common、操作记录中间件、统一错误码和 Swagger |

### 5.2 统一写服务模板

每个写服务建议按以下顺序实现：

1. 解析当前登录用户和业务角色。
2. 校验功能开关、实名、会员和资源归属。
3. 查询当前状态，验证允许的状态迁移。
4. 开启数据库事务并锁定需要竞争的用户权益或资源行。
5. 写主表、流水表、审计表和状态事件。
6. 提交事务后同步搜索索引或投递可靠重试任务。
7. 返回资源最新状态、可用权益和下一步操作。

不要在 controller 中直接调用 GORM 更新状态，也不要用前端传入的 status、approval_status 或权限字段覆盖服务端计算结果。

## 6. 状态机

### 6.1 房源状态

~~~text
draft
  -> pending_review      提交上架
  -> rejected            审核驳回
  -> on_shelf            审核通过
  -> off_shelf           经纪人/房东/后台下架
  -> expired             普通房源15天到期
  -> deleted             已下架后受控清除
~~~

约束：

- pending_review、rejected、off_shelf、expired 不可被公开搜索。
- on_shelf 才能进入地图和房源列表。
- 房东授权房源的 source_type 决定它跳过自动过期任务。
- deleted 必须保留审计记录，不能物理删除联系方式和审核历史。

### 6.2 邀约状态

~~~text
pending_owner_auth -> authorized -> pending_review -> approved
         |                             |
         |-> expired                    -> rejected
         |-> failed
~~~

- `expired`：expires_at 到期，旧 token 不能再授权。
- `failed`：授权被拒绝，目前唯一来源是角色冲突（手机号已是经纪人账号，`ROLE_CONFLICT_AGENT_EXISTS`）。

`expired` 和 `failed` 必须分开，不能合并成一个状态——数据中心统计「邀约已过期」只算 `expired`，`failed` 不计入（见 10.2 和 R-25）。重新发起创建新邀约，不复用旧记录。

### 6.3 会员状态

~~~text
pending_payment -> active -> expired
                         -> disabled
~~~

独立权益包也应有独立流水和剩余数量，不要直接覆盖会员总额度。

### 6.4 公司成员状态

~~~text
not_joined -> pending -> member
                    \-> rejected
member -> admin
member/admin -> left
~~~

## 7. 数据模型建议

### 7.1 扩展 house_resources

建议字段：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| source_type | varchar | agent、landlord_direct（邀约授权房源也用这个值） |
| landlord_user_id | bigint | 房东用户。只有房东来源才有值，经纪人普通房源为 0 |
| long_price | int | 长租价格 |
| long_commission | int | 长租返佣 |
| short_price | int | 短租价格，可空 |
| short_commission | int | 短租返佣，可空 |
| last_refresh_at | datetime | 最近刷新时间 |
| published_at | datetime | 最近一次上架时间 |
| is_promoted | bool | 是否占用推广位 |
| promoted_at | datetime | 推广开始时间 |
| off_shelf_reason | varchar | 下架原因 |
| rental_period | varchar | 签约周期 |
| virtual_number_id | bigint | 虚拟号绑定（指向 virtual_number_bindings） |

注意 `is_promoted` 就是「置顶」，两者是同一个概念，不要再加 `is_top` 字段。

**`public_phone` 不放在房源表上。** 一个房东可能有多套房源，号码存成每套一份会出现同一房东不同房源号码不一致；而房东在「我的房源」里改对外电话时，预期是全部房源一起生效。正确做法是放在房东档案表上按 `user_id` 挂一份（密文），房源表只通过 `virtual_number_id` 引用绑定关系。

现有 price、commission_price 不应立即删除，可先兼容旧数据并通过迁移填充新字段。

**不要加 `publisher_user_id`。** 原方案想用它表示「录入或邀约的经纪人」，但这个字段把两件不相干的事混在了一起：

- 「录入人」对经纪人普通房源而言就是现有的 `owner`，两者完全重复。全仓库有 45 处 `owner` 查询按「经纪人」语义在用，包括录入额度统计（`CountOnShelfByUser`）、我的房源列表、团队房源标记、批量导入查重，`owner` 的含义必须保持不变。
- 「邀约人」属于邀约关系，不属于房源归属，记在 `house_landlord_invites.inviter_user_id` 上。把它写进房源表会让人误以为那个经纪人对房源有归属权。

`source_type` 只有两个取值，两种来源下字段取值如下：

| source_type | owner | landlord_user_id |
| --- | --- | --- |
| agent | 经纪人 | 0 |
| landlord_direct | 0 | 房东 |

**经纪人邀约、房东授权产生的房源也用 `landlord_direct`，不单独设 `landlord_invited`。** 经纪人只是发起了邀约，房东提交的房源跟这个经纪人**没有归属关系**：不占他的录入额度、不进他的「我的房源」、他也不能编辑这套房源。所以它在房源表上和房东自己发布的房源没有任何区别——字段取值一样、行为一样，分成两个值没有任何判断会用到，只会让人误写成 `== landlord_direct` 而漏掉邀约来的那一半。

要查某套房源是不是邀约来的，查 `house_landlord_invites` 的 `resource_id`。那张表才是「谁邀约的」的唯一来源，有邀约人、佣金快照和授权时间，用于邀请记录页的聚合统计（被查看 / 被联系次数）和佣金归属（R-13）。房源表上不保留经纪人字段。

判断「是否房东房源」一律用 `house.IsLandlordSource()` 或 `ScopeLandlordResources`，不要直接比较单个取值。

额度统计必须**同时按 `source_type` 过滤**，不能只靠 `owner = 0` 兜底——漏了过滤条件时 `owner = 0` 不会报错，只会静默算错。

### 7.2 house_landlord_invites

~~~text
id
invite_no
resource_id
inviter_user_id
landlord_user_id
status
expires_at
authorized_at
authorized_phone_ciphertext
public_phone_ciphertext
commission_enabled
commission_amount
promise_snapshot
share_token_hash
created_at
updated_at
~~~

索引：invite_no、resource_id、inviter_user_id、status、expires_at。不对门牌号建立唯一约束。

### 7.3 house_review_records

~~~text
id
resource_id
invite_id
action                  submit/approve/reject/off_shelf/relist
result                  pending/approved/rejected
reason_code
reason_text
rental_period
operator_id
operator_source         agent/landlord/admin/system
snapshot_json
created_at
~~~

审核记录保存提交时的房源信息快照，避免后续编辑覆盖审核证据。

### 7.4 联系方式和呼叫

house_contact_events：

~~~text
id
resource_id
viewer_user_id
publisher_user_id
landlord_user_id
event_type              reveal/call
quota_cost
dedupe_until_at
virtual_number_id
created_at
~~~

建议使用“房源 + 查看用户 + 事件类型 + 有效窗口”的业务幂等策略，并在事务中锁定用户额度。不能只用前端按钮防重复。

virtual_number_bindings：保存房源、真实号码密文、虚拟号码、供应商、有效期和失效时间。

call_records：保存呼叫 token、发起人、房源、供应商请求号、状态、开始和结束时间。

### 7.5 实名认证

~~~text
identity_verifications
  id, user_id, identity_type
  real_name_ciphertext, masked_id_number
  result, provider, provider_request_id
  verified_at, deleted_at, created_at
~~~

身份证原文只在调用第三方时短暂存在于内存或受控密钥服务中，不写日志、不写普通数据库字段、不返回前端。

### 7.6 会员、权益包和收款

建议拆成商品配置、用户购买实例和消费流水三层：

~~~text
membership_plans
  code, name, plan_type, duration_days
  rent_contact_quota, publish_quota, promotion_quota
  price, enabled, purchase_condition

entitlement_packages
  code, name, package_type, quantity
  duration_days, price, enabled, purchase_condition
  expire_action

user_memberships
  user_id, plan_id, starts_at, expires_at, status
  plan_snapshot_json, payment_id

user_entitlements
  user_id, package_id, entitlement_type
  total_amount, used_amount, reserved_amount
  starts_at, expires_at, status, package_snapshot_json
  payment_id

entitlement_allocations
  entitlement_lot_id, user_id, entitlement_type
  resource_id, amount, allocation_status
  reserved_at, allocated_at, released_at, release_reason
  idempotency_key

entitlement_usage_logs
  entitlement_lot_id, user_id, entitlement_type
  amount, resource_id, dedupe_key, idempotency_key
  balance_after, created_at

entitlement_grant_logs
  user_id, entitlement_type, source_type
  source_id, change_amount, balance_after
  operator_id, idempotency_key, created_at

membership_usage_logs
  user_id, entitlement_type, source_entitlement_id
  change_amount, balance_after, related_resource_id
  operator_id, idempotency_key, created_at

offline_payments
  user_id, product_type, product_id, amount
  payment_date, starts_at, duration_days
  status, operator_id, idempotency_key, remark
~~~


  code, name, duration_days, rent_contact_quota
  publish_quota, promotion_quota, enabled

user_memberships
  user_id, plan_id, starts_at, expires_at, status

user_quota_snapshots
  user_id, publish_total, publish_used, publish_reserved
  promotion_total, promotion_used, expires_at

membership_entitlements
  user_id, entitlement_type, total_amount
  used_amount, remaining_amount, source_id, expires_at

membership_usage_logs
  user_id, entitlement_type, change_amount
  related_resource_id, operator_id, idempotency_key

offline_payments
  user_id, plan_id, package_type, amount
  payment_date, duration_days, operator_id, remark
~~~

### 7.7 公司和弹窗

~~~text
companies
  name, status, owner_user_id, created_at

company_members
  company_id, user_id, role, status, joined_at

company_join_requests
  company_id, user_id, status, reviewer_id, reviewed_at

popup_ads
  title, content_json, audience, enabled
  max_show_count, version, starts_at, ends_at

popup_ad_deliveries
  popup_id, user_id, version, session_id, shown_at, closed_at
~~~

新表需要加入 server/initialize/gorm.go 的 RegisterTables()，同时准备已有数据的迁移脚本和回滚说明。

## 8. 接口草案

以下是建议的领域接口，不要求一次性全部实现，但接口语义应保持稳定。

### 8.1 小程序和房东端

| 方法 | 路径示例 | 说明 |
| --- | --- | --- |
| GET | /center/house/view | 房源详情，按用户权限脱敏 |
| GET | /center/house/contact | 获取联系方式，执行 24 小时幂等扣次 |
| POST | /center/house/call/token | 创建虚拟号呼叫 token |
| POST | /center/house/refresh | 刷新普通房源，续 15 天 |
| POST | /center/house/promote | 开通、取消或替换推广 |
| POST | /center/invite/create | 创建房东邀约 |
| GET | /center/invite/list | 经纪人邀请记录和聚合统计 |
| GET | /center/invite/public | 根据分享 token 获取授权页数据 |
| POST | /center/invite/authorize | 房东授权、佣金和对外电话 |
| GET | /center/landlord/houses | 房东自己的房源 |
| POST | /center/landlord/house/edit | 房东编辑租金、图片、佣金 |
| POST | /center/landlord/house/off-shelf | 房东下架并提交签约周期 |
| POST | /center/identity/verify | 实名核验 |
| GET | /center/identity/profile | 实名档案，返回脱敏数据 |
| POST | /center/company/apply | 申请加入公司 |
| POST | /center/membership/usage | 返回会员权益和剩余量 |
| GET | /center/popup/active | 获取当前用户可展示弹窗 |
| POST | /center/popup/close | 记录用户关闭弹窗 |

### 8.2 后台运营端

| 方法 | 路径示例 | 说明 |
| --- | --- | --- |
| POST | /house/admin/list | 房源筛选和分页 |
| POST | /house/admin/review | 通过或驳回房源 |
| POST | /house/admin/off-shelf | 后台下架，必须记录原因 |
| POST | /house/admin/batch-review | 批量通过或驳回，逐条记录结果 |
| POST | /invite/admin/list | 邀约查询和状态统计 |
| POST | /identity/admin/list | 实名记录查询 |
| POST | /identity/admin/delete | 删除实名记录并回退状态 |
| POST | /company/admin/list | 公司和成员管理 |
| POST | /membership/admin/payment | 登记线下收款并开通权益 |
| POST | /membership/admin/disable | 停用会员或权益 |
| POST | /popup/admin/save | 保存弹窗版本 |
| POST | /statistics/dashboard | 日期范围统计 |
| GET | /feature-switches | 查询功能开关 |

所有写接口需要：

- 登录身份和 Casbin 权限校验。
- 业务幂等键，尤其是授权、收款、扣次、会员开通和推广切换。
- 操作记录，包括操作者、来源、目标 ID、前后状态和请求号。
- 统一错误码，前端不能依赖中文错误文本判断状态。

建议错误码：

~~~text
REAL_NAME_REQUIRED
INVITE_PERMISSION_REQUIRED
MEMBERSHIP_ENTITLEMENT_INSUFFICIENT
CONTACT_QUOTA_INSUFFICIENT
CONTACT_DEDUPE_HIT
INVITE_EXPIRED
RESOURCE_NOT_VISIBLE
RESOURCE_REVIEW_REQUIRED
RESOURCE_ALREADY_OFF_SHELF
COMPANY_ALREADY_JOINED
COMPANY_DISABLED
IDEMPOTENCY_REPLAY
ROLE_CONFLICT_AGENT_EXISTS
ROLE_CONFLICT_LANDLORD_EXISTS
OPENID_CONFLICT
PUBLISH_QUOTA_INSUFFICIENT
PROMOTION_QUOTA_INSUFFICIENT
~~~

`ROLE_CONFLICT_AGENT_EXISTS` 用于业主授权时手机号已是经纪人，`ROLE_CONFLICT_LANDLORD_EXISTS` 用于后台添加经纪人时手机号已是房东。

## 9. 定时任务和一致性

在 server/initialize/timer.go 增加以下任务：

| 任务 | 频率 | 处理 |
| --- | --- | --- |
| ResourceExpiry | 每分钟或每 5 分钟 | 普通房源到期下架，释放推广位 |
| InviteExpiry | 每分钟 | 48 小时未授权邀约置为过期 |
| MembershipExpiry | 每分钟或每小时 | 会员和独立权益到期；一次做完：下架该用户普通房源 + 释放推广位 + 同步索引 |
| EntitlementResourceExpiry | 每分钟 | 扫描过期权益批次，关联房源同步下架/释放推广位 |
| VirtualNumberExpiry | 每分钟 | 下架房源虚拟号解绑 |
| StatisticsAggregate | 每日 | 生成数据中心日汇总 |
| PopupCleanup | 每日 | 清理超出保留期的投放记录 |

任务必须可重复执行，使用条件更新和状态条件避免重复操作。例如邀约过期只能更新 status=pending_owner_auth 且 expires_at < now() 的记录。

关键事务：

1. 查看直租电话：锁用户额度 → 检查 24 小时事件 → 扣减额度 → 写事件 → 返回呼叫 token。
2. 会员收款：写收款 → 写会员实例 → 写权益授予流水 → 更新用户汇总，全部成功后提交。
3. 房东授权：校验 token → 写授权快照 → 创建或更新房源草稿 → 进入待审核，不能直接上架。
4. 审核通过：写审核记录 → 更新房源公开状态 → 同步搜索索引 → 更新统计事件。
5. 推广切换：锁定用户权益 → 释放旧房源或占用新房源 → 写使用流水 → 同步索引。

## 10. 搜索、统计和隐私

### 10.1 ZincSearch

房源新增、编辑、审核、上下架、推广和来源变化后同步以下字段：

~~~text
source_type
house_type
rent_type
long_price
short_price
long_commission
short_commission
is_team_house
is_promoted
status
approval_status
last_refresh_at
xiaoqu_id
~~~

索引失败不能让接口返回成功。可以先提交数据库事务，再通过可靠重试队列补偿，但最终必须能查询到索引同步状态。

### 10.2 数据中心

统计口径：

- 新增经纪人：sys_users.created_at 在日期区间内。
- 活跃经纪人：有有效业务事件的去重用户数。
- 新增房源：房源创建事件数或去重房源数，口径必须固定。
- 浏览次数：按访问事件统计。
- 联系方式点击：按联系方式事件统计，重复 24 小时事件不重复计数。
- 邀约发出、授权和过期：按邀约事件和最终状态统计。「邀约已过期」只算 `expired`，角色冲突导致的 `failed` 不计入（见 6.2）。
- 有效会员：统计时刻处于 active 的会员。
- 收款：只汇总有效的后台线下收款记录。

### 10.3 隐私和日志

- 身份证号、授权手机号、房东对外电话和真实号码加密或脱敏保存。
- 日志不得打印身份证原文、完整手机号或虚拟号供应商密钥。
- 普通房源响应不能包含私有房东电话。
- 房东真实号码只用于虚拟号绑定，不返回给经纪人。
- 联系方式授权和房源下架必须有审计记录。

## 11. 现有代码对照

当前可复用：

- server/model/house/resource.go：已有房源、图片、备注、审核、状态、访问量字段。
- server/model/system/sys_user.go：已有找房超市标识、上架额度、直租联系方式额度。
- server/service/house/contact_quota.go：已有联系方式额度扣减基础。
- server/model/house/landlord_contact_view.go：已有房东联系方式查看记录基础。
- server/model/search/visit_daily.go：已有访问汇总基础，但不能单独承担幂等和审计。
- server/router/center/center.go：已有小程序房源边界。
- server/router/house_resource/enter.go：已有后台房源边界。
- server/initialize/gorm.go：已有自动迁移入口。

当前差距：

- 房源只有单一价格和返佣，缺少长租/短租结构。
- 现有录入配额只通过 CountOnShelfByUser 查询，缺少并发锁（产品已确认不做提交时预占，但并发锁仍需补，否则同时提交多套会同时通过校验）。
- SysUser 没有独立的推广位配额字段和推广权益流水。
- 现有房源模型没有 is_promoted、推广开始时间和推广释放原因。
- 现有定时任务没有按权益批次关联房源并同步下架的处理链路。
- ~~owner 无法同时表达经纪人和房东~~ —— 这条判断是错的，已纠正：`owner` 不需要同时表达两者。它保持「经纪人」语义不变，房东另用 `landlord_user_id` 表达。详见 7.1。
- `findUser`（`api/v1/system/wx_user_loggin.go:222`）在手机号无账号时直接报错，房东首次从分享卡片进入会被拦住，需要新增自动创建路径。详见 2.3。
- `human.WxUser` / `wx_users` 是死代码（创建路径已注释、服务方法无人调用），房东不需要它，但清理属于独立重构。
- 现有悬赏流程（`RewardApplication`、`reward.go`、`reward_auto_approve.go`）需要按 1.2 的要求软下线，本期改状态机时会碰到。
- 上下架接口缺少审核原因、签约周期和状态历史。
- 联系方式扣次没有 24 小时幂等。
- 没有完整的邀约、授权、会员、收款、公司、实名、弹窗和虚拟号模型。
- server/initialize/timer.go 没有房源、邀约和会员过期任务。
- server/initialize/router_biz.go 仍是占位文件，新业务需在实际路由入口注册。

## 12. 验收标准

### 12.1 房源和搜索

- 普通房源按最新上架、编辑、刷新时间计算 15 天到期。
- 已下架或待审核房源不能通过地图、列表、分享或详情接口泄露。
- 在架数量不能超过可用配额；驳回/下架立即释放、重新上架重新占用。并发提交不能同时通过校验。
- 推广数量不能超过推广位权益，重复推广请求不会重复扣额度。
- 录入和推广两种配额互不混用，会员到期和房源下架的释放规则可追溯。
- 房东授权房源不被普通房源过期任务下架。
- 长租、短租、返佣字段在详情、列表和索引中口径一致。

### 12.2 邀约和房东

- 无实名、无邀约资格或功能关闭时不能创建邀约。
- 邀约未授权前不能被搜索、查看或联系。
- 48 小时后旧 token 不能授权，重新发起必须产生新邀约。
- 房东授权后只能进入待审核，不能绕过后台审核直接上架。
- 房东修改和下架都能追溯到房东账号、时间和操作来源。

### 12.3 联系方式和隐私

- 同一经纪人 24 小时内重复查看同一房源只扣 1 次。
- 并发请求不能造成重复扣减或负数额度。
- 房东电话只有录入人自己可见；其他用户只能得到脱敏或虚拟号能力。
- 下架后旧呼叫 token 和虚拟号立即失效。

### 12.4 会员、实名和公司

- 收款登记成功后权益一次性生效，重复提交不会重复开通。
- 会员包、录房包、直租查看包分别发放和消费，权益来源、到期时间和余额可追溯。
- 录入、推广、直租查看分别使用对应权益，不能用一种额度抵扣另一种额度。
- 多个录房包和直租查看包可以叠加，聚合余额正确，不能覆盖旧批次。
- 同一权益批次并发消费不能超卖；到期、退款和释放只影响对应批次。
- 录房/会员权益批次到期后，关联房源同步下架、释放推广位并写系统审计；直租查看包到期不下架房源。
- 到期后会员和独立权益不能继续消费。
- 实名核验失败、身份证校验位错误不会开通实名。
- 删除实名记录后用户回到未实名状态。
- 一个用户不能同时加入两家公司，公司停用不影响已有成员。

### 12.5 运营和审计

- 审核驳回没有原因时接口拒绝。
- 已出租下架没有签约周期时接口拒绝。
- 所有状态变化都有操作人、来源、时间和前后状态。
- 数据中心收款只统计后台登记记录。
- 定时任务重复执行不会重复下架、扣款、过期或写重复流水。

## 13. 待产品确认项

完整清单和建议口径见 `product-open-questions.md`，本节只保留与本文实现直接相关的条目，编号与那份文档对齐。

### 13.1 仍需确认

| 本文编号 | 待确认项 | 本文暂按 |
| --- | --- | --- |
| Q1 | 后台 27 条规则是否为最新版（请产品导出规则清单） | 按原型内置默认规则 |
| Q2 | 实名认证供应商、费用、保留期限、删除权限 | 待产品提供 |

### 13.2 权益包相关口径（已全部确认）

本节原有 7 条待确认项现已全部有答案，口径见 1.1：

- 配额不预占，按现有代码行为。
- 房源下架后配额立即释放。
- 录房包「10 套」是并发槽位，下架后还回来。
- 会员额度优先消费，用尽后再用独立包。
- 房东直租不占用经纪人的任何额度（推广位和录入配额都不占）。
- 会员到期时在推广的房源跟着一起下架、释放推广位。
- 独立包有效期支持自定义（开始时间 + 开通天数），到期后剩余额度作废。
- 独立包已消费后禁止退款，不提供收款作废入口。

### 13.3 已确认、不再是待确认项

以下原列在本章，现已有明确答案，口径见 1.1：到期窗口 15 天、到期重新上架不需审核、置顶即推广、房东授权房源不自动下架、未过期可重复发起邀约、会员到期立即下架、会员价格和额度、邀约资格开通方式、同一房东授权多个经纪人各自独立上架、房源亮点两端去掉、虚拟号暂无供应商先预留。

## 14. 建议实施顺序

1. 定稿来源、状态、审核原因、下架原因和签约周期枚举，并把现有中文状态字面量收敛成常量（`service/house/` 和 `api/v1/` 下 23 处房源状态硬编码；悬赏和房东联系方式查看的状态已是常量，不在此列）。
2. 扩展房源模型，补齐长短租、推广（`is_promoted` + `promoted_at`）、房东/经纪人关系和索引字段；15 天窗口值做成可配置参数。
3. ~~查存量重复的 `phone` 和 `openid`，给两个字段补唯一索引。~~ **已取消**（2026-11-17 产品确认）：房东改落 `wx_users` 后，房东建号不再碰 `sys_users`，原来「必须排在房东自动创建之前」的理由消失；`sys_users` 本期维持现状不加索引。替代方案见 2.3 约束二——跨表约束改由建号代码双向检查保障。这一步不再阻塞第 6 步。
4. 实现状态变更服务、审核历史和过期任务（按 `source_type` 跳过房东授权房源）。
5. 实现联系方式事件和 24 小时幂等；虚拟号把完整流程写完（两张表 + 绑定/解绑/发 token/下架失效的调用链），`VirtualCallProvider` 留空实现待供应商到位后填，挂功能开关默认关闭。
6. 实现邀约、房东授权、佣金快照和房东端房源管理。房东账号落 `wx_users`（见 2.3）：建 `wx_users` 的唯一索引和房东档案表、房东侧独立的身份载荷和路由组（不挂后台路由）、建号时双向跨表检查拦截角色冲突。不再被第 3 步阻塞。
7. 实现实名、公司、会员、线下收款和权益批次流水。
8. 实现弹窗、数据中心、审计、补偿任务和后台查询。
9. 更新 Swagger、迁移脚本、ZincSearch 同步（含 `is_promoted`）和后端测试。
10. 独立重构（排在最后、不与业务改动混在一起）：清理 `service/human/human.go` 的注释代码和 `model/human/request/` 下无人引用的结构体。**注意：`wx_users` 表和 `human.WxUser` 模型不在清理范围内**——它们是第 6 步房东账号的落地表（见 2.3）。

出房有礼不在实施顺序里——后端全部保留不动，本期不做任何改造（见 1.2）。
