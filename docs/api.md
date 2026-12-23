# HTTP API

生产 Base URL：`https://discuss.integ.life`。

除了反馈组件的接口（`/v1/embed*.js`、`/v1/widget/*`，按来源识别网站，见 [widget.md](widget.md)），所有 `/v1/*` 请求必须带 `X-Project-Key`。登录用户另带 `Authorization: Bearer <integ-auth access token>`。JSON 错误格式为 `{"error":{"code":"...","message":"..."}}`。

| Method | Path | 用途 |
|---|---|---|
| GET | `/v1/comments?resource=...&limit=30&after=...` | 获取线程 |
| POST | `/v1/comments` | 发表评论或回复 |
| DELETE | `/v1/comments/{id}` | 登录用户删除自己的评论 |
| POST | `/v1/feedback` | 提交反馈 |

发表评论：

```json
{"resource":"/blog/a","body":"正文","parent_id":"","guest_name":"可选","guest_email":"可选且私密"}
```

提交反馈：

```json
{"resource":"/settings","kind":"issue","body":"保存后没有提示","guest_name":"","guest_email":""}
```

可选字段 `website` 是隐藏字段，只有机器人会填。明显是垃圾的评论照样返回 201，但不会出现在线程里（见 [comments.md](comments.md)）。

`resource` 是宿主站自行定义的稳定内容标识（建议 pathname 或业务实体 URN），最大 500 字符。正文最大 10,000 字符。

## Image reports

`POST /v1/feedback` may include `image_base64` or `images_base64` (up to four images) (JPEG, at most 512 KiB and 1280
pixels per edge) and `attachment_consent: true`. Responses include `id` and
`has_attachment` and `attachment_count`, never image bytes. `GET /v1/feedback/capabilities` requires
the project key. `GET /v1/feedback/client.js` serves the public shared SDK
without a key. See [shared image feedback](image-reports.md) for integration,
privacy, quotas, retention and internal export.
