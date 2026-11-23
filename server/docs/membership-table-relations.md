# 会员和权益表关系

本文说明会员套餐、独立权益包、用户会员、用户权益批次和权益流水之间的关系。示例中的 ID、额度和日期仅用于说明。

## 五张表各自负责什么

| 表 | 对应 Model | 用途 |
| --- | --- | --- |
| `membership_level_packages` | `MembershipLevelPackage` | 等级套餐包配置，定义会员等级、价格、有效期和各项权益额度 |
| `membership_benefit_packages` | `MembershipBenefitPackage` | 独立权益包配置，定义权益类型、数量、价格和有效期 |
| `membership_user_level_packages` | `MembershipUserLevelPackage` | 用户开通的等级套餐包，保存生效时间、到期时间、状态和购买时的套餐快照 |
| `membership_user_benefits` | `MembershipUserBenefit` | 用户拥有的权益，包含等级套餐权益和独立权益包权益，按权益类型和发放批次记录额度、使用量和有效期 |
| `membership_user_benefit_records` | `MembershipUserBenefitRecord` | 权益发放、消费和作废流水，记录每次变动及其对应批次 |

前两张表是等级套餐包和独立权益包的配置；后三张表分别记录用户开通的套餐包、用户拥有的权益和权益变动流水。用户拥有的权益按类型拆成批次：例如一个套餐包含录房、推广、直租查看三种权益时，会生成三条权益记录；购买一个独立权益包则生成该权益的一条新批次。

```mermaid
flowchart LR
    A["会员套餐配置<br/>membership_level_packages"]
    B["独立权益包配置<br/>membership_benefit_packages"]
    C["用户会员记录<br/>membership_user_level_packages"]
    D["用户权益批次<br/>membership_user_benefits"]
    E["权益变动流水<br/>membership_user_benefit_records"]

    A -->|开通会员| C
    C -->|发放多种权益| D
    B -->|购买独立权益包| D
    D -->|发放、消费、作废| E
```

## 关联字段

| 来源字段 | 指向或含义 |
| --- | --- |
| `membership_user_level_packages.plan_id` | 对应 `membership_level_packages.id`，表示购买的会员套餐 |
| `membership_user_benefits.source_membership_id` | 会员套餐发放的批次对应 `membership_user_level_packages.id`；独立权益包批次为 0 |
| `membership_user_benefits.source_kind` 和 `source_product_id` | `source_kind = membership` 时，商品 ID 对应 `membership_level_packages.id`；`source_kind = package` 时，对应 `membership_benefit_packages.id` |
| `membership_user_benefit_records.entitlement_lot_id` | 对应 `membership_user_benefits.id`，表示发生变动的权益批次 |
| `membership_user_level_packages.user_id`、`membership_user_benefits.user_id`、`membership_user_benefit_records.user_id` | 对应用户 ID，用于归属用户 |
| `membership_user_level_packages.payment_id`、`membership_user_benefits.source_payment_id` | 对应来源收款记录，方便追溯购买来源 |

这些字段在业务代码中用于关联；`source_product_id` 的目标表由 `source_kind` 决定。除会员和独立包外，系统也支持从旧额度迁移或后台发放的批次，不能假设每个批次都有会员记录。

## 用户权益数据的来源

`membership_user_benefits` 的一行代表用户获得的一种权益的一个批次。`total_amount` 是该批次的总额度，具体单位取决于权益类型：录房和推广按套数计算，直租查看按次数计算。

| 写入来源 | 如何识别 | `total_amount` 的来源 |
| --- | --- | --- |
| 开通等级套餐 | `source_kind = membership` | 开通时套餐配置中的对应权益额度 |
| 购买独立权益包 | `source_kind = package`，商品编码为权益包编码 | 购买时权益包配置的 `quantity` |
| 后台手动发放直租查看次数 | `source_kind = package`，`source_product_code = admin_grant` | 后台输入的发放次数 |
| 迁移用户旧额度 | `source_kind = legacy`，`source_product_code = legacy_migration` | `sys_users` 中原有的录房额度或直租查看剩余次数 |

服务启动时会执行 `MigrateMembershipQuota`，检查 `sys_users.publish_quota_total` 和 `sys_users.contact_view_quota_total`。对于大于 0 且尚无同类型 `legacy` 批次的用户，系统会创建对应的权益批次：

