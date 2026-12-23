package api

import (
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/integ-life/integ-feedback/internal/inbox"
	"github.com/integ-life/integ-feedback/internal/store"
)

// The owner's list. Everything shown is visitor text: html/template escapes it and nothing becomes a link.

var singapore = time.FixedZone("SGT", 8*3600)

const adminCSS = `:root{color-scheme:light dark;--line:#8885;--soft:#8881}
body{font:16px/1.6 system-ui,sans-serif;max-width:46rem;margin:0 auto;padding:1.25rem}
h1{font-size:1.35rem;margin:0 0 .75rem}nav{display:flex;flex-wrap:wrap;gap:.4rem;margin-bottom:.6rem}
nav a,button{font:inherit;font-size:.92rem;color:inherit;text-decoration:none;border:1px solid var(--line);border-radius:8px;padding:.35rem .75rem;background:none;cursor:pointer}
nav a[aria-current]{background:CanvasText;color:Canvas}
article{border:1px solid var(--line);border-radius:12px;padding:1rem;margin:1rem 0}article:target{outline:2px solid #3b82f6}
header{display:flex;flex-wrap:wrap;gap:.25rem .75rem;align-items:baseline}header b{font-size:1.02rem}small,dl{color:GrayText;font-size:.86rem}
.text{white-space:pre-wrap;overflow-wrap:anywhere;margin:.7rem 0;max-height:28rem;overflow:auto}
dl{display:grid;grid-template-columns:auto 1fr;gap:.1rem .75rem;margin:.6rem 0}dt{white-space:nowrap}dd{margin:0;overflow-wrap:anywhere}
.reply{color:CanvasText;font-weight:600}img{max-width:100%;max-height:22rem;border:1px solid var(--line);border-radius:8px}
`

var adminTemplate = template.Must(template.New("admin").Funcs(template.FuncMap{
	"kind":  inbox.KindLabel,
	"when":  func(t time.Time) string { return t.In(singapore).Format("2006-01-02 15:04") },
	"times": func(n int) []int { return make([]int, n) },
}).Parse(`<!doctype html><html lang="zh"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>网站反馈</title>
<style nonce="{{.Nonce}}">
` + adminCSS + `</style>
<h1>网站反馈</h1>
{{if .Comments}}<nav aria-label="类型"><a href="/admin" aria-current="page">反馈</a><a href="/admin/comments">评论</a></nav>
{{end}}<nav aria-label="站点"><a href="/admin{{if .Handled}}?handled=1{{end}}"{{if not .Site}} aria-current="page"{{end}}>全部</a>{{range .Projects}}<a href="/admin?site={{.Slug}}{{if $.Handled}}&amp;handled=1{{end}}"{{if eq .Slug $.Site}} aria-current="page"{{end}}>{{.Name}}{{if .Open}} {{.Open}}{{end}}</a>{{end}}</nav>
<nav aria-label="状态"><a href="/admin{{if .Site}}?site={{.Site}}{{end}}"{{if not .Handled}} aria-current="page"{{end}}>未处理</a><a href="/admin?handled=1{{if .Site}}&amp;site={{.Site}}{{end}}"{{if .Handled}} aria-current="page"{{end}}>已处理</a></nav>
<p><small>内容由外部访客填写。截图保留 30 天。最多显示最近 200 条。</small></p>
{{range .Reports}}{{$id := .ID}}<article id="fb-{{.ID}}"><header><b>{{kind .Kind}}</b><span>{{.ProjectName}}{{with .Context.Item}} · {{.}}{{end}}</span><small>{{when .CreatedAt}}</small></header>
<div class="text">{{.Body}}</div>
{{range $n, $_ := times .Images}}<img src="/admin/{{$id}}/image/{{$n}}" alt="访客附的截图" loading="lazy">{{end}}
<dl>{{if .UserID}}<dt>登录用户</dt><dd class="reply">{{if ne .AuthorName .AuthorEmail}}{{.AuthorName}} {{end}}{{.AuthorEmail}}</dd>{{else if .AuthorEmail}}<dt>访客填的邮箱</dt><dd class="reply">{{.AuthorEmail}}</dd>{{end}}
{{with .Contact}}<dt>联系方式</dt><dd class="reply">{{.}}</dd>{{end}}
<dt>页面</dt><dd>{{.Context.Site}}{{.Resource}}</dd>
{{if .Context.Browser}}<dt>环境</dt><dd>{{.Context.Browser}} · {{.Context.Screen}} · {{.Context.Lang}} · {{.Context.Version}}</dd>{{end}}</dl>
<form method="post" action="/admin/{{.ID}}/status"><input type="hidden" name="site" value="{{$.Site}}">{{if $.Handled}}<button name="handled" value="0">改回未处理</button>{{else}}<button name="handled" value="1">标记已处理</button>{{end}}</form></article>
{{else}}<p>{{if .Handled}}还没有已处理的反馈。{{else}}没有未处理的反馈。{{end}}</p>{{end}}</html>`))

