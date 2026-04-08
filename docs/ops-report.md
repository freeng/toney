# 运维快照

可以使用 [ops-report.ps1](D:/workspace/go/user_persona/scripts/ops-report.ps1) 一次性采集运行状态，用于发布留档、现场排障和演示环境巡检。

## 运行命令

```powershell
./scripts/ops-report.ps1 -OutputPath .\tmp\ops-report.json
```

## 输出内容

- 4 个服务的 `/healthz`
- 4 个服务的 `/readyz`
- MySQL、Redis、RabbitMQ 的 TCP 可达性
- `8081`、`8082`、`8083`、`8084` 的监听状态和 PID
- `message-service`、`tag-service`、`profile-service` 的关键 metrics 快照
- 最近的圈选任务、画像重建任务、标签重建任务
- 当前画像重建聚合统计

## 适用场景

- 发布前确认服务、基础设施和异步任务系统都在线
- 压测后保存一份现场运行快照
- 排查“服务正常但任务没跑 / 指标没涨 / 端口没监听”这类问题
