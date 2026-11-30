CREATE TABLE IF NOT EXISTS loan_removals (
    id TEXT PRIMARY KEY,
    member_id TEXT NOT NULL REFERENCES members(id),
    removed_by TEXT NOT NULL REFERENCES users(id),
    removed_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    removal_reason TEXT NOT NULL,
    source_snapshot TEXT NOT NULL,
    journal_history TEXT NOT NULL DEFAULT '[]'
);

CREATE INDEX IF NOT EXISTS idx_loan_removals_member_date
    ON loan_removals(member_id, removed_at, id);

ALTER TABLE loan_removals ENABLE ROW LEVEL SECURITY;
