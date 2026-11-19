# 第 9 步：迁移、索引和验证说明

本说明用于准备发布；命令涉及数据库或 ZincSearch 写入时，应在目标环境确认配置和备份后由部署人员执行。不要把真实配置或凭据写进命令输出。

## 存量迁移

1. 先备份数据库及现有 ZincSearch 索引，确认恢复方式。
2. 在生产数据副本上演练 AutoMigrate、已有权益批次和统一流水；核对迁移前后房源数、在架数、用户额度与流水。房源占用按实际状态计算，不再回填批次分配记录。旧价格、返佣和房源到期时间不自动回填。
3. 权益表切换需要先停止所有旧版本写入，再启动新版本；旧分配表不自动删除；切换后不得直接回滚到继续写旧表的版本，回滚需先制定数据同步方案。
4. 当前启动流程会运行 `RegisterTables()`、来源回填、商品种子、存量额度回填和功能开关种子。旧价格和返佣的回填当前已停用；是否需要处理任何存量数据，应根据实际部署数据确认。
5. 对已有房源数超过额度、历史房东来源以及重复手机号/OpenID 等异常，先导出清单并人工确认。
6. 迁移日志存在错误时应停止切流并排查。重点核对有效总容量、在架和推广数量、权益流水数量与金额，不能仅凭进程启动成功判断迁移完成。

当前不会自动回填存量房源的到期时间；缺少 `expires_at` 的在架房源不会被 15 天到期任务选中。是否处理这些房源需按实际存量数据确认。

权益表名称调整如下，启动时在 AutoMigrate 前重命名，保留原表数据和 ID；数据库用户需要重命名表的权限：

| 原表名 | 新表名 | 用途 |
| --- | --- | --- |
| `entitlement_packages` / `benefit_packages` | `membership_benefit_packages` | 权益包配置 |
| `user_memberships` | `membership_user_plans` | 用户会员开通和续费记录 |
| `entitlement_lots` / `user_benefit_batches` / `membership_user_benefit_batches` / `user_memberships_info` | `membership_user_benefits` | 用户权益批次 |
| `entitlement_ledgers` / `benefit_records` / `membership_benefit_records` | `membership_user_benefit_records` | 权益发放、作废和消费记录 |

如一组新旧表同时存在，启动会报错停止；应先核对两表数据并确定处理方式，不能直接覆盖或删除。中途改名失败后，可修复原因并重启继续；不要在新旧版本同时运行时执行切换。

## ZincSearch 存量重建

新增 `is_promoted`、`promotion_sort`、来源、审核状态和长短租价格等字段只会在重新写索引后进入历史文档。确认目标环境的数据和配置后，再执行仓库已有工具：

```bash
cd server
go run ./utilities/search
```

工具逐条按 ID 重建；遇到失败会继续处理并将失败记录写入 `resource_index_syncs`，同时返回错误。检查待处理、已放弃的补偿记录，并抽样核对房源来源、上下架状态、`is_promoted`、价格和刷新时间。工具不会清理所有历史孤儿索引，必要时需另行比对已删除房源。

索引字段写入不等于推广功能闭环：推广接口、额度占位、排序及公开可见性仍需按需求完成端到端验证。当前补偿队列只在首次同步失败后入队，数据库提交到入队之间的进程中断窗口尚未通过事务性 outbox 消除；发布前需评估该风险。

## 验证

```bash
cd server
swag init
go build ./...
go test ./initialize ./service/house ./service/membership ./model/house ./model/membership ./utils
```

运行全量 `go test ./...` 前，应准备对应 MCP、数据库和代码生成测试环境。仓库现有部分测试依赖本地服务或缺失的插件目录，代码生成相关测试还可能改写工作区文件；应在隔离的测试环境运行并检查工作区。

上线前仍需覆盖 MySQL 并发、完整微信授权、房东身份隔离、额度到期补偿、推广和真实 ZincSearch 集成。SQLite 单测不能证明 MySQL 行锁与多实例任务安全。
