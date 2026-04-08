# API 样例

## 1. 导入短信

```http
POST /messages/import
Content-Type: application/json
```

```json
{
  "phone": "13800138000",
  "content": "【某电商】您购买的商品已发货，快递单号SF123456",
  "sent_at": "2026-04-07T10:30:00+08:00"
}
```

成功返回会包含：

- `message.id`
- `message.user_id`
- `duplicated`

## 1.1 批量导入短信

```http
POST /messages/import/batch
Content-Type: application/json
```

```json
{
  "items": [
    {
      "phone": "13800138000",
      "content": "【某平台】您正在注册，验证码是123456，请勿泄露。",
      "sent_at": "2026-04-07T10:30:00+08:00"
    },
    {
      "phone": "13800138001",
      "content": "【某电商】您购买的商品已发货，快递单号SF123456",
      "sent_at": "2026-04-07T11:00:00+08:00"
    }
  ]
}
```

说明：

- 当前单次最多支持 `500` 条
- 返回会带 `total/accepted/duplicated/failed`
- `items` 会按输入顺序返回逐条结果，包含 `index`、`status`、`message`、`error`
- 单条失败不会中断整批，其余条目会继续导入

## 1.2 文件导入短信

```http
POST /messages/import/file
Content-Type: multipart/form-data
```

表单字段：

- `file`: 必填，当前支持 `.csv`、`.json`
- `format`: 可选，强制指定 `csv` 或 `json`

CSV 示例：

```csv
phone,content,sent_at
13800138000,【某平台】您正在注册，验证码是123456，请勿泄露。,2026-04-07T10:30:00+08:00
13800138001,【某电商】您购买的商品已发货，快递单号SF123456,2026-04-07T11:00:00+08:00
```

JSON 文件示例：

```json
[
  {
    "phone": "13800138000",
    "content": "【某平台】您正在注册，验证码是123456，请勿泄露。",
    "sent_at": "2026-04-07T10:30:00+08:00"
  }
]
```

说明：

- 当前支持 `csv` 和 `json` 两种文件格式
- 文件大小上限为 `5 MB`
- 文件内容会复用批量导入链路，因此返回结构与 `/messages/import/batch` 一致，并额外返回 `file_name`、`format`
- CSV 必须带表头 `phone,content,sent_at`

## 2. 查用户

```http
GET /users/by-phone/13800138000
```

## 3. 查当前画像

```http
GET /profiles/by-phone/13800138000
X-Actor: console-demo
```

示例返回：

```json
{
  "user_id": 10001,
  "phone": "13800138000",
  "phone_masked": "138****8000",
  "msg_count_7d": 4,
  "msg_count_30d": 8,
  "message_days_30d": 6,
  "message_activity_level": "medium",
  "last_message_gap_days": 2,
  "night_message_ratio_high": false,
  "dominant_time_slot": "morning",
  "top_biz_themes": ["ecommerce", "logistics"],
  "intents": ["delivery"],
  "journey_stage": "delivery",
  "risk_level": "low",
  "last_message_at": "2026-04-07T10:30:00+08:00",
  "updated_at": "2026-04-07T10:35:00+08:00"
}
```

## 4. 查标签

```http
GET /tags/users/10001
```

## 5. 内部重建画像

```http
POST /profiles/rebuild/10001
```

## 6. 内部批量重建画像

```http
POST /profiles/rebuild
Content-Type: application/json
X-Actor: ops-console
```

```json
{
  "user_ids": [10001, 10002, 10003],
  "limit": 100,
  "async": true
}
```

说明：

- 传 `user_ids` 时按显式用户列表重建，重复 ID 会自动去重
- 不传 `user_ids` 时，会按最近活跃用户批量重建，默认上限由服务配置决定
- `limit` 最大为 `1000`
- `async=true` 时会先返回 `pending`，随后由后台任务循环异步执行
- 响应会返回 `task_id` 和 `status`，并把本次重建持久化到历史任务表
- 异步任务会经历 `pending -> running -> completed/failed/cancelled`

