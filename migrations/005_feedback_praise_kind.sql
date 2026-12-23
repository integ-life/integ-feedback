-- Its own file: a new enum value cannot be used in the transaction that adds it.
ALTER TYPE feedback_kind ADD VALUE IF NOT EXISTS 'praise';
