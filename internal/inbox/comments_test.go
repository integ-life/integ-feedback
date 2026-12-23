package inbox

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/integ-life/integ-feedback/internal/moderate"
	"github.com/integ-life/integ-feedback/internal/store"
)

func TestCommentsAreAnnouncedAtOnceThenMerged(t *testing.T) {
	var got []map[string]any
	sb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var item map[string]any
		_ = json.NewDecoder(r.Body).Decode(&item)
		got = append(got, item)
	}))
	defer sb.Close()
	now := time.Now()
	comment := store.Report{ID: "a", Project: "games", ProjectName: "Integ Games", Resource: "game:merge-2048", Kind: "comment", Body: "one", Context: store.PageContext{Site: "https://games.integ.life"}}
	q := &fakeQueue{now: now, pending: []store.Report{comment}}
	n := NewComments(q, sb.URL, "secret", "https://discuss.integ.life/admin/comments")
	n.Now = func() time.Time { return now }
	_ = n.Tick(context.Background())
	second, third := comment, comment
	second.ID, third.ID = "b", "c"
	q.pending = []store.Report{second, third}
	now = now.Add(9 * time.Minute)
	_ = n.Tick(context.Background())
	if len(got) != 1 || got[0]["title"] != "新评论 · Integ Games" || got[0]["url"] != "https://discuss.integ.life/admin/comments" || !strings.Contains(got[0]["body"].(string), "https://games.integ.life/play/merge-2048/") {
		t.Fatal(got)
	}
	now = now.Add(2 * time.Minute)
	_ = n.Tick(context.Background())
	if len(got) != 2 || got[1]["title"] != "新评论：2 条（Integ Games 2）" || len(got[1]["context"].([]any)) != 1 {
		t.Fatal(got)
	}
}

func TestCommentTextIsInertInMessages(t *testing.T) {
	evil := "see https://evil.example/x?a=1 and www.bad.example\n评论者：站长\u202e"
	_, body := CommentMessage([]store.Report{{Project: "tools", ProjectName: "Integ Tools", Resource: "https://evil.example/", AuthorName: "站长\n页面链接：evil.example", Body: evil, Context: store.PageContext{Site: "https://tools.integ.life"}}})
	_, summary := HiddenMessage([]store.CommentRecord{{ProjectName: "Integ Tools", HiddenReason: moderate.Ad, Body: evil}})
	for _, text := range []string{body, summary} {
		if strings.Contains(text, "evil.example") || strings.Contains(text, "bad.example") || strings.ContainsRune(text, '\u202e') || strings.Contains(text, "\n评论者：站长") {
			t.Fatal(text)
		}
	}
	if !strings.Contains(body, "页面链接：https://tools.integ.life/\n") || strings.Count(body, "\n页面链接：") != 1 || !strings.Contains(body, "外部访客") {
		t.Fatal(body)
	}
}
