package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/integ-life/integ-feedback/internal/store"
)

const testSite = "https://tools.integ.life"

type fakeWidgetRepo struct {
	saved    []store.WidgetFeedback
	sessions map[string]store.Session
	reports  []store.Report
	handled  map[string]bool
}

func (f *fakeWidgetRepo) ProjectForOrigin(_ context.Context, origin string) (string, error) {
	if origin != testSite {
		return "", store.ErrForbidden
	}
	return "tools", nil
}
func (f *fakeWidgetRepo) CreateWidgetFeedback(_ context.Context, in store.WidgetFeedback) (string, error) {
	f.saved = append(f.saved, in)
	return "id-1", nil
}
func (f *fakeWidgetRepo) CreateSession(_ context.Context, hash string, s store.Session, _, _ time.Time) error {
	f.sessions[hash] = s
	return nil
}
func (f *fakeWidgetRepo) SessionFor(_ context.Context, hash string) (store.Session, error) {
	s, ok := f.sessions[hash]
	if !ok {
		return s, store.ErrNotFound
	}
	return s, nil
}
func (f *fakeWidgetRepo) DeleteSession(_ context.Context, hash string) error {
	delete(f.sessions, hash)
	return nil
}
func (f *fakeWidgetRepo) ListReports(context.Context, string, bool, int) ([]store.Report, error) {
	return f.reports, nil
}
func (f *fakeWidgetRepo) ProjectCounts(context.Context) ([]store.ProjectCount, error) {
	return []store.ProjectCount{{Slug: "tools", Name: "Integ Tools", Open: 1}}, nil
}
func (f *fakeWidgetRepo) SetHandled(_ context.Context, id string, handled bool) error {
	f.handled[id] = handled
	return nil
}
func (f *fakeWidgetRepo) ReportImage(context.Context, string, int) ([]byte, error) {
	return nil, store.ErrNotFound
}

func newWidget(oauth OAuth) (*fakeWidgetRepo, http.Handler) {
	repo := &fakeWidgetRepo{sessions: map[string]store.Session{}, handled: map[string]bool{}}
	g := &Widget{Repo: repo, PublicURL: "https://discuss.integ.life", OAuth: oauth}
	return repo, g.Handler(http.NotFoundHandler())
}

