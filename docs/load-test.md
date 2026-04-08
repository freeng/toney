# 压测样例

可以使用仓库里的 [load-check.ps1](D:/workspace/go/user_persona/scripts/load-check.ps1) 做压测、指标采样和结果留档；如果只想快速打流量，也可以继续用 [load-sample.ps1](D:/workspace/go/user_persona/scripts/load-sample.ps1)。

## 前置条件

- `user-service`、`message-service`、`profile-service` 已启动
- MySQL、Redis、RabbitMQ 已启动
- 迁移已执行完成

## 运行命令

```powershell
./scripts/load-check.ps1 -MessageService http://127.0.0.1:8082 -TagService http://127.0.0.1:8084 -ProfileService http://127.0.0.1:8083 -Count 100 -OutputPath .\tmp\load-check.json
```

如果要提升压力，可以把 `Count` 增加到 `500` 或 `1000`，但建议先从 `100` 开始。`PhonePoolSize` 默认会把请求分摊到 20 个手机号上，避免只压单个用户。

## 观察项

- `message-service` `/metrics`
- `tag-service` `/metrics`
- `profile-service` `/metrics`
- `tag-service` 的 `consumer_messages_total`、`consumer_failures_total`、`publisher_messages_total`
- `profile-service` 的 `consumer_messages_total`
- `profile-service` 的 `consumer_failures_total`
- `profile-service` 的 `segment_tasks_created_total`、`segment_tasks_completed_total`
- `profile-service` 的 `profile_rebuild_tasks_created_total`、`profile_rebuild_tasks_completed_total`
- MySQL 写入延迟
- RabbitMQ 队列堆积

## 建议判定

- `message-service` 能稳定返回 `200`
- `tag-service` 和 `profile-service` 的消费者都应能在超时前追平成功请求数
- `tag-service` 与 `profile-service` 的 `consumer_failures_total` 不应增长
- `profile-service` 的 `consumer_failures_total` 不应持续增长
- 异步任务相关计数应只增不减，且 `*_failed_total` 不应在压测期间异常增长
- RabbitMQ 队列不应长时间持续堆积
- 压测结束后可用 [acceptance.ps1](D:/workspace/go/user_persona/scripts/acceptance.ps1) 再跑一次回归

## 输出内容

- `load-check.ps1` 会输出 JSON 结果，包含请求成功率、吞吐、`p50/p95` 延迟、消息链路消费进度和 metrics delta
- 如果指定 `-OutputPath`，脚本会把完整结果落到文件，便于发布留档
