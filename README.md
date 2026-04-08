# 短信代理画像系统 MVP

基于 Go、MySQL、Redis、RabbitMQ 的单仓多服务 MVP，实现短信导入、用户归一化、事件驱动标签计算和当前画像查询。

## 服务

- `user-service`: 手机号标准化与用户主档
- `message-service`: 单条导入、批量导入、文件导入、幂等去重、事件发布
- `tag-service`: 规则匹配、标签聚合、证据与统计沉淀
- `profile-service`: 消费标签变更、从 `tag-service` 拉取 tag state / tag 圈选候选 / 最近活跃用户、生成画像快照与查询

## 快速开始

1. 准备 MySQL、Redis、RabbitMQ。
2. 复制 [.env.example](D:/workspace/go/user_persona/.env.example) 为 `.env` 并按实际环境修改。
3. 运行迁移：

```powershell
./scripts/migrate-all.ps1
```

4. 分别启动服务：

```powershell
./scripts/start-local.ps1
```

5. 参考 [scripts/smoke.ps1](D:/workspace/go/user_persona/scripts/smoke.ps1) 做冒烟验证。
6. 参考 [scripts/acceptance.ps1](D:/workspace/go/user_persona/scripts/acceptance.ps1) 做 MVP 验收。
7. 参考 [scripts/task-runtime-check.ps1](D:/workspace/go/user_persona/scripts/task-runtime-check.ps1) 做异步圈选/重建任务验收。
8. 参考 [scripts/verify-replay.ps1](D:/workspace/go/user_persona/scripts/verify-replay.ps1) 做事件重放幂等验证。
9. 参考 [scripts/release-check.ps1](D:/workspace/go/user_persona/scripts/release-check.ps1) 执行一键发布校验，必要时可加 `-OutputPath .\\tmp\\release-check.json` 把完整结果落盘。
10. 参考 [scripts/seed-demo-data.ps1](D:/workspace/go/user_persona/scripts/seed-demo-data.ps1) 生成演示用画像样例数据。

说明：

- 直接 `go run` 时会自动尝试加载仓库根目录下的 `.env`。
- `message-service` 会把每次导入结果记录到 `sms_message_import_log`。
- `profile-service` 的 `/metrics` 现在会暴露异步圈选、批量重建和维护循环的运行计数。
- `profile-service` 支持用 `PROFILE_SERVICE_ENABLE_*` 开关控制后台循环，便于做隔离验证和发布校验。
- `PROFILE_SERVICE_TAG_SERVICE_BASE_URL` 用于让 `profile-service` 从 `tag-service` 拉取标签与统计状态。
- `tag-service` 现在使用独立的 `tag_service_*` 表保存标签、证据、统计和消息事件。
- 发布前可按 [release-checklist.md](D:/workspace/go/user_persona/docs/release-checklist.md) 执行收口检查。
