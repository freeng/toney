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
- 一键发布校验：`./scripts/release-check.ps1`
- 发布前清单：参考 [release-checklist.md](D:/workspace/go/user_persona/docs/release-checklist.md)
