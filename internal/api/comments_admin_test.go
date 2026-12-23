package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/integ-life/integ-feedback/internal/auth"
	"github.com/integ-life/integ-feedback/internal/moderate"
	"github.com/integ-life/integ-feedback/internal/store"
)

func TestSpamIsStoredHiddenWithTheSameAnswer(t *testing.T) {
	repo := &fakeRepo{}
	s := New(repo, auth.New(""), nil)
	stored := 0
	s.CommentStored = func() { stored++ }
	post := func(body string) string {
		req := httptest.NewRequest("POST", "/v1/comments", strings.NewReader(body))
		req.Header.Set("X-Project-Key", "pk_test")
		rr := httptest.NewRecorder()
		s.Handler().ServeHTTP(rr, req)
		if rr.Code != 201 || strings.Contains(rr.Body.String(), "hidden") {
			t.Fatalf("%d %s", rr.Code, rr.Body)
		}
		return repo.hideReason
	}
	if got := post(`{"resource":"x","body":"nice","website":"http://spam"}`); got != moderate.Honeypot || stored != 0 {
		t.Fatal(got, stored)
	}
	if got := post(`{"resource":"x","body":"online casino, free spins https://c.example"}`); got != moderate.Phrases || stored != 0 {
		t.Fatal(got, stored)
	}
	if got := post(`{"resource":"x","body":"太难用了，垃圾"}`); got != "" || stored != 1 {
		t.Fatal(got, stored)
	}
}

type fakeComments struct{ decided map[string]bool }

func (f *fakeComments) ListCommentRecords(context.Context, store.CommentFilter) ([]store.CommentRecord, error) {
	now := time.Now()
	return []store.CommentRecord{{ID: "1", Project: "tools", ProjectName: "Integ Tools", Origin: "https://tools.integ.life", Resource: "javascript:alert(1)", Body: "<script>x</script>", HiddenAt: &now, HiddenBy: "rule", HiddenReason: moderate.Links}}, nil
}
func (f *fakeComments) CommentCounts(context.Context) ([]store.CommentCount, error) {
	return []store.CommentCount{{Slug: "tools", Name: "Integ Tools", Total: 1, Hidden: 1}}, nil
}
func (f *fakeComments) DecideComment(_ context.Context, id string, hide bool) error {
	f.decided[id] = hide
	return nil
}

func TestCommentListIsForTheOwnerOnly(t *testing.T) {
	const self = "https://discuss.integ.life"
	comments := &fakeComments{decided: map[string]bool{}}
	repo := &fakeWidgetRepo{sessions: map[string]store.Session{hashToken("user"): {UserID: "u"}, hashToken("boss"): {UserID: "o", Admin: true}}}
	h := (&Widget{Repo: repo, Comments: comments, PublicURL: self}).Handler(http.NotFoundHandler())
	user, boss := &http.Cookie{Name: sessionCookie, Value: "user"}, &http.Cookie{Name: sessionCookie, Value: "boss"}
	if rr := call(h, "GET", "/admin/comments", "", ""); rr.Code != 303 || !strings.Contains(rr.Header().Get("Location"), "next=comments") || strings.Contains(rr.Body.String(), "script") {
		t.Fatal(rr.Code, rr.Header())
	}
	if rr := call(h, "GET", "/admin/comments", "", "", user); rr.Code != 403 || strings.Contains(rr.Body.String(), "Integ Tools") {
		t.Fatal(rr.Code)
	}
	rr := call(h, "GET", "/admin/comments?state=hidden", "", "", boss)
	if page := rr.Body.String(); rr.Code != 200 || strings.Contains(page, "<script") || strings.Contains(page, "javascript:") || !strings.Contains(page, "恢复") || !strings.Contains(page, "刷链接") {
		t.Fatal(rr.Code, page)
	}
	const path = "/admin/comments/1/decision"
	for _, bad := range []*httptest.ResponseRecorder{call(h, "POST", path, self, "do=show"), call(h, "POST", path, self, "do=show", user), call(h, "POST", path, "https://tools.integ.life", "do=show", boss), call(h, "POST", path, "", "do=show", boss)} {
		if bad.Code != 403 && bad.Code != 303 || len(comments.decided) != 0 {
			t.Fatal(bad.Code, comments.decided)
		}
	}
	if rr := call(h, "POST", path, self, "do=show&state=hidden", boss); rr.Code != 303 || rr.Header().Get("Location") != "/admin/comments?state=hidden" || len(comments.decided) != 1 || comments.decided["1"] {
		t.Fatal(rr.Code, comments.decided)
	}
}
