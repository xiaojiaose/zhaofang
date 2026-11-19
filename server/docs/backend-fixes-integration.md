# 本期后端修复：接口联调说明

## 房东授权

`POST /center/invite/authorize` 现在需要提供微信登录凭证 `openidCode` 和手机号授权凭证 `mobileCode`。服务端向微信换取 OpenID 和手机号；请求中直接提供的 `openid`、`mobile` 不作为身份依据。联调需要真实微信小程序配置及可用的微信授权环境。

`POST /center/invite/create` 支持提交小区 ID、门牌、户型、租金、图片和 `promiseAccepted` 创建未上架草稿，也支持对已有未上架草稿传 `resourceId` 再发起邀约。经纪人必须实名、已开通邀约资格，且邀约功能开关开启。后台通过 `POST /house/invite/admin/qualification` 设置 `userId` 和布尔值 `enabled`；该新路由需在部署环境的 API/Casbin 权限中配置。

## 录房、推广和权益到期

- 新建、重新上架和审核上架时，普通经纪人房源和录房槽位在同一事务中分配；批量上架额度不足时整批回滚。待审核邀约草稿不预占录房槽位。
- `POST /center/house/promote` 接收房源 `id`、布尔值 `enabled` 和可选 `replaceId`；替换在同一事务中释放旧推广位并占用新推广位。
- 批次到期任务先尝试将房源分配迁移到其他有效同类型批次；没有空余才下架或取消推广。租约和未完成分配用于重试中断的处理。
- 会员续费顺延时，当前会员继续有效，未来会员在开始时间后生效；独立权益包要求当前有有效付费会员。

## 联系方式和索引

公开详情、地图列表和分享列表对联系方式及房东门牌进行服务端过滤。查看房东联系方式前必须有可用虚拟号绑定；呼叫凭证通过 `POST /center/house/call/token` 获取，再通过 `POST /center/house/call` 使用。虚拟号供应商仍是空实现，供应商接入前应保持功能关闭。

推广排序新增 ZincSearch 字段 `promotion_sort`。历史索引不会自动补齐该字段；需在目标环境确认配置和数据后，按 [第 9 步运行说明](phase9-migration-index-runbook.md)重建索引。已有数据库表通过项目现有 AutoMigrate 增加字段；未新增旧价格、返佣或存量到期时间回填。

## 验证限制

当前回归包含 SQLite 和内存测试替身，不能替代 MySQL 并发/多实例任务测试，也不能证明真实微信、虚拟号供应商和 ZincSearch 服务联通。上线前需要在隔离环境完成这些联调，并确认既有公开房源和会员数据的处理策略。
