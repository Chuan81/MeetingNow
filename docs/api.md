# MeetingNow HTTP 接口

[返回首页](../README.md) · [部署](deployment.md) · [使用指南](guide.md)

路径均以 `/api` 开头。请求体使用 JSON。除注册、登录外，请发送 `Authorization: Bearer <token>`。登录后从 `data.token` 取得令牌，默认有效期 24 小时。

业务响应包含 `code`、`msg`、`data`。当前服务的业务错误也可能使用 HTTP 200，客户端需要检查 `code === 0`。例如时段冲突会返回以下内容。

```json
{"code":409,"msg":"该时段已有预约","data":null}
```

## 2.0 接口

[OpenAPI 3.0.3 定义](openapi.yaml)包含请求体和响应结构。以下路径同样以 `/api` 开头。

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| GET | /health | 无需登录。数据库可用时返回 HTTP 200，不可用时返回 503，响应体为 status 对象。 |
| GET | /schedule | 登录后传 start 和 end 两个 RFC 3339 时间。最多 192 小时，返回房间数组及各自的 slots，不含主题和用户。 |
| GET | /events | WebSocket 握手。5 秒内首帧发送原始 JWT，收到 ready 后监听 refresh 并重新请求数据。收到 ping 应回复 pong。 |
| GET | /admin/audit | 管理员按 page、page_size、username、method、resource 和 result 查询审计。 |

创建预约可传 `repeat_weeks`。省略、0 或 1 表示单次，2 或 3 表示包括首次的总周数。响应保持单个首场预约对象，通过个人列表读取全部场次。

## 路由

| 方法 | 路径 | 访问权限与参数 |
| --- | --- | --- |
| POST | /users/register | 公开。username 最多 50 字符，email 最多 100 字符，password 至少 6 字符且不超过 bcrypt 的 72 字节限制 |
| POST | /users/login | 公开。username、password，返回 user 与 token |
| GET | /users/me | 当前用户资料 |
| GET | /rooms | 已登录，返回会议室列表 |
| GET | /rooms/:id/bookings | 已登录，返回有效占用的 id、start_time、end_time 和 status，按开始时间升序 |
| POST | /rooms | 管理员，新建会议室 |
| PUT | /rooms/:id | 管理员，全量更新可编辑字段 |
| DELETE | /rooms/:id | 管理员，删除会议室 |
| POST | /bookings | 已登录，创建预约 |
| GET | /bookings/my | 当前用户的预约及会议室信息 |
| GET | /bookings | 管理员，全部预约及申请人信息 |
| PUT | /bookings/:id/approve | 管理员，提交 `{"status":"approved"}` 或 `{"status":"rejected"}` |
| PUT | /bookings/:id/cancel | 本人或管理员，无请求体 |
| PUT | /bookings/:id/checkin | 本人或管理员，无请求体，需在签到窗口内 |

## 新建会议室

```json
{
  "name": "云杉",
  "location": "A 座 · 3F 301",
  "capacity": 8,
  "equipment": "投影仪、白板",
  "min_advance_time": 15,
  "need_approval": true
}
```

名称必须唯一，容量必须为正。提前量以分钟计，小于 5 时按 5 处理。

## 预约示例

将 room_id 换为实际会议室编号，使用带时区的 RFC 3339 时间，并选取满足提前量的未来时段。

```json
{
  "room_id": 1,
  "title": "交互方案走查",
  "start_time": "2030-06-12T10:00:00+08:00",
  "end_time": "2030-06-12T10:30:00+08:00"
}
```

| 当前状态 | 允许的后续状态 |
| --- | --- |
| pending 待审批 | approved、rejected、cancelled、expired |
| approved 已通过 | checked_in、cancelled、expired |
| checked_in 已签到 | completed |

免审批会议室直接进入 approved。查询预约列表时会更新已结束或超出签到期限的记录。时段占用查询和预约写入会直接判断时间，无需先刷新列表。

## 错误处理

| 业务码 | 处理方式 |
| --- | --- |
| 400 | 检查必填字段、起止时间、提前量和当前预约状态 |
| 401 | 检查登录信息或重新登录 |
| 403 | 核对权限或个人活跃预约上限 |
| 404 | 刷新资源列表，确认编号仍然存在 |
| 409 | 查看会议室是否可用，重新获取占用时段 |
| 500 | 检查后端日志与数据库连接。创建请求的结果不确定时先查列表，再决定是否重试 |
