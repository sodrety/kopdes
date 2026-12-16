CREATE TABLE journal_deletions (
    journal_id TEXT PRIMARY KEY,
    transaction_id TEXT NOT NULL,
    request_id TEXT NOT NULL UNIQUE,
    approved_by TEXT NOT NULL REFERENCES users(id),
    deleted_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    snapshot TEXT NOT NULL
);

UPDATE journal_corrections SET status='cancelled',decided_at=CURRENT_TIMESTAMP WHERE action='delete' AND status='pending';

ALTER TABLE journal_deletions ENABLE ROW LEVEL SECURITY;

DROP TRIGGER protect_manual_cash_transactions_immutable ON manual_cash_transactions;

CREATE TRIGGER protect_manual_cash_transactions_immutable BEFORE UPDATE ON manual_cash_transactions
FOR EACH ROW EXECUTE FUNCTION protect_manual_cash_transactions_immutable();

CREATE FUNCTION guard_journal_cash_delete() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF EXISTS (
    SELECT 1 FROM journal_deletions d
    JOIN journal_corrections c ON c.id=d.request_id AND c.journal_id=d.journal_id
    JOIN financial_journal_entries e ON e.id=d.journal_id AND e.transaction_id=d.transaction_id
    WHERE d.transaction_id=OLD.id AND e.transaction_type='manual' AND e.reversal_of IS NULL
      AND c.action='delete' AND c.status='approved' AND c.decided_by=d.approved_by
) THEN RETURN OLD; END IF;
    RAISE EXCEPTION 'manual cash transactions are immutable';
END $$;

CREATE TRIGGER protect_manual_cash_transactions_delete BEFORE DELETE ON manual_cash_transactions
FOR EACH ROW EXECUTE FUNCTION guard_journal_cash_delete();
INSERT INTO schema_migrations(version,name) VALUES (60,'journal_deletions') ON CONFLICT(version) DO NOTHING;
