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
