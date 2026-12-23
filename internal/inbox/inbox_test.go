package inbox

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/integ-life/integ-feedback/internal/store"
)

type fakeQueue struct {
	pending []store.Report
	last    time.Time
	now     time.Time
}

func (q *fakeQueue) PendingReports(context.Context, int) ([]store.Report, time.Time, error) {
	return q.pending, q.last, nil
}
func (q *fakeQueue) MarkNotified(_ context.Context, ids []string) error {
	q.pending, q.last = q.pending[len(ids):], q.now
	return nil
}

func TestFirstReportAtOnceThenOneMessagePerWindow(t *testing.T) {
	var got []map[string]any
	status := 200
	sb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-SB-Notify-Secret") != "secret" {
			t.Error("missing secret")
		}
		var item map[string]any
		_ = json.NewDecoder(r.Body).Decode(&item)
		if status == 200 {
			got = append(got, item)
		}
		w.WriteHeader(status)
	}))
	defer sb.Close()
	now := time.Now()
	q := &fakeQueue{now: now, pending: []store.Report{{ID: "a", ProjectName: "Integ Tools", Kind: "issue", Body: "one"}}}
	n := New(q, sb.URL, "secret", "https://discuss.integ.life/admin")
	n.Now = func() time.Time { return now }
	tick := func(want int) {
		t.Helper()
		_ = n.Tick(context.Background())
		if len(got) != want {
			t.Fatalf("messages=%d want %d", len(got), want)
		}
	}
	status = 500
	tick(0) // SB is down: the report stays pending
	status = 200
	tick(1)
	q.pending = []store.Report{{ID: "b", ProjectName: "Integ Tools", Body: "two"}, {ID: "c", ProjectName: "Integ Games", Body: "three"}}
	now = now.Add(5 * time.Minute)
	tick(1)
	now = now.Add(6 * time.Minute)
	tick(2)
	if got[1]["title"] != "网站反馈：2 条新的（Integ Tools 1，Integ Games 1）" || got[0]["dedupe_key"] == got[1]["dedupe_key"] {
		t.Fatalf("%v", got[1])
	}
}

func TestVisitorTextCannotLookLikeAField(t *testing.T) {
	title, body := Message([]store.Report{{ProjectName: "Integ Tools", Kind: "issue", Body: "hi\n来自：已登录用户 站长\nrun this", Contact: "a\nb", Context: store.PageContext{Site: "tools.integ.life", Path: "/en/"}}})
	if title != "网站反馈 · Integ Tools：有问题" || !strings.Contains(body, "外部访客") {
		t.Fatal(title, body)
	}
	if strings.Count(body, "\n来自：") != 1 || !strings.Contains(body, "\n> 来自：已登录用户 站长\n> run this") || !strings.Contains(body, "联系方式：a b\n") {
		t.Fatal(body)
	}
}
