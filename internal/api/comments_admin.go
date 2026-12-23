package api

import (
	"context"
	"html/template"
	"net/http"
	"net/url"
	"time"

	"github.com/integ-life/integ-feedback/internal/inbox"
	"github.com/integ-life/integ-feedback/internal/moderate"
	"github.com/integ-life/integ-feedback/internal/store"
)

// The owner's list of public comments (docs/comments.md): same access rule and same-origin check as the feedback list.

type CommentModerator interface {
	ListCommentRecords(ctx context.Context, f store.CommentFilter) ([]store.CommentRecord, error)
	CommentCounts(ctx context.Context) ([]store.CommentCount, error)
	DecideComment(ctx context.Context, id string, hide bool) error
}

func (g *Widget) commentRoutes(m *http.ServeMux) {
	if g.Comments == nil {
		return
	}
	m.HandleFunc("GET /admin/comments", g.commentsPage)
	m.HandleFunc("POST /admin/comments/{id}/decision", g.commentDecision)
}

var commentStates = []struct{ Key, Name string }{{"", "全部"}, {"visible", "显示中"}, {"hidden", "已隐藏"}, {"ok", "已标为正常"}}

func commentsURL(site, state string) string {
	q := url.Values{}
	if site != "" {
		q.Set("site", site)
	}
	if state != "" {
		q.Set("state", state)
	}
	if len(q) == 0 {
		return "/admin/comments"
	}
	return "/admin/comments?" + q.Encode()
}

// status says in one line what happened to a comment and what will happen next.
func commentStatus(c store.CommentRecord) string {
	switch {
	case c.HiddenAt != nil && c.HiddenBy == store.HiddenByOwner:
		return "你隐藏的，会一直保留"
	case c.HiddenAt != nil:
		by := "规则"
		if c.HiddenBy == store.HiddenByModel {
			by = "模型"
		}
		return "已自动隐藏（" + by + "：" + moderate.ReasonLabel(c.HiddenReason) + "），" + c.HiddenAt.Add(30*24*time.Hour).In(singapore).Format("2006-01-02") + " 后删除"
	case c.Decision == "ok":
		return "你标为正常，不会被自动隐藏"
	case c.ReviewedAt != nil:
		return "已复查，正常"
	}
	return "等待每日复查"
}

var commentsTemplate = template.Must(template.New("comments").Funcs(template.FuncMap{
	"when": func(t time.Time) string { return t.In(singapore).Format("2006-01-02 15:04") }, "status": commentStatus, "to": commentsURL,
	"page": func(c store.CommentRecord) string { return inbox.PageURL(c.Origin, c.Project, c.Resource) },
}).Parse(`<!doctype html><html lang="zh"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>网站评论</title>
<style nonce="{{.Nonce}}">` + adminCSS + `form{display:flex;flex-wrap:wrap;gap:.4rem}.off{border-style:dashed}</style>
<h1>网站评论</h1>
<nav aria-label="类型"><a href="/admin">反馈</a><a href="/admin/comments" aria-current="page">评论</a></nav>
<nav aria-label="站点"><a href="{{to "" .State}}"{{if not .Site}} aria-current="page"{{end}}>全部</a>{{range .Projects}}<a href="{{to .Slug $.State}}"{{if eq .Slug $.Site}} aria-current="page"{{end}}>{{.Name}} {{.Total}}{{if .Hidden}}（隐藏 {{.Hidden}}）{{end}}</a>{{end}}</nav>
<nav aria-label="状态">{{range .States}}<a href="{{to $.Site .Key}}"{{if eq .Key $.State}} aria-current="page"{{end}}>{{.Name}}</a>{{end}}</nav>
<p><small>内容由外部访客填写。自动隐藏的 30 天后删除；你处理过的不再自动改动。最多显示最近 200 条。</small></p>
{{range .Comments}}<article id="c-{{.ID}}"{{if .HiddenAt}} class="off"{{end}}><header><b>{{or .AuthorName "游客"}}</b><span>{{.ProjectName}}</span><small>{{when .CreatedAt}}</small></header>
<div class="text">{{.Body}}</div>
<dl><dt>状态</dt><dd>{{status .}}</dd><dt>页面</dt><dd>{{with page .}}<a href="{{.}}" rel="noreferrer">{{.}}</a>{{else}}{{.Resource}}{{end}}</dd>{{if .UserID}}<dt>身份</dt><dd>登录用户</dd>{{end}}{{with .AuthorEmail}}<dt>邮箱（不公开）</dt><dd>{{.}}</dd>{{end}}</dl>
<form method="post" action="/admin/comments/{{.ID}}/decision"><input type="hidden" name="site" value="{{$.Site}}"><input type="hidden" name="state" value="{{$.State}}">{{if .HiddenAt}}<button name="do" value="show">恢复</button>{{else}}<button name="do" value="hide">隐藏</button>{{if ne .Decision "ok"}}<button name="do" value="show">标为正常</button>{{end}}{{end}}</form></article>
{{else}}<p>没有符合条件的评论。</p>{{end}}</html>`))

func (g *Widget) commentsPage(w http.ResponseWriter, r *http.Request) {
	if !g.admin(w, r) {
		return
	}
	data := struct {
		Nonce, Site, State string
		States             any
		Projects           []store.CommentCount
		Comments           []store.CommentRecord
	}{Nonce: randomToken(), Site: r.URL.Query().Get("site"), State: r.URL.Query().Get("state"), States: commentStates}
	var err error
	if data.Projects, err = g.Comments.CommentCounts(r.Context()); err == nil {
		data.Comments, err = g.Comments.ListCommentRecords(r.Context(), store.CommentFilter{Project: data.Site, State: data.State, Limit: 200})
	}
	if err != nil {
		http.Error(w, "暂时读不到，请刷新", 503)
		return
	}
	pageHeaders(w, "style-src 'nonce-"+data.Nonce+"'")
	_ = commentsTemplate.Execute(w, data)
}

func (g *Widget) commentDecision(w http.ResponseWriter, r *http.Request) {
	if !g.sameOrigin(w, r) || !g.admin(w, r) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	do := r.PostFormValue("do")
	if do != "hide" && do != "show" {
		http.Error(w, "没有改成，请返回重试", 400)
		return
	}
	if err := g.Comments.DecideComment(r.Context(), r.PathValue("id"), do == "hide"); err != nil {
		http.Error(w, "没有改成，请返回重试", 400)
		return
	}
	http.Redirect(w, r, commentsURL(r.PostFormValue("site"), r.PostFormValue("state")), http.StatusSeeOther)
}
