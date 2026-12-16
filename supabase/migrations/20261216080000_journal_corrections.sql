ALTER TABLE manual_cash_transaction_drafts ADD COLUMN posted_journal_id TEXT REFERENCES financial_journal_entries(id);
CREATE INDEX journal_draft_origin ON manual_cash_transaction_drafts(posted_journal_id);
CREATE INDEX journal_draft_transaction ON manual_cash_transaction_drafts(transaction_id);
CREATE TABLE journal_corrections (
 id TEXT PRIMARY KEY,
 journal_id TEXT NOT NULL REFERENCES financial_journal_entries(id),
 action TEXT NOT NULL CHECK(action IN ('edit','delete')),
 reason TEXT NOT NULL,
 payload TEXT NOT NULL,
 requested_by TEXT NOT NULL REFERENCES users(id),
 requested_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
 status TEXT NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','approved','cancelled')),
 decided_by TEXT REFERENCES users(id),
 decided_at TIMESTAMP,
 reversal_id TEXT REFERENCES financial_journal_entries(id),
 replacement_id TEXT UNIQUE REFERENCES financial_journal_entries(id)
);
CREATE UNIQUE INDEX journal_one_active_correction ON journal_corrections(journal_id) WHERE status <> 'cancelled';
ALTER TABLE journal_corrections ENABLE ROW LEVEL SECURITY;
CREATE TABLE journal_draft_history (
 id TEXT PRIMARY KEY,
 draft_id TEXT NOT NULL,
 original_author TEXT NOT NULL,
 previous_payload TEXT NOT NULL,
 new_payload TEXT,
 actor_id TEXT NOT NULL REFERENCES users(id),
 changed_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
ALTER TABLE journal_draft_history ENABLE ROW LEVEL SECURITY;
INSERT INTO schema_migrations(version,name) VALUES (59,'journal_corrections') ON CONFLICT(version) DO NOTHING;
