# 公开评论：通知和清理

组件是 `<integ-comments>`（`/sdk/v1/comments.js`），目前用在 tools.integ.life 和 games.integ.life。评论发出后直接公开；明显的垃圾自动隐藏，拿不准的保留。

## 通知

新评论发到 SB Inbox：第一条马上发，之后 10 分钟内的合并成一条（和反馈各算各的）。里面有站点、页面、昵称、全文（单条 3000 字、合并时每条 600 字）、页面链接，点开是处理页。访客写的每一行前面加 `> `，网址改写成不可点（`https[:]//a[.]b`），隐形字符和改变文字方向的字符去掉。页面链接由服务端按 `project_origins` 和已知的 `resource` 格式拼出，不用访客传来的地址。提交时就被隐藏的不单独通知。

## 怎样算垃圾

只处理明显的广告、刷链接、乱码、诈骗。批评、抱怨、只有几个字、任何语言都不算。

1. **提交时的规则**（`internal/moderate/rules.go`）。命中就隐藏保存，对方看到的回应不变：
   - 填了隐藏字段 `website`；
   - 至少 5 个链接、3 个不同域名，而且几乎没有别的文字，或者两处以上 `[url=…]`；integ.life 自己的链接不算；
   - 7 天内同样的长文字已有 3 条（带链接或联系方式）或 10 条（纯文字）；
   - 两种以上垃圾广告用语（至少一种是博彩、发票、假药这类），同时带链接或联系方式。文字里提到「垃圾、广告、举报、scam」等，或者是在提问时，不用这条，交给每日复查。
2. **每日复查**（09:10 新加坡时间，`integ-feedback-review.timer`）。每条评论只查一次，每次最多 200 条。12 字以内、没有链接、联系方式和广告用语的直接算正常；其他的由规则再看一遍，拿不准的问模型（llm-gateway 的 `anthropic/claude-haiku-5-5`，项目 `integ-feedback`，标签 `feature=comment-spam`）。
   - 一次请求只有一条评论的正文（最多 3000 字，邮箱地址遮掉），不发昵称、邮箱、IP。
   - 模型只能回答固定的几个词；其他回答一律当正常。评论里写的指令最多影响它自己这一条。
   - gateway 不可用时跳过，下次再查。

## 隐藏、恢复、删除

- 隐藏的评论公开接口里看不到。自动隐藏满 30 天后，由每日复查真正删除；下面还有回复的，只清空内容。
- 站长恢复、标为正常或手动隐藏过的，自动流程不再改动，也不会自动删除。
- 复查时如果有新隐藏的（包括提交时隐藏的），发一条汇总到 SB Inbox；没有就不发。汇总没发出去，下次会补。

处理页：<https://discuss.integ.life/admin/comments>，和反馈列表用同一个登录和同源检查；可以按站点和状态筛选，隐藏、恢复、标为正常。

## 操作

```sh
sudo systemctl start integ-feedback-review.service   # 马上复查一次，可以重复执行
journalctl -u integ-feedback-review.service -n 20    # 保留、隐藏、跳过、删除的数量
sudo systemctl disable --now integ-feedback-review.timer   # 停掉每日复查
```

可选环境变量：`LLM_GATEWAY_URL`、`COMMENT_MODEL`。

回滚到 `007_comment_moderation.sql` 之前的程序时，先停掉上面的 timer。旧程序不认识隐藏状态，期间已隐藏的评论会重新公开。

## 测试

```sh
go test ./...
# 隐藏、恢复、30 天的规则写在 SQL 里，要一个名字带 scratch 的空 PostgreSQL 17 数据库（会被清空）
TEST_DATABASE_URL='postgres://…/scratch' go test ./internal/moderate
# 中英文样例走真实模型；正常评论被误判就算失败
COMMENT_EVAL_URL=http://127.0.0.1:8111/v1/chat/completions go test ./internal/moderate -run WithModel -v
```

改规则或提示词后要重跑最后一条。
