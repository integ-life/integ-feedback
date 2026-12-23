-- The hosted widget (docs/widget.md). Additive: every column is nullable or defaulted, so the previous binary
-- keeps inserting after a rollback.
ALTER TABLE feedback ADD COLUMN IF NOT EXISTS contact text;
ALTER TABLE feedback ADD COLUMN IF NOT EXISTS client_ref uuid;
ALTER TABLE feedback ADD COLUMN IF NOT EXISTS context jsonb NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE feedback ADD COLUMN IF NOT EXISTS notified_at timestamptz;
-- Reports from before the notifier existed are not announced.
UPDATE feedback SET notified_at=created_at WHERE notified_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS feedback_client_ref_idx ON feedback(project_id,client_ref) WHERE client_ref IS NOT NULL;
CREATE INDEX IF NOT EXISTS feedback_unnotified_idx ON feedback(created_at) WHERE notified_at IS NULL;

-- One row per site that may use the widget; the project follows from the browser's Origin header.
CREATE TABLE IF NOT EXISTS project_origins (
  origin text PRIMARY KEY CHECK (origin ~ '^https?://[a-z0-9.:-]+$'),
  project_id uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  created_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO project_origins(origin,project_id) SELECT 'https://tools.integ.life',id FROM projects WHERE slug='tools' ON CONFLICT DO NOTHING;
INSERT INTO project_origins(origin,project_id) SELECT 'https://games.integ.life',id FROM projects WHERE slug='games' ON CONFLICT DO NOTHING;

-- This service's own sign-in sessions (integ-auth client "integ-feedback"). Only the token's hash is stored.
CREATE TABLE IF NOT EXISTS widget_sessions (
  token_hash text PRIMARY KEY,
  user_id text NOT NULL,
  name text NOT NULL DEFAULT '',
  email text NOT NULL DEFAULT '',
  admin_until timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL
);
