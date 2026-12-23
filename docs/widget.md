# 给网站加反馈按钮

任何登记过的 integ.life 网站加一行就能收反馈。不需要 key，也不依赖框架；脚本加载失败时页面照常，只是没有按钮。

## 1. 登记网站（每个站一次）

在 Pi 上执行。`project` 是列表页里的一个分类，一个站一个：

```sh
sudo -u postgres psql -d integ_feedback <<'SQL'
SET ROLE integ_feedback;
INSERT INTO projects(slug,name) VALUES ('smash','Glass Smash') ON CONFLICT DO NOTHING;
INSERT INTO project_origins(origin,project_id) SELECT 'https://smash.integ.life',id FROM projects WHERE slug='smash';
SQL
```

立即生效，不用重启。没登记的来源一律 403。要停掉某个站，删掉它在 `project_origins` 的那一行。

## 2. 在网页里加一行

```html
<script async src="https://discuss.integ.life/v1/embed.js"></script>
```

默认把按钮放在最后一个 `<footer>` 里；页面没有 `<footer>` 就放在右下角。可选属性：

| 属性 | 作用 |
|---|---|
| `data-placement="corner"` | 固定在右下角 |
| `data-placement="manual"` | 不自动放，由网站决定位置（见下） |
| `data-item="Glass Smash"` | 工具或游戏名；不写就用网页标题 |
| `data-lang` / `data-theme` | 不写就跟随 `<html lang>` 和 `data-integ-theme` / 系统深浅色 |

**位置要求**：不滚动、最多点一次菜单就能看到「反馈 / Feedback」这几个字。

用自己的按钮打开（现在各站都这样做，脚本在第一次点按时才加载）：

```js
await IntegFeedback.open({ item: 'Merge 2048', lang: 'zh', theme: 'dark', onOpen() {}, onClose() {} });
```

| 选项 | 作用 |
|---|---|
| `item` | 工具或游戏名；不写就用网页标题 |
| `path` | 代替网页地址里的路径。地址或标题里有短链后缀、作品编号、人名这类内容时，`path` 和 `item` 都要写成固定的词 |
| `version` | 站点版本；不写就读 `/build-version.json` |

## 哪些站接了（2026-12-23）

| 网站 | 按钮在哪里 | 代码 | 上线方式 |
|---|---|---|---|
| tools | 顶栏；工具下方另有一处 | flyfy1/integ-tools `src/feedback.ts` | push 后 Actions 自动 |
| games | 首页和游戏顶栏、暂停面板、部分结算处 | flyfy1/integ-games `src/feedback.ts` | push 后 Actions 自动 |
| 36 个 toy（名单在下面） | 「更多」菜单最下面 | 各仓库 `src/feedback.ts`、`src/components/MorePanel.tsx`，由 toys-tools 的 `sync.sh` 同步 | push 后 Actions 自动 |
| lab | 顶栏 | integ-life/integ-lab `feedback-bar.js` | push 后 Actions 自动 |
| snake | 菜单页顶栏（对局中没有） | integ-life/snake-arena `web/feedback-bar.js` | 交叉编译后换 Pi 上的二进制 |
| story | 顶栏 | integ-life/integ-story `web/feedback-bar.js` | `scripts/deploy.sh` |
| fitness | 首页、画廊、作品页顶栏（游玩画面没有） | flyfy1/fitness-pair `apps/arcade/src/feedback-bar.js` | `apps/arcade/deploy/pi/deploy.py` |
| chess | 每页顶栏 | integ-life/chess `frontend/src/FeedbackAction.tsx` | `cd frontend && npm run deploy` |
| lang | 每页顶栏（静态阅读页没有） | integ-life/lingulet `frontend/src/app/FeedbackAction.tsx`、`openFeedback.ts` | `scripts/release-frontend.sh` |
| go | 首页、落地页、「我的链接」、统计页顶栏（跳转、预览、停用说明、举报、隐私页没有） | integ-life/short-url `static/go/feedback.js` | 在 Pi 上跑 `scripts/deploy.sh` |
| 3d | 页头右侧 | integ-life/3d-integ-life `web/js/feedback.js` | 交叉编译后换 Pi 上的二进制 |