## 7. 查询批量重建任务列表

```http
GET /profiles/rebuild/tasks?actor=ops-console&status=completed&scope=explicit_user_ids&created_from=2026-04-01&created_to=2026-04-08&page=1&size=20
X-Actor: ops-console
```

说明：

- `actor`、`status`、`scope` 都是可选过滤条件
- `status` 当前支持 `pending`、`running`、`completed`、`failed`、`cancelled`
- `scope` 当前支持 `explicit_user_ids`、`recent_active_users`
- `created_from`、`created_to` 支持 RFC3339，也支持 `2026-04-08` 这种日期格式
- 列表默认按 `created_at desc, id desc` 返回
- 返回里会包含 `retry_count` 和 `cancelled`

## 8. 查询批量重建任务统计

```http
GET /profiles/rebuild/stats?actor=ops-console&scope=explicit_user_ids
X-Actor: ops-console
```

说明：

- 支持按 `actor`、`status`、`scope`、`created_from`、`created_to` 过滤统计范围
- 返回任务数量分布，以及累计 `requested/succeeded/failed/cancelled`
- `success_rate = total_succeeded / total_requested`

## 9. 查询批量重建任务详情

```http
GET /profiles/rebuild/tasks/1
X-Actor: ops-console
```

说明：

- 任务详情会返回原始 `request`、实际执行的 `user_ids`，以及 `requested/succeeded/failed`
- 任务详情会返回 `cancelled`
- 单个用户是否失败以失败分页接口为准，不会重新实时计算
- 如果任务在 `running` 状态下超时，后台恢复逻辑会把它重新置回 `pending`；超过最大重试次数后会标记为 `failed`

## 10. 取消批量重建任务

```http
POST /profiles/rebuild/tasks/1/cancel
X-Actor: ops-console
```

说明：

- `pending` 任务会直接终止并把全部未执行用户标记为 `cancelled`
- `running` 任务会进入协作式取消，正在执行的循环会在下一位用户前感知取消并停止
- 已经 `completed`、`failed`、`cancelled` 的任务不能再次取消

## 11. 分页查询批量重建失败明细

```http
GET /profiles/rebuild/tasks/1/failures?page=1&size=50
X-Actor: ops-console
```

说明：

- 只返回本次任务里失败的用户明细
- 当前默认每页 `50` 条，最大 `200` 条
- 返回字段包含 `user_id`、`error`、`updated_at`

## 12. 分页查询批量重建全量结果

```http
GET /profiles/rebuild/tasks/1/items?page=1&size=100&status=failed
X-Actor: ops-console
```

说明：

- 默认返回本次任务的全部用户结果，支持 `status=success|failed|cancelled` 过滤
- 当前默认每页 `100` 条，最大 `200` 条
- 返回字段包含 `user_id`、`status`、`error`、`updated_at`

## 13. 导出批量重建结果 CSV

```http
GET /profiles/rebuild/tasks/1/export.csv?status=failed
X-Actor: ops-console
```

说明：

- 仅已结束任务支持导出，`pending/running` 会拒绝导出
- 支持按 `status=success|failed|cancelled` 过滤导出内容
- 导出列固定为 `user_id`、`status`、`error`、`updated_at`

## 14. 人群圈选

```http
POST /segments/query
X-Actor: ops-console
Content-Type: application/json
```

```json
{
  "conditions": [
    {"scope": "profile", "tag_code": "journey_stage", "op": "eq", "value": "register"},
    {"scope": "tag", "tag_code": "risk_high_verification_code_rate", "op": "eq", "value": "false"}
  ],
  "match_type": "any",
  "async": true,
  "fields": ["journey_stage", "updated_at", "risk_level"],
  "sort_by": "updated_at",
  "sort_order": "desc",
  "page": 1,
  "size": 50
}
```

说明：

