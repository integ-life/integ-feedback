package api

import (
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/integ-life/integ-feedback/internal/store"
)

// The hosted widget: one script any registered integ.life site can add (docs/widget.md). A site is recognised by
// its Origin (table project_origins), so the embed line is the same everywhere and carries no key.

//go:embed assets/embed.js
var embedJS string

//go:embed assets/embed-panel.js
var panelJS []byte

const maxWidgetText = 5000

type Widget struct {
	Repo      store.WidgetRepository
	PublicURL string // https://discuss.integ.life
	OAuth     OAuth
	Comments  CommentModerator // the owner's comment list; nil leaves it out
	Stored    func()           // called after a report is stored; must not block
	limits    limiter
}

// Handler serves the widget and the owner's list, and passes everything else to next (the keyed API).
func (g *Widget) Handler(next http.Handler) http.Handler {
	g.limits.salt = make([]byte, 16)
	_, _ = rand.Read(g.limits.salt)
	sum := sha256.Sum256(panelJS)
	version := hex.EncodeToString(sum[:6])
	loader := []byte(strings.ReplaceAll(embedJS, "__PANEL_VERSION__", version))
	script := func(body []byte, cache string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			w.Header().Set("Cache-Control", cache)
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Access-Control-Allow-Origin", "*") // public code; the CDN keeps one copy for all sites
			_, _ = w.Write(body)
		}
	}
	m := http.NewServeMux()
	m.HandleFunc("GET /v1/embed.js", script(loader, "public, max-age=300"))
	m.HandleFunc("GET /v1/embed-panel.js", script(panelJS, "public, max-age=31536000, immutable"))
	m.HandleFunc("GET /v1/widget/session", g.site(g.session))
	m.HandleFunc("POST /v1/widget/feedback", g.site(g.submit))
	m.HandleFunc("POST /v1/widget/logout", g.site(g.logout))
	m.HandleFunc("OPTIONS /v1/widget/", g.site(nil))
	m.HandleFunc("GET /v1/widget/login", g.login)
	m.HandleFunc("GET /oauth/callback", g.callback)
	m.HandleFunc("GET /admin", g.adminPage)
	m.HandleFunc("GET /admin/{id}/image/{n}", g.adminImage)
	m.HandleFunc("POST /admin/{id}/status", g.adminStatus)
	g.commentRoutes(m)
	m.Handle("/", next)
	return m
}

type siteHandler func(w http.ResponseWriter, r *http.Request, project, host string)

// site admits only registered origins, on every method, and lets that one origin send this service's own cookie.
func (g *Widget) site(next siteHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		w.Header().Set("Vary", "Origin")
		w.Header().Set("Cache-Control", "no-store")
		project, err := "", store.ErrForbidden
		if origin != "" {
			project, err = g.Repo.ProjectForOrigin(r.Context(), origin)
		}
		if errors.Is(err, store.ErrForbidden) {
			problem(w, 403, "origin_not_allowed", "This site is not registered")
			return
		}
		if err != nil {
			problem(w, 503, "store_error", "Please retry")
			return
		}
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		if r.Method == http.MethodOptions {
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST")
			w.Header().Set("Access-Control-Max-Age", "600")
			w.WriteHeader(204)
			return
		}
		_, host, _ := strings.Cut(origin, "://")
		next(w, r, project, host)
	}
}

func (g *Widget) session(w http.ResponseWriter, r *http.Request, _, _ string) {
	s, err := g.currentSession(r)
	if err != nil {
		write(w, 200, map[string]any{"signed_in": false})
		return
	}
	write(w, 200, map[string]any{"signed_in": true, "name": s.Name})
}

func (g *Widget) logout(w http.ResponseWriter, r *http.Request, _, _ string) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		_ = g.Repo.DeleteSession(r.Context(), hashToken(c.Value))
	}
	setCookie(w, sessionCookie, "", -1)
	w.WriteHeader(204)
}

type widgetRequest struct {
	Ref       string `json:"ref"`
	Kind      string `json:"kind"`
	Text      string `json:"text"`
	Contact   string `json:"contact"`
	Image     string `json:"image"`
	Anonymous bool   `json:"anonymous"`
	Path      string `json:"path"`
	Item      string `json:"item"`
	Lang      string `json:"lang"`
	Screen    string `json:"screen"`
	Version   string `json:"version"`
	Website   string `json:"website"` // honeypot: a field no person sees
}

var (
	screenPattern = regexp.MustCompile(`^\d{1,5}x\d{1,5}(@\d(\.\d{1,2})?)?$`)
	wordPattern   = regexp.MustCompile(`^[A-Za-z0-9._-]{1,60}$`)
)