- 录房额度：`publish_quota_total` 写入批次的 `total_amount`。
- 直租查看额度：`contact_view_quota_total` 是旧系统中的剩余次数，写入新批次的 `total_amount`，`used_amount` 从 0 开始，不能据此还原历史总次数。

迁入的旧额度批次没有到期时间。例如看到 `total_amount = 300` 时，应结合 `source_kind`、权益类型及用户原额度判断；如果是 `legacy`，则数值来自对应的旧额度字段。服务每次启动都会检查是否需要迁入，已有同用户、同权益类型的 `legacy` 批次会跳过。

可用以下只读 SQL 排查记录来源：

```sql
SELECT
    id,
    user_id,
    entitlement_type,
    source_kind,
    source_product_code,
    total_amount,
    used_amount,
    starts_at,
    expires_at,
    created_at
FROM membership_user_benefits
ORDER BY id;
```

## 示例：开通会员，再购买权益包

假设张三的用户 ID 为 `1001`，后台已配置：

| 商品 | 商品表及 ID | 内容 |
| --- | --- | --- |
| 初级会员 | `membership_level_packages.id = 1` | 有效 30 天，录房 20 套、推广 2 套、直租查看 10 次 |
| 录房包 | `membership_benefit_packages.id = 10` | 录房 10 套，按该权益包配置计算有效期 |

### 1. 张三开通初级会员

登记会员后，`membership_user_level_packages` 新增一条记录：

| id | user_id | plan_id | 说明 |
| --- | --- | --- | --- |
| 101 | 1001 | 1 | 张三开通初级会员，记录生效时间、到期时间和购买时的套餐快照 |

同一次发放会在 `membership_user_benefits` 创建三条批次；额度为 0 的权益类型不创建批次：

| id | user_id | 权益类型 | source_kind | source_membership_id | 总额度 |
| --- | --- | --- | --- | --- | --- |
| 201 | 1001 | 录房 | `membership` | 101 | 20 套 |
| 202 | 1001 | 推广 | `membership` | 101 | 2 套 |
| 203 | 1001 | 直租查看 | `membership` | 101 | 10 次 |

同时，`membership_user_benefit_records` 分别生成三条 `grant` 发放流水，每条通过 `entitlement_lot_id` 关联对应的权益批次。

套餐快照记录购买时的配置。后台后来修改套餐价格或额度，不会直接改变张三已经获得的会员记录和权益批次。

### 2. 张三购买一个录房包

购买权益包不会新增用户会员记录，而是在 `membership_user_benefits` 新增一个批次：

| id | user_id | 权益类型 | source_kind | source_product_id | source_membership_id | 总额度 |
| --- | --- | --- | --- | --- | --- | --- |
| 204 | 1001 | 录房 | `package` | 10 | 0 | 10 套 |

同时新增一条关联批次 `204` 的 `grant` 发放流水。张三可以多次购买权益包，每次形成独立批次，分别记录有效期。

会员批次 `201` 和录房包批次 `204` 都有效时，张三的录房总容量为 **20 + 10 = 30 套**。录房和推广按有效批次总容量及实际房源数量核算，房源不绑定某个权益批次。

### 3. 张三查看一次房东直租电话

符合扣费条件时，系统从有效的直租查看批次扣减 1 次，更新该批次的 `used_amount`，并在 `membership_user_benefit_records` 新增一条 `consume` 流水，例如：

| user_id | entitlement_lot_id | action | change_amount | 说明 |
| --- | --- | --- | --- | --- |
| 1001 | 203 | `consume` | -1 | 从会员直租查看批次扣减 1 次 |

直租查看优先消耗会员权益，再消耗独立包；同类来源内优先消耗较早到期的批次。批次未用完但到期后，剩余次数失效，不转移到其他批次。

### 4. 录房或推广权益到期

系统重新计算用户当前有效的录房和推广总容量，与实际在架、推广数量比较：

- 在架房源超过有效录房容量时，按最近上架顺序下架超出的房源。
- 推广房源超过有效推广容量时，按最近推广顺序取消超出的推广。
- 直租查看权益到期后停止使用该批次的剩余次数。

因此，单个录房批次到期并不直接决定某套房源下架；只要其他有效批次提供的总容量足够，房源仍可保持在架。

推广操作和权益到期处理会写入 `membership_user_benefit_records`，但不绑定具体的 `membership_user_benefits` 批次：推广是按用户维度的并发总容量核算。推广时记录 `action = consume`、`change_amount = -1`；取消推广或权益到期释放时记录 `action = release`、`change_amount = 1`。