toy：smash、charge、void、pop、knock、purr、squish、scratch、peel、twirl、yoink、silk、crunch、pour、scoop、boom、zip、stamp、chop、skip、pan、roll、clack、snip、stack、sweep、hop、fog、fan、split、thread、knot、sneak、cart、kick、pack。

还没接：

| 网站 | 原因 |
|---|---|
| chinese-chess | 主工作区在 `feat/wasm-engine-play` 分支，有没提交的改动 |
| elements | 主工作区有没提交的改动和一个没推送的提交 |
| 门户、knowledge、blog、chat 等应用、后台和接口类网站 | 不是公开的工具、游戏或学习站，不在这次范围内 |

新接一个站：用 `<integ-family-bar>` 的可以直接拷 lab 的 `feedback-bar.js`，再调用 `addFeedback(bar, { lang, item })`；用 React `FamilyBar` 的把 chess 的 `FeedbackAction` 传给 `actions`；没有共用顶栏的看 3d。

顶栏在手机上最多放两个站内按钮，第三个会被收进「⋯」。

也可以放一个 `<integ-feedback item="JSON Formatter" lang="zh"></integ-feedback>`，脚本会在那里画出按钮。

`onClose` 在面板消失后只执行一次，不论怎么关的。打不开时 `open()` 会 reject。

**游戏要注意**：打开前先暂停，`onClose` 里只恢复原本在运行的游戏。面板开着时，脚本会在 `window` 捕获阶段拦下按键；如果游戏自己也在 `window` 捕获阶段监听按键，而且比这个脚本早，就要像 integ-games 的 `guardKeys()` 那样在最前面装一个。

## 面板做什么

- 支持英、中、西、印地、阿拉伯（从右到左）、日、印尼、法语。只有文字必填。
- 按钮脚本约 6 KB；面板在第一次点开时才下载，图片处理代码在选图时才下载。
- 用浏览器自带的模态 `<dialog>` 加 Shadow DOM：样式互不影响，会显示在全屏游戏上面，Esc 或返回键可以关闭。
- 发送失败时文字还在；同一条重试不会重复入库（`ref`）。没发出的文字存在本页的 `sessionStorage`。

## 登录

「用 Integ.Life 登录」打开新窗口，走 integ-auth 的 Authorization Code + PKCE，client 是 `integ-feedback`，由服务端换取身份。浏览器只拿到 discuss.integ.life 自己的 `__Host-` HttpOnly cookie（30 天），拿不到中心 access token。integ.life 的子域之间是 same-site，所以面板的请求会带上它；只有登记过的来源能读到回应，而且只读得到「是否登录」和名字。

## 存什么

文字、类型、联系方式、截图（重新编码，30 天后删除），以及站点、页面路径、名称、界面语言、浏览器和系统（例如 `Chrome 142, macOS`）、窗口大小、站点版本。不存 IP、完整 user agent、查询参数。登录后另存用户 id、名字和邮箱。

防垃圾：隐藏字段（填了就假装成功）、正文 5000 字、请求 1 MB、同一网段 10 分钟 20 条、同一站点 10 分钟 200 条。频率计数只在内存里，用加盐哈希。

## 站长怎么看

- 列表：<https://discuss.integ.life/admin>，只有 integ-auth 的 admin 角色能打开；可以按站点筛选、标记已处理。
- 通知：发到 SB Inbox（分类「消息」）。第一条马上发，之后 10 分钟内的合并成一条。SB 不通时会一直重试，不会丢。通知把访客写的每一行都加上 `> `，并注明是外部访客写的。旧的 `/v1/feedback` 报告（例如元件识别的 Debug 报告）也会通知。

## 改脚本

`internal/api/assets/embed.js` 会被 Cloudflare 和浏览器缓存最多 4 小时，所以改动要兼容；面板 `embed-panel.js` 的地址带内容哈希，新的按钮脚本生效后就用新面板。
