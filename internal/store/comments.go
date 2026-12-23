package store

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Comment moderation. Two rules hold in every statement here: what the owner decided is never changed by an
// automatic step, and an automatic step hides — only a comment hidden automatically 30 days ago is removed.

const (
	HiddenByRule  = "rule"
	HiddenByModel = "model"
	HiddenByOwner = "owner"
)

// CommentRecord is one row of the owner's list and of the cleanup summary.
type CommentRecord struct {
	ID, Project, ProjectName, Origin, Resource, Body string
	UserID, AuthorName, AuthorEmail                  string
	HiddenBy, HiddenReason, Decision                 string
	HiddenAt, ReviewedAt                             *time.Time
	CreatedAt                                        time.Time
}

// Candidate is a comment the daily check has not looked at. Copies counts other comments with the same text.
type Candidate struct {
	ID, Body string
	Copies   int
}

type CommentFilter struct {
	Project, State string // State: "" (all), "visible", "hidden" or "ok"
	Limit          int
}

type CommentCount struct {
	Slug, Name    string
	Total, Hidden int
}

const (
	// untouched is the guard of every automatic change.
	untouched = ` deleted_at IS NULL AND hidden_at IS NULL AND owner_decision IS NULL `

	commentSelect = `SELECT c.id::text,p.slug,p.name,COALESCE((SELECT min(o.origin) FROM project_origins o WHERE o.project_id=p.id),''),c.resource,c.body,
	COALESCE(c.user_id,''),c.author_name,COALESCE(c.author_email,''),COALESCE(c.hidden_by,''),c.hidden_reason,COALESCE(c.owner_decision,''),c.hidden_at,c.reviewed_at,c.created_at
	FROM comments c JOIN projects p ON p.id=c.project_id `
)

// CommentCopies counts comments of the last 7 days with the same text, on any site.
func (p *Postgres) CommentCopies(ctx context.Context, body string) (int, error) {
	var n int
	err := p.pool.QueryRow(ctx, `SELECT count(*)::int FROM comments WHERE created_at>now()-interval '7 days' AND deleted_at IS NULL
		AND lower(regexp_replace(body,'\s+',' ','g'))=lower(regexp_replace($1,'\s+',' ','g'))`, body).Scan(&n)
	return n, err
}