- 当前实现支持 `eq`、`in`、`exists`、`not_exists`、`gt`、`gte`、`lt`、`lte`
- `scope` 默认是 `tag`，也支持 `profile`
- `match_type` 支持 `all`、`any`，默认是 `all`
- `async=true` 时任务会先返回 `pending`，随后由后台任务循环异步完成
- `profile` 维度当前支持 `msg_count_7d`、`msg_count_30d`、`message_days_30d`、`message_activity_level`、`last_message_gap_days`、`night_message_ratio_high`、`dominant_time_slot`、`journey_stage`、`risk_level`、`last_message_at`、`updated_at`、`top_biz_themes`、`intents`、`phone_masked`
- 当 `eq=false` 用在布尔型风险标签上时，会按“当前不存在该标签”处理
- `fields` 可让结果只返回指定画像字段，响应中会写到 `selected_profile`
- `sort_by` 当前支持 `user_id`、`msg_count_7d`、`msg_count_30d`、`message_days_30d`、`updated_at`、`last_message_gap_days`、`last_message_at`、`night_message_ratio_high`、`journey_stage`、`risk_level`、`message_activity_level`
- 每次查询都会落 `segment_task`、`segment_task_condition`、`segment_result`

## 15. 分页查询圈选任务列表

```http
GET /segments?actor=ops-console&status=completed&created_from=2026-04-01&created_to=2026-04-07&sort_by=created_at&sort_order=desc&page=1&size=20
X-Actor: ops-console
```

说明：

- `actor` 和 `status` 都是可选过滤条件
- `created_from`、`created_to` 支持 RFC3339，也支持 `2026-04-07` 这种日期格式
- `status` 当前支持 `pending`、`completed`、`running`、`failed`
- `sort_by` 当前支持 `created_at`、`total`、`returned`
- `sort_order` 当前支持 `asc`、`desc`
- 返回里会包含 `retry_count`、`started_at`、`updated_at`
- 默认按 `created_at desc, id desc` 返回

## 16. 查询圈选任务详情

```http
GET /segments/1
X-Actor: ops-console
```

说明：

- 任务详情会回显当时的 `conditions`、`fields`、`sort_by`、`sort_order`
- 异步任务会经历 `pending -> running -> completed/failed`
- 如果任务在 `running` 状态下超时，后台恢复逻辑会把它重新置回 `pending`；超过最大重试次数后会标记为 `failed`

## 17. 分页查询圈选结果

```http
GET /segments/1/results?page=1&size=50
X-Actor: ops-console
```

说明：

- 结果分页读取的是任务生成时保存的查询快照
- 如果原始任务使用了 `fields`，分页结果也会返回 `selected_profile`
- 当前同步圈选会保存最多 2000 条结果用于后续分页

## 18. 导出圈选结果 CSV

```http
GET /segments/1/export.csv
X-Actor: ops-console
```

说明：

- 仅 `completed` 任务支持导出
- 导出结果默认包含 `user_id`、`phone_masked`
- 如果任务指定了 `fields`，CSV 会按这些字段导出；否则导出默认画像字段集合

## 19. 内部标签候选查询

```http
POST /tag-segments/users/query
Content-Type: application/json
```

```json
{
  "conditions": [
    {"tag_code": "journey_stage", "op": "eq", "value": "register"}
  ],
  "match_type": "all",
  "limit": 100
}
```

说明：

- 这是 `tag-service` 提供给 `profile-service` 的内部接口
- 返回 `user_ids` 候选集合和 `total`
- 当前支持 `eq`、`in`、`exists`、`not_exists`、`gt`、`gte`、`lt`、`lte`

## 20. 内部最近活跃用户查询

```http
GET /tag-state/users/recent?limit=100
```

说明：

- 这是 `tag-service` 提供给 `profile-service` 的内部接口
- 用于 `recent_active_users` 模式下的批量画像重建选人
- 按最近短信时间倒序返回 `user_ids`

## 21. 单用户标签重算

```http
POST /tags/rebuild/10001
```

说明：

