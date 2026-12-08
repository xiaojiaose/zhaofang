# 本期后端修复：接口联调说明

## Apifox 测试经纪人/房东短信登录

`POST /wx/login` 本地测试可在 `config.yaml` 的 `system` 下配置专用手机号和测试码：

```yaml
system:
  env: local
  wx-login-test-mobile: "需要测试的账号手机号"
  wx-login-test-code: "自行设置的测试码"
```

仅当 `system.env` 为 `local`、手机号和测试码都精确匹配时，Apifox 请求只需：

```json
{"mobile":"测试账号手机号","smn":"你设置的测试码"}
```

此时服务端从这个账号已绑定的 OpenID 登录，不需要 `code`、微信会话或实际短信。其他手机号和配置环境仍走完整的真实短信与微信 code 校验。测试账号必须已存在、已绑定 OpenID 且未被禁用；接口不会创建账号或改绑 OpenID。测试码字段不对外返回，生产环境不要设置测试手机号和测试码。

## 房东授权

邀约授权分两步：`POST /center/invite/phone` 提供微信登录凭证 `openidCode` 和手机号授权凭证 `mobileCode`，服务端换取手机号、识别或创建房东并返回房东 JWT 和脱敏手机号；`POST /center/invite/authorize` 使用该 JWT 和 `shareToken` 提交发布。请求中直接提供的手机号和 OpenID 不作为身份依据。联调需要真实微信小程序配置及可用的微信授权环境。

`POST /center/invite/create` 支持提交小区 ID、门牌、户型、租金、图片和 `promiseAccepted` 创建邀约；重新发起时传原 `inviteId` 和 `promiseAccepted`。房源信息保存在邀约中，房东授权提交成功后才创建房源。经纪人必须实名、已开通邀约资格，且邀约功能开关开启。后台通过 `POST /house/invite/admin/qualification` 设置 `userId` 和布尔值 `enabled`；该新路由需在部署环境的 API/Casbin 权限中配置。

## 录房、推广和权益到期

- 新建、重新上架和审核上架时，普通经纪人房源在同一事务中核算录房额度；批量上架额度不足时整批回滚。邀约及授权后待审核的房东房源不占经纪人录房额度。
- `POST /center/house/promote` 接收房源 `id`、布尔值 `enabled` 和可选 `replaceId`；替换在同一事务中释放旧推广位并占用新推广位。
- 批次到期任务按用户当前有效同类型权益总容量核算实际房源；容量不足时下架或取消推广。权益批次不分配房源，租约和未完成核算用于重试中断的处理。
- 到期任务每日执行两次；同一任务禁止重叠运行，超过单批处理量时会在本次任务内继续领取，直到没有待处理批次或遇到错误。
- 会员续费顺延时，当前会员继续有效，未来会员在开始时间后生效；独立权益包要求当前有有效付费会员。

## 联系方式和索引

公开详情、地图列表和分享列表对联系方式及房东门牌进行服务端过滤。查看房东联系方式前必须有可用虚拟号绑定；呼叫凭证通过 `POST /center/house/call/token` 获取，再通过 `POST /center/house/call` 使用。虚拟号供应商仍是空实现，供应商接入前应保持功能关闭。

推广排序新增 ZincSearch 字段 `promotion_sort`。历史索引不会自动补齐该字段；需在目标环境确认配置和数据后，按 [第 9 步运行说明](phase9-migration-index-runbook.md)重建索引。已有数据库表通过项目现有 AutoMigrate 增加字段；未新增旧价格、返佣或存量到期时间回填。

## 验证限制

当前回归包含 SQLite 和内存测试替身，不能替代 MySQL 并发/多实例任务测试，也不能证明真实微信、虚拟号供应商和 ZincSearch 服务联通。上线前需要在隔离环境完成这些联调，并确认既有公开房源和会员数据的处理策略。