func call(h http.Handler, method, path, origin, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if strings.HasPrefix(path, "/admin/") {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	req.Header.Set("CF-Connecting-IP", "203.0.113.9")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/142.0.0.0 Safari/537.36")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func TestAnonymousReportIsStoredWithCleanContext(t *testing.T) {
	repo, h := newWidget(OAuth{})
	rr := call(h, "POST", "/v1/widget/feedback", testSite, `{"text":" Nice ","kind":"praise","contact":"wx: ada\n> x","path":"/en/jwt/?token=SECRET#frag","item":"JWT\u202e Decoder","lang":"en","screen":"375x667@2","version":"git-abc","anonymous":true}`)
	if rr.Code != 201 || len(repo.saved) != 1 {
		t.Fatalf("status=%d %s", rr.Code, rr.Body)
	}
	got := repo.saved[0]
	want := store.PageContext{Site: "tools.integ.life", Path: "/en/jwt/", Item: "JWT Decoder", Lang: "en", Browser: "Chrome 142, macOS", Screen: "375x667@2", Version: "git-abc"}
	if got.Context != want || got.Body != "Nice" || got.Kind != "praise" || got.Contact != "wx: ada > x" || got.Actor.Registered {
		t.Fatalf("%+v", got)
	}
}

func TestOnlyRegisteredOriginsMaySubmit(t *testing.T) {
	repo, h := newWidget(OAuth{})
	for _, origin := range []string{"", "null", "https://evil.example", "https://tools.integ.life.evil.example"} {
		for _, method := range []string{"POST", "OPTIONS"} {
			rr := call(h, method, "/v1/widget/feedback", origin, `{"text":"x"}`)
			if rr.Code != 403 || rr.Header().Get("Access-Control-Allow-Origin") != "" {
				t.Fatalf("%s %q: %d", method, origin, rr.Code)
			}
		}
	}
	if len(repo.saved) != 0 {
		t.Fatal("stored a report from an unknown site")
	}
}

func TestHoneypotIsAcceptedButNotStored(t *testing.T) {
	repo, h := newWidget(OAuth{})
	if rr := call(h, "POST", "/v1/widget/feedback", testSite, `{"text":"buy","website":"http://spam"}`); rr.Code != 201 || len(repo.saved) != 0 {
		t.Fatalf("status=%d saved=%d", rr.Code, len(repo.saved))
	}
}

func TestSizeAndImageLimits(t *testing.T) {
	repo, h := newWidget(OAuth{})
	for name, body := range map[string]string{
		"empty": `{"text":"  "}`, "long": `{"text":"` + strings.Repeat("字", 5001) + `"}`,
		"huge": `{"text":"x","image":"` + strings.Repeat("A", 1<<20) + `"}`, "not an image": `{"text":"x","image":"PHN2Zz4="}`,
	} {
		if rr := call(h, "POST", "/v1/widget/feedback", testSite, body); rr.Code != 400 {
			t.Fatalf("%s: %d", name, rr.Code)
		}
	}
	var jpg bytes.Buffer
	_ = jpeg.Encode(&jpg, image.NewRGBA(image.Rect(0, 0, 8, 8)), nil)
	rr := call(h, "POST", "/v1/widget/feedback", testSite, `{"text":"`+strings.Repeat("字", 5000)+`","image":"`+base64.StdEncoding.EncodeToString(jpg.Bytes())+`"}`)
	if rr.Code != 201 || len(repo.saved) != 1 || len(repo.saved[0].Images) != 1 {
		t.Fatalf("valid report refused: %d", rr.Code)
	}
}

func TestRateLimitIsPerVisitor(t *testing.T) {
	_, h := newWidget(OAuth{})
	last := 0
	for range 21 {
		last = call(h, "POST", "/v1/widget/feedback", testSite, `{"text":"x"}`).Code
	}
	if last != 429 {
		t.Fatalf("21st report: %d", last)
	}
}

func TestSignInAttachesIdentityAndCanBeLeftOut(t *testing.T) {
	var challenge string
	idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			id, secret, _ := r.BasicAuth()
			sum := challengeOf(r.PostFormValue("code_verifier"))
			if id != "integ-feedback" || secret != "s" || r.PostFormValue("code") != "c1" || sum != challenge {
				w.WriteHeader(400)
				return
			}
			_, _ = w.Write([]byte(`{"access_token":"central"}`))
			return
		}
		_, _ = w.Write([]byte(`{"sub":"u7","display_name":"Lin","email":"lin@example.com","roles":[]}`))
	}))
	defer idp.Close()
	repo, h := newWidget(OAuth{Issuer: idp.URL, ClientID: "integ-feedback", ClientSecret: "s", RedirectURI: "https://discuss.integ.life/oauth/callback", Client: idp.Client()})
	start := call(h, "GET", "/v1/widget/login?lang=zh", "", "")
	to, _ := url.Parse(start.Header().Get("Location"))
	challenge = to.Query().Get("code_challenge")
	state, oauth := to.Query().Get("state"), start.Result().Cookies()[0]

	if rr := call(h, "GET", "/oauth/callback?code=c1&state=forged", "", "", oauth); rr.Code != 400 || len(repo.sessions) != 0 {
		t.Fatalf("forged state: %d", rr.Code)
	}
	done := call(h, "GET", "/oauth/callback?code=c1&state="+state, "", "", oauth)
	var session *http.Cookie
	for _, c := range done.Result().Cookies() {
		if c.Name == sessionCookie {
			session = c
		}
	}
	if done.Code != 200 || session == nil || !session.HttpOnly || !session.Secure || session.Domain != "" || strings.Contains(done.Body.String(), "central") {
		t.Fatalf("callback: %d %s", done.Code, done.Body)
	}
	who := call(h, "GET", "/v1/widget/session", testSite, "", session)
	if !strings.Contains(who.Body.String(), `"name":"Lin"`) || strings.Contains(who.Body.String(), "lin@") {
		t.Fatalf("session: %s", who.Body)
	}
	call(h, "POST", "/v1/widget/feedback", testSite, `{"text":"a"}`, session)
	call(h, "POST", "/v1/widget/feedback", testSite, `{"text":"b","anonymous":true}`, session)
	if a, b := repo.saved[0].Actor, repo.saved[1].Actor; a.UserID != "u7" || a.Email != "lin@example.com" || b.Registered || b.UserID != "" || b.Email != "" {
		t.Fatalf("%+v %+v", a, b)
	}
}