- 按 `tag-service_message_event` 中保存的历史短信事件重放标签
- 会重建标签、证据、日统计，并重新发布 `UserTagChanged`

## 22. 批量标签重算

```http
POST /tags/rebuild
X-Actor: ops-console
Content-Type: application/json
```

```json
{
  "user_ids": [10001, 10002],
  "async": true
}
```

或按最近活跃用户批量重算：

```json
{
  "limit": 100,
  "async": true
}
```

说明：

- 支持 `user_ids` 显式指定用户，或用 `limit` 选择最近活跃用户
- `async=true` 时返回 `pending` 任务，后台循环会自动执行
- 当前任务状态支持 `pending`、`running`、`completed`、`failed`、`cancelled`

## 23. 查询标签重算任务列表

```http
GET /tags/rebuild/tasks?actor=ops-console&status=completed&scope=explicit_user_ids&created_from=2026-04-01&created_to=2026-04-08&page=1&size=20
```

说明：

- 支持按 `actor`、`status`、`scope`、`created_from`、`created_to` 过滤
- `scope` 当前支持 `explicit_user_ids`、`recent_active_users`

## 24. 查询标签重算任务统计

```http
GET /tags/rebuild/stats?actor=ops-console&scope=explicit_user_ids
```

说明：

- 支持按 `actor`、`status`、`scope`、`created_from`、`created_to` 过滤统计范围
- 返回任务数量分布，以及累计 `requested/succeeded/failed/cancelled`
- `success_rate = total_succeeded / total_requested`

## 25. 查询标签重算任务详情

```http
GET /tags/rebuild/tasks/1
```

说明：

- 返回任务的请求参数、目标 `user_ids`、重试次数和完成状态
- 详情中会包含 `cancelled`

## 25.1 查询标签重算失败明细

```http
GET /tags/rebuild/tasks/1/failures?page=1&size=50
```

说明：

- 只返回本次任务里失败的用户明细
- 当前默认每页 `50` 条，最大 `200` 条
- 返回字段包含 `user_id`、`error`、`updated_at`

## 26. 取消标签重算任务

```http
POST /tags/rebuild/tasks/1/cancel
X-Actor: ops-console
```

说明：

- `pending` 任务会直接终止并把全部未执行用户标记为 `cancelled`
- `running` 任务会进入协作式取消，执行循环会在下一位用户前感知取消并停止
- 已经 `completed`、`failed`、`cancelled` 的任务不能再次取消

## 27. 查询标签重算任务明细

```http
GET /tags/rebuild/tasks/1/items?page=1&size=100&status=failed
```

说明：

- `status` 可选，支持 `success`、`failed`、`cancelled`
- 用于查看每个用户在批量重算里的执行结果

## 28. 导出标签重算任务 CSV

```http
GET /tags/rebuild/tasks/1/export.csv?status=failed
```

说明：

- 仅已结束任务支持导出，`pending/running` 会拒绝导出
- 支持按 `status=success|failed|cancelled` 过滤导出内容
- 导出列固定为 `user_id`、`status`、`error`、`updated_at`

## 29. 创建动态标签规则

```http
POST /tag-rules
Content-Type: application/json
```

```json
{
  "name": "tail-payment-reminder",
  "description": "命中尾款提醒短信时补充支付意图",
  "tag_code": "intent_payment",
  "tag_value": "true",
  "keywords": ["尾款", "补款"],
  "match_mode": "any",
  "priority": 150,
  "score": 0.92,
  "confidence": 0.84,
  "source": "rule_center",
  "ttl_hours": 168
}
```

说明：

- 当前支持关键词、排除关键词、正则、平台、时间段、验证码数字要求这几类匹配条件
- `match_mode` 支持 `any`、`all`，用于控制 `keywords` 和 `regex_patterns` 内部的匹配方式
- 至少要提供一类正向匹配条件
- `tag_code` 必须已经存在于 `tag_service_tag_definition`
- 规则创建后默认是 `draft`，不会立刻参与运行时计算
- 响应会返回 `current_version=1`、`approved_version=0`