// UnreviewedComments is in random order, so comments that keep failing cannot hold up the others.
func (p *Postgres) UnreviewedComments(ctx context.Context, limit int) ([]Candidate, error) {
	rows, err := p.pool.Query(ctx, `SELECT c.id::text,c.body,(SELECT count(*)::int FROM comments d WHERE d.id<>c.id AND d.deleted_at IS NULL
			AND d.created_at BETWEEN c.created_at-interval '7 days' AND c.created_at+interval '7 days'
			AND lower(regexp_replace(d.body,'\s+',' ','g'))=lower(regexp_replace(c.body,'\s+',' ','g')))
		FROM comments c WHERE c.reviewed_at IS NULL AND c.deleted_at IS NULL AND c.hidden_at IS NULL AND c.owner_decision IS NULL ORDER BY random() LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Candidate])
}

func (p *Postgres) MarkReviewed(ctx context.Context, id string) error {
	_, err := p.pool.Exec(ctx, `UPDATE comments SET reviewed_at=now() WHERE id=$1`, id)
	return err
}

// AutoHide hides a comment unless the owner has decided about it in the meantime.
func (p *Postgres) AutoHide(ctx context.Context, id, by, reason string) (bool, error) {
	tag, err := p.pool.Exec(ctx, `UPDATE comments SET hidden_at=now(),hidden_by=$2,hidden_reason=$3,reviewed_at=now(),hidden_reported_at=NULL WHERE id=$1 AND`+untouched, id, by, reason)
	return tag.RowsAffected() == 1, err
}

// PurgeHidden removes comments that an automatic step hid 30 days ago. A comment that still has replies becomes
// an empty deleted row, because deleting it would take the replies with it.
func (p *Postgres) PurgeHidden(ctx context.Context) (int, error) {
	const due = ` c.hidden_at<now()-interval '30 days' AND c.hidden_by IN ('rule','model') AND c.owner_decision IS NULL AND c.deleted_at IS NULL `
	kept, err := p.pool.Exec(ctx, `UPDATE comments c SET deleted_at=now(),body='[deleted]',author_name='',author_email=NULL,user_id=NULL WHERE`+due+`AND EXISTS (SELECT 1 FROM comments r WHERE r.parent_id=c.id)`)
	if err != nil {
		return 0, err
	}
	gone, err := p.pool.Exec(ctx, `DELETE FROM comments c WHERE`+due+`AND NOT EXISTS (SELECT 1 FROM comments r WHERE r.parent_id=c.id)`)
	return int(kept.RowsAffected() + gone.RowsAffected()), err
}

// UnreportedHidden returns what was hidden automatically (also at submission) and not yet summarised.
func (p *Postgres) UnreportedHidden(ctx context.Context) ([]CommentRecord, error) {
	return p.commentRecords(ctx, commentSelect+`WHERE c.hidden_at IS NOT NULL AND c.hidden_by IN ('rule','model') AND c.owner_decision IS NULL AND c.deleted_at IS NULL AND c.hidden_reported_at IS NULL ORDER BY c.created_at`)
}

func (p *Postgres) MarkHiddenReported(ctx context.Context, ids []string) error {
	_, err := p.pool.Exec(ctx, `UPDATE comments SET hidden_reported_at=now() WHERE id=ANY($1::uuid[])`, ids)
	return err
}

func (p *Postgres) ListCommentRecords(ctx context.Context, f CommentFilter) ([]CommentRecord, error) {
	return p.commentRecords(ctx, commentSelect+`WHERE c.deleted_at IS NULL AND ($1='' OR p.slug=$1)
		AND CASE $2 WHEN 'visible' THEN c.hidden_at IS NULL WHEN 'hidden' THEN c.hidden_at IS NOT NULL WHEN 'ok' THEN c.owner_decision='ok' ELSE true END
		ORDER BY COALESCE(c.hidden_at,c.created_at) DESC LIMIT $3`, f.Project, f.State, f.Limit)
}

func (p *Postgres) CommentCounts(ctx context.Context) ([]CommentCount, error) {
	rows, err := p.pool.Query(ctx, `SELECT p.slug,p.name,count(*)::int,count(c.hidden_at)::int FROM comments c JOIN projects p ON p.id=c.project_id WHERE c.deleted_at IS NULL GROUP BY p.slug,p.name ORDER BY p.name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[CommentCount])
}

// DecideComment records the owner's decision: hide it, or show it for good.
func (p *Postgres) DecideComment(ctx context.Context, id string, hide bool) error {
	if _, err := uuid.Parse(id); err != nil {
		return ErrNotFound
	}
	change := `owner_decision='ok',hidden_at=NULL,hidden_by=NULL`
	if hide {
		change = `owner_decision='hidden',hidden_at=now(),hidden_by='owner',hidden_reason=''`
	}
	tag, err := p.pool.Exec(ctx, `UPDATE comments SET `+change+`,reviewed_at=now() WHERE id=$1 AND deleted_at IS NULL`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

func (p *Postgres) commentRecords(ctx context.Context, sql string, args ...any) ([]CommentRecord, error) {
	rows, err := p.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[CommentRecord])
}

// CommentQueue feeds new comments to the inbox notifier. It has its own window: feedback does not delay comments.
type CommentQueue struct{ *Postgres }

func (q CommentQueue) PendingReports(ctx context.Context, limit int) ([]Report, time.Time, error) {
	records, err := q.commentRecords(ctx, commentSelect+`WHERE c.notified_at IS NULL AND c.deleted_at IS NULL AND c.hidden_at IS NULL AND c.owner_decision IS NULL ORDER BY c.created_at LIMIT $1`, limit)
	if err != nil || len(records) == 0 {
		return nil, time.Time{}, err
	}
	reports := make([]Report, len(records))
	for i, c := range records {
		reports[i] = Report{ID: c.ID, Project: c.Project, ProjectName: c.ProjectName, Resource: c.Resource, Kind: "comment", Body: c.Body,
			UserID: c.UserID, AuthorName: c.AuthorName, Context: PageContext{Site: c.Origin}, CreatedAt: c.CreatedAt}
	}
	var last *time.Time
	if err = q.pool.QueryRow(ctx, `SELECT max(notified_at) FROM comments`).Scan(&last); err != nil || last == nil {
		return reports, time.Time{}, err
	}
	return reports, *last, nil
}

func (q CommentQueue) MarkNotified(ctx context.Context, ids []string) error {
	_, err := q.pool.Exec(ctx, `UPDATE comments SET notified_at=now() WHERE id=ANY($1::uuid[])`, ids)
	return err
}
