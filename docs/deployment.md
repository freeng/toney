# 部署说明

## 组件

- MySQL 8.0
- Redis 7
- RabbitMQ 3
- Go 1.25.1
- `user-service`
- `message-service`
- `tag-service`
- `profile-service`

## 初始化

```powershell
Copy-Item .env.example .env
go run ./cmd/migrate -service user-service
go run ./cmd/migrate -service message-service
go run ./cmd/migrate -service tag-service
go run ./cmd/migrate -service profile-service
```

## 启动顺序

1. `user-service`
2. `tag-service`
3. `profile-service`
4. `message-service`

说明：

- `tag-service` 会消费 `SmsMessageCreated`，维护标签/统计/聚合标签，并发布 `UserTagChanged`。
- `tag-service` 的持久化已收敛到独立的 `tag_service_*` 表，不再依赖共享 `user_tag` / `profile_message_event` 表名。
- `tag-service` 现在支持动态规则中心，规则草稿会写入 `tag_service_tag_rule`，各版本快照会写入 `tag_service_tag_rule_version`。
- 规则动作审计会写入 `tag_service_tag_rule_audit_log`，可用于排查是谁创建、修改、提审、审批、归档了一条规则。
- `tag-service` 的批量标签重算任务现在也支持统计、取消和 CSV 导出，可和 `profile-service` 的批量重建任务一起做统一运维。
- 动态规则需要经过 `draft -> pending_review -> approved/rejected` 审批链路；运行时只会加载已审批且启用的版本。
- 规则归档会把已审批版本立即下线，但不会清掉历史版本和审计记录。
- 规则恢复会基于当前归档版本生成一版新的草稿；历史版本回滚会基于指定版本再生成一版新草稿，二者都需要重新提审后才会上线。
- 动态规则支持样本预览：既可以预览临时规则草案，也可以预览已保存规则的当前草稿或历史版本，预览过程不会落标签、不写事件。
- 动态规则也支持历史命中回放：可以拿临时规则、当前草稿或历史版本去扫描 `tag_service_message_event` 历史样本，返回命中数、命中率和样本结果。
- 动态规则支持上线前冲突检测：可以拿临时规则、当前草稿或历史版本去和现有规则做重叠分析，返回冲突严重度、共享关键词、共享正则以及作用域重叠原因。
- 已审批规则如果被编辑，旧的已审批版本会继续在线，直到新的草稿版本再次审批通过。
- `profile-service` 会消费 `UserTagChanged`，再从 `tag-service` 拉取最新 tag state 刷新画像快照。
- `profile-service` 的 tag 圈选候选也会通过 `tag-service` 内部接口获取，不再直接查 `user_tag`。
- `profile-service` 的 `recent_active_users` 批量重建选人也会通过 `tag-service` 内部接口获取，不再直接查消息事件表。
- `message-service` 成功导入后会发布 `SmsMessageCreated` 事件。
- 当前画像缓存位于 Redis DB 1。
- 如需隔离验证，可用 `PROFILE_SERVICE_ENABLE_MAINTENANCE_LOOP=false`、`PROFILE_SERVICE_ENABLE_SEGMENT_TASK_LOOP=false`、`PROFILE_SERVICE_ENABLE_REBUILD_TASK_LOOP=false` 关闭后台任务循环，只保留事件消费和查询接口。

## 验证建议

- 基础冒烟：`./scripts/smoke.ps1`
- MVP 验收：`./scripts/acceptance.ps1`
- 异步任务验收：`./scripts/task-runtime-check.ps1`
- 事件重放验证：`./scripts/verify-replay.ps1`
- 样例数据生成：`./scripts/seed-demo-data.ps1 -OutputPath .\tmp\seed-demo-data.json`
- 压测与指标留档：`./scripts/load-check.ps1 -OutputPath .\tmp\load-check.json`
- 运行快照：`./scripts/ops-report.ps1 -OutputPath .\tmp\ops-report.json`
- 一键发布校验：`./scripts/release-check.ps1`
- 服务就绪检查：`/readyz`
- 服务停止时会走优雅关闭，后台消费与异步任务循环会跟随主上下文退出
- 发布前清单：参考 [release-checklist.md](D:/workspace/go/user_persona/docs/release-checklist.md)
