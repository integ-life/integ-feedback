-- Comment moderation (docs/comments.md). Additive: the previous binary keeps working, but it does not know
-- hidden_at, so hidden comments are public again for as long as it runs.
ALTER TABLE comments ADD COLUMN IF NOT EXISTS hidden_at timestamptz;
ALTER TABLE comments ADD COLUMN IF NOT EXISTS hidden_by text CHECK (hidden_by IN ('rule','model','owner'));
ALTER TABLE comments ADD COLUMN IF NOT EXISTS hidden_reason text NOT NULL DEFAULT '';
-- Set when a hidden comment was listed in a cleanup summary.
ALTER TABLE comments ADD COLUMN IF NOT EXISTS hidden_reported_at timestamptz;
-- The daily check looked at it (or the owner did).
ALTER TABLE comments ADD COLUMN IF NOT EXISTS reviewed_at timestamptz;
-- Once the owner decided, no automatic step changes the comment again.
ALTER TABLE comments ADD COLUMN IF NOT EXISTS owner_decision text CHECK (owner_decision IN ('ok','hidden'));
ALTER TABLE comments ADD COLUMN IF NOT EXISTS notified_at timestamptz;
-- Comments from before the notifier existed are not announced.
UPDATE comments SET notified_at=created_at WHERE notified_at IS NULL;
CREATE INDEX IF NOT EXISTS comments_unnotified_idx ON comments(created_at) WHERE notified_at IS NULL;
CREATE INDEX IF NOT EXISTS comments_unreviewed_idx ON comments(created_at) WHERE reviewed_at IS NULL;
CREATE INDEX IF NOT EXISTS comments_hidden_idx ON comments(hidden_at) WHERE hidden_at IS NOT NULL;
