# 发布清单

## 1. 基础环境

- 确认 MySQL、Redis、RabbitMQ 已启动
- 确认 `.env` 中的 MySQL、Redis、RabbitMQ 连接信息正确
- 确认 `user-service`、`message-service`、`tag-service`、`profile-service` 都能启动并返回 `/healthz`
- 确认 4 个服务的 `/readyz` 也返回 `200`

## 2. 迁移与构建

- 执行 `./scripts/migrate-all.ps1`
- 执行 `go test ./... -p 1`
- 执行 `go build ./cmd/migrate ./cmd/verify-replay ./services/user-service/cmd/server ./services/message-service/cmd/server ./services/tag-service/cmd/server ./services/profile-service/cmd/server`

## 3. 基础冒烟

- 执行 `./scripts/smoke.ps1`
- 确认短信导入成功
- 确认用户查询成功
- 确认画像查询成功

## 4. MVP 验收

- 执行 `./scripts/acceptance.ps1`
- 确认重复导入返回 `duplicated=true`
- 确认新手机号自动建档并复用相同 `user_id`
- 确认注册验证码产生 `intent_register`
- 确认物流短信产生 `journey_stage=delivery` 和 `biz_theme_logistics`
- 确认 `tag-service` 的 `consumer_messages_total` 有增长
- 确认 `message-service` 和 `profile-service` 的 `/metrics` 可访问

## 5. 事件重放验证

- 执行 `./scripts/verify-replay.ps1`
- 确认输出 `passed=true`
- 若使用临时回放实例，确认其关闭了 `tag-service` 的维护循环
- 确认 `tag-service` 的 `consumer_messages_total` 至少增加 1
- 确认 `tag_service_message_event`、`tag_service_tag_evidence`、`tag_service_user_tag`、`user_profile_snapshot` 计数在重放前后不变

## 6. 二阶段任务能力

- 执行 `./scripts/task-runtime-check.ps1`
- 用 `POST /segments/query` 提交异步圈选任务，确认能走完 `pending -> running -> completed/failed`
- 用 `POST /profiles/rebuild` 提交异步重建任务，确认能走完 `pending -> running -> completed/failed/cancelled`
- 验证 `GET /segments/{taskId}/results` 和 `GET /profiles/rebuild/tasks/{taskId}/items` 可分页读取结果
- 验证 `GET /segments/{taskId}/export.csv` 和 `GET /profiles/rebuild/tasks/{taskId}/export.csv` 可导出

## 7. 压测与运行观测

- 执行 `./scripts/load-check.ps1 -MessageService http://127.0.0.1:8082 -TagService http://127.0.0.1:8084 -ProfileService http://127.0.0.1:8083 -Count 100 -OutputPath .\tmp\load-check.json`
- 记录 `message-service/metrics` 的 `http_requests_total`
- 记录 `tag-service/metrics` 的 `consumer_messages_total`、`consumer_failures_total`、`publisher_messages_total`
- 记录 `profile-service/metrics` 的 `consumer_messages_total` 和 `consumer_failures_total`
- 记录 `profile-service/metrics` 的 `segment_tasks_created_total`、`segment_tasks_completed_total`
- 记录 `profile-service/metrics` 的 `profile_rebuild_tasks_created_total`、`profile_rebuild_tasks_completed_total`
- 检查 RabbitMQ 队列是否存在明显堆积
- 检查 MySQL 是否有异常慢查询或连接失败

## 8. 发布留档

- 推荐直接执行 `./scripts/release-check.ps1`
- 如需留档，建议执行 `./scripts/release-check.ps1 -OutputPath .\tmp\release-check.json`
- 建议额外保留 `./scripts/load-check.ps1` 的结果文件：`.\\tmp\\load-check.json`
- 建议额外保留 `./scripts/ops-report.ps1` 的结果文件：`.\\tmp\\ops-report.json`
- 如需演示环境，建议执行 `./scripts/seed-demo-data.ps1 -OutputPath .\tmp\seed-demo-data.json`
- 保存本次 `.env` 的非敏感配置摘要
- 保存脚本输出：`smoke.ps1`、`acceptance.ps1`、`verify-replay.ps1`
- 保存脚本输出：`task-runtime-check.ps1`、`release-check.ps1`
- 保存样例数据输出：`seed-demo-data.ps1`
- 记录本次迁移文件版本
- 记录已知风险和回滚方式
