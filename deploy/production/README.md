# discuss.integ.life deployment

1. 将 Linux binary 安装为 `/usr/local/bin/integ-feedback`。
2. 创建不可登录的 `integ-feedback` 系统用户。
3. 把环境变量写入 root-only 的 `/etc/integ-feedback.env`。
4. 安装 `integ-feedback.service` 到 `/etc/systemd/system/`。
5. 安装 `discuss.caddy` 到 Caddy 的站点配置目录。
6. 将 `discuss.integ.life` 的 proxied A 记录指向生产服务器。
7. 为 `discuss.integ.life/sdk/*` 绑定 Cloudflare Worker；Worker 从
   `https://flyfy1.github.io/integ-feedback/sdk/*` 获取并缓存静态资源。
8. 运行 migration，启动服务，并验证：

```bash
systemctl enable --now integ-feedback
caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile
systemctl reload caddy
curl --fail https://discuss.integ.life/healthz
curl --fail https://discuss.integ.life/sdk/v1/comments.js
```

`ALLOWED_ORIGINS` 必须列出每个实际嵌入 SDK 的主站或子站 origin，不能使用 `*`。

## 当前生产环境（2026-12-23 核对）

Raspberry Pi `songyy-pi`，不是上面的 Docker + Caddy：本机 PostgreSQL 17（库 `integ_feedback`，表属于角色 `integ_feedback`），Cloudflare Tunnel `integ-pi` 直接转到 `127.0.0.1:8385`。**不要在 Pi 上运行 `install-on-host.sh`。**

- 服务环境：`/etc/integ-feedback.env`；登录和通知在 drop-in `integ-feedback.service.d/widget.conf`（本目录 `widget.conf`）和 root-only 的 `/etc/integ-feedback-widget.env`（只有 `INTEG_AUTH_CLIENT_SECRET`）。
- SB Inbox 的密钥由 systemd `LoadCredential` 从 `~songyy/.config/second-brain/notify-secret` 交给服务，不复制。
- integ-auth 的 client `integ-feedback` 登记在 `/etc/integ-auth-notify.env` 的 `INTEG_AUTH_EXTRA_CLIENTS`（和 `integ-notify` 同一个 JSON 数组）。
- 每日评论复查：`integ-feedback-review.timer` + `.service`（本目录，由发布脚本安装），说明见 [docs/comments.md](../../docs/comments.md)。
- 发布：`scripts/deploy-pi.sh`（本机测试、交叉编译、备份数据库和旧程序、执行新 migration、重启、核对版本）。回滚命令由脚本打印；migration 只新增，旧程序可以直接用新表结构。