// admin lets only an integ-auth admin through; everyone else gets the sign-in page or a refusal.
func (g *Widget) admin(w http.ResponseWriter, r *http.Request) bool {
	s, err := g.currentSession(r)
	if err == nil && s.Admin {
		return true
	}
	login := "/v1/widget/login?next=admin&lang=zh"
	if strings.HasPrefix(r.URL.Path, "/admin/comments") {
		login = "/v1/widget/login?next=comments&lang=zh"
	}
	if err == nil {
		pageHeaders(w, "style-src 'none'")
		w.WriteHeader(403)
		_, _ = w.Write([]byte(`<!doctype html><meta charset="utf-8"><title>网站反馈</title><p>这个页面只对站长开放。<a href="` + template.HTMLEscapeString(login) + `">用站长账户登录</a></p>`))
		return false
	}
	http.Redirect(w, r, login, http.StatusSeeOther)
	return false
}

func (g *Widget) adminPage(w http.ResponseWriter, r *http.Request) {
	if !g.admin(w, r) {
		return
	}
	data := struct {
		Nonce, Site string
		Handled     bool
		Comments    bool // the comments list exists
		Projects    []store.ProjectCount
		Reports     []store.Report
	}{Nonce: randomToken(), Site: r.URL.Query().Get("site"), Handled: r.URL.Query().Get("handled") == "1", Comments: g.Comments != nil}
	var err error
	if data.Projects, err = g.Repo.ProjectCounts(r.Context()); err == nil {
		data.Reports, err = g.Repo.ListReports(r.Context(), data.Site, data.Handled, 200)
	}
	if err != nil {
		http.Error(w, "暂时读不到，请刷新", 503)
		return
	}
	pageHeaders(w, "img-src 'self'; style-src 'nonce-"+data.Nonce+"'")
	_ = adminTemplate.Execute(w, data)
}

// sameOrigin guards every write. Sibling subdomains are same-site and would carry the cookie, so the origin must be
// this one exactly.
func (g *Widget) sameOrigin(w http.ResponseWriter, r *http.Request) bool {
	if r.Header.Get("Origin") != g.PublicURL {
		http.Error(w, "forbidden", 403)
		return false
	}
	return true
}

func (g *Widget) adminStatus(w http.ResponseWriter, r *http.Request) {
	if !g.sameOrigin(w, r) || !g.admin(w, r) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	handled := r.PostFormValue("handled") == "1"
	if err := g.Repo.SetHandled(r.Context(), r.PathValue("id"), handled); err != nil {
		http.Error(w, "没有改成，请返回重试", 400)
		return
	}
	to := "/admin?site=" + template.URLQueryEscaper(r.PostFormValue("site"))
	if !handled {
		to += "&handled=1"
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
}

func (g *Widget) adminImage(w http.ResponseWriter, r *http.Request) {
	if !g.admin(w, r) {
		return
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n < 0 || n > 3 {
		http.NotFound(w, r)
		return
	}
	image, err := g.Repo.ReportImage(r.Context(), r.PathValue("id"), n)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	_, _ = w.Write(image)
}
