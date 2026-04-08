# 压测样例

可以使用仓库里的 [load-sample.ps1](D:/workspace/go/user_persona/scripts/load-sample.ps1) 做简单导入压测。

## 前置条件

- `user-service`、`message-service`、`profile-service` 已启动
- MySQL、Redis、RabbitMQ 已启动
- 迁移已执行完成

## 运行命令

```powershell
./scripts/load-sample.ps1 -BaseUrl http://127.0.0.1:8082 -Count 100
```

如果要提升压力，可以把 `Count` 增加到 `500` 或 `1000`，但建议先从 `100` 开始。

## 观察项

- `message-service` `/metrics`
- `profile-service` `/metrics`
- `profile-service` 的 `consumer_messages_total`
- `profile-service` 的 `consumer_failures_total`
- `profile-service` 的 `segment_tasks_created_total`、`segment_tasks_completed_total`
- `profile-service` 的 `profile_rebuild_tasks_created_total`、`profile_rebuild_tasks_completed_total`
- MySQL 写入延迟
- RabbitMQ 队列堆积

## 建议判定

- `message-service` 能稳定返回 `200`
- `profile-service` 的 `consumer_failures_total` 不应持续增长
- 异步任务相关计数应只增不减，且 `*_failed_total` 不应在压测期间异常增长
- RabbitMQ 队列不应长时间持续堆积
- 压测结束后可用 [acceptance.ps1](D:/workspace/go/user_persona/scripts/acceptance.ps1) 再跑一次回归
