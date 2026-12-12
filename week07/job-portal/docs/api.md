# HTTP 接口

统一前缀 /api/v1。除注册、登录外均带 `Authorization: Bearer <token>`，凭证有效期 24 小时。JSON 成功响应为 200。列表支持 page（默认 1）、size（默认 20，上限 100），按 ID 倒序，结构为 `{"page":1,"size":20,"items":[]}`。路径 j 为岗位 ID，a 为投递 ID，均为正整数。

|权限|方法和路径|请求 → 响应|
|---|---|---|
|公开|POST /auth/register|email、password（8–72 字节）、role（student 或 hr）→ token、role|
|公开|POST /auth/login|email、password → token、role|
|学生|POST /student/resume/file|multipart/form-data 的 file，PDF 或 DOCX ≤10 MiB → 简历字段|
|学生|GET /student/resume|返回 draft、current、version，无数据时为 null|
|学生|PUT /student/resume|完整简历字段，Name 必填 → version|
|学生|GET /jobs|开放岗位列表|
|学生|GET /jobs/{j}|开放岗位详情|
|学生|POST /jobs/{j}/applications|无正文 → id|
|学生|GET /student/applications|列表含 id、job_id、title、company、created_at、status、version_id|
|HR|GET /hr/jobs|本人岗位列表，另含 open 与投递数 count|
|HR|POST /hr/jobs|岗位字段 → 岗位记录，初始 open 为 false|
|HR|PATCH /hr/jobs/{j}|替换全部岗位文本字段 → 岗位记录|
|HR|PATCH /hr/jobs/{j}/status|布尔 open → 岗位记录|
|HR|DELETE /hr/jobs/{j}|无正文 → 被删除的岗位记录|
|HR|GET /hr/jobs/{j}/applications|列表含 id、name、version_id、created_at、status|
|HR|GET /hr/jobs/{j}/applications/{a}|id、student_id、job_id、status、created_at、version_id、profile|
|HR|POST /hr/jobs/{j}/applications/{a}/analysis|无正文 → SSE|
|HR|GET /hr/jobs/{j}/applications/{a}/analysis|status（null、running、done、failed）及 result（未成功时为 null）|

岗位文本字段为 title、company（两者必填）、location、description、requirements。岗位记录另有 id、hr_id、open，学生接口隐藏 hr_id。简历字段区分大小写。

## 示例

```http
PUT /api/v1/student/resume HTTP/1.1
Authorization: Bearer <token>
Content-Type: application/json

{"Name":"林小禾","Contact":"lin@example.invalid","Education":"软件工程本科","Experience":"校内活动平台","Skills":"Vue"}
```
```json
{"version":12}
```

POST 分析使用 fetch 流式读取 text/event-stream，空行分隔消息。已有结果只发 result。最后一条也可能为 error，data 包含 message 或空对象，可重新 GET 查询后重试。

```text
event: start
data: {}

event: running
data: {}

event: result
data: {"score":86,"highlights":["有 Vue 项目实践"],"gaps":["缺少性能测试经验"],"questions":["如何优化首屏加载？"]}
```

## 错误

示例 `{"code":409,"message":"请先确认并保存简历"}`。400 为参数或解析错误，401 为未登录、过期或账号密码错误，403 为角色不符，404 为资源不存在或无归属，409 为重复注册、重复投递、无法删除、未确认简历、已下架或分析进行中，413 为体积超限，415 为不支持的文件类型，503 为依赖或后端不可用。SSE 开始后的错误通过流内事件报告。