## 30. 查询动态标签规则列表

```http
GET /tag-rules?enabled=true&tag_code=intent_payment
```

说明：

- `enabled`、`tag_code` 都是可选过滤条件
- `status` 也支持过滤，当前支持 `draft`、`pending_review`、`approved`、`rejected`
- 结果按 `enabled desc, priority desc, id desc` 返回

## 31. 查询动态标签规则详情

```http
GET /tag-rules/1
```

说明：

- 返回完整规则定义，包括匹配条件、标签输出和运行参数

## 32. 更新动态标签规则

```http
PUT /tag-rules/1
Content-Type: application/json
```

```json
{
  "description": "命中尾款提醒或补款短信时补充支付意图",
  "enabled": true,
  "keywords": ["尾款", "补款", "尾款提醒"],
  "priority": 160
}
```

说明：

- 当前更新接口支持“按已存在规则做覆盖式补全”，未传字段会沿用原规则已有值
- 更新后会生成新的草稿版本，并保留之前的已审批版本继续在线

## 33. 提交规则审核

```http
POST /tag-rules/1/submit
X-Actor: ops-console
```

说明：

- 只有存在草稿版本时才能提交审核
- 提交后规则状态会变成 `pending_review`
- 运行时仍继续使用上一版已审批版本

## 34. 审批通过规则

```http
POST /tag-rules/1/approve
X-Actor: reviewer-console
Content-Type: application/json
```

```json
{
  "comment": "内容和标签定义已确认"
}
```

说明：

- 只有 `pending_review` 规则才能审批通过
- 审批通过后，`approved_version` 会切到当前版本
- 运行时缓存会失效，后续短信会按新审批版本参与计算

## 35. 驳回规则

```http
POST /tag-rules/1/reject
X-Actor: reviewer-console
Content-Type: application/json
```

```json
{
  "comment": "关键词过宽，容易误伤"
}
```

说明：

- 驳回后当前草稿版本不会上线
- 如果此前已有已审批版本，运行时会继续使用旧版本

## 36. 查询规则版本历史

```http
GET /tag-rules/1/versions
```

说明：

- 返回该规则所有版本快照，按 `version desc` 排序
- 每个版本会返回 `status`、`actor`、`submitted_by`、`reviewed_by`、`review_comment`

## 37. 归档规则

```http
POST /tag-rules/1/archive
X-Actor: reviewer-console
Content-Type: application/json
```

```json
{
  "comment": "规则已过时，执行归档下线"
}
```

说明：

- 归档会立即让这条规则退出运行时生效集合
- 归档后 `status=archived`，`approved_version=0`
- 历史版本和审计记录会保留，不会物理删除

## 38. 查询规则审计列表

```http
GET /tag-rules/audit?rule_id=1&action=approve&page=1&size=20
```

说明：

- 支持按 `rule_id`、`actor`、`action`、`created_from`、`created_to` 过滤
- `action` 当前支持 `create`、`update`、`submit`、`approve`、`reject`、`archive`
- 返回按 `created_at desc, id desc` 排序

## 39. 查询单条规则审计

```http
GET /tag-rules/1/audit?page=1&size=20
```

说明：

- 用于查看单条规则的完整操作轨迹
- 返回字段包含 `version`、`action`、`actor`、`from_status`、`to_status`、`comment`、`payload`

## 40. 恢复归档规则

```http
POST /tag-rules/1/restore
X-Actor: reviewer-console
Content-Type: application/json
```

```json
{
  "comment": "恢复到可编辑草稿"
}
```

说明：

- 只有 `archived` 规则才能恢复
- 恢复会基于当前归档版本复制一版新的 `draft`
- 恢复后的规则在再次 `submit + approve` 之前不会重新参与运行时计算

## 41. 按历史版本回滚

```http
POST /tag-rules/1/versions/2/rollback
X-Actor: reviewer-console
Content-Type: application/json
```

```json
{
  "comment": "回滚到 version 2"
}
```