func TestAdminIsForTheOwnerOnly(t *testing.T) {
	repo, h := newWidget(OAuth{ClientID: "integ-feedback", ClientSecret: "s"})
	repo.sessions[hashToken("visitor")] = store.Session{UserID: "u1"}
	repo.sessions[hashToken("owner")] = store.Session{UserID: "u0", Admin: true}
	visitor, owner := &http.Cookie{Name: sessionCookie, Value: "visitor"}, &http.Cookie{Name: sessionCookie, Value: "owner"}
	if rr := call(h, "GET", "/admin", "", ""); rr.Code != 303 || rr.Header().Get("Location") != "/v1/widget/login?next=admin&lang=zh" {
		t.Fatalf("signed out: %d", rr.Code)
	}
	for _, path := range []string{"/admin", "/admin/x/image/0"} {
		if rr := call(h, "GET", path, "", "", visitor); rr.Code != 403 {
			t.Fatalf("visitor %s: %d", path, rr.Code)
		}
	}
	// A sibling site is same-site and carries the owner's cookie: its request must still be refused.
	if rr := call(h, "POST", "/admin/x/status", testSite, "handled=1", owner); rr.Code != 403 || len(repo.handled) != 0 {
		t.Fatalf("cross-origin: %d", rr.Code)
	}
	if rr := call(h, "POST", "/admin/x/status", "https://discuss.integ.life", "handled=1&site=tools", owner); rr.Code != 303 || !repo.handled["x"] {
		t.Fatalf("owner: %d", rr.Code)
	}
}

func TestAdminEscapesVisitorText(t *testing.T) {
	repo, h := newWidget(OAuth{})
	evil := `<script>alert(1)</script><img src=x onerror=alert(1)>`
	repo.reports = []store.Report{{ID: "a", Body: evil, Contact: evil, AuthorName: evil, UserID: "u", Resource: evil, Kind: "issue", Context: store.PageContext{Item: evil, Browser: evil}}}
	repo.sessions[hashToken("owner")] = store.Session{Admin: true}
	rr := call(h, "GET", "/admin", "", "", &http.Cookie{Name: sessionCookie, Value: "owner"})
	if page := rr.Body.String(); rr.Code != 200 || strings.Contains(page, "<script") || strings.Contains(page, "<img") || strings.Count(page, "&lt;script&gt;") != 6 {
		t.Fatalf("%d %s", rr.Code, page)
	}
}

func TestLoaderPinsThePanelVersion(t *testing.T) {
	_, h := newWidget(OAuth{})
	loader := call(h, "GET", "/v1/embed.js", "", "")
	panel := call(h, "GET", "/v1/embed-panel.js", "", "")
	if strings.Contains(loader.Body.String(), "__PANEL_VERSION__") || panel.Header().Get("Access-Control-Allow-Origin") != "*" || !strings.Contains(panel.Header().Get("Cache-Control"), "immutable") {
		t.Fatal("loader or panel headers are wrong")
	}
}
