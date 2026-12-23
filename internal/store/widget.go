package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// PageContext is what the widget sends along with the text. Nothing else about the visitor is stored: no IP
// address, no query string, no full user agent.
type PageContext struct {
	Site    string `json:"site,omitempty"`
	Path    string `json:"path,omitempty"`
	Item    string `json:"item,omitempty"`
	Lang    string `json:"lang,omitempty"`
	Browser string `json:"browser,omitempty"`
	Screen  string `json:"screen,omitempty"`
	Version string `json:"version,omitempty"`
}

type WidgetFeedback struct {
	ProjectID, Kind, Body, Contact, ClientRef string
	Context                                   PageContext
	Actor                                     Actor
	Images                                    [][]byte
}

// Report is one row of the owner's list and of the notifications.
type Report struct {
	ID, Project, ProjectName, Resource, Kind, Status, Body, Contact string
	UserID, AuthorName, AuthorEmail                                 string
	Context                                                         PageContext
	Images                                                          int
	CreatedAt                                                       time.Time
}

type Session struct {
	UserID, Name, Email string
	Admin               bool
}

type ProjectCount struct {
	Slug, Name string
	Open       int
}

type WidgetRepository interface {
	ProjectForOrigin(ctx context.Context, origin string) (string, error)
	CreateWidgetFeedback(ctx context.Context, f WidgetFeedback) (string, error)
	CreateSession(ctx context.Context, tokenHash string, s Session, expires time.Time, adminUntil time.Time) error
	SessionFor(ctx context.Context, tokenHash string) (Session, error)
	DeleteSession(ctx context.Context, tokenHash string) error
	ListReports(ctx context.Context, project string, handled bool, limit int) ([]Report, error)
	ProjectCounts(ctx context.Context) ([]ProjectCount, error)
	SetHandled(ctx context.Context, id string, handled bool) error
	ReportImage(ctx context.Context, id string, n int) ([]byte, error)
}

var _ WidgetRepository = (*Postgres)(nil)

func (p *Postgres) ProjectForOrigin(ctx context.Context, origin string) (string, error) {
	var id string
	err := p.pool.QueryRow(ctx, `SELECT project_id::text FROM project_origins WHERE origin=$1`, origin).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrForbidden
	}
	return id, err
}

// CreateWidgetFeedback stores one report. A retry with the same client_ref returns the first report's id.
func (p *Postgres) CreateWidgetFeedback(ctx context.Context, f WidgetFeedback) (string, error) {
	created, err := p.insertFeedback(ctx, f)
	return created.ID, err
}

const sessionColumns = `user_id,name,email,COALESCE(admin_until>now(),false)`

func (p *Postgres) CreateSession(ctx context.Context, hash string, s Session, expires, adminUntil time.Time) error {
	var admin any
	if s.Admin {
		admin = adminUntil
	}
	if _, err := p.pool.Exec(ctx, `DELETE FROM widget_sessions WHERE expires_at<now()`); err != nil {
		return err
	}
	_, err := p.pool.Exec(ctx, `INSERT INTO widget_sessions(token_hash,user_id,name,email,admin_until,expires_at) VALUES($1,$2,$3,$4,$5,$6)`, hash, s.UserID, s.Name, s.Email, admin, expires)
	return err
}

func (p *Postgres) SessionFor(ctx context.Context, hash string) (Session, error) {
	var s Session
	err := p.pool.QueryRow(ctx, `SELECT `+sessionColumns+` FROM widget_sessions WHERE token_hash=$1 AND expires_at>now()`, hash).Scan(&s.UserID, &s.Name, &s.Email, &s.Admin)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, ErrNotFound
	}
	return s, err
}

func (p *Postgres) DeleteSession(ctx context.Context, hash string) error {
	_, err := p.pool.Exec(ctx, `DELETE FROM widget_sessions WHERE token_hash=$1`, hash)
	return err
}

const reportSelect = `SELECT f.id::text,p.slug,p.name,f.resource,f.kind::text,f.status::text,f.body,COALESCE(f.contact,''),COALESCE(f.user_id,''),f.author_name,COALESCE(f.author_email,''),f.context,
	CASE WHEN f.created_at>=now()-interval '30 days' THEN (f.attachment IS NOT NULL)::int+cardinality(f.extra_attachments) ELSE 0 END,f.created_at
	FROM feedback f JOIN projects p ON p.id=f.project_id `

func scanReports(rows pgx.Rows) ([]Report, error) {
	defer rows.Close()
	var out []Report
	for rows.Next() {
		var r Report
		var page []byte
		if err := rows.Scan(&r.ID, &r.Project, &r.ProjectName, &r.Resource, &r.Kind, &r.Status, &r.Body, &r.Contact, &r.UserID, &r.AuthorName, &r.AuthorEmail, &page, &r.Images, &r.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(page, &r.Context)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (p *Postgres) ListReports(ctx context.Context, project string, handled bool, limit int) ([]Report, error) {
	rows, err := p.pool.Query(ctx, reportSelect+`WHERE ($1='' OR p.slug=$1) AND (f.status IN ('resolved','closed'))=$2 ORDER BY f.created_at DESC LIMIT $3`, project, handled, limit)
	if err != nil {
		return nil, err
	}
	return scanReports(rows)
}

func (p *Postgres) ProjectCounts(ctx context.Context) ([]ProjectCount, error) {
	rows, err := p.pool.Query(ctx, `SELECT p.slug,p.name,count(f.id) FILTER (WHERE f.status NOT IN ('resolved','closed'))::int FROM projects p LEFT JOIN feedback f ON f.project_id=p.id GROUP BY p.slug,p.name ORDER BY p.name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ProjectCount])
}

func (p *Postgres) SetHandled(ctx context.Context, id string, handled bool) error {
	status := "new"
	if handled {
		status = "resolved"
	}
	if _, err := uuid.Parse(id); err != nil {
		return ErrNotFound
	}
	tag, err := p.pool.Exec(ctx, `UPDATE feedback SET status=$2::feedback_status,updated_at=now() WHERE id=$1`, id, status)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

func (p *Postgres) ReportImage(ctx context.Context, id string, n int) ([]byte, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, ErrNotFound
	}
	var image []byte
	err := p.pool.QueryRow(ctx, `SELECT CASE WHEN $2=0 THEN attachment ELSE extra_attachments[$2] END FROM feedback WHERE id=$1 AND created_at>=now()-interval '30 days'`, id, n).Scan(&image)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && image == nil) {
		return nil, ErrNotFound
	}
	return image, err
}

// PendingReports returns reports nobody has been told about, oldest first, and when the last notification went out.
func (p *Postgres) PendingReports(ctx context.Context, limit int) ([]Report, time.Time, error) {
	rows, err := p.pool.Query(ctx, reportSelect+`WHERE f.notified_at IS NULL ORDER BY f.created_at LIMIT $1`, limit)
	if err != nil {
		return nil, time.Time{}, err
	}
	reports, err := scanReports(rows)
	if err != nil || len(reports) == 0 {
		return nil, time.Time{}, err
	}
	var last *time.Time
	if err = p.pool.QueryRow(ctx, `SELECT max(notified_at) FROM feedback`).Scan(&last); err != nil {
		return nil, time.Time{}, err
	}
	if last == nil {
		return reports, time.Time{}, nil
	}
	return reports, *last, nil
}

func (p *Postgres) MarkNotified(ctx context.Context, ids []string) error {
	_, err := p.pool.Exec(ctx, `UPDATE feedback SET notified_at=now() WHERE id=ANY($1::uuid[])`, ids)
	return err
}