说明：

- 回滚不会直接覆盖线上版本，而是基于目标版本生成一版新的 `draft`
- 新草稿仍需重新 `submit + approve`
- 回滚动作会记录到规则审计中，`action=rollback`

## 42. 预览临时规则草案

```http
POST /tag-rules/preview
Content-Type: application/json
```

```json
{
  "content": "【某平台】注册验证码123456，请勿泄露。",
  "sent_at": "2026-04-08T18:10:00+08:00",
  "include_builtin": true,
  "rule": {
    "name": "register-preview",
    "tag_code": "intent_register",
    "tag_value": "true",
    "keywords": ["注册"],
    "requires_code": true,
    "mark_as_auth": true
  }
}
```

说明：

- 用于在真正创建规则前先做样本试跑
- `rule` 字段必填，走和正式规则一致的校验
- 不会落库、不写标签、不产生审计
- `include_builtin=true` 时会额外返回内置规则结果和合并后的结果

## 43. 预览已保存规则或历史版本

```http
POST /tag-rules/1/preview
Content-Type: application/json
```

```json
{
  "version": 2,
  "content": "【某平台】注册验证码123456，请勿泄露。",
  "sent_at": "2026-04-08T18:12:00+08:00"
}
```

说明：

- `version` 可选；不传时默认预览当前版本，传了则预览指定历史版本
- 可以预览 `draft`、`approved`、`rejected`、`archived` 等任意已保存版本
- 预览结果会返回 `matched`、`preview.tags`、`preview.evidences`、`platform`、`time_slot`

## 44. 回放临时规则效果

```http
POST /tag-rules/replay
Content-Type: application/json
```

```json
{
  "limit": 200,
  "sample_size": 20,
  "include_builtin": true,
  "rule": {
    "name": "logistics-replay",
    "tag_code": "biz_theme_logistics",
    "tag_value": "high",
    "keywords": ["发货"]
  }
}
```

说明：

- 用于评估一条临时规则在历史短信样本上的潜在命中面
- `limit` 默认 `200`，最大 `5000`
- `sample_size` 默认 `20`，最大 `100`
- 返回 `scanned`、`matched`、`matched_users`、`match_rate`、`platform_summary`、`time_slot_summary`
- 样本结果只返回命中的短信样本，并会对手机号和验证码做脱敏

## 45. 回放已保存规则或历史版本效果

```http
POST /tag-rules/1/replay
Content-Type: application/json
```

```json
{
  "version": 2,
  "limit": 200,
  "sample_size": 20
}
```

说明：

- `version` 可选；不传时默认评估当前版本，传了则评估指定历史版本
- 可用于比较当前草稿和历史已审批版本的潜在命中差异
- 不会写标签、不改状态、不产生审计

## 46. 检测临时规则冲突

```http
POST /tag-rules/conflicts
Content-Type: application/json
```

```json
{
  "include_archived": false,
  "rule": {
    "name": "register-conflict-check",
    "tag_code": "intent_register",
    "tag_value": "true",
    "keywords": ["注册"],
    "requires_code": true
  }
}
```

说明：

- 用于在创建规则前先做一轮重叠检查
- `rule` 字段必填，走和正式规则一致的校验
- 返回 `total`、`items[].severity`、`items[].overlap_score`、`items[].reasons`
- 如果命中重叠，还会返回 `shared_keywords`、`shared_regex_patterns`、`shared_platforms`、`shared_time_slots`
- `include_archived=true` 时会把已归档规则也纳入冲突分析

## 47. 检测已保存规则或历史版本冲突

```http
POST /tag-rules/1/conflicts
Content-Type: application/json
```

```json
{
  "version": 2,
  "include_archived": false
}
```

说明：

- `version` 可选；不传时默认分析当前版本，传了则分析指定历史版本
- 可用于在提审前检查当前草稿与线上规则是否存在高重叠
- 返回项会按 `overlap_score desc` 排序，便于优先处理高冲突规则
