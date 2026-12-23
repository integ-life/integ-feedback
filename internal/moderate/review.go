package moderate

import (
	"context"
	"errors"

	"github.com/integ-life/integ-feedback/internal/store"
)

type Repo interface {
	UnreviewedComments(ctx context.Context, limit int) ([]store.Candidate, error)
	MarkReviewed(ctx context.Context, id string) error
	AutoHide(ctx context.Context, id, by, reason string) (bool, error)
	PurgeHidden(ctx context.Context) (int, error)
	UnreportedHidden(ctx context.Context) ([]store.CommentRecord, error)
	MarkHiddenReported(ctx context.Context, ids []string) error
}

type Classifier interface {
	Classify(ctx context.Context, body string) (string, error)
}

// Review is the daily cleanup.
type Review struct {
	Repo   Repo
	Model  Classifier
	Report func(ctx context.Context, hidden []store.CommentRecord) error // tells the owner; called only when something was hidden
	Limit  int                                                           // comments per run, which also caps the model's cost
}

type Result struct{ Kept, Hidden, Skipped, Purged, Reported int }

func (v Review) Run(ctx context.Context) (Result, error) {
	var out Result
	list, err := v.Repo.UnreviewedComments(ctx, v.Limit)
	if err != nil {
		return out, err
	}
	failures := 0
	for _, c := range list {
		level, reason := Check(c.Body, c.Copies)
		by := store.HiddenByRule
		if level == Suspect {
			if failures >= 3 { // the gateway is down: leave the rest for the next run
				out.Skipped++
				continue
			}
			by = store.HiddenByModel
			if reason, err = v.Model.Classify(ctx, c.Body); err != nil {
				failures++
				out.Skipped++
				continue
			}
			failures = 0
		}
		if reason == "" {
			if err = v.Repo.MarkReviewed(ctx, c.ID); err != nil {
				return out, err
			}
			out.Kept++
			continue
		}
		hidden, err := v.Repo.AutoHide(ctx, c.ID, by, reason)
		if err != nil {
			return out, err
		}
		if hidden {
			out.Hidden++
		}
	}
	// A failed purge or message must not stop the other; both are tried again on the next run.
	purged, purgeErr := v.Repo.PurgeHidden(ctx)
	out.Purged = purged
	hidden, err := v.Repo.UnreportedHidden(ctx)
	if err == nil && len(hidden) > 0 {
		if err = v.Report(ctx, hidden); err == nil {
			ids := make([]string, len(hidden))
			for i, c := range hidden {
				ids[i] = c.ID
			}
			out.Reported = len(ids)
			err = v.Repo.MarkHiddenReported(ctx, ids)
		}
	}
	return out, errors.Join(purgeErr, err)
}