func (g *Widget) submit(w http.ResponseWriter, r *http.Request, project, host string) {
	if !g.limits.allow(r, project) {
		problem(w, 429, "rate_limit", "Too many reports. Please retry later.")
		return
	}
	var in widgetRequest
	if !decodeLimit(w, r, &in, 1<<20) {
		problem(w, 400, "invalid_feedback", "Unreadable or too large")
		return
	}
	if in.Website != "" {
		write(w, 201, map[string]string{"id": uuid.NewString()}) // a bot learns nothing
		return
	}
	text := strings.TrimSpace(strings.ReplaceAll(strings.ToValidUTF8(in.Text, ""), "\x00", ""))
	contact := clean(in.Contact, 200)
	if text == "" || utf8.RuneCountInString(text) > maxWidgetText {
		problem(w, 400, "invalid_feedback", "Text of 1-5000 characters is required")
		return
	}
	kind := in.Kind
	if kind != "praise" && kind != "issue" && kind != "idea" {
		kind = "other"
	}
	if _, err := uuid.Parse(in.Ref); err != nil {
		in.Ref = ""
	}
	image, err := normalizeAttachment(in.Image, true) // picking the image and pressing Send is the consent
	if err != nil {
		problem(w, 400, "invalid_attachment", err.Error())
		return
	}
	actor := store.Actor{Name: "Guest"}
	if !in.Anonymous {
		if s, err := g.currentSession(r); err == nil {
			actor = store.Actor{UserID: s.UserID, Name: s.Name, Email: s.Email, Registered: true}
		}
	}
	page := store.PageContext{Site: host, Path: cleanPath(in.Path), Item: clean(in.Item, 120), Browser: browserName(r.UserAgent())}
	if wordPattern.MatchString(in.Lang) {
		page.Lang = in.Lang
	}
	if wordPattern.MatchString(in.Version) {
		page.Version = in.Version
	}
	if screenPattern.MatchString(in.Screen) {
		page.Screen = in.Screen
	}
	f := store.WidgetFeedback{ProjectID: project, Kind: kind, Body: text, Contact: contact, ClientRef: in.Ref, Context: page, Actor: actor}
	if image != nil {
		f.Images = [][]byte{image}
	}
	id, err := g.Repo.CreateWidgetFeedback(r.Context(), f)
	if errors.Is(err, store.ErrAttachmentQuota) {
		problem(w, 429, "attachment_quota", "Image storage is full. Please send without the image.")
		return
	}
	if err != nil {
		problem(w, 500, "store_error", "Could not save feedback")
		return
	}
	if g.Stored != nil {
		g.Stored()
	}
	write(w, 201, map[string]string{"id": id})
}

// clean makes one line of at most max characters without control characters.
func clean(v string, max int) string {
	v = strings.Join(strings.Fields(strings.Map(func(c rune) rune {
		if unicode.IsControl(c) || unicode.Is(unicode.Cf, c) {
			return ' '
		}
		return c
	}, strings.ToValidUTF8(v, ""))), " ")
	if r := []rune(v); len(r) > max {
		v = string(r[:max])
	}
	return v
}

// cleanPath keeps the path only: whatever the page sent, no query string and no fragment is stored.
func cleanPath(v string) string {
	if i := strings.IndexAny(v, "?#"); i >= 0 {
		v = v[:i]
	}
	if v = clean(v, 120); !strings.HasPrefix(v, "/") {
		return "/"
	}
	return v
}

var browsers = []struct{ mark, name string }{
	{"MicroMessenger/", "WeChat"}, {"Edg/", "Edge"}, {"EdgA/", "Edge"}, {"OPR/", "Opera"}, {"SamsungBrowser/", "Samsung Internet"},
	{"Firefox/", "Firefox"}, {"FxiOS/", "Firefox"}, {"CriOS/", "Chrome"}, {"Chrome/", "Chrome"}, {"Version/", "Safari"},
}

// browserName reduces a user agent to "Chrome 142, macOS": enough to reproduce a problem, no fingerprint.
func browserName(ua string) string {
	name := "Other browser"
	for _, b := range browsers {
		if _, rest, ok := strings.Cut(ua, b.mark); ok {
			end := strings.IndexFunc(rest, func(c rune) bool { return c < '0' || c > '9' })
			if end < 0 {
				end = len(rest)
			}
			name = strings.TrimSpace(b.name + " " + rest[:min(end, 4)])
			break
		}
	}
	for _, os := range [][2]string{{"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Android", "Android"}, {"Windows", "Windows"}, {"CrOS", "ChromeOS"}, {"Mac OS X", "macOS"}, {"Linux", "Linux"}} {
		if strings.Contains(ua, os[0]) {
			return name + ", " + os[1]
		}
	}
	return name
}

// limiter is deliberately loose: 20 reports per visitor and 200 per site in ten minutes. A visitor is a salted hash
// of a shortened address, kept in memory for the window only.
type limiter struct {
	mu    sync.Mutex
	salt  []byte
	since time.Time
	count map[string]int
}

func (l *limiter) allow(r *http.Request, project string) bool {
	sum := sha256.Sum256(append(append([]byte{}, l.salt...), shortAddress(r)...))
	visitor := string(sum[:8])
	l.mu.Lock()
	defer l.mu.Unlock()
	if time.Since(l.since) > 10*time.Minute {
		l.since, l.count = time.Now(), map[string]int{}
	}
	if l.count[visitor] >= 20 || l.count["site:"+project] >= 200 {
		return false
	}
	l.count[visitor]++
	l.count["site:"+project]++
	return true
}

// shortAddress is the visitor's /24 or /48. The service listens on loopback behind the tunnel, so the header is Cloudflare's.
func shortAddress(r *http.Request) string {
	ip := net.ParseIP(r.Header.Get("CF-Connecting-IP"))
	if ip == nil {
		return "unknown"
	}
	if v4 := ip.To4(); v4 != nil {
		return v4.Mask(net.CIDRMask(24, 32)).String()
	}
	return ip.Mask(net.CIDRMask(48, 128)).String()
}
