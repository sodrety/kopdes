package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

var sqliteMigrationMu sync.Mutex

type migration struct {
	Version    int
	Name       string
	Statements []string
}

var migrations = []migration{
	{
		Version: 1,
		Name:    "create_users",
		Statements: []string{
			`CREATE TABLE IF NOT EXISTS users (
				id TEXT PRIMARY KEY,
				email TEXT NOT NULL UNIQUE,
				password_hash TEXT NOT NULL,
				role TEXT NOT NULL CHECK (role IN ('admin', 'member')),
				member_id TEXT NULL,
				created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
			)`,
		},
	},
	{
		Version: 2,
		Name:    "create_members",
		Statements: []string{
			`CREATE TABLE IF NOT EXISTS members (
				id TEXT PRIMARY KEY,
				member_no TEXT NOT NULL UNIQUE,
				full_name TEXT NOT NULL,
				phone TEXT NOT NULL DEFAULT '',
				address TEXT NOT NULL DEFAULT '',
				join_date TEXT NOT NULL,
				status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'inactive', 'suspended')),
				created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
			)`,
		},
	},
	{
		Version: 3,
		Name:    "create_saving_records",
		Statements: []string{
			`CREATE TABLE IF NOT EXISTS saving_records (
				id TEXT PRIMARY KEY,
				member_id TEXT NOT NULL,
				type TEXT NOT NULL CHECK (type IN ('deposit', 'withdrawal')),
				amount INTEGER NOT NULL CHECK (amount > 0),
				record_date TEXT NOT NULL,
				reference_no TEXT NOT NULL DEFAULT '',
				note TEXT NOT NULL DEFAULT '',
				recorded_by TEXT NOT NULL,
				created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				FOREIGN KEY (member_id) REFERENCES members(id),
				FOREIGN KEY (recorded_by) REFERENCES users(id)
			)`,
		},
	},
	{
		Version: 4,
		Name:    "create_loan_requests",
		Statements: []string{
			`CREATE TABLE IF NOT EXISTS loan_requests (
				id TEXT PRIMARY KEY,
				member_id TEXT NOT NULL,
				requested_amount INTEGER NOT NULL CHECK (requested_amount > 0),
				duration_months INTEGER NOT NULL CHECK (duration_months > 0),
				purpose TEXT NOT NULL DEFAULT '',
				status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
				reviewed_by TEXT NULL,
				reviewed_at TIMESTAMP NULL,
				rejection_reason TEXT NOT NULL DEFAULT '',
				created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				FOREIGN KEY (member_id) REFERENCES members(id),
				FOREIGN KEY (reviewed_by) REFERENCES users(id)
			)`,
		},
	},
	{
		Version: 5,
		Name:    "create_loans",
		Statements: []string{
			`CREATE TABLE IF NOT EXISTS loans (
				id TEXT PRIMARY KEY,
				loan_request_id TEXT NOT NULL UNIQUE,
				member_id TEXT NOT NULL,
				approved_amount INTEGER NOT NULL CHECK (approved_amount > 0),
				duration_months INTEGER NOT NULL CHECK (duration_months > 0),
				monthly_installment INTEGER NOT NULL CHECK (monthly_installment > 0),
				remaining_balance INTEGER NOT NULL CHECK (remaining_balance >= 0),
				status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'paid', 'cancelled')),
				approved_by TEXT NOT NULL,
				approved_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				FOREIGN KEY (loan_request_id) REFERENCES loan_requests(id),
				FOREIGN KEY (member_id) REFERENCES members(id),
				FOREIGN KEY (approved_by) REFERENCES users(id)
			)`,
			`CREATE UNIQUE INDEX IF NOT EXISTS idx_loans_one_active_per_member ON loans(member_id) WHERE status = 'active'`,
		},
	},
	{
		Version: 6,
		Name:    "create_loan_repayments",
		Statements: []string{
			`CREATE TABLE IF NOT EXISTS loan_repayments (
				id TEXT PRIMARY KEY,
				loan_id TEXT NOT NULL,
				member_id TEXT NOT NULL,
				amount INTEGER NOT NULL CHECK (amount > 0),
				record_date TEXT NOT NULL,
				reference_no TEXT NOT NULL DEFAULT '',
				note TEXT NOT NULL DEFAULT '',
				recorded_by TEXT NOT NULL,
				created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				FOREIGN KEY (loan_id) REFERENCES loans(id),
				FOREIGN KEY (member_id) REFERENCES members(id),
				FOREIGN KEY (recorded_by) REFERENCES users(id)
			)`,
		},
	},
	{
		Version: 7,
		Name:    "add_saving_record_categories",
		Statements: []string{
			`ALTER TABLE saving_records
			 ADD COLUMN category TEXT NOT NULL DEFAULT 'sukarela' CHECK (category IN ('pokok', 'wajib', 'sukarela'))`,
		},
	},
	{
		Version: 8,
		Name:    "create_withdrawal_requests",
		Statements: []string{
			`CREATE TABLE IF NOT EXISTS withdrawal_requests (
				id TEXT PRIMARY KEY,
				member_id TEXT NOT NULL,
				amount INTEGER NOT NULL CHECK (amount > 0),
				note TEXT NOT NULL DEFAULT '',
				status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
				reviewed_by TEXT NULL,
				reviewed_at TIMESTAMP NULL,
				rejection_reason TEXT NOT NULL DEFAULT '',
				saving_record_id TEXT NULL,
				created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				FOREIGN KEY (member_id) REFERENCES members(id),
				FOREIGN KEY (reviewed_by) REFERENCES users(id),
				FOREIGN KEY (saving_record_id) REFERENCES saving_records(id)
			)`,
		},
	},
	{
		Version: 9,
		Name:    "add_loan_schedules_and_deadlines",
	},
	{
		Version: 10,
		Name:    "enforce_one_pending_loan_request_per_member",
		Statements: []string{
			`CREATE UNIQUE INDEX IF NOT EXISTS idx_loan_requests_one_pending_per_member ON loan_requests(member_id) WHERE status = 'pending'`,
		},
	},
	{
		Version: 11,
		Name:    "enforce_maximum_loan_tenor",
	},
	{
		Version: 12,
		Name:    "add_officer_hierarchy_and_approvals",
	},
	{
		Version: 13,
		Name:    "add_member_backed_officer_appointments",
	},
	{
		Version: 14,
		Name:    "lock_officer_trigger_function_search_path",
	},
	{
		Version: 15,
		Name:    "classify_legacy_loans_and_remove_pending_requests",
		Statements: []string{
			`ALTER TABLE loan_requests ADD COLUMN loan_type TEXT CHECK (loan_type IN ('regular','secondary_goods','goods_purchase_paylater'))`,
			`ALTER TABLE loan_requests ADD COLUMN legacy_terms BOOLEAN NOT NULL DEFAULT FALSE`,
			`ALTER TABLE loans ADD COLUMN loan_type TEXT CHECK (loan_type IN ('regular','secondary_goods','goods_purchase_paylater'))`,
			`ALTER TABLE loans ADD COLUMN legacy_terms BOOLEAN NOT NULL DEFAULT FALSE`,
			`UPDATE loan_requests SET loan_type='regular',legacy_terms=TRUE WHERE status<>'pending'`,
			`UPDATE loans SET loan_type='regular',legacy_terms=TRUE`,
			`CREATE TEMPORARY TABLE migration_15_pending_loan_members AS SELECT DISTINCT member_id FROM loan_requests WHERE status='pending'`,
			`CREATE TEMPORARY TABLE migration_15_notification_preflight (missing_member_count INTEGER NOT NULL CHECK (missing_member_count=0))`,
			`INSERT INTO migration_15_notification_preflight (missing_member_count)
			 SELECT COUNT(*) FROM migration_15_pending_loan_members pending
			 WHERE (SELECT COUNT(*) FROM users WHERE users.member_id=pending.member_id AND users.historical_identity=FALSE) <> 1`,
			`INSERT INTO notification_events (id,event_type,request_type,request_id,payload)
			 SELECT 'migration-15-loan-request-removed-event-' || member_id,'loan_request_removed_for_type_selection','loan','', '{}'
			 FROM migration_15_pending_loan_members`,
			`INSERT INTO notifications (id,event_id,user_id,title_key,body_key,link,audience)
			 SELECT 'migration-15-loan-request-removed-notification-' || pending.member_id,
			        'migration-15-loan-request-removed-event-' || pending.member_id,
			        users.id,
			        'notification_loan_request_removed_title',
			        'notification_loan_request_removed_body',
			        '/member/loan-requests',
			        'member'
			 FROM migration_15_pending_loan_members pending
			 INNER JOIN users ON users.member_id=pending.member_id AND users.historical_identity=FALSE`,
			`DELETE FROM notifications
			 WHERE audience='officer' AND resolved_at IS NULL
			   AND event_id IN (SELECT id FROM notification_events WHERE request_type='loan' AND request_id IN (SELECT id FROM loan_requests WHERE status='pending'))`,
			`DELETE FROM loan_request_approvals WHERE request_id IN (SELECT id FROM loan_requests WHERE status='pending')`,
			`DELETE FROM loan_requests WHERE status='pending'`,
			`DROP TABLE migration_15_notification_preflight`,
			`DROP TABLE migration_15_pending_loan_members`,
		},
	},
	{
		Version: 16,
		Name:    "add_regular_loan_admin_fee_terms",
	},
	{
		Version: 17,
		Name:    "add_member_type",
		Statements: []string{
			`ALTER TABLE members ADD COLUMN member_type TEXT NOT NULL DEFAULT 'employee' CHECK (member_type IN ('daily_worker', 'employee', 'self_employed'))`,
		},
	},
	{
		Version: 18,
		Name:    "limit_loan_amount_to_200m",
	},
	{
		Version: 19,
		Name:    "add_extended_saving_categories",
	},
	{
		Version: 20,
		Name:    "add_member_bank_details_and_saving_based_loan_limit",
	},
	{
		Version: 21,
		Name:    "create_historical_loan_repayment_events",
		Statements: []string{
			`CREATE TABLE IF NOT EXISTS loan_repayment_events (
				id TEXT PRIMARY KEY,
				loan_id TEXT NOT NULL,
				member_id TEXT NOT NULL,
				event_type TEXT NOT NULL CHECK (event_type IN ('adjustment', 'suspension')),
				amount BIGINT NOT NULL CHECK ((event_type = 'adjustment' AND amount < 0) OR (event_type = 'suspension' AND amount = 0)),
				record_date TEXT NOT NULL DEFAULT '',
				reference_no TEXT NOT NULL DEFAULT '',
				note TEXT NOT NULL DEFAULT '',
				recorded_by TEXT NOT NULL,
				created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				source_key TEXT NOT NULL UNIQUE,
				FOREIGN KEY (loan_id) REFERENCES loans(id),
				FOREIGN KEY (member_id) REFERENCES members(id),
				FOREIGN KEY (recorded_by) REFERENCES users(id)
			)`,
			`CREATE INDEX IF NOT EXISTS idx_loan_repayment_events_member_date ON loan_repayment_events(member_id, record_date, created_at)`,
			`CREATE INDEX IF NOT EXISTS idx_loan_repayment_events_loan_date ON loan_repayment_events(loan_id, record_date, created_at)`,
		},
	},
	{
		Version: 22,
		Name:    "expand_member_types",
	},
	{
		Version: 23,
		Name:    "create_manual_cash_transactions",
	},
	{
		Version:    24,
		Name:       "sync_member_types_from_seed_workbook",
		Statements: memberTypeSyncMigrationStatements,
	},
	{
		Version:    25,
		Name:       "sync_member_types_case_insensitive",
		Statements: memberTypeCaseInsensitiveSyncMigrationStatements,
	},
	{
		Version: 26,
		Name:    "add_cash_transaction_category_tree",
		Statements: []string{
			`ALTER TABLE cash_transaction_categories ADD COLUMN category_key TEXT`,
			`ALTER TABLE cash_transaction_categories ADD COLUMN account_code TEXT`,
			`ALTER TABLE cash_transaction_categories ADD COLUMN normal_balance TEXT CHECK (normal_balance IS NULL OR normal_balance IN ('D','C'))`,
			`ALTER TABLE cash_transaction_categories ADD COLUMN parent_id TEXT NULL REFERENCES cash_transaction_categories(id)`,
			`ALTER TABLE cash_transaction_categories ADD COLUMN is_group BOOLEAN NOT NULL DEFAULT FALSE`,
			`UPDATE cash_transaction_categories SET category_key=id WHERE category_key IS NULL OR category_key=''`,
			`CREATE UNIQUE INDEX idx_cash_transaction_categories_category_key ON cash_transaction_categories(category_key)`,
			`CREATE INDEX idx_cash_transaction_categories_parent ON cash_transaction_categories(parent_id)`,
		},
	},
	{
		Version: 27,
		Name:    "change_loan_approval_hierarchy",
	},
	{
		Version: 28,
		Name:    "add_super_admin_support",
	},
	{
		Version: 29,
		Name:    "add_admin_role_and_member_tagihan_config",
	},
	{
		Version: 30,
		Name:    "add_admin_loan_request_intake_audit",
	},
	{
		Version: 31,
		Name:    "add_accounting_transaction_hierarchy",
		Statements: []string{
			`ALTER TABLE saving_records ADD COLUMN source TEXT NOT NULL DEFAULT 'bank' CHECK (source IN ('cash','bank'))`,
			`ALTER TABLE saving_records ADD COLUMN coa_code TEXT`,
			`ALTER TABLE loan_repayments ADD COLUMN source TEXT NOT NULL DEFAULT 'bank' CHECK (source IN ('cash','bank'))`,
			`ALTER TABLE loan_repayments ADD COLUMN coa_code TEXT`,
			`ALTER TABLE loan_repayment_events ADD COLUMN source TEXT NOT NULL DEFAULT 'bank' CHECK (source IN ('cash','bank'))`,
			`ALTER TABLE loans ADD COLUMN source TEXT NOT NULL DEFAULT 'bank' CHECK (source IN ('cash','bank'))`,
			`ALTER TABLE loans ADD COLUMN coa_code TEXT`,
			`ALTER TABLE manual_cash_transactions ADD COLUMN source TEXT NOT NULL DEFAULT 'bank' CHECK (source IN ('cash','bank'))`,
			`ALTER TABLE manual_cash_transactions ADD COLUMN coa_code TEXT`,
			`ALTER TABLE manual_cash_transactions ADD COLUMN accounting_direction TEXT CHECK (accounting_direction IN ('debit','credit'))`,
			`UPDATE manual_cash_transactions SET accounting_direction = CASE direction WHEN 'cash_in' THEN 'debit' WHEN 'cash_out' THEN 'credit' END WHERE accounting_direction IS NULL`,
			`CREATE TABLE IF NOT EXISTS coa_accounts (
				id TEXT PRIMARY KEY,
				code TEXT NOT NULL UNIQUE,
				name TEXT NOT NULL,
				parent_code TEXT NULL REFERENCES coa_accounts(code),
				account_type TEXT NOT NULL CHECK (account_type IN ('asset','liability','equity','revenue','expense')),
				subtype TEXT NOT NULL DEFAULT '',
				normal_balance TEXT NOT NULL CHECK (normal_balance IN ('D','C')),
				is_group BOOLEAN NOT NULL DEFAULT FALSE,
				active BOOLEAN NOT NULL DEFAULT TRUE,
				system_key TEXT NULL UNIQUE,
				created_by TEXT NULL REFERENCES users(id),
				created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
			)`,
			`CREATE INDEX IF NOT EXISTS idx_coa_accounts_parent ON coa_accounts(parent_code)`,
			`CREATE INDEX IF NOT EXISTS idx_coa_accounts_active_posting ON coa_accounts(active,is_group,code)`,
			`INSERT INTO coa_accounts (id,code,name,account_type,subtype,normal_balance,is_group,active,system_key)
			 VALUES ('coa-system-cash','CASH','Kas','asset','cash','D',FALSE,TRUE,'CASH')
			 ON CONFLICT(code) DO NOTHING`,
			`INSERT INTO coa_accounts (id,code,name,account_type,subtype,normal_balance,is_group,active,system_key)
			 VALUES ('coa-system-bank','BANK','Bank','asset','bank','D',FALSE,TRUE,'BANK')
			 ON CONFLICT(code) DO NOTHING`,
			`CREATE TABLE IF NOT EXISTS accounting_mappings (
				id TEXT PRIMARY KEY,
				mapping_key TEXT NOT NULL UNIQUE,
				transaction_type TEXT NOT NULL,
				component TEXT NOT NULL,
				loan_type TEXT NOT NULL DEFAULT '',
				coa_code TEXT NULL,
				effective_from TEXT NULL,
				effective_to TEXT NULL,
				active BOOLEAN NOT NULL DEFAULT TRUE,
				created_by TEXT NULL REFERENCES users(id),
				created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
			)`,
			`CREATE INDEX IF NOT EXISTS idx_accounting_mappings_lookup ON accounting_mappings(transaction_type,component,loan_type,effective_from,effective_to,active)`,
			`CREATE TABLE IF NOT EXISTS coa_import_batches (
				id TEXT PRIMARY KEY,
				file_name TEXT NOT NULL DEFAULT '',
				status TEXT NOT NULL CHECK (status IN ('draft','activated','rejected')),
				uploaded_by TEXT NOT NULL REFERENCES users(id),
				created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				activated_at TIMESTAMP NULL
			)`,
			`CREATE TABLE IF NOT EXISTS coa_import_rows (
				id TEXT PRIMARY KEY,
				batch_id TEXT NOT NULL REFERENCES coa_import_batches(id),
				excel_row INTEGER NOT NULL,
				code TEXT NOT NULL DEFAULT '',
				name TEXT NOT NULL DEFAULT '',
				parent_code TEXT NOT NULL DEFAULT '',
				account_type TEXT NOT NULL DEFAULT '',
				subtype TEXT NOT NULL DEFAULT '',
				normal_balance TEXT NOT NULL DEFAULT '',
				is_group BOOLEAN NOT NULL DEFAULT FALSE,
				active BOOLEAN NOT NULL DEFAULT TRUE,
				status TEXT NOT NULL CHECK (status IN ('valid','invalid')),
				error_message TEXT NOT NULL DEFAULT ''
			)`,
			`CREATE INDEX IF NOT EXISTS idx_coa_import_rows_batch ON coa_import_rows(batch_id,excel_row)`,
			`CREATE TABLE IF NOT EXISTS financial_journal_entries (
				id TEXT PRIMARY KEY,
				reference_no TEXT NOT NULL,
				transaction_id TEXT NOT NULL,
				transaction_type TEXT NOT NULL,
				transaction_date TEXT NOT NULL,
				source TEXT NOT NULL CHECK (source IN ('cash','bank')),
				amount BIGINT NOT NULL CHECK (amount > 0),
				status TEXT NOT NULL CHECK (status IN ('pending_mapping','posted')),
				batch_id TEXT NOT NULL DEFAULT '',
				description TEXT NOT NULL DEFAULT '',
				recorded_by TEXT NOT NULL REFERENCES users(id),
				created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
			)`,
			`CREATE INDEX IF NOT EXISTS idx_financial_journal_entries_date ON financial_journal_entries(transaction_date,created_at)`,
			`CREATE INDEX IF NOT EXISTS idx_financial_journal_entries_transaction ON financial_journal_entries(transaction_id,transaction_type)`,
			`CREATE TABLE IF NOT EXISTS financial_journal_lines (
				id TEXT PRIMARY KEY,
				journal_id TEXT NOT NULL REFERENCES financial_journal_entries(id),
				side TEXT NOT NULL CHECK (side IN ('debit','credit')),
				coa_code TEXT NOT NULL,
				amount BIGINT NOT NULL CHECK (amount > 0),
				component TEXT NOT NULL DEFAULT '',
				created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
			)`,
			`CREATE INDEX IF NOT EXISTS idx_financial_journal_lines_journal ON financial_journal_lines(journal_id,side,coa_code)`,
			`CREATE TABLE IF NOT EXISTS financial_transaction_audits (
				id TEXT PRIMARY KEY,
				transaction_id TEXT NOT NULL,
				transaction_type TEXT NOT NULL,
				actor_id TEXT NOT NULL REFERENCES users(id),
				field_name TEXT NOT NULL,
				old_value TEXT NOT NULL DEFAULT '',
				new_value TEXT NOT NULL DEFAULT '',
				batch_id TEXT NOT NULL DEFAULT '',
				created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
			)`,
			`CREATE INDEX IF NOT EXISTS idx_financial_transaction_audits_transaction ON financial_transaction_audits(transaction_id,created_at)`,
		},
	},
	{
		Version: 32,
		Name:    "allow_historical_product_legacy_terms",
		Statements: []string{
			`ALTER TABLE loans DROP CONSTRAINT IF EXISTS loans_admin_fee_policy_identity_check`,
			`ALTER TABLE loans ADD CONSTRAINT loans_admin_fee_policy_identity_check CHECK (
				(loan_type='regular' AND legacy_terms=FALSE AND admin_fee_policy='regular_tiered_monthly_v1') OR
				(loan_type='secondary_goods' AND legacy_terms=FALSE AND admin_fee_policy='secondary_goods_one_time_v1') OR
				(loan_type='goods_purchase_paylater' AND legacy_terms=FALSE AND admin_fee_policy='goods_purchase_paylater_one_time_v1') OR
				(loan_type IN ('regular','secondary_goods','goods_purchase_paylater') AND legacy_terms=TRUE AND admin_fee_policy='legacy_flat_monthly')
			)`,
			`ALTER TABLE loan_requests DROP CONSTRAINT IF EXISTS loan_requests_admin_fee_policy_identity_check`,
			`ALTER TABLE loan_requests ADD CONSTRAINT loan_requests_admin_fee_policy_identity_check CHECK (
				proposed_admin_fee_policy IS NULL OR
				(loan_type='regular' AND legacy_terms=FALSE AND proposed_admin_fee_policy='regular_tiered_monthly_v1') OR
				(loan_type='secondary_goods' AND legacy_terms=FALSE AND proposed_admin_fee_policy='secondary_goods_one_time_v1') OR
				(loan_type='goods_purchase_paylater' AND legacy_terms=FALSE AND proposed_admin_fee_policy='goods_purchase_paylater_one_time_v1') OR
				(loan_type IN ('regular','secondary_goods','goods_purchase_paylater') AND legacy_terms=TRUE AND proposed_admin_fee_policy='legacy_flat_monthly')
			)`,
		},
	},
	{
		Version: 33,
		Name:    "multi_line_coa_journals",
		Statements: []string{
			`ALTER TABLE accounting_mappings ADD COLUMN category TEXT NOT NULL DEFAULT ''`,
			`UPDATE accounting_mappings SET mapping_key=transaction_type || '|' || component || '|' || category || '|' || loan_type || '|' || COALESCE(effective_from,'') || '|' || COALESCE(effective_to,'')`,
			`ALTER TABLE financial_journal_entries ADD COLUMN category TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE financial_journal_entries ADD COLUMN loan_type TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE financial_journal_entries ADD COLUMN reversal_of TEXT NULL REFERENCES financial_journal_entries(id)`,
			`ALTER TABLE financial_journal_entries ADD COLUMN correction_reason TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE financial_journal_lines ADD COLUMN mapping_override BOOLEAN NOT NULL DEFAULT FALSE`,
			`ALTER TABLE loan_requests ADD COLUMN proposed_cash_coa_code TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE loan_requests ADD COLUMN proposed_loan_coa_code TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE loan_requests ADD COLUMN proposed_admin_fee_coa_code TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE withdrawal_requests ADD COLUMN proposed_cash_coa_code TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE withdrawal_requests ADD COLUMN proposed_savings_coa_code TEXT NOT NULL DEFAULT ''`,
			`INSERT INTO coa_accounts (id,code,name,account_type,subtype,normal_balance,is_group,active,system_key) VALUES ('coa-primary-sales-income','40101','HASIL USAHA PENJUALAN PRIMER','revenue','Laba Rugi','C',FALSE,TRUE,NULL) ON CONFLICT (code) DO NOTHING`,
			defaultAccountingMappingSeedStatement(),
			`CREATE INDEX idx_accounting_mappings_category_lookup ON accounting_mappings(transaction_type,component,category,loan_type,effective_from,effective_to,active)`,
			`CREATE INDEX idx_financial_journal_entries_status_date ON financial_journal_entries(status,transaction_date)`,
			`CREATE INDEX idx_financial_journal_entries_reversal ON financial_journal_entries(reversal_of)`,
			`CREATE TABLE accounting_backfill_runs (name TEXT PRIMARY KEY,completed_at TIMESTAMP NULL)`,
		},
	},
	{
		Version: 34,
		Name:    "member_type_loan_limits_and_disbursement",
		Statements: []string{
			`ALTER TABLE loan_requests ADD COLUMN disbursement_date TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE loan_requests ADD COLUMN disbursed_by TEXT NULL REFERENCES users(id)`,
			`ALTER TABLE loan_requests ADD COLUMN disbursed_at TIMESTAMP NULL`,
			`UPDATE loan_requests SET disbursement_date=(SELECT start_date FROM loans WHERE loans.loan_request_id=loan_requests.id), disbursed_by=(SELECT approved_by FROM loans WHERE loans.loan_request_id=loan_requests.id), disbursed_at=(SELECT approved_at FROM loans WHERE loans.loan_request_id=loan_requests.id) WHERE EXISTS (SELECT 1 FROM loans WHERE loans.loan_request_id=loan_requests.id)`,
			`DROP INDEX IF EXISTS idx_loan_requests_one_pending_per_member`,
			`CREATE UNIQUE INDEX idx_loan_requests_one_pending_per_member ON loan_requests(member_id) WHERE status='pending' OR (status='approved' AND disbursement_date='')`,
		},
	},
	{
		Version: 35,
		Name:    "fix_bendahara_loan_disbursement_guard",
	},
	{
		Version: 36,
		Name:    "manual_cash_transaction_drafts",
		Statements: []string{
			`CREATE TABLE manual_cash_transaction_drafts (
				id TEXT PRIMARY KEY,
				entry_type TEXT NOT NULL CHECK (entry_type IN ('cash','journal')),
				payload TEXT NOT NULL,
				status TEXT NOT NULL CHECK (status IN ('pending','approved')),
				recorded_by TEXT NOT NULL REFERENCES users(id),
				approved_by TEXT NULL REFERENCES users(id),
				transaction_id TEXT NULL UNIQUE REFERENCES manual_cash_transactions(id),
				created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				approved_at TIMESTAMP NULL,
				CHECK ((status='pending' AND approved_by IS NULL AND transaction_id IS NULL AND approved_at IS NULL) OR (status='approved' AND approved_by IS NOT NULL AND transaction_id IS NOT NULL AND approved_at IS NOT NULL))
			)`,
			`CREATE INDEX idx_manual_cash_transaction_drafts_pending ON manual_cash_transaction_drafts(entry_type,status,created_at)`,
			`ALTER TABLE manual_cash_transaction_drafts ENABLE ROW LEVEL SECURITY`,
		},
	},
	{
		Version: 37,
		Name:    "officer_withdrawal_request_intake",
		Statements: []string{
			`ALTER TABLE withdrawal_requests ADD COLUMN created_by TEXT NULL REFERENCES users(id)`,
			`ALTER TABLE withdrawal_requests ADD COLUMN creation_source TEXT NOT NULL DEFAULT 'member' CHECK (creation_source IN ('member','officer'))`,
		},
	},
	{
		Version: 38,
		Name:    "add_old_npp_to_members",
	},
	{
		Version: 39,
		Name:    "allow_non_cash_general_journal_approval",
	},
	{
		Version: 40,
		Name:    "audit_super_admin_repayment_corrections",
		Statements: []string{
			`CREATE TABLE loan_repayment_audits (
				id TEXT PRIMARY KEY,
				repayment_id TEXT NOT NULL,
				loan_id TEXT NOT NULL REFERENCES loans(id),
				member_id TEXT NOT NULL REFERENCES members(id),
				action TEXT NOT NULL CHECK (action IN ('edited','removed')),
				reason TEXT NOT NULL,
				before_state TEXT NOT NULL,
				after_state TEXT NOT NULL DEFAULT '',
				actor_id TEXT NOT NULL REFERENCES users(id),
				created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
			)`,
			`CREATE INDEX idx_loan_repayment_audits_created ON loan_repayment_audits(created_at,id)`,
			`CREATE INDEX idx_loan_repayment_audits_repayment ON loan_repayment_audits(repayment_id,created_at,id)`,
		},
	},
	{
		Version: 41,
		Name:    "allow_added_repayment_audits",
	},
	{
		Version: 42,
		Name:    "member_deactivation_requests",
		Statements: []string{
			`CREATE TABLE member_deactivation_requests (
				id TEXT PRIMARY KEY,
				member_id TEXT NOT NULL REFERENCES members(id),
				reason TEXT NOT NULL,
				status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected','cancelled')),
				current_approval_stage TEXT NULL CHECK (current_approval_stage IS NULL OR current_approval_stage IN ('manager','ketua_i','ketua_ii','ketua_utama')),
				payout_source TEXT NULL CHECK (payout_source IS NULL OR payout_source IN ('cash','bank')),
				requested_by TEXT NOT NULL REFERENCES users(id),
				reviewed_by TEXT NULL REFERENCES users(id),
				reviewed_at TIMESTAMP NULL,
				cancelled_by TEXT NULL REFERENCES users(id),
				cancelled_at TIMESTAMP NULL,
				rejection_reason TEXT NOT NULL DEFAULT '',
				cancellation_reason TEXT NOT NULL DEFAULT '',
				created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				CHECK ((status='pending' AND current_approval_stage IS NOT NULL AND reviewed_by IS NULL AND reviewed_at IS NULL) OR (status='approved' AND current_approval_stage IS NULL AND reviewed_by IS NOT NULL AND reviewed_at IS NOT NULL) OR (status IN ('rejected','cancelled') AND current_approval_stage IS NULL))
			)`,
			`CREATE UNIQUE INDEX idx_member_deactivation_one_pending ON member_deactivation_requests(member_id) WHERE status='pending'`,
			`CREATE INDEX idx_member_deactivation_requests_status ON member_deactivation_requests(status,current_approval_stage,created_at)`,
			`CREATE TABLE member_deactivation_request_balances (
				request_id TEXT NOT NULL REFERENCES member_deactivation_requests(id),
				category TEXT NOT NULL CHECK (category IN ('pokok','wajib','sukarela','shu','khusus')),
				amount BIGINT NOT NULL CHECK (amount >= 0),
				PRIMARY KEY (request_id,category)
			)`,
			`CREATE TABLE member_deactivation_approvals (
				id TEXT PRIMARY KEY,
				request_id TEXT NOT NULL REFERENCES member_deactivation_requests(id),
				stage TEXT NOT NULL CHECK (stage IN ('manager','ketua_i','ketua_ii','ketua_utama')),
				decision TEXT NOT NULL CHECK (decision IN ('approved','rejected')),
				officer_id TEXT NOT NULL REFERENCES users(id),
				officer_name TEXT NOT NULL,
				officer_role TEXT NOT NULL,
				note TEXT NOT NULL DEFAULT '',
				reason TEXT NOT NULL DEFAULT '',
				created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				UNIQUE (request_id,stage)
			)`,
			`CREATE INDEX idx_member_deactivation_approvals_request ON member_deactivation_approvals(request_id,created_at)`,
			`ALTER TABLE member_deactivation_requests ENABLE ROW LEVEL SECURITY`,
			`ALTER TABLE member_deactivation_request_balances ENABLE ROW LEVEL SECURITY`,
			`ALTER TABLE member_deactivation_approvals ENABLE ROW LEVEL SECURITY`,
		},
	},
	{Version: 43, Name: "add_voucher_loans"},
	{Version: 44, Name: "add_loan_suspensions", Statements: loanSuspensionMigrationStatements},
	{Version: 45, Name: "admin_loan_limit_override_and_withdrawal_disbursement"},
	{Version: 46, Name: "remove_ketua_utama_from_withdrawal_approval"},
	{Version: 47, Name: "align_loan_approval_threshold_integrity"},
	{Version: 48, Name: "member_type_loan_limit_total_savings"},
	{Version: 49, Name: "add_loan_pelunasan_at_manager_approval", Statements: []string{
		`ALTER TABLE loan_requests ADD COLUMN settle_outstanding_loans BOOLEAN NOT NULL DEFAULT FALSE`,
		`ALTER TABLE loan_requests ADD COLUMN loan_payoff_amount BIGINT NOT NULL DEFAULT 0 CHECK (loan_payoff_amount >= 0)`,
	}},
	{Version: 50, Name: "add_super_admin_saving_removals", Statements: []string{
		`CREATE TABLE IF NOT EXISTS saving_record_removals (
			id TEXT PRIMARY KEY,
			member_id TEXT NOT NULL REFERENCES members(id),
			type TEXT NOT NULL CHECK (type IN ('deposit','withdrawal')),
			category TEXT NOT NULL,
			source TEXT NOT NULL CHECK (source IN ('cash','bank')),
			coa_code TEXT,
			amount BIGINT NOT NULL CHECK (amount > 0),
			record_date TEXT NOT NULL,
			reference_no TEXT NOT NULL DEFAULT '',
			note TEXT NOT NULL DEFAULT '',
			recorded_by TEXT NOT NULL REFERENCES users(id),
			created_at TIMESTAMP NOT NULL,
			removed_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			removed_by TEXT NOT NULL REFERENCES users(id),
			removal_reason TEXT NOT NULL,
			source_journal_id TEXT NOT NULL DEFAULT '',
			reversal_journal_id TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_saving_record_removals_member_date ON saving_record_removals(member_id,record_date,created_at)`,
		`ALTER TABLE saving_record_removals ENABLE ROW LEVEL SECURITY`,
	}},
	{Version: 51, Name: "auto_create_imported_voucher_paylater_loans"},
	{Version: 52, Name: "preserve_loan_approval_integrity_for_auto_imports"},
	{Version: 53, Name: "add_retirement_loans_and_first_due_dates"},
	{Version: 54, Name: "allow_voucher_imports_with_other_pending_requests", Statements: []string{
		`DROP INDEX IF EXISTS idx_loan_requests_one_pending_per_member`,
		`CREATE UNIQUE INDEX idx_loan_requests_one_pending_per_member ON loan_requests(member_id) WHERE (status='pending' OR (status='approved' AND disbursement_date='')) AND NOT (auto_approved_import=TRUE AND loan_type='voucher')`,
	}},
	{Version: 55, Name: "super_admin_withdrawal_disbursement_override_audit"},
	{Version: 56, Name: "allow_super_admin_withdrawal_disbursement"},
	{Version: 57, Name: "add_super_admin_loan_removals", Statements: []string{
		`CREATE TABLE IF NOT EXISTS loan_removals (
			id TEXT PRIMARY KEY,
			member_id TEXT NOT NULL REFERENCES members(id),
			removed_by TEXT NOT NULL REFERENCES users(id),
			removed_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			removal_reason TEXT NOT NULL,
			source_snapshot TEXT NOT NULL,
			journal_history TEXT NOT NULL DEFAULT '[]'
		)`,
		`CREATE INDEX IF NOT EXISTS idx_loan_removals_member_date ON loan_removals(member_id, removed_at, id)`,
		`ALTER TABLE loan_removals ENABLE ROW LEVEL SECURITY`,
	}},
	{Version: 58, Name: "switch_member_deactivation_approval_order", Statements: []string{
		`UPDATE member_deactivation_requests
			SET current_approval_stage='ketua_ii',updated_at=CURRENT_TIMESTAMP
			WHERE status='pending' AND current_approval_stage='ketua_i'
			AND NOT EXISTS (
				SELECT 1 FROM member_deactivation_approvals
				WHERE request_id=member_deactivation_requests.id AND stage IN ('ketua_i','ketua_ii')
			)`,
	}},
	{Version: 59, Name: "journal_corrections", Statements: []string{
		`ALTER TABLE manual_cash_transaction_drafts ADD COLUMN posted_journal_id TEXT REFERENCES financial_journal_entries(id)`,
		`CREATE INDEX journal_draft_origin ON manual_cash_transaction_drafts(posted_journal_id)`,
		`CREATE INDEX journal_draft_transaction ON manual_cash_transaction_drafts(transaction_id)`,
		`CREATE TABLE journal_corrections (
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
)`,
		`CREATE UNIQUE INDEX journal_one_active_correction ON journal_corrections(journal_id) WHERE status <> 'cancelled'`,
		`ALTER TABLE journal_corrections ENABLE ROW LEVEL SECURITY`,
		`CREATE TABLE journal_draft_history (
 id TEXT PRIMARY KEY,
 draft_id TEXT NOT NULL,
 original_author TEXT NOT NULL,
 previous_payload TEXT NOT NULL,
 new_payload TEXT,
 actor_id TEXT NOT NULL REFERENCES users(id),
 changed_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
)`,
		`ALTER TABLE journal_draft_history ENABLE ROW LEVEL SECURITY`,
	}},
	{Version: 60, Name: "journal_deletions", Statements: []string{
		`CREATE TABLE journal_deletions (
    journal_id TEXT PRIMARY KEY,
    transaction_id TEXT NOT NULL,
    request_id TEXT NOT NULL UNIQUE,
    approved_by TEXT NOT NULL REFERENCES users(id),
    deleted_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    snapshot TEXT NOT NULL
)`,
		// Requests submitted with the old reversal wording must not authorize permanent deletion.
		`UPDATE journal_corrections SET status='cancelled',decided_at=CURRENT_TIMESTAMP WHERE action='delete' AND status='pending'`,
	}},
	{Version: 61, Name: "allow_paylater_imports_with_other_pending_requests", Statements: []string{
		`DROP INDEX IF EXISTS idx_loan_requests_one_pending_per_member`,
		`CREATE UNIQUE INDEX idx_loan_requests_one_pending_per_member ON loan_requests(member_id) WHERE (status='pending' OR (status='approved' AND disbursement_date='')) AND NOT (auto_approved_import=TRUE AND loan_type IN ('voucher','goods_purchase_paylater'))`,
	}},
	{Version: 62, Name: "add_loan_batch_disbursement_date", Statements: []string{
		`ALTER TABLE loan_request_batch_rows ADD COLUMN disbursement_date TEXT NOT NULL DEFAULT ''`,
	}},
}

func defaultAccountingMappingSeedStatement() string {
	type mappingSeed struct {
		id, transactionType, component, category, loanType, coaCode string
	}
	seeds := []mappingSeed{
		{"seed-map-savings-cash-bank", "savings", "cash_bank", "", "", "10200"},
		{"seed-map-savings-pokok", "savings", "savings_liability", "pokok", "", "31001"},
		{"seed-map-savings-wajib", "savings", "savings_liability", "wajib", "", "31002"},
		{"seed-map-savings-sukarela", "savings", "savings_liability", "sukarela", "", "31003"},
		{"seed-map-savings-shu", "savings", "savings_liability", "shu", "", "31004"},
		{"seed-map-savings-khusus", "savings", "savings_liability", "khusus", "", "31004"},
		{"seed-map-withdrawal-cash-bank", "withdrawal", "cash_bank", "", "", "10200"},
		{"seed-map-withdrawal-pokok", "withdrawal", "savings_liability", "pokok", "", "31001"},
		{"seed-map-withdrawal-wajib", "withdrawal", "savings_liability", "wajib", "", "31002"},
		{"seed-map-withdrawal-sukarela", "withdrawal", "savings_liability", "sukarela", "", "31003"},
		{"seed-map-withdrawal-shu", "withdrawal", "savings_liability", "shu", "", "31004"},
		{"seed-map-withdrawal-khusus", "withdrawal", "savings_liability", "khusus", "", "31004"},
		{"seed-map-loan-cash-bank", "loan", "cash_bank", "", "", "10200"},
		{"seed-map-loan-regular-receivable", "loan", "loan_receivable", "", "regular", "14001"},
		{"seed-map-loan-secondary-receivable", "loan", "loan_receivable", "", "secondary_goods", "11102"},
		{"seed-map-loan-paylater-receivable", "loan", "loan_receivable", "", "goods_purchase_paylater", "11101"},
		{"seed-map-loan-regular-fee", "loan", "admin_fee_income", "", "regular", "40201"},
		{"seed-map-loan-secondary-income", "loan", "admin_fee_income", "", "secondary_goods", "40100"},
		{"seed-map-loan-primary-income", "loan", "admin_fee_income", "", "goods_purchase_paylater", "40101"},
		{"seed-map-repayment-cash-bank", "repayment", "cash_bank", "", "", "10200"},
		{"seed-map-repayment-regular-receivable", "repayment", "loan_receivable", "", "regular", "14001"},
		{"seed-map-repayment-secondary-receivable", "repayment", "loan_receivable", "", "secondary_goods", "11102"},
		{"seed-map-repayment-paylater-receivable", "repayment", "loan_receivable", "", "goods_purchase_paylater", "11101"},
		{"seed-map-manual-cash-bank", "manual", "cash_bank", "", "", "10200"},
	}
	var query strings.Builder
	query.WriteString(`INSERT INTO accounting_mappings (id,mapping_key,transaction_type,component,category,loan_type,coa_code,active)
		SELECT seed.id,seed.mapping_key,seed.transaction_type,seed.component,seed.category,seed.loan_type,seed.coa_code,TRUE
		FROM (`)
	for index, seed := range seeds {
		if index > 0 {
			query.WriteString(" UNION ALL ")
		}
		mappingKey := fmt.Sprintf("%s|%s|%s|%s||", seed.transactionType, seed.component, seed.category, seed.loanType)
		if index == 0 {
			fmt.Fprintf(&query, "SELECT '%s' AS id,'%s' AS mapping_key,'%s' AS transaction_type,'%s' AS component,'%s' AS category,'%s' AS loan_type,'%s' AS coa_code", seed.id, mappingKey, seed.transactionType, seed.component, seed.category, seed.loanType, seed.coaCode)
		} else {
			fmt.Fprintf(&query, "SELECT '%s','%s','%s','%s','%s','%s','%s'", seed.id, mappingKey, seed.transactionType, seed.component, seed.category, seed.loanType, seed.coaCode)
		}
	}
	query.WriteString(`) AS seed
		JOIN coa_accounts coa ON coa.code=seed.coa_code
		WHERE coa.active=TRUE AND coa.is_group=FALSE
		ON CONFLICT (mapping_key) DO NOTHING`)
	return query.String()
}

func Migrate(db *sql.DB) error {
	return MigrateTo(db, 0)
}

// MigrateTo applies pending migrations up to maxVersion. A maxVersion of zero
// applies every available migration. The seed importer uses the bounded form
// to stage historical legacy rows before the provenance protections are
// installed by migrations 15 and 16.
func MigrateTo(db *sql.DB, maxVersion int) error {
	if maxVersion < 0 {
		return fmt.Errorf("migration max version must be non-negative")
	}
	isSQLite := strings.Contains(strings.ToLower(fmt.Sprintf("%T", db.Driver())), "sqlite")
	if isSQLite {
		sqliteMigrationMu.Lock()
		defer sqliteMigrationMu.Unlock()
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY,
		name TEXT NOT NULL,
		applied_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
	)`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	for _, migration := range migrations {
		if maxVersion != 0 && migration.Version > maxVersion {
			break
		}
		applied, err := migrationApplied(db, migration.Version)
		if err != nil {
			return fmt.Errorf("check migration %03d %s: %w", migration.Version, migration.Name, err)
		}
		if applied {
			continue
		}
		if err := applyMigration(db, migration); err != nil {
			return fmt.Errorf("apply migration %03d %s: %w", migration.Version, migration.Name, err)
		}
	}
	return nil
}

func migrationApplied(db *sql.DB, version int) (bool, error) {
	var storedVersion int
	err := db.QueryRow(`SELECT version FROM schema_migrations WHERE version = $1`, version).Scan(&storedVersion)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func applyMigration(db *sql.DB, migration migration) error {
	isSQLite := strings.Contains(strings.ToLower(fmt.Sprintf("%T", db.Driver())), "sqlite")
	if isSQLite && (migration.Version == 9 || migration.Version == 12 || migration.Version == 19 || migration.Version == 22 || migration.Version == 23 || migration.Version == 26 || migration.Version == 28 || migration.Version == 29 || migration.Version == 30 || migration.Version == 31 || migration.Version == 43 || migration.Version == 53) {
		conn, err := db.Conn(context.Background())
		if err != nil {
			return err
		}
		defer conn.Close()
		var priorForeignKeys int
		if err := conn.QueryRowContext(context.Background(), `PRAGMA foreign_keys`).Scan(&priorForeignKeys); err != nil {
			return fmt.Errorf("read sqlite foreign keys: %w", err)
		}
		if _, err := conn.ExecContext(context.Background(), `PRAGMA foreign_keys = OFF`); err != nil {
			return err
		}
		migrationErr := applyMigrationOnTx(func() (*sql.Tx, error) {
			return conn.BeginTx(context.Background(), nil)
		}, migration, true)
		restoreSetting := "OFF"
		if priorForeignKeys != 0 {
			restoreSetting = "ON"
		}
		_, restoreErr := conn.ExecContext(context.Background(), `PRAGMA foreign_keys = `+restoreSetting)
		if migrationErr != nil {
			if restoreErr != nil {
				return fmt.Errorf("%v; restore sqlite foreign keys: %w", migrationErr, restoreErr)
			}
			return migrationErr
		}
		if restoreErr != nil {
			return fmt.Errorf("restore sqlite foreign keys: %w", restoreErr)
		}
		return nil
	}
	return applyMigrationOnTx(db.Begin, migration, isSQLite)
}

func applyMigrationOnTx(begin func() (*sql.Tx, error), migration migration, isSQLite bool) error {
	tx, err := begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if !isSQLite {
		// Serialize application migrations across processes. The transaction-level
		// lock is automatically released on commit/rollback and the in-transaction
		// recheck closes the race after Migrate's optimistic preflight query.
		if _, err := tx.Exec(`SELECT pg_advisory_xact_lock(1263488837, $1)`, migration.Version); err != nil {
			return err
		}
	}
	var alreadyApplied int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version=$1`, migration.Version).Scan(&alreadyApplied); err != nil {
		return err
	}
	if alreadyApplied != 0 {
		return tx.Commit()
	}
	if migration.Version == 33 && isSQLite {
		for _, tableName := range []string{"accounting_mappings", "financial_journal_entries", "financial_journal_lines", "loan_requests", "withdrawal_requests", "coa_accounts"} {
			var exists bool
			if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM sqlite_master WHERE type='table' AND name=$1)`, tableName).Scan(&exists); err != nil {
				return err
			}
			if !exists {
				// Some historical SQLite fixtures contain only their subject table
				// while marking every prior migration as applied. Leave v33 pending
				// until the complete production-shaped schema is available.
				return tx.Commit()
			}
		}
	}

	if migration.Version == 10 {
		// Preserve the oldest pending request per member. Later duplicates are
		// deterministically rejected before the unique index is installed.
		if _, err := tx.Exec(`UPDATE loan_requests SET status = 'rejected', updated_at = CURRENT_TIMESTAMP
			WHERE id IN (SELECT id FROM (SELECT id, ROW_NUMBER() OVER (PARTITION BY member_id ORDER BY created_at, id) AS sequence FROM loan_requests WHERE status = 'pending') ranked WHERE sequence > 1)`); err != nil {
			return err
		}
	}
	for _, statement := range migration.Statements {
		if (migration.Version == 36 || migration.Version == 42 || migration.Version == 44 || migration.Version == 50 || migration.Version == 57 || migration.Version == 59) && isSQLite && strings.Contains(statement, "ENABLE ROW LEVEL SECURITY") {
			continue
		}
		if migration.Version == 32 && isSQLite {
			// SQLite's legacy-term identity triggers already allow historical
			// product types; this PostgreSQL constraint correction is not needed.
			continue
		}
		if migration.Version == 31 {
			applicable, err := accountingMigrationStatementApplicable(tx, statement, isSQLite)
			if err != nil {
				return err
			}
			if !applicable {
				continue
			}
		}
		if _, err := tx.Exec(statement); err != nil {
			return err
		}
	}
	if migration.Version == 9 {
		if err := applyLoanScheduleMigration(tx, isSQLite); err != nil {
			return err
		}
	}
	if migration.Version == 11 {
		if err := enforceMaximumLoanTenor(tx, isSQLite); err != nil {
			return err
		}
	}
	if migration.Version == 12 {
		if err := addOfficerHierarchyAndApprovals(tx, isSQLite); err != nil {
			return err
		}
	}
	if migration.Version == 13 {
		if err := addMemberBackedOfficerAppointments(tx, isSQLite); err != nil {
			return err
		}
	}
	if migration.Version == 14 && !isSQLite {
		if err := lockOfficerTriggerFunctionSearchPath(tx); err != nil {
			return err
		}
	}
	if migration.Version == 15 {
		if err := enforceRequiredLoanType(tx, isSQLite); err != nil {
			return err
		}
	}
	if migration.Version == 16 {
		if err := addRegularLoanAdminFeeTerms(tx, isSQLite); err != nil {
			return err
		}
	}
	if migration.Version == 18 {
		if err := limitLoanAmountTo200M(tx, isSQLite); err != nil {
			return err
		}
	}
	if migration.Version == 19 {
		if err := addExtendedSavingCategories(tx, isSQLite); err != nil {
			return err
		}
	}
	if migration.Version == 20 {
		if err := addMemberBankDetailsAndSavingBasedLoanLimit(tx, isSQLite); err != nil {
			return err
		}
	}
	if migration.Version == 22 {
		if err := expandMemberTypes(tx, isSQLite); err != nil {
			return err
		}
	}
	if migration.Version == 23 {
		if err := addManualCashTransactions(tx, isSQLite); err != nil {
			return err
		}
	}
	if migration.Version == 27 {
		if err := changeLoanApprovalHierarchy(tx, isSQLite); err != nil {
			return err
		}
	}
	if migration.Version == 28 {
		if err := addSuperAdminSupport(tx, isSQLite); err != nil {
			return err
		}
	}
	if migration.Version == 29 {
		if err := addAdminRoleAndMemberTagihanConfig(tx, isSQLite); err != nil {
			return err
		}
	}
	if migration.Version == 30 {
		if err := addAdminLoanRequestIntakeAudit(tx, isSQLite); err != nil {
			return err
		}
	}
	if migration.Version == 31 {
		if err := relaxManualCashTransactionSourceProtection(tx, isSQLite); err != nil {
			return err
		}
	}
	if migration.Version == 34 {
		if err := addMemberTypeLoanLimitIntegrity(tx, isSQLite); err != nil {
			return err
		}
		if err := addLoanApprovalDisbursementIntegrity(tx, isSQLite); err != nil {
			return err
		}
	}
	if migration.Version == 35 {
		if err := fixBendaharaLoanDisbursementGuard(tx, isSQLite); err != nil {
			return err
		}
	}
	if migration.Version == 38 {
		if err := addOldNPPColumnIfMissing(tx, isSQLite); err != nil {
			return err
		}
	}
	if migration.Version == 39 {
		if err := allowNonCashGeneralJournalApproval(tx, isSQLite); err != nil {
			return err
		}
	}
	if migration.Version == 40 {
		if err := addLoanRepaymentAuditProtection(tx, isSQLite); err != nil {
			return err
		}
	}
	if migration.Version == 41 {
		if err := allowAddedRepaymentAuditActions(tx, isSQLite); err != nil {
			return err
		}
	}
	if migration.Version == 42 {
		if err := allowUndisbursedLoanRequestCancellation(tx, isSQLite); err != nil {
			return err
		}
	}
	if migration.Version == 43 {
		if err := addVoucherLoans(tx, isSQLite); err != nil {
			return err
		}
	}
	if migration.Version == 45 {
		if err := addAdminLoanLimitOverrideAndWithdrawalDisbursement(tx, isSQLite); err != nil {
			return err
		}
	}
	if migration.Version == 46 {
		if err := finalizeLegacyWithdrawalsAwaitingKetuaUtama(tx, isSQLite); err != nil {
			return err
		}
	}
	if migration.Version == 47 {
		if err := addLoanApprovalDisbursementIntegrity(tx, isSQLite); err != nil {
			return err
		}
	}
	if migration.Version == 48 {
		if err := updateMemberTypeLoanLimitCalculation(tx, isSQLite); err != nil {
			return err
		}
	}
	if migration.Version == 51 {
		if err := allowAutoApprovedImportedLoans(tx, isSQLite); err != nil {
			return err
		}
	}
	if migration.Version == 52 {
		if err := refreshAutoApprovedImportedLoanGuards(tx, isSQLite); err != nil {
			return err
		}
	}
	if migration.Version == 53 {
		if err := addRetirementLoanSupport(tx, isSQLite); err != nil {
			return err
		}
	}
	if migration.Version == 55 {
		if err := addSuperAdminWithdrawalDisbursementOverrideAudit(tx, isSQLite); err != nil {
			return err
		}
	}
	if migration.Version == 56 {
		if err := allowSuperAdminWithdrawalDisbursementInGuard(tx, isSQLite); err != nil {
			return err
		}
	}
	if migration.Version == 60 {
		statements := []string{`ALTER TABLE journal_deletions ENABLE ROW LEVEL SECURITY`,
			`DROP TRIGGER protect_manual_cash_transactions_immutable ON manual_cash_transactions`,
			`CREATE TRIGGER protect_manual_cash_transactions_immutable BEFORE UPDATE ON manual_cash_transactions
FOR EACH ROW EXECUTE FUNCTION protect_manual_cash_transactions_immutable()`,
			`CREATE FUNCTION guard_journal_cash_delete() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF EXISTS (
    SELECT 1 FROM journal_deletions d
    JOIN journal_corrections c ON c.id=d.request_id AND c.journal_id=d.journal_id
    JOIN financial_journal_entries e ON e.id=d.journal_id AND e.transaction_id=d.transaction_id
    WHERE d.transaction_id=OLD.id AND e.transaction_type='manual' AND e.reversal_of IS NULL
      AND c.action='delete' AND c.status='approved' AND c.decided_by=d.approved_by
) THEN RETURN OLD; END IF;
    RAISE EXCEPTION 'manual cash transactions are immutable';
END $$`,
			`CREATE TRIGGER protect_manual_cash_transactions_delete BEFORE DELETE ON manual_cash_transactions
FOR EACH ROW EXECUTE FUNCTION guard_journal_cash_delete()`,
		}
		if isSQLite {
			statements = []string{`DROP TRIGGER protect_manual_cash_transactions_delete`,
				`CREATE TRIGGER protect_manual_cash_transactions_delete BEFORE DELETE ON manual_cash_transactions
WHEN NOT EXISTS (
    SELECT 1 FROM journal_deletions d
    JOIN journal_corrections c ON c.id=d.request_id AND c.journal_id=d.journal_id
    JOIN financial_journal_entries e ON e.id=d.journal_id AND e.transaction_id=d.transaction_id
    WHERE d.transaction_id=OLD.id AND e.transaction_type='manual' AND e.reversal_of IS NULL
      AND c.action='delete' AND c.status='approved' AND c.decided_by=d.approved_by
)
BEGIN SELECT RAISE(ABORT, 'manual cash transactions are immutable'); END`,
			}
		}
		for _, statement := range statements {
			if _, err := tx.Exec(statement); err != nil {
				return err
			}
		}
	}
	if migration.Version == 57 {
		if err := addLoanRemovalAuditProtection(tx, isSQLite); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(
		`INSERT INTO schema_migrations (version, name) VALUES ($1, $2)`,
		migration.Version,
		migration.Name,
	); err != nil {
		return err
	}
	return tx.Commit()
}

func allowNonCashGeneralJournalApproval(tx *sql.Tx, isSQLite bool) error {
	const approvedDraftCheck = `
		(status='pending' AND approved_by IS NULL AND transaction_id IS NULL AND approved_at IS NULL)
		OR
		(status='approved' AND approved_by IS NOT NULL AND approved_at IS NOT NULL
			AND (entry_type='journal' OR transaction_id IS NOT NULL))`
	if !isSQLite {
		if _, err := tx.Exec(`ALTER TABLE manual_cash_transaction_drafts DROP CONSTRAINT IF EXISTS manual_cash_transaction_drafts_check`); err != nil {
			return fmt.Errorf("drop manual cash draft approval constraint: %w", err)
		}
		if _, err := tx.Exec(`ALTER TABLE manual_cash_transaction_drafts ADD CONSTRAINT manual_cash_transaction_drafts_approval_state_check CHECK (` + approvedDraftCheck + `)`); err != nil {
			return fmt.Errorf("allow non-cash journal draft approval: %w", err)
		}
		return nil
	}

	statements := []string{
		`CREATE TABLE manual_cash_transaction_drafts_v39 (
			id TEXT PRIMARY KEY,
			entry_type TEXT NOT NULL CHECK (entry_type IN ('cash','journal')),
			payload TEXT NOT NULL,
			status TEXT NOT NULL CHECK (status IN ('pending','approved')),
			recorded_by TEXT NOT NULL REFERENCES users(id),
			approved_by TEXT NULL REFERENCES users(id),
			transaction_id TEXT NULL UNIQUE REFERENCES manual_cash_transactions(id),
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			approved_at TIMESTAMP NULL,
			CONSTRAINT manual_cash_transaction_drafts_approval_state_check CHECK (` + approvedDraftCheck + `)
		)`,
		`INSERT INTO manual_cash_transaction_drafts_v39
			(id,entry_type,payload,status,recorded_by,approved_by,transaction_id,created_at,updated_at,approved_at)
			SELECT id,entry_type,payload,status,recorded_by,approved_by,transaction_id,created_at,updated_at,approved_at
			FROM manual_cash_transaction_drafts`,
		`DROP TABLE manual_cash_transaction_drafts`,
		`ALTER TABLE manual_cash_transaction_drafts_v39 RENAME TO manual_cash_transaction_drafts`,
		`CREATE INDEX idx_manual_cash_transaction_drafts_pending ON manual_cash_transaction_drafts(entry_type,status,created_at)`,
	}
	for _, statement := range statements {
		if _, err := tx.Exec(statement); err != nil {
			return fmt.Errorf("rebuild manual cash transaction drafts: %w", err)
		}
	}
	return nil
}

func addOldNPPColumnIfMissing(tx *sql.Tx, isSQLite bool) error {
	var columnCount int
	query := `SELECT COUNT(*) FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='members' AND column_name='old_npp'`
	if isSQLite {
		query = `SELECT COUNT(*) FROM pragma_table_info('members') WHERE name='old_npp'`
	}
	if err := tx.QueryRow(query).Scan(&columnCount); err != nil {
		return err
	}
	if columnCount != 0 {
		return nil
	}
	_, err := tx.Exec(`ALTER TABLE members ADD COLUMN old_npp TEXT`)
	return err
}

func accountingMigrationStatementApplicable(tx *sql.Tx, statement string, isSQLite bool) (bool, error) {
	fields := strings.Fields(statement)
	if len(fields) < 3 {
		return true, nil
	}
	tableName := ""
	switch {
	case fields[0] == "ALTER" && fields[1] == "TABLE":
		tableName = fields[2]
	case fields[0] == "UPDATE":
		tableName = fields[1]
	default:
		return true, nil
	}
	if isSQLite {
		var exists bool
		err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM sqlite_master WHERE type='table' AND name=$1)`, tableName).Scan(&exists)
		return exists, err
	}
	var exists bool
	err := tx.QueryRow(`SELECT to_regclass($1) IS NOT NULL`, tableName).Scan(&exists)
	return exists, err
}

func expandMemberTypes(tx *sql.Tx, isSQLite bool) error {
	if !isSQLite {
		for _, statement := range []string{
			`ALTER TABLE members DROP CONSTRAINT IF EXISTS members_member_type_check`,
			`UPDATE members SET member_type='customer' WHERE member_type='self_employed'`,
			`ALTER TABLE members ADD CONSTRAINT members_member_type_check CHECK (member_type IN ('employee', 'contract_worker', 'daily_worker', 'customer'))`,
		} {
			if _, err := tx.Exec(statement); err != nil {
				return err
			}
		}
		return nil
	}

	statements := []string{
		`DROP TRIGGER IF EXISTS protect_last_ketua_utama_member_deactivation`,
		`DROP TRIGGER IF EXISTS suspend_officer_on_member_deactivation`,
		`DROP TRIGGER IF EXISTS protect_last_ketua_utama_appointment`,
		`CREATE TABLE members_v22 (
			id TEXT PRIMARY KEY,
			member_no TEXT NOT NULL UNIQUE,
			full_name TEXT NOT NULL,
			phone TEXT NOT NULL DEFAULT '',
			address TEXT NOT NULL DEFAULT '',
			join_date TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'inactive', 'suspended')),
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			member_type TEXT NOT NULL DEFAULT 'employee' CHECK (member_type IN ('employee', 'contract_worker', 'daily_worker', 'customer')),
			bank_name TEXT NOT NULL DEFAULT '',
			bank_account TEXT NOT NULL DEFAULT ''
		)`,
		`INSERT INTO members_v22 (id,member_no,full_name,phone,address,join_date,status,created_at,updated_at,member_type,bank_name,bank_account)
			SELECT id,member_no,full_name,phone,address,join_date,status,created_at,updated_at,
				CASE WHEN member_type='self_employed' THEN 'customer' ELSE member_type END,
				bank_name,bank_account
			FROM members`,
		`DROP TABLE members`,
		`ALTER TABLE members_v22 RENAME TO members`,
	}
	for _, statement := range statements {
		if _, err := tx.Exec(statement); err != nil {
			return err
		}
	}

	var officerAppointmentsExists bool
	if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM sqlite_master WHERE type='table' AND name='officer_appointments')`).Scan(&officerAppointmentsExists); err != nil {
		return err
	}
	if !officerAppointmentsExists {
		return nil
	}

	triggerStatements := []string{
		`CREATE TRIGGER protect_last_ketua_utama_member_deactivation
			 BEFORE UPDATE OF status ON members
			 WHEN OLD.status='active' AND NEW.status<>'active'
			  AND EXISTS (SELECT 1 FROM officer_appointments WHERE member_id=OLD.id AND role='ketua_utama' AND active=TRUE)
			  AND (SELECT COUNT(*) FROM officer_appointments oa JOIN members m ON m.id=oa.member_id WHERE oa.role='ketua_utama' AND oa.active=TRUE AND m.status='active') <= 1
			 BEGIN SELECT RAISE(ABORT, 'at least one active Ketua Utama is required'); END`,
		`CREATE TRIGGER suspend_officer_on_member_deactivation
			 AFTER UPDATE OF status ON members
			 WHEN OLD.status='active' AND NEW.status<>'active'
			 BEGIN UPDATE officer_appointments SET active=FALSE,updated_at=CURRENT_TIMESTAMP WHERE member_id=NEW.id AND active=TRUE; END`,
		`CREATE TRIGGER protect_last_ketua_utama_appointment
			 BEFORE UPDATE OF role,active ON officer_appointments
			 WHEN OLD.role='ketua_utama' AND OLD.active=TRUE AND (NEW.role<>'ketua_utama' OR NEW.active=FALSE)
			  AND EXISTS (SELECT 1 FROM members WHERE id=OLD.member_id AND status='active')
			  AND (SELECT COUNT(*) FROM officer_appointments oa JOIN members m ON m.id=oa.member_id WHERE oa.role='ketua_utama' AND oa.active=TRUE AND m.status='active') <= 1
			 BEGIN SELECT RAISE(ABORT, 'at least one active Ketua Utama is required'); END`,
	}
	for _, statement := range triggerStatements {
		if _, err := tx.Exec(statement); err != nil {
			return err
		}
	}
	return nil
}

func addManualCashTransactions(tx *sql.Tx, isSQLite bool) error {
	var officerAppointmentsExists bool
	if isSQLite {
		if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM sqlite_master WHERE type='table' AND name='officer_appointments')`).Scan(&officerAppointmentsExists); err != nil {
			return fmt.Errorf("check Officer appointments: %w", err)
		}
	} else {
		if err := tx.QueryRow(`SELECT to_regclass('officer_appointments') IS NOT NULL`).Scan(&officerAppointmentsExists); err != nil {
			return fmt.Errorf("check Officer appointments: %w", err)
		}
	}

	if !officerAppointmentsExists {
		return addManualCashTransactionTables(tx, isSQLite)
	}

	if isSQLite {
		statements := []string{
			`DROP TRIGGER IF EXISTS protect_last_ketua_utama_member_deactivation`,
			`DROP TRIGGER IF EXISTS suspend_officer_on_member_deactivation`,
			`DROP TRIGGER IF EXISTS protect_last_ketua_utama_appointment`,
			`CREATE TABLE officer_appointments_v23 (
				id TEXT PRIMARY KEY,
				member_id TEXT NOT NULL UNIQUE,
				role TEXT NOT NULL CHECK (role IN ('manager','bendahara','ketua_i','ketua_ii','ketua_utama')),
				active BOOLEAN NOT NULL DEFAULT TRUE,
				created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				FOREIGN KEY (member_id) REFERENCES members(id)
			)`,
			`INSERT INTO officer_appointments_v23 (id,member_id,role,active,created_at,updated_at)
			 SELECT id,member_id,role,active,created_at,updated_at FROM officer_appointments`,
			`DROP TABLE officer_appointments`,
			`ALTER TABLE officer_appointments_v23 RENAME TO officer_appointments`,
			`CREATE INDEX idx_officer_appointments_role_active ON officer_appointments(role,active)`,
			`CREATE TRIGGER protect_last_ketua_utama_member_deactivation
				 BEFORE UPDATE OF status ON members
				 WHEN OLD.status='active' AND NEW.status<>'active'
				  AND EXISTS (SELECT 1 FROM officer_appointments WHERE member_id=OLD.id AND role='ketua_utama' AND active=TRUE)
				  AND (SELECT COUNT(*) FROM officer_appointments oa JOIN members m ON m.id=oa.member_id WHERE oa.role='ketua_utama' AND oa.active=TRUE AND m.status='active') <= 1
				 BEGIN SELECT RAISE(ABORT, 'at least one active Ketua Utama is required'); END`,
			`CREATE TRIGGER suspend_officer_on_member_deactivation
				 AFTER UPDATE OF status ON members
				 WHEN OLD.status='active' AND NEW.status<>'active'
				 BEGIN UPDATE officer_appointments SET active=FALSE,updated_at=CURRENT_TIMESTAMP WHERE member_id=NEW.id AND active=TRUE; END`,
			`CREATE TRIGGER protect_last_ketua_utama_appointment
				 BEFORE UPDATE OF role,active ON officer_appointments
				 WHEN OLD.role='ketua_utama' AND OLD.active=TRUE AND (NEW.role<>'ketua_utama' OR NEW.active=FALSE)
				  AND EXISTS (SELECT 1 FROM members WHERE id=OLD.member_id AND status='active')
				  AND (SELECT COUNT(*) FROM officer_appointments oa JOIN members m ON m.id=oa.member_id WHERE oa.role='ketua_utama' AND oa.active=TRUE AND m.status='active') <= 1
				 BEGIN SELECT RAISE(ABORT, 'at least one active Ketua Utama is required'); END`,
		}
		for _, statement := range statements {
			if _, err := tx.Exec(statement); err != nil {
				return fmt.Errorf("expand Officer roles: %w", err)
			}
		}
	} else {
		for _, statement := range []string{
			`ALTER TABLE officer_appointments DROP CONSTRAINT IF EXISTS officer_appointments_role_check`,
			`ALTER TABLE officer_appointments ADD CONSTRAINT officer_appointments_role_check CHECK (role IN ('manager','bendahara','ketua_i','ketua_ii','ketua_utama'))`,
		} {
			if _, err := tx.Exec(statement); err != nil {
				return fmt.Errorf("expand Officer roles: %w", err)
			}
		}
	}

	return addManualCashTransactionTables(tx, isSQLite)
}

func addManualCashTransactionTables(tx *sql.Tx, isSQLite bool) error {
	statements := []string{
		`CREATE TABLE cash_transaction_categories (
			id TEXT PRIMARY KEY,
			direction TEXT NOT NULL CHECK (direction IN ('cash_in','cash_out')),
			name TEXT NOT NULL,
			active BOOLEAN NOT NULL DEFAULT TRUE,
			created_by TEXT NULL,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (created_by) REFERENCES users(id)
		)`,
		`CREATE UNIQUE INDEX idx_cash_transaction_categories_direction_name ON cash_transaction_categories(direction, lower(name))`,
		`CREATE TABLE manual_cash_transaction_sequences (
			transaction_date TEXT PRIMARY KEY,
			next_sequence INTEGER NOT NULL CHECK (next_sequence > 0)
		)`,
		`CREATE TABLE manual_cash_transactions (
			id TEXT PRIMARY KEY,
			transaction_date TEXT NOT NULL,
			direction TEXT NOT NULL CHECK (direction IN ('cash_in','cash_out')),
			category_id TEXT NOT NULL,
			description TEXT NOT NULL,
			amount BIGINT NOT NULL CHECK (amount > 0),
			reference_no TEXT NOT NULL UNIQUE,
			note TEXT NOT NULL DEFAULT '',
			recorded_by TEXT NOT NULL,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (category_id) REFERENCES cash_transaction_categories(id),
			FOREIGN KEY (recorded_by) REFERENCES users(id)
		)`,
		`CREATE INDEX idx_manual_cash_transactions_date ON manual_cash_transactions(transaction_date, created_at)`,
		`CREATE INDEX idx_manual_cash_transactions_direction_category ON manual_cash_transactions(direction, category_id)`,
		`CREATE TABLE cash_transaction_category_audits (
			id TEXT PRIMARY KEY,
			category_id TEXT NOT NULL,
			actor_id TEXT NOT NULL,
			action TEXT NOT NULL CHECK (action IN ('created','renamed','deactivated','reactivated')),
			old_name TEXT NOT NULL DEFAULT '',
			new_name TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (category_id) REFERENCES cash_transaction_categories(id),
			FOREIGN KEY (actor_id) REFERENCES users(id)
		)`,
		`CREATE INDEX idx_cash_transaction_category_audits_category ON cash_transaction_category_audits(category_id, created_at)`,
		`INSERT INTO cash_transaction_categories (id,direction,name) VALUES
			('cash-in-pendapatan-jasa','cash_in','Pendapatan Jasa'),
			('cash-in-pengembalian-dana','cash_in','Pengembalian Dana'),
			('cash-in-penerimaan-lainnya','cash_in','Penerimaan Lainnya'),
			('cash-out-atk','cash_out','ATK'),
			('cash-out-transportasi','cash_out','Transportasi'),
			('cash-out-konsumsi','cash_out','Konsumsi'),
			('cash-out-utilitas','cash_out','Utilitas'),
			('cash-out-biaya-bank','cash_out','Biaya Bank'),
			('cash-out-pemeliharaan','cash_out','Pemeliharaan'),
			('cash-out-pengeluaran-lainnya','cash_out','Pengeluaran Lainnya')`,
	}
	if isSQLite {
		statements = append(statements,
			`CREATE TRIGGER protect_manual_cash_transactions_immutable
				 BEFORE UPDATE ON manual_cash_transactions
				 BEGIN SELECT RAISE(ABORT, 'manual cash transactions are immutable'); END`,
			`CREATE TRIGGER protect_manual_cash_transactions_delete
				 BEFORE DELETE ON manual_cash_transactions
				 BEGIN SELECT RAISE(ABORT, 'manual cash transactions are immutable'); END`,
			`CREATE TRIGGER protect_cash_transaction_category_name
				 BEFORE UPDATE OF name ON cash_transaction_categories
				 WHEN EXISTS (SELECT 1 FROM manual_cash_transactions WHERE category_id=OLD.id)
				 BEGIN SELECT RAISE(ABORT, 'used cash transaction category names are immutable'); END`)
	}
	for _, statement := range statements {
		if _, err := tx.Exec(statement); err != nil {
			return fmt.Errorf("create manual cash transaction schema: %w", err)
		}
	}
	if !isSQLite {
		for _, statement := range []string{
			`CREATE FUNCTION protect_manual_cash_transactions_immutable() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'manual cash transactions are immutable'; END $$`,
			`CREATE TRIGGER protect_manual_cash_transactions_immutable BEFORE UPDATE OR DELETE ON manual_cash_transactions FOR EACH ROW EXECUTE FUNCTION protect_manual_cash_transactions_immutable()`,
			`CREATE FUNCTION protect_cash_transaction_category_name() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF EXISTS (SELECT 1 FROM manual_cash_transactions WHERE category_id=OLD.id) AND NEW.name IS DISTINCT FROM OLD.name THEN RAISE EXCEPTION 'used cash transaction category names are immutable'; END IF; RETURN NEW; END $$`,
			`CREATE TRIGGER protect_cash_transaction_category_name BEFORE UPDATE OF name ON cash_transaction_categories FOR EACH ROW EXECUTE FUNCTION protect_cash_transaction_category_name()`,
		} {
			if _, err := tx.Exec(statement); err != nil {
				return fmt.Errorf("protect manual cash transaction schema: %w", err)
			}
		}
		for _, table := range []string{"cash_transaction_categories", "manual_cash_transaction_sequences", "manual_cash_transactions", "cash_transaction_category_audits"} {
			if _, err := tx.Exec(`ALTER TABLE ` + table + ` ENABLE ROW LEVEL SECURITY`); err != nil {
				return fmt.Errorf("secure manual cash transaction table %s: %w", table, err)
			}
		}
	}
	return nil
}

func addExtendedSavingCategories(tx *sql.Tx, isSQLite bool) error {
	if !isSQLite {
		if _, err := tx.Exec(`ALTER TABLE saving_records DROP CONSTRAINT IF EXISTS saving_records_category_check`); err != nil {
			return err
		}
		_, err := tx.Exec(`ALTER TABLE saving_records ADD CONSTRAINT saving_records_category_check CHECK (category IN ('pokok', 'wajib', 'sukarela', 'shu', 'khusus')) NOT VALID`)
		return err
	}
	var tableName string
	if err := tx.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name='saving_records'`).Scan(&tableName); err == sql.ErrNoRows {
		return nil
	} else if err != nil {
		return err
	}

	statements := []string{
		`DROP TRIGGER IF EXISTS saving_records_amount_aggregate_insert`,
		`DROP TRIGGER IF EXISTS saving_records_amount_aggregate_update`,
		`DROP TRIGGER IF EXISTS saving_records_amount_aggregate_delete`,
		`CREATE TABLE saving_records_v19 (
			id TEXT PRIMARY KEY,
			member_id TEXT NOT NULL,
			type TEXT NOT NULL CHECK (type IN ('deposit', 'withdrawal')),
			amount INTEGER NOT NULL CHECK (amount > 0),
			record_date TEXT NOT NULL,
			reference_no TEXT NOT NULL DEFAULT '',
			note TEXT NOT NULL DEFAULT '',
			recorded_by TEXT NOT NULL,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			category TEXT NOT NULL DEFAULT 'sukarela' CHECK (category IN ('pokok', 'wajib', 'sukarela', 'shu', 'khusus')),
			FOREIGN KEY (member_id) REFERENCES members(id),
			FOREIGN KEY (recorded_by) REFERENCES users(id)
		)`,
		`INSERT INTO saving_records_v19 (id,member_id,type,amount,record_date,reference_no,note,recorded_by,created_at,category)
		 SELECT id,member_id,type,amount,record_date,reference_no,note,recorded_by,created_at,category FROM saving_records`,
		`DROP TABLE saving_records`,
		`ALTER TABLE saving_records_v19 RENAME TO saving_records`,
	}
	for _, statement := range statements {
		if _, err := tx.Exec(statement); err != nil {
			return err
		}
	}
	for _, statement := range sqliteSavingRecordAggregateStatements() {
		if _, err := tx.Exec(statement); err != nil {
			return err
		}
	}
	return nil
}

func sqliteSavingRecordAggregateStatements() []string {
	return []string{
		`CREATE TRIGGER saving_records_amount_aggregate_insert BEFORE INSERT ON saving_records BEGIN UPDATE monetary_aggregate_totals SET saving_records_total=CASE WHEN typeof(NEW.amount)<>'integer' THEN RAISE(ABORT,'invalid monetary amount') WHEN NEW.amount>9223372036854775807-saving_records_total THEN RAISE(ABORT,'monetary aggregate capacity exceeded') ELSE saving_records_total+NEW.amount END WHERE singleton=1; SELECT CASE WHEN changes()<>1 THEN RAISE(ABORT,'monetary aggregate ledger is required') END; END`,
		`CREATE TRIGGER saving_records_amount_aggregate_update BEFORE UPDATE OF amount ON saving_records BEGIN UPDATE monetary_aggregate_totals SET saving_records_total=CASE WHEN typeof(NEW.amount)<>'integer' OR typeof(OLD.amount)<>'integer' THEN RAISE(ABORT,'invalid monetary amount') WHEN NEW.amount>OLD.amount AND NEW.amount-OLD.amount>9223372036854775807-saving_records_total THEN RAISE(ABORT,'monetary aggregate capacity exceeded') WHEN NEW.amount<OLD.amount AND saving_records_total<OLD.amount-NEW.amount THEN RAISE(ABORT,'invalid monetary aggregate total') WHEN NEW.amount>OLD.amount THEN saving_records_total+(NEW.amount-OLD.amount) WHEN NEW.amount<OLD.amount THEN saving_records_total-(OLD.amount-NEW.amount) ELSE saving_records_total END WHERE singleton=1; SELECT CASE WHEN changes()<>1 THEN RAISE(ABORT,'monetary aggregate ledger is required') END; END`,
		`CREATE TRIGGER saving_records_amount_aggregate_delete BEFORE DELETE ON saving_records BEGIN UPDATE monetary_aggregate_totals SET saving_records_total=CASE WHEN typeof(OLD.amount)<>'integer' OR saving_records_total<OLD.amount THEN RAISE(ABORT,'invalid monetary aggregate total') ELSE saving_records_total-OLD.amount END WHERE singleton=1; SELECT CASE WHEN changes()<>1 THEN RAISE(ABORT,'monetary aggregate ledger is required') END; END`,
	}
}

func limitLoanAmountTo200M(tx *sql.Tx, isSQLite bool) error {
	var statements []string
	if isSQLite {
		statements = []string{
			`DROP INDEX IF EXISTS idx_loans_one_active_per_member`,
			`CREATE TRIGGER loan_requests_requested_amount_limit_insert BEFORE INSERT ON loan_requests WHEN NEW.requested_amount > 200000000 BEGIN SELECT RAISE(ABORT, 'loan amount exceeds maximum'); END`,
			`CREATE TRIGGER loan_requests_requested_amount_limit_update BEFORE UPDATE OF requested_amount ON loan_requests WHEN NEW.requested_amount > 200000000 BEGIN SELECT RAISE(ABORT, 'loan amount exceeds maximum'); END`,
			`CREATE TRIGGER loan_requests_proposed_amount_limit_insert BEFORE INSERT ON loan_requests WHEN NEW.proposed_approved_amount IS NOT NULL AND NEW.proposed_approved_amount > 200000000 BEGIN SELECT RAISE(ABORT, 'approved loan amount exceeds maximum'); END`,
			`CREATE TRIGGER loan_requests_proposed_amount_limit_update BEFORE UPDATE OF proposed_approved_amount ON loan_requests WHEN NEW.proposed_approved_amount IS NOT NULL AND NEW.proposed_approved_amount > 200000000 BEGIN SELECT RAISE(ABORT, 'approved loan amount exceeds maximum'); END`,
			`CREATE TRIGGER loans_approved_amount_limit_insert BEFORE INSERT ON loans WHEN NEW.approved_amount > 200000000 BEGIN SELECT RAISE(ABORT, 'approved loan amount exceeds maximum'); END`,
			`CREATE TRIGGER loans_approved_amount_limit_update BEFORE UPDATE OF approved_amount ON loans WHEN NEW.approved_amount > 200000000 BEGIN SELECT RAISE(ABORT, 'approved loan amount exceeds maximum'); END`,
		}
	} else {
		statements = []string{
			`DROP INDEX IF EXISTS idx_loans_one_active_per_member`,
			`ALTER TABLE loan_requests ADD CONSTRAINT loan_requests_requested_amount_max CHECK (requested_amount <= 200000000) NOT VALID`,
			`ALTER TABLE loan_requests ADD CONSTRAINT loan_requests_proposed_approved_amount_max CHECK (proposed_approved_amount IS NULL OR proposed_approved_amount <= 200000000) NOT VALID`,
			`ALTER TABLE loans ADD CONSTRAINT loans_approved_amount_max CHECK (approved_amount <= 200000000) NOT VALID`,
		}
	}
	for _, statement := range statements {
		if _, err := tx.Exec(statement); err != nil {
			return err
		}
	}
	return nil
}

func addMemberBankDetailsAndSavingBasedLoanLimit(tx *sql.Tx, isSQLite bool) error {
	statements := []string{
		`ALTER TABLE members ADD COLUMN bank_name TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE members ADD COLUMN bank_account TEXT NOT NULL DEFAULT ''`,
	}
	if isSQLite {
		var loanTableCount int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name IN ('loan_requests','saving_records','loans')`).Scan(&loanTableCount); err != nil {
			return err
		}
		if loanTableCount < 3 {
			for _, statement := range statements {
				if _, err := tx.Exec(statement); err != nil {
					return err
				}
			}
			return nil
		}
		statements = []string{
			`ALTER TABLE members ADD COLUMN bank_name TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE members ADD COLUMN bank_account TEXT NOT NULL DEFAULT ''`,
			`DROP TRIGGER IF EXISTS loan_requests_requested_amount_limit_insert`,
			`DROP TRIGGER IF EXISTS loan_requests_requested_amount_limit_update`,
			`DROP TRIGGER IF EXISTS loan_requests_proposed_amount_limit_insert`,
			`DROP TRIGGER IF EXISTS loan_requests_proposed_amount_limit_update`,
			`DROP TRIGGER IF EXISTS loans_approved_amount_limit_insert`,
			`DROP TRIGGER IF EXISTS loans_approved_amount_limit_update`,
			`CREATE TRIGGER loan_requests_requested_amount_savings_limit_insert BEFORE INSERT ON loan_requests WHEN NEW.requested_amount > COALESCE((SELECT SUM(CASE WHEN type='deposit' THEN amount ELSE -amount END) FROM saving_records WHERE member_id=NEW.member_id),0) * 4 BEGIN SELECT RAISE(ABORT,'loan amount exceeds four times saving balance'); END`,
			`CREATE TRIGGER loan_requests_requested_amount_savings_limit_update BEFORE UPDATE OF requested_amount,member_id ON loan_requests WHEN NEW.requested_amount > COALESCE((SELECT SUM(CASE WHEN type='deposit' THEN amount ELSE -amount END) FROM saving_records WHERE member_id=NEW.member_id),0) * 4 BEGIN SELECT RAISE(ABORT,'loan amount exceeds four times saving balance'); END`,
			`CREATE TRIGGER loan_requests_proposed_amount_savings_limit_insert BEFORE INSERT ON loan_requests WHEN NEW.proposed_approved_amount IS NOT NULL AND NEW.proposed_approved_amount > COALESCE((SELECT SUM(CASE WHEN type='deposit' THEN amount ELSE -amount END) FROM saving_records WHERE member_id=NEW.member_id),0) * 4 BEGIN SELECT RAISE(ABORT,'approved loan amount exceeds four times saving balance'); END`,
			`CREATE TRIGGER loan_requests_proposed_amount_savings_limit_update BEFORE UPDATE OF proposed_approved_amount,member_id ON loan_requests WHEN NEW.proposed_approved_amount IS NOT NULL AND NEW.proposed_approved_amount > COALESCE((SELECT SUM(CASE WHEN type='deposit' THEN amount ELSE -amount END) FROM saving_records WHERE member_id=NEW.member_id),0) * 4 BEGIN SELECT RAISE(ABORT,'approved loan amount exceeds four times saving balance'); END`,
			`CREATE TRIGGER loans_approved_amount_savings_limit_insert BEFORE INSERT ON loans WHEN NEW.approved_amount > COALESCE((SELECT SUM(CASE WHEN type='deposit' THEN amount ELSE -amount END) FROM saving_records WHERE member_id=NEW.member_id),0) * 4 BEGIN SELECT RAISE(ABORT,'approved loan amount exceeds four times saving balance'); END`,
			`CREATE TRIGGER loans_approved_amount_savings_limit_update BEFORE UPDATE OF approved_amount,member_id ON loans WHEN NEW.approved_amount > COALESCE((SELECT SUM(CASE WHEN type='deposit' THEN amount ELSE -amount END) FROM saving_records WHERE member_id=NEW.member_id),0) * 4 BEGIN SELECT RAISE(ABORT,'approved loan amount exceeds four times saving balance'); END`,
		}
	} else {
		statements = []string{
			`ALTER TABLE members ADD COLUMN bank_name TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE members ADD COLUMN bank_account TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE loan_requests DROP CONSTRAINT IF EXISTS loan_requests_requested_amount_max`,
			`ALTER TABLE loan_requests DROP CONSTRAINT IF EXISTS loan_requests_proposed_approved_amount_max`,
			`ALTER TABLE loans DROP CONSTRAINT IF EXISTS loans_approved_amount_max`,
			`CREATE OR REPLACE FUNCTION validate_loan_request_amount_against_savings() RETURNS trigger LANGUAGE plpgsql AS $$ DECLARE saving_balance NUMERIC; BEGIN SELECT COALESCE(SUM(CASE WHEN type='deposit' THEN amount::NUMERIC ELSE -amount::NUMERIC END),0) INTO saving_balance FROM saving_records WHERE member_id=NEW.member_id; IF NEW.requested_amount::NUMERIC > saving_balance * 4 THEN RAISE EXCEPTION 'loan amount exceeds four times saving balance'; END IF; RETURN NEW; END $$`,
			`DROP TRIGGER IF EXISTS loan_requests_requested_amount_savings_limit ON loan_requests`,
			`CREATE TRIGGER loan_requests_requested_amount_savings_limit BEFORE INSERT OR UPDATE OF requested_amount,member_id ON loan_requests FOR EACH ROW EXECUTE FUNCTION validate_loan_request_amount_against_savings()`,
			`CREATE OR REPLACE FUNCTION validate_loan_proposed_amount_against_savings() RETURNS trigger LANGUAGE plpgsql AS $$ DECLARE saving_balance NUMERIC; BEGIN SELECT COALESCE(SUM(CASE WHEN type='deposit' THEN amount::NUMERIC ELSE -amount::NUMERIC END),0) INTO saving_balance FROM saving_records WHERE member_id=NEW.member_id; IF NEW.proposed_approved_amount IS NOT NULL AND NEW.proposed_approved_amount::NUMERIC > saving_balance * 4 THEN RAISE EXCEPTION 'approved loan amount exceeds four times saving balance'; END IF; RETURN NEW; END $$`,
			`DROP TRIGGER IF EXISTS loan_requests_proposed_amount_savings_limit ON loan_requests`,
			`CREATE TRIGGER loan_requests_proposed_amount_savings_limit BEFORE INSERT OR UPDATE OF proposed_approved_amount,member_id ON loan_requests FOR EACH ROW EXECUTE FUNCTION validate_loan_proposed_amount_against_savings()`,
			`CREATE OR REPLACE FUNCTION validate_loan_approved_amount_against_savings() RETURNS trigger LANGUAGE plpgsql AS $$ DECLARE saving_balance NUMERIC; BEGIN SELECT COALESCE(SUM(CASE WHEN type='deposit' THEN amount::NUMERIC ELSE -amount::NUMERIC END),0) INTO saving_balance FROM saving_records WHERE member_id=NEW.member_id; IF NEW.approved_amount::NUMERIC > saving_balance * 4 THEN RAISE EXCEPTION 'approved loan amount exceeds four times saving balance'; END IF; RETURN NEW; END $$`,
			`DROP TRIGGER IF EXISTS loans_approved_amount_savings_limit ON loans`,
			`CREATE TRIGGER loans_approved_amount_savings_limit BEFORE INSERT OR UPDATE OF approved_amount,member_id ON loans FOR EACH ROW EXECUTE FUNCTION validate_loan_approved_amount_against_savings()`,
		}
	}
	for _, statement := range statements {
		if _, err := tx.Exec(statement); err != nil {
			return err
		}
	}
	return nil
}

func addRegularLoanAdminFeeTerms(tx *sql.Tx, isSQLite bool) error {
	statements := []string{
		`ALTER TABLE loan_requests ADD COLUMN proposed_admin_fee_policy TEXT NULL CHECK (proposed_admin_fee_policy IS NULL OR proposed_admin_fee_policy IN ('regular_tiered_monthly_v1','secondary_goods_one_time_v1','goods_purchase_paylater_one_time_v1','legacy_flat_monthly'))`,
		`ALTER TABLE loan_requests ADD COLUMN proposed_monthly_admin_fee BIGINT NULL CHECK (proposed_monthly_admin_fee IS NULL OR proposed_monthly_admin_fee >= 0)`,
		`ALTER TABLE loan_requests ADD COLUMN proposed_total_admin_fee BIGINT NULL CHECK (proposed_total_admin_fee IS NULL OR proposed_total_admin_fee >= 0)`,
		`ALTER TABLE loan_requests ADD COLUMN proposed_total_obligation BIGINT NULL CHECK (proposed_total_obligation IS NULL OR proposed_total_obligation > 0)`,
		`ALTER TABLE loans ADD COLUMN admin_fee_policy TEXT NULL CHECK (admin_fee_policy IS NULL OR admin_fee_policy IN ('regular_tiered_monthly_v1','secondary_goods_one_time_v1','goods_purchase_paylater_one_time_v1','legacy_flat_monthly'))`,
		`ALTER TABLE loans ADD COLUMN monthly_admin_fee BIGINT NULL CHECK (monthly_admin_fee IS NULL OR monthly_admin_fee >= 0)`,
		`ALTER TABLE loans ADD COLUMN total_admin_fee BIGINT NULL CHECK (total_admin_fee IS NULL OR total_admin_fee >= 0)`,
		`UPDATE loans SET admin_fee_policy='legacy_flat_monthly',monthly_admin_fee=NULL,total_admin_fee=total_interest`,
	}
	if isSQLite {
		statements = append(statements,
			`CREATE TRIGGER loans_admin_fee_terms_insert BEFORE INSERT ON loans BEGIN SELECT CASE WHEN NEW.admin_fee_policy IS NULL OR NEW.admin_fee_policy NOT IN ('regular_tiered_monthly_v1','secondary_goods_one_time_v1','goods_purchase_paylater_one_time_v1','legacy_flat_monthly') OR NEW.total_admin_fee IS NULL OR NEW.total_obligation IS NULL OR (NEW.admin_fee_policy='regular_tiered_monthly_v1' AND (NEW.approved_amount<=0 OR NEW.duration_months NOT BETWEEN 1 AND 24 OR NEW.monthly_admin_fee IS NULL OR NEW.monthly_admin_fee<>CASE WHEN NEW.approved_amount<=25000000 THEN (NEW.approved_amount+50)/100 ELSE 250000+((NEW.approved_amount-25000000)/200)*3+((((NEW.approved_amount-25000000)%200)*3+100)/200) END OR NEW.total_admin_fee%NULLIF(NEW.duration_months,0)<>0 OR NEW.total_admin_fee/NULLIF(NEW.duration_months,0)<>NEW.monthly_admin_fee OR NEW.total_obligation<NEW.approved_amount OR NEW.total_obligation-NEW.approved_amount<>NEW.total_admin_fee)) OR (NEW.admin_fee_policy='secondary_goods_one_time_v1' AND (NEW.approved_amount<=0 OR NEW.duration_months NOT BETWEEN 1 AND 12 OR NEW.monthly_admin_fee IS NOT NULL OR NEW.total_admin_fee<>(NEW.approved_amount*20+50)/100 OR NEW.total_obligation-NEW.approved_amount<>NEW.total_admin_fee)) OR (NEW.admin_fee_policy='goods_purchase_paylater_one_time_v1' AND (NEW.approved_amount<=0 OR NEW.duration_months<>1 OR NEW.monthly_admin_fee IS NOT NULL OR NEW.total_admin_fee<>(NEW.approved_amount*5+50)/100 OR NEW.total_obligation-NEW.approved_amount<>NEW.total_admin_fee)) OR (NEW.admin_fee_policy='legacy_flat_monthly' AND NEW.monthly_admin_fee IS NOT NULL) THEN RAISE(ABORT,'invalid loan admin fee snapshot') END; END`,
			`CREATE TRIGGER loans_admin_fee_terms_update BEFORE UPDATE OF admin_fee_policy,monthly_admin_fee,total_admin_fee,total_obligation,approved_amount,duration_months ON loans BEGIN SELECT CASE WHEN OLD.admin_fee_policy IS NOT NEW.admin_fee_policy OR OLD.monthly_admin_fee IS NOT NEW.monthly_admin_fee OR OLD.total_admin_fee IS NOT NEW.total_admin_fee OR OLD.total_obligation IS NOT NEW.total_obligation OR OLD.approved_amount IS NOT NEW.approved_amount OR OLD.duration_months IS NOT NEW.duration_months THEN RAISE(ABORT,'loan admin fee snapshot is immutable') END; END`,
			`CREATE TRIGGER loan_requests_admin_fee_terms_insert BEFORE INSERT ON loan_requests BEGIN SELECT CASE WHEN (NEW.proposed_admin_fee_policy IS NULL AND (NEW.proposed_monthly_admin_fee IS NOT NULL OR NEW.proposed_total_admin_fee IS NOT NULL OR NEW.proposed_total_obligation IS NOT NULL)) OR (NEW.proposed_admin_fee_policy IS NOT NULL AND (NEW.proposed_admin_fee_policy NOT IN ('regular_tiered_monthly_v1','secondary_goods_one_time_v1','goods_purchase_paylater_one_time_v1','legacy_flat_monthly') OR NEW.proposed_approved_amount IS NULL OR NEW.proposed_duration_months IS NULL OR NEW.proposed_total_admin_fee IS NULL OR NEW.proposed_total_obligation IS NULL OR (NEW.proposed_admin_fee_policy='regular_tiered_monthly_v1' AND (NEW.proposed_approved_amount<=0 OR NEW.proposed_duration_months NOT BETWEEN 1 AND 24 OR NEW.proposed_monthly_admin_fee IS NULL OR NEW.proposed_monthly_admin_fee<>CASE WHEN NEW.proposed_approved_amount<=25000000 THEN (NEW.proposed_approved_amount+50)/100 ELSE 250000+((NEW.proposed_approved_amount-25000000)/200)*3+((((NEW.proposed_approved_amount-25000000)%200)*3+100)/200) END OR NEW.proposed_total_admin_fee%NULLIF(NEW.proposed_duration_months,0)<>0 OR NEW.proposed_total_admin_fee/NULLIF(NEW.proposed_duration_months,0)<>NEW.proposed_monthly_admin_fee OR NEW.proposed_total_obligation<NEW.proposed_approved_amount OR NEW.proposed_total_obligation-NEW.proposed_approved_amount<>NEW.proposed_total_admin_fee)) OR (NEW.proposed_admin_fee_policy='secondary_goods_one_time_v1' AND (NEW.proposed_approved_amount<=0 OR NEW.proposed_duration_months NOT BETWEEN 1 AND 12 OR NEW.proposed_monthly_admin_fee IS NOT NULL OR NEW.proposed_total_admin_fee<>(NEW.proposed_approved_amount*20+50)/100 OR NEW.proposed_total_obligation-NEW.proposed_approved_amount<>NEW.proposed_total_admin_fee)) OR (NEW.proposed_admin_fee_policy='goods_purchase_paylater_one_time_v1' AND (NEW.proposed_approved_amount<=0 OR NEW.proposed_duration_months<>1 OR NEW.proposed_monthly_admin_fee IS NOT NULL OR NEW.proposed_total_admin_fee<>(NEW.proposed_approved_amount*5+50)/100 OR NEW.proposed_total_obligation-NEW.proposed_approved_amount<>NEW.proposed_total_admin_fee)) OR (NEW.proposed_admin_fee_policy='legacy_flat_monthly' AND NEW.proposed_monthly_admin_fee IS NOT NULL))) THEN RAISE(ABORT,'invalid proposed loan admin fee snapshot') END; END`,
			`CREATE TRIGGER loan_requests_admin_fee_terms_update BEFORE UPDATE OF proposed_admin_fee_policy,proposed_monthly_admin_fee,proposed_total_admin_fee,proposed_total_obligation,proposed_approved_amount,proposed_duration_months ON loan_requests BEGIN SELECT CASE WHEN OLD.proposed_admin_fee_policy IS NOT NULL AND (OLD.proposed_admin_fee_policy IS NOT NEW.proposed_admin_fee_policy OR OLD.proposed_monthly_admin_fee IS NOT NEW.proposed_monthly_admin_fee OR OLD.proposed_total_admin_fee IS NOT NEW.proposed_total_admin_fee OR OLD.proposed_total_obligation IS NOT NEW.proposed_total_obligation OR OLD.proposed_approved_amount IS NOT NEW.proposed_approved_amount OR OLD.proposed_duration_months IS NOT NEW.proposed_duration_months) THEN RAISE(ABORT,'proposed loan admin fee snapshot is immutable') WHEN NEW.proposed_admin_fee_policy IS NULL AND (NEW.proposed_monthly_admin_fee IS NOT NULL OR NEW.proposed_total_admin_fee IS NOT NULL OR NEW.proposed_total_obligation IS NOT NULL) THEN RAISE(ABORT,'invalid proposed loan admin fee snapshot') WHEN NEW.proposed_admin_fee_policy IS NOT NULL AND (NEW.proposed_approved_amount IS NULL OR NEW.proposed_duration_months IS NULL) THEN RAISE(ABORT,'invalid proposed loan admin fee snapshot') WHEN NEW.proposed_admin_fee_policy NOT IN ('regular_tiered_monthly_v1','secondary_goods_one_time_v1','goods_purchase_paylater_one_time_v1','legacy_flat_monthly') THEN RAISE(ABORT,'invalid proposed loan admin fee snapshot') WHEN NEW.proposed_admin_fee_policy='regular_tiered_monthly_v1' AND (NEW.proposed_approved_amount<=0 OR NEW.proposed_duration_months NOT BETWEEN 1 AND 24 OR NEW.proposed_monthly_admin_fee IS NULL OR NEW.proposed_total_admin_fee IS NULL OR NEW.proposed_total_obligation IS NULL OR NEW.proposed_monthly_admin_fee<>CASE WHEN NEW.proposed_approved_amount<=25000000 THEN (NEW.proposed_approved_amount+50)/100 ELSE 250000+((NEW.proposed_approved_amount-25000000)/200)*3+((((NEW.proposed_approved_amount-25000000)%200)*3+100)/200) END OR NEW.proposed_total_admin_fee%NULLIF(NEW.proposed_duration_months,0)<>0 OR NEW.proposed_total_admin_fee/NULLIF(NEW.proposed_duration_months,0)<>NEW.proposed_monthly_admin_fee OR NEW.proposed_total_obligation<NEW.proposed_approved_amount OR NEW.proposed_total_obligation-NEW.proposed_approved_amount<>NEW.proposed_total_admin_fee) THEN RAISE(ABORT,'invalid proposed loan admin fee snapshot') WHEN NEW.proposed_admin_fee_policy='secondary_goods_one_time_v1' AND (NEW.proposed_approved_amount<=0 OR NEW.proposed_duration_months NOT BETWEEN 1 AND 12 OR NEW.proposed_monthly_admin_fee IS NOT NULL OR NEW.proposed_total_admin_fee IS NULL OR NEW.proposed_total_obligation IS NULL OR NEW.proposed_total_admin_fee<>(NEW.proposed_approved_amount*20+50)/100 OR NEW.proposed_total_obligation-NEW.proposed_approved_amount<>NEW.proposed_total_admin_fee) THEN RAISE(ABORT,'invalid proposed loan admin fee snapshot') WHEN NEW.proposed_admin_fee_policy='goods_purchase_paylater_one_time_v1' AND (NEW.proposed_approved_amount<=0 OR NEW.proposed_duration_months<>1 OR NEW.proposed_monthly_admin_fee IS NOT NULL OR NEW.proposed_total_admin_fee IS NULL OR NEW.proposed_total_obligation IS NULL OR NEW.proposed_total_admin_fee<>(NEW.proposed_approved_amount*5+50)/100 OR NEW.proposed_total_obligation-NEW.proposed_approved_amount<>NEW.proposed_total_admin_fee) THEN RAISE(ABORT,'invalid proposed loan admin fee snapshot') WHEN NEW.proposed_admin_fee_policy='legacy_flat_monthly' AND (NEW.proposed_monthly_admin_fee IS NOT NULL OR NEW.proposed_total_admin_fee IS NULL OR NEW.proposed_total_obligation IS NULL) THEN RAISE(ABORT,'invalid proposed loan admin fee snapshot') END; END`,
			`CREATE TRIGGER loans_admin_fee_policy_identity_insert BEFORE INSERT ON loans WHEN NOT ((NEW.loan_type='regular' AND NEW.legacy_terms=0 AND NEW.admin_fee_policy='regular_tiered_monthly_v1') OR (NEW.loan_type='secondary_goods' AND NEW.legacy_terms=0 AND NEW.admin_fee_policy='secondary_goods_one_time_v1') OR (NEW.loan_type='goods_purchase_paylater' AND NEW.legacy_terms=0 AND NEW.admin_fee_policy='goods_purchase_paylater_one_time_v1') OR (NEW.loan_type='regular' AND NEW.legacy_terms=1 AND NEW.admin_fee_policy='legacy_flat_monthly')) BEGIN SELECT RAISE(ABORT,'loan admin fee policy does not match loan terms'); END`,
			`CREATE TRIGGER loans_admin_fee_policy_identity_update BEFORE UPDATE OF loan_type,legacy_terms ON loans BEGIN SELECT RAISE(ABORT,'loan terms identity is immutable after snapshot'); END`,
			`CREATE TRIGGER loan_requests_admin_fee_policy_identity_insert BEFORE INSERT ON loan_requests WHEN NEW.proposed_admin_fee_policy IS NOT NULL AND (NEW.status<>'pending' OR NEW.current_approval_stage<>'manager' OR NOT ((NEW.loan_type='regular' AND NEW.legacy_terms=0 AND NEW.proposed_admin_fee_policy='regular_tiered_monthly_v1') OR (NEW.loan_type='secondary_goods' AND NEW.legacy_terms=0 AND NEW.proposed_admin_fee_policy='secondary_goods_one_time_v1') OR (NEW.loan_type='goods_purchase_paylater' AND NEW.legacy_terms=0 AND NEW.proposed_admin_fee_policy='goods_purchase_paylater_one_time_v1') OR (NEW.loan_type='regular' AND NEW.legacy_terms=1 AND NEW.proposed_admin_fee_policy='legacy_flat_monthly'))) BEGIN SELECT RAISE(ABORT,'proposed loan admin fee policy does not match Manager-stage terms'); END`,
			`CREATE TRIGGER loan_requests_admin_fee_policy_first_update BEFORE UPDATE OF proposed_admin_fee_policy ON loan_requests WHEN OLD.proposed_admin_fee_policy IS NULL AND NEW.proposed_admin_fee_policy IS NOT NULL AND (OLD.status<>'pending' OR OLD.current_approval_stage<>'manager' OR NOT ((NEW.loan_type='regular' AND NEW.legacy_terms=0 AND NEW.proposed_admin_fee_policy='regular_tiered_monthly_v1') OR (NEW.loan_type='secondary_goods' AND NEW.legacy_terms=0 AND NEW.proposed_admin_fee_policy='secondary_goods_one_time_v1') OR (NEW.loan_type='goods_purchase_paylater' AND NEW.legacy_terms=0 AND NEW.proposed_admin_fee_policy='goods_purchase_paylater_one_time_v1') OR (NEW.loan_type='regular' AND NEW.legacy_terms=1 AND NEW.proposed_admin_fee_policy='legacy_flat_monthly'))) BEGIN SELECT RAISE(ABORT,'proposed loan admin fee snapshot must be assigned at Manager stage'); END`,
			`CREATE TRIGGER loan_requests_admin_fee_policy_identity_update BEFORE UPDATE OF loan_type,legacy_terms ON loan_requests WHEN OLD.proposed_admin_fee_policy IS NOT NULL BEGIN SELECT RAISE(ABORT,'loan terms identity is immutable after snapshot'); END`)
	} else {
		statements = append([]string{
			`ALTER TABLE saving_records ALTER COLUMN amount TYPE BIGINT`,
			`ALTER TABLE withdrawal_requests ALTER COLUMN amount TYPE BIGINT`,
			`ALTER TABLE withdrawal_reservations ALTER COLUMN amount TYPE BIGINT`,
			`ALTER TABLE loan_requests ALTER COLUMN requested_amount TYPE BIGINT`,
			`ALTER TABLE loan_requests ALTER COLUMN proposed_approved_amount TYPE BIGINT`,
			`ALTER TABLE loans ALTER COLUMN approved_amount TYPE BIGINT`,
			`ALTER TABLE loans ALTER COLUMN monthly_installment TYPE BIGINT`,
			`ALTER TABLE loans ALTER COLUMN remaining_balance TYPE BIGINT`,
			`ALTER TABLE loans ALTER COLUMN total_interest TYPE BIGINT`,
			`ALTER TABLE loans ALTER COLUMN total_obligation TYPE BIGINT`,
			`ALTER TABLE loan_installments ALTER COLUMN scheduled_amount TYPE BIGINT`,
			`ALTER TABLE loan_installments ALTER COLUMN paid_amount TYPE BIGINT`,
			`ALTER TABLE loan_repayments ALTER COLUMN amount TYPE BIGINT`,
		}, statements...)
		statements = append(statements,
			`ALTER TABLE loans ALTER COLUMN admin_fee_policy SET NOT NULL`,
			`ALTER TABLE loans ALTER COLUMN total_admin_fee SET NOT NULL`,
			`ALTER TABLE loans ADD CONSTRAINT loans_admin_fee_policy_fields_check CHECK ((admin_fee_policy='regular_tiered_monthly_v1' AND approved_amount>0 AND duration_months BETWEEN 1 AND 24 AND monthly_admin_fee IS NOT NULL AND monthly_admin_fee=CASE WHEN approved_amount<=25000000 THEN (approved_amount+50)/100 ELSE 250000+((approved_amount-25000000)/200)*3+((((approved_amount-25000000)%200)*3+100)/200) END AND total_admin_fee IS NOT NULL AND total_admin_fee%NULLIF(duration_months,0)=0 AND total_admin_fee/NULLIF(duration_months,0)=monthly_admin_fee AND total_obligation IS NOT NULL AND total_obligation>=approved_amount AND total_obligation-approved_amount=total_admin_fee) OR (admin_fee_policy='secondary_goods_one_time_v1' AND approved_amount>0 AND duration_months BETWEEN 1 AND 12 AND monthly_admin_fee IS NULL AND total_admin_fee=(approved_amount*20+50)/100 AND total_obligation IS NOT NULL AND total_obligation-approved_amount=total_admin_fee) OR (admin_fee_policy='goods_purchase_paylater_one_time_v1' AND approved_amount>0 AND duration_months=1 AND monthly_admin_fee IS NULL AND total_admin_fee=(approved_amount*5+50)/100 AND total_obligation IS NOT NULL AND total_obligation-approved_amount=total_admin_fee) OR (admin_fee_policy='legacy_flat_monthly' AND monthly_admin_fee IS NULL AND total_admin_fee IS NOT NULL AND total_obligation IS NOT NULL))`,
			`ALTER TABLE loan_requests ADD CONSTRAINT loan_requests_admin_fee_fields_check CHECK ((proposed_admin_fee_policy IS NULL AND proposed_monthly_admin_fee IS NULL AND proposed_total_admin_fee IS NULL AND proposed_total_obligation IS NULL) OR (proposed_admin_fee_policy='regular_tiered_monthly_v1' AND proposed_approved_amount>0 AND proposed_duration_months BETWEEN 1 AND 24 AND proposed_monthly_admin_fee IS NOT NULL AND proposed_monthly_admin_fee=CASE WHEN proposed_approved_amount<=25000000 THEN (proposed_approved_amount+50)/100 ELSE 250000+((proposed_approved_amount-25000000)/200)*3+((((proposed_approved_amount-25000000)%200)*3+100)/200) END AND proposed_total_admin_fee IS NOT NULL AND proposed_total_admin_fee%NULLIF(proposed_duration_months,0)=0 AND proposed_total_admin_fee/NULLIF(proposed_duration_months,0)=proposed_monthly_admin_fee AND proposed_total_obligation IS NOT NULL AND proposed_total_obligation>=proposed_approved_amount AND proposed_total_obligation-proposed_approved_amount=proposed_total_admin_fee) OR (proposed_admin_fee_policy='secondary_goods_one_time_v1' AND proposed_approved_amount>0 AND proposed_duration_months BETWEEN 1 AND 12 AND proposed_monthly_admin_fee IS NULL AND proposed_total_admin_fee=(proposed_approved_amount*20+50)/100 AND proposed_total_obligation IS NOT NULL AND proposed_total_obligation-proposed_approved_amount=proposed_total_admin_fee) OR (proposed_admin_fee_policy='goods_purchase_paylater_one_time_v1' AND proposed_approved_amount>0 AND proposed_duration_months=1 AND proposed_monthly_admin_fee IS NULL AND proposed_total_admin_fee=(proposed_approved_amount*5+50)/100 AND proposed_total_obligation IS NOT NULL AND proposed_total_obligation-proposed_approved_amount=proposed_total_admin_fee) OR (proposed_admin_fee_policy='legacy_flat_monthly' AND proposed_approved_amount IS NOT NULL AND proposed_duration_months IS NOT NULL AND proposed_monthly_admin_fee IS NULL AND proposed_total_admin_fee IS NOT NULL AND proposed_total_obligation IS NOT NULL))`,
			`CREATE FUNCTION protect_loan_admin_fee_snapshot() RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog AS $$ BEGIN IF OLD.admin_fee_policy IS DISTINCT FROM NEW.admin_fee_policy OR OLD.monthly_admin_fee IS DISTINCT FROM NEW.monthly_admin_fee OR OLD.total_admin_fee IS DISTINCT FROM NEW.total_admin_fee OR OLD.total_obligation IS DISTINCT FROM NEW.total_obligation OR OLD.approved_amount IS DISTINCT FROM NEW.approved_amount OR OLD.duration_months IS DISTINCT FROM NEW.duration_months THEN RAISE EXCEPTION 'loan admin fee snapshot is immutable'; END IF; RETURN NEW; END $$`,
			`CREATE TRIGGER protect_loan_admin_fee_snapshot BEFORE UPDATE OF admin_fee_policy,monthly_admin_fee,total_admin_fee,total_obligation,approved_amount,duration_months ON loans FOR EACH ROW EXECUTE FUNCTION protect_loan_admin_fee_snapshot()`,
			`CREATE FUNCTION protect_proposed_loan_admin_fee_snapshot() RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog AS $$ BEGIN IF OLD.proposed_admin_fee_policy IS NOT NULL AND (OLD.proposed_admin_fee_policy IS DISTINCT FROM NEW.proposed_admin_fee_policy OR OLD.proposed_monthly_admin_fee IS DISTINCT FROM NEW.proposed_monthly_admin_fee OR OLD.proposed_total_admin_fee IS DISTINCT FROM NEW.proposed_total_admin_fee OR OLD.proposed_total_obligation IS DISTINCT FROM NEW.proposed_total_obligation OR OLD.proposed_approved_amount IS DISTINCT FROM NEW.proposed_approved_amount OR OLD.proposed_duration_months IS DISTINCT FROM NEW.proposed_duration_months) THEN RAISE EXCEPTION 'proposed loan admin fee snapshot is immutable'; END IF; RETURN NEW; END $$`,
			`CREATE TRIGGER protect_proposed_loan_admin_fee_snapshot BEFORE UPDATE OF proposed_admin_fee_policy,proposed_monthly_admin_fee,proposed_total_admin_fee,proposed_total_obligation,proposed_approved_amount,proposed_duration_months ON loan_requests FOR EACH ROW EXECUTE FUNCTION protect_proposed_loan_admin_fee_snapshot()`,
			`ALTER TABLE loans ADD CONSTRAINT loans_admin_fee_policy_identity_check CHECK ((loan_type='regular' AND legacy_terms=FALSE AND admin_fee_policy='regular_tiered_monthly_v1') OR (loan_type='secondary_goods' AND legacy_terms=FALSE AND admin_fee_policy='secondary_goods_one_time_v1') OR (loan_type='goods_purchase_paylater' AND legacy_terms=FALSE AND admin_fee_policy='goods_purchase_paylater_one_time_v1') OR (loan_type='regular' AND legacy_terms=TRUE AND admin_fee_policy='legacy_flat_monthly'))`,
			`ALTER TABLE loan_requests ADD CONSTRAINT loan_requests_admin_fee_policy_identity_check CHECK (proposed_admin_fee_policy IS NULL OR (loan_type='regular' AND legacy_terms=FALSE AND proposed_admin_fee_policy='regular_tiered_monthly_v1') OR (loan_type='secondary_goods' AND legacy_terms=FALSE AND proposed_admin_fee_policy='secondary_goods_one_time_v1') OR (loan_type='goods_purchase_paylater' AND legacy_terms=FALSE AND proposed_admin_fee_policy='goods_purchase_paylater_one_time_v1') OR (loan_type='regular' AND legacy_terms=TRUE AND proposed_admin_fee_policy='legacy_flat_monthly'))`,
			`CREATE FUNCTION protect_loan_terms_identity() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$ BEGIN RAISE EXCEPTION 'loan terms identity is immutable after snapshot'; END $$`,
			`CREATE TRIGGER protect_loan_terms_identity BEFORE UPDATE OF loan_type,legacy_terms ON loans FOR EACH ROW EXECUTE FUNCTION protect_loan_terms_identity()`,
			`CREATE FUNCTION protect_proposed_loan_terms_identity() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$ BEGIN IF OLD.proposed_admin_fee_policy IS NOT NULL AND (OLD.loan_type IS DISTINCT FROM NEW.loan_type OR OLD.legacy_terms IS DISTINCT FROM NEW.legacy_terms) THEN RAISE EXCEPTION 'loan terms identity is immutable after snapshot'; END IF; IF OLD.proposed_admin_fee_policy IS NULL AND NEW.proposed_admin_fee_policy IS NOT NULL AND (OLD.status<>'pending' OR OLD.current_approval_stage<>'manager') THEN RAISE EXCEPTION 'proposed loan admin fee snapshot must be assigned at Manager stage'; END IF; RETURN NEW; END $$`,
			`CREATE TRIGGER protect_proposed_loan_terms_identity BEFORE UPDATE OF loan_type,legacy_terms,proposed_admin_fee_policy ON loan_requests FOR EACH ROW EXECUTE FUNCTION protect_proposed_loan_terms_identity()`,
			`CREATE FUNCTION validate_proposed_loan_snapshot_insert() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$ BEGIN IF NEW.proposed_admin_fee_policy IS NOT NULL AND (NEW.status<>'pending' OR NEW.current_approval_stage<>'manager') THEN RAISE EXCEPTION 'proposed loan admin fee snapshot must be assigned at Manager stage'; END IF; RETURN NEW; END $$`,
			`CREATE TRIGGER validate_proposed_loan_snapshot_insert BEFORE INSERT ON loan_requests FOR EACH ROW EXECUTE FUNCTION validate_proposed_loan_snapshot_insert()`)
	}
	if isSQLite {
		statements = append(statements, sqliteMonetaryAggregateStatements()...)
		statements = append(statements, sqliteLoanStateIntegrityStatements()...)
	} else {
		statements = append(statements, postgresMonetaryAggregateStatements()...)
		statements = append(statements, postgresLoanStateIntegrityStatements()...)
	}
	// Historical secondary and pay-later loans still need legacy provenance
	// because their source terms cannot be reconstructed from the current fee
	// calculators. Keep the fee policy legacy-only, but allow any supported
	// product type to carry that provenance marker.
	if isSQLite {
		statements = append(statements,
			`DROP TRIGGER IF EXISTS loans_admin_fee_policy_identity_insert`,
			`DROP TRIGGER IF EXISTS loan_requests_admin_fee_policy_identity_insert`,
			`DROP TRIGGER IF EXISTS loan_requests_admin_fee_policy_first_update`,
			`CREATE TRIGGER loans_admin_fee_policy_identity_insert BEFORE INSERT ON loans WHEN NOT ((NEW.legacy_terms=1 AND NEW.admin_fee_policy='legacy_flat_monthly') OR (NEW.legacy_terms=0 AND ((NEW.loan_type='regular' AND NEW.admin_fee_policy='regular_tiered_monthly_v1') OR (NEW.loan_type='secondary_goods' AND NEW.admin_fee_policy='secondary_goods_one_time_v1') OR (NEW.loan_type='goods_purchase_paylater' AND NEW.admin_fee_policy='goods_purchase_paylater_one_time_v1')))) BEGIN SELECT RAISE(ABORT,'loan admin fee policy does not match loan terms'); END`,
			`CREATE TRIGGER loan_requests_admin_fee_policy_identity_insert BEFORE INSERT ON loan_requests WHEN NEW.proposed_admin_fee_policy IS NOT NULL AND (NEW.status<>'pending' OR NEW.current_approval_stage<>'manager' OR NOT ((NEW.legacy_terms=1 AND NEW.proposed_admin_fee_policy='legacy_flat_monthly') OR (NEW.legacy_terms=0 AND ((NEW.loan_type='regular' AND NEW.proposed_admin_fee_policy='regular_tiered_monthly_v1') OR (NEW.loan_type='secondary_goods' AND NEW.proposed_admin_fee_policy='secondary_goods_one_time_v1') OR (NEW.loan_type='goods_purchase_paylater' AND NEW.proposed_admin_fee_policy='goods_purchase_paylater_one_time_v1'))))) BEGIN SELECT RAISE(ABORT,'proposed loan admin fee policy does not match Manager-stage terms'); END`,
			`CREATE TRIGGER loan_requests_admin_fee_policy_first_update BEFORE UPDATE OF proposed_admin_fee_policy ON loan_requests WHEN OLD.proposed_admin_fee_policy IS NULL AND NEW.proposed_admin_fee_policy IS NOT NULL AND (OLD.status<>'pending' OR OLD.current_approval_stage<>'manager' OR NOT ((NEW.legacy_terms=1 AND NEW.proposed_admin_fee_policy='legacy_flat_monthly') OR (NEW.legacy_terms=0 AND ((NEW.loan_type='regular' AND NEW.proposed_admin_fee_policy='regular_tiered_monthly_v1') OR (NEW.loan_type='secondary_goods' AND NEW.proposed_admin_fee_policy='secondary_goods_one_time_v1') OR (NEW.loan_type='goods_purchase_paylater' AND NEW.proposed_admin_fee_policy='goods_purchase_paylater_one_time_v1'))))) BEGIN SELECT RAISE(ABORT,'proposed loan admin fee snapshot must be assigned at Manager stage'); END`)
	} else {
		statements = append(statements,
			`ALTER TABLE loans DROP CONSTRAINT IF EXISTS loans_admin_fee_policy_identity_check`,
			`ALTER TABLE loan_requests DROP CONSTRAINT IF EXISTS loan_requests_admin_fee_policy_identity_check`,
			`ALTER TABLE loans ADD CONSTRAINT loans_admin_fee_policy_identity_check CHECK (((loan_type='regular' AND legacy_terms=FALSE AND admin_fee_policy='regular_tiered_monthly_v1') OR (loan_type='secondary_goods' AND legacy_terms=FALSE AND admin_fee_policy='secondary_goods_one_time_v1') OR (loan_type='goods_purchase_paylater' AND legacy_terms=FALSE AND admin_fee_policy='goods_purchase_paylater_one_time_v1') OR (legacy_terms=TRUE AND admin_fee_policy='legacy_flat_monthly')))`,
			`ALTER TABLE loan_requests ADD CONSTRAINT loan_requests_admin_fee_policy_identity_check CHECK (proposed_admin_fee_policy IS NULL OR ((loan_type='regular' AND legacy_terms=FALSE AND proposed_admin_fee_policy='regular_tiered_monthly_v1') OR (loan_type='secondary_goods' AND legacy_terms=FALSE AND proposed_admin_fee_policy='secondary_goods_one_time_v1') OR (loan_type='goods_purchase_paylater' AND legacy_terms=FALSE AND proposed_admin_fee_policy='goods_purchase_paylater_one_time_v1') OR (legacy_terms=TRUE AND proposed_admin_fee_policy='legacy_flat_monthly')))`,
			`DROP TRIGGER IF EXISTS loans_admin_fee_policy_identity_insert ON loans`,
			`DROP TRIGGER IF EXISTS loan_requests_admin_fee_policy_identity_insert ON loan_requests`,
			`CREATE FUNCTION validate_loan_admin_fee_policy_identity() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$ BEGIN IF NOT ((NEW.legacy_terms=TRUE AND NEW.admin_fee_policy='legacy_flat_monthly') OR (NEW.legacy_terms=FALSE AND ((NEW.loan_type='regular' AND NEW.admin_fee_policy='regular_tiered_monthly_v1') OR (NEW.loan_type='secondary_goods' AND NEW.admin_fee_policy='secondary_goods_one_time_v1') OR (NEW.loan_type='goods_purchase_paylater' AND NEW.admin_fee_policy='goods_purchase_paylater_one_time_v1')))) THEN RAISE EXCEPTION 'loan admin fee policy does not match loan terms'; END IF; RETURN NEW; END $$`,
			`CREATE TRIGGER loans_admin_fee_policy_identity_insert BEFORE INSERT ON loans FOR EACH ROW EXECUTE FUNCTION validate_loan_admin_fee_policy_identity()`,
			`CREATE FUNCTION validate_proposed_loan_admin_fee_policy_identity() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$ BEGIN IF NEW.proposed_admin_fee_policy IS NOT NULL AND NOT ((NEW.legacy_terms=TRUE AND NEW.proposed_admin_fee_policy='legacy_flat_monthly') OR (NEW.legacy_terms=FALSE AND ((NEW.loan_type='regular' AND NEW.proposed_admin_fee_policy='regular_tiered_monthly_v1') OR (NEW.loan_type='secondary_goods' AND NEW.proposed_admin_fee_policy='secondary_goods_one_time_v1') OR (NEW.loan_type='goods_purchase_paylater' AND NEW.proposed_admin_fee_policy='goods_purchase_paylater_one_time_v1')))) THEN RAISE EXCEPTION 'proposed loan admin fee policy does not match loan terms'; END IF; RETURN NEW; END $$`,
			`CREATE TRIGGER loan_requests_admin_fee_policy_identity_insert BEFORE INSERT ON loan_requests FOR EACH ROW EXECUTE FUNCTION validate_proposed_loan_admin_fee_policy_identity()`)
	}
	for _, statement := range statements {
		if _, err := tx.Exec(statement); err != nil {
			return err
		}
	}
	return nil
}

func sqliteMonetaryAggregateStatements() []string {
	type aggregate struct{ table, value, ledger string }
	aggregates := []aggregate{
		{"saving_records", "amount", "saving_records_total"}, {"withdrawal_requests", "amount", "withdrawal_requests_total"},
		{"withdrawal_reservations", "amount", "withdrawal_reservations_total"}, {"loan_requests", "requested_amount", "loan_requests_requested_total"},
		{"loans", "approved_amount", "loans_approved_total"}, {"loans", "total_obligation", "loans_obligation_total"},
		{"loans", "remaining_balance", "loans_remaining_total"}, {"loan_repayments", "amount", "loan_repayments_total"},
		{"loan_installments", "scheduled_amount", "loan_installments_scheduled_total"}, {"loan_installments", "paid_amount", "loan_installments_paid_total"},
	}
	columns := make([]string, 0, len(aggregates))
	values := make([]string, 0, len(aggregates))
	statements := make([]string, 0, 4+len(aggregates)*3)
	for _, a := range aggregates {
		columns = append(columns, a.ledger+" BIGINT NOT NULL CHECK ("+a.ledger+">=0)")
		values = append(values, "(SELECT COALESCE(SUM("+a.value+"),0) FROM "+a.table+")")
	}
	statements = append(statements,
		`CREATE TABLE monetary_aggregate_totals (singleton INTEGER PRIMARY KEY CHECK (singleton=1),`+strings.Join(columns, ",")+`)`,
		`INSERT INTO monetary_aggregate_totals VALUES (1,`+strings.Join(values, ",")+`)`,
		`CREATE TRIGGER monetary_aggregate_totals_protect_delete BEFORE DELETE ON monetary_aggregate_totals BEGIN SELECT RAISE(ABORT,'monetary aggregate ledger is required'); END`,
		`CREATE TRIGGER monetary_aggregate_totals_protect_key BEFORE UPDATE OF singleton ON monetary_aggregate_totals BEGIN SELECT RAISE(ABORT,'monetary aggregate ledger key is immutable'); END`)
	for _, a := range aggregates {
		prefix := a.table + "_" + a.value + "_aggregate"
		statements = append(statements,
			`CREATE TRIGGER `+prefix+`_insert BEFORE INSERT ON `+a.table+` BEGIN UPDATE monetary_aggregate_totals SET `+a.ledger+`=CASE WHEN typeof(NEW.`+a.value+`)<>'integer' THEN RAISE(ABORT,'invalid monetary amount') WHEN NEW.`+a.value+`>9223372036854775807-`+a.ledger+` THEN RAISE(ABORT,'monetary aggregate capacity exceeded') ELSE `+a.ledger+`+NEW.`+a.value+` END WHERE singleton=1; SELECT CASE WHEN changes()<>1 THEN RAISE(ABORT,'monetary aggregate ledger is required') END; END`,
			`CREATE TRIGGER `+prefix+`_update BEFORE UPDATE OF `+a.value+` ON `+a.table+` BEGIN UPDATE monetary_aggregate_totals SET `+a.ledger+`=CASE WHEN typeof(NEW.`+a.value+`)<>'integer' OR typeof(OLD.`+a.value+`)<>'integer' THEN RAISE(ABORT,'invalid monetary amount') WHEN NEW.`+a.value+`>OLD.`+a.value+` AND NEW.`+a.value+`-OLD.`+a.value+`>9223372036854775807-`+a.ledger+` THEN RAISE(ABORT,'monetary aggregate capacity exceeded') WHEN NEW.`+a.value+`<OLD.`+a.value+` AND `+a.ledger+`<OLD.`+a.value+`-NEW.`+a.value+` THEN RAISE(ABORT,'invalid monetary aggregate total') WHEN NEW.`+a.value+`>OLD.`+a.value+` THEN `+a.ledger+`+(NEW.`+a.value+`-OLD.`+a.value+`) WHEN NEW.`+a.value+`<OLD.`+a.value+` THEN `+a.ledger+`-(OLD.`+a.value+`-NEW.`+a.value+`) ELSE `+a.ledger+` END WHERE singleton=1; SELECT CASE WHEN changes()<>1 THEN RAISE(ABORT,'monetary aggregate ledger is required') END; END`,
			`CREATE TRIGGER `+prefix+`_delete BEFORE DELETE ON `+a.table+` BEGIN UPDATE monetary_aggregate_totals SET `+a.ledger+`=CASE WHEN typeof(OLD.`+a.value+`)<>'integer' OR `+a.ledger+`<OLD.`+a.value+` THEN RAISE(ABORT,'invalid monetary aggregate total') ELSE `+a.ledger+`-OLD.`+a.value+` END WHERE singleton=1; SELECT CASE WHEN changes()<>1 THEN RAISE(ABORT,'monetary aggregate ledger is required') END; END`)
	}
	return statements
}

func sqliteLoanStateIntegrityStatements() []string {
	return []string{
		`CREATE TRIGGER loan_requests_nonlegacy_origin BEFORE INSERT ON loan_requests WHEN NEW.legacy_terms<>0 OR NEW.status<>'pending' OR NEW.current_approval_stage<>'manager' OR NEW.proposed_admin_fee_policy IS NOT NULL OR NEW.proposed_monthly_admin_fee IS NOT NULL OR NEW.proposed_total_admin_fee IS NOT NULL OR NEW.proposed_total_obligation IS NOT NULL OR NEW.proposed_approved_amount IS NOT NULL OR NEW.proposed_duration_months IS NOT NULL OR NEW.proposed_start_date<>'' BEGIN SELECT RAISE(ABORT,'new loan requests must begin nonlegacy at Manager stage without a snapshot'); END`,
		`CREATE TRIGGER loan_requests_legacy_provenance BEFORE UPDATE OF legacy_terms ON loan_requests WHEN OLD.legacy_terms=0 AND NEW.legacy_terms<>0 BEGIN SELECT RAISE(ABORT,'legacy loan terms are migration-only'); END`,
		`CREATE TRIGGER loans_legacy_provenance BEFORE INSERT ON loans WHEN NEW.legacy_terms<>0 BEGIN SELECT RAISE(ABORT,'legacy loan terms are migration-only'); END`,
		`CREATE TRIGGER loan_requests_state_integrity BEFORE UPDATE OF status,current_approval_stage,legacy_terms,proposed_admin_fee_policy,proposed_monthly_admin_fee,proposed_total_admin_fee,proposed_total_obligation,proposed_approved_amount,proposed_duration_months,proposed_start_date ON loan_requests WHEN OLD.legacy_terms=0 BEGIN
			SELECT CASE WHEN NEW.legacy_terms<>0 THEN RAISE(ABORT,'legacy loan terms are migration-only')
			 WHEN NEW.status='pending' AND (NEW.current_approval_stage IS NULL OR NEW.current_approval_stage NOT IN ('manager','ketua_i','ketua_ii','ketua_utama') OR (NEW.current_approval_stage<>'manager' AND NEW.proposed_admin_fee_policy IS NULL)) THEN RAISE(ABORT,'invalid loan request approval state')
			 WHEN NEW.status='approved' AND (NEW.current_approval_stage IS NOT NULL OR NEW.proposed_admin_fee_policy IS NULL) THEN RAISE(ABORT,'invalid approved loan request state')
			 WHEN NEW.status IN ('rejected','cancelled') AND NEW.current_approval_stage IS NOT NULL THEN RAISE(ABORT,'invalid terminal loan request state') END;
			SELECT CASE WHEN OLD.status='pending' AND NEW.status='pending' AND OLD.current_approval_stage=NEW.current_approval_stage THEN NULL
			 WHEN OLD.status='pending' AND NEW.status='pending' AND ((OLD.current_approval_stage='manager' AND NEW.current_approval_stage='ketua_ii') OR (OLD.current_approval_stage='ketua_ii' AND NEW.current_approval_stage='ketua_i') OR (OLD.current_approval_stage='ketua_i' AND NEW.current_approval_stage='ketua_utama')) AND EXISTS (SELECT 1 FROM loan_request_approvals a WHERE a.request_id=OLD.id AND a.stage=OLD.current_approval_stage AND a.decision='approved') THEN NULL
			 WHEN OLD.status='pending' AND NEW.status='approved' AND OLD.current_approval_stage='ketua_utama' AND EXISTS (SELECT 1 FROM loan_request_approvals a WHERE a.request_id=OLD.id AND a.stage='ketua_utama' AND a.decision='approved') THEN NULL
			 WHEN OLD.status='pending' AND NEW.status='rejected' AND EXISTS (SELECT 1 FROM loan_request_approvals a WHERE a.request_id=OLD.id AND a.stage=OLD.current_approval_stage AND a.decision='rejected') THEN NULL
			 WHEN OLD.status='pending' AND NEW.status='cancelled' THEN NULL
			 WHEN OLD.status<>'pending' AND OLD.status=NEW.status AND OLD.current_approval_stage IS NEW.current_approval_stage THEN NULL
			 ELSE RAISE(ABORT,'invalid loan request state transition') END;
			SELECT CASE WHEN NEW.proposed_admin_fee_policy IS NOT NULL AND (NEW.current_approval_stage<>'manager' OR NEW.status<>'pending') AND NOT EXISTS (SELECT 1 FROM loan_request_approvals a WHERE a.request_id=NEW.id AND a.stage='manager' AND a.decision='approved') THEN RAISE(ABORT,'Manager approval is required for snapshotted terms') END;
		END`,
		`CREATE TRIGGER loans_request_provenance BEFORE INSERT ON loans WHEN NEW.legacy_terms=0 BEGIN SELECT CASE WHEN (SELECT COUNT(*) FROM loan_requests r WHERE r.id=NEW.loan_request_id AND r.status='approved' AND r.current_approval_stage IS NULL AND r.legacy_terms=0 AND r.member_id=NEW.member_id AND r.loan_type=NEW.loan_type AND r.proposed_approved_amount=NEW.approved_amount AND r.proposed_duration_months=NEW.duration_months AND r.proposed_start_date=NEW.start_date AND r.proposed_admin_fee_policy=NEW.admin_fee_policy AND r.proposed_monthly_admin_fee IS NEW.monthly_admin_fee AND r.proposed_total_admin_fee=NEW.total_admin_fee AND r.proposed_total_obligation=NEW.total_obligation)=0 OR NEW.remaining_balance<>NEW.total_obligation OR (SELECT COUNT(*) FROM loan_request_approvals a WHERE a.request_id=NEW.loan_request_id AND a.decision='approved' AND a.stage IN ('manager','ketua_i','ketua_ii','ketua_utama'))<>4 OR NOT EXISTS (SELECT 1 FROM loan_request_approvals a WHERE a.request_id=NEW.loan_request_id AND a.stage='ketua_utama' AND a.decision='approved' AND a.officer_id=NEW.approved_by) THEN RAISE(ABORT,'loan must match a fully approved loan request') END; END`,
	}
}

func postgresMonetaryAggregateStatements() []string {
	return []string{
		`CREATE TABLE monetary_aggregate_totals (singleton BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (singleton),saving_records_total BIGINT NOT NULL CHECK (saving_records_total>=0),withdrawal_requests_total BIGINT NOT NULL CHECK (withdrawal_requests_total>=0),withdrawal_reservations_total BIGINT NOT NULL CHECK (withdrawal_reservations_total>=0),loan_requests_requested_total BIGINT NOT NULL CHECK (loan_requests_requested_total>=0),loans_approved_total BIGINT NOT NULL CHECK (loans_approved_total>=0),loans_obligation_total BIGINT NOT NULL CHECK (loans_obligation_total>=0),loans_remaining_total BIGINT NOT NULL CHECK (loans_remaining_total>=0),loan_repayments_total BIGINT NOT NULL CHECK (loan_repayments_total>=0),loan_installments_scheduled_total BIGINT NOT NULL CHECK (loan_installments_scheduled_total>=0),loan_installments_paid_total BIGINT NOT NULL CHECK (loan_installments_paid_total>=0))`,
		`INSERT INTO monetary_aggregate_totals SELECT TRUE,(SELECT COALESCE(SUM(amount::NUMERIC),0) FROM saving_records),(SELECT COALESCE(SUM(amount::NUMERIC),0) FROM withdrawal_requests),(SELECT COALESCE(SUM(amount::NUMERIC),0) FROM withdrawal_reservations),(SELECT COALESCE(SUM(requested_amount::NUMERIC),0) FROM loan_requests),(SELECT COALESCE(SUM(approved_amount::NUMERIC),0) FROM loans),(SELECT COALESCE(SUM(total_obligation::NUMERIC),0) FROM loans),(SELECT COALESCE(SUM(remaining_balance::NUMERIC),0) FROM loans),(SELECT COALESCE(SUM(amount::NUMERIC),0) FROM loan_repayments),(SELECT COALESCE(SUM(scheduled_amount::NUMERIC),0) FROM loan_installments),(SELECT COALESCE(SUM(paid_amount::NUMERIC),0) FROM loan_installments)`,
		`CREATE FUNCTION maintain_monetary_aggregate_total() RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog AS $$ DECLARE aggregate_column TEXT:=TG_ARGV[0]; value_column TEXT:=TG_ARGV[1]; old_value NUMERIC; new_value NUMERIC; delta NUMERIC; changed BIGINT; allowed_columns CONSTANT TEXT[]:=ARRAY['saving_records_total','withdrawal_requests_total','withdrawal_reservations_total','loan_requests_requested_total','loans_approved_total','loans_obligation_total','loans_remaining_total','loan_repayments_total','loan_installments_scheduled_total','loan_installments_paid_total']; BEGIN IF NOT aggregate_column=ANY(allowed_columns) THEN RAISE EXCEPTION 'invalid monetary aggregate column'; END IF; IF TG_OP<>'INSERT' THEN old_value:=(to_jsonb(OLD)->>value_column)::NUMERIC; END IF; IF TG_OP<>'DELETE' THEN new_value:=(to_jsonb(NEW)->>value_column)::NUMERIC; END IF; IF TG_OP='INSERT' THEN delta:=new_value; ELSIF TG_OP='DELETE' THEN delta:=-old_value; ELSE delta:=new_value-old_value; END IF; EXECUTE format('UPDATE %I.monetary_aggregate_totals SET %I=%I+$1 WHERE singleton=TRUE AND (($1>=0 AND %I<=9223372036854775807-$1) OR ($1<0 AND %I>=-$1))',TG_TABLE_SCHEMA,aggregate_column,aggregate_column,aggregate_column,aggregate_column) USING delta; GET DIAGNOSTICS changed=ROW_COUNT; IF changed<>1 THEN RAISE EXCEPTION USING ERRCODE='22003',MESSAGE='monetary aggregate capacity exceeded'; END IF; IF TG_OP='DELETE' THEN RETURN OLD; END IF; RETURN NEW; END $$`,
		`CREATE TRIGGER saving_records_aggregate_total BEFORE INSERT OR DELETE OR UPDATE OF amount ON saving_records FOR EACH ROW EXECUTE FUNCTION maintain_monetary_aggregate_total('saving_records_total','amount')`,
		`CREATE TRIGGER withdrawal_requests_aggregate_total BEFORE INSERT OR DELETE OR UPDATE OF amount ON withdrawal_requests FOR EACH ROW EXECUTE FUNCTION maintain_monetary_aggregate_total('withdrawal_requests_total','amount')`,
		`CREATE TRIGGER withdrawal_reservations_aggregate_total BEFORE INSERT OR DELETE OR UPDATE OF amount ON withdrawal_reservations FOR EACH ROW EXECUTE FUNCTION maintain_monetary_aggregate_total('withdrawal_reservations_total','amount')`,
		`CREATE TRIGGER loan_requests_requested_aggregate_total BEFORE INSERT OR DELETE OR UPDATE OF requested_amount ON loan_requests FOR EACH ROW EXECUTE FUNCTION maintain_monetary_aggregate_total('loan_requests_requested_total','requested_amount')`,
		`CREATE TRIGGER loans_approved_aggregate_total BEFORE INSERT OR DELETE OR UPDATE OF approved_amount ON loans FOR EACH ROW EXECUTE FUNCTION maintain_monetary_aggregate_total('loans_approved_total','approved_amount')`,
		`CREATE TRIGGER loans_obligation_aggregate_total BEFORE INSERT OR DELETE OR UPDATE OF total_obligation ON loans FOR EACH ROW EXECUTE FUNCTION maintain_monetary_aggregate_total('loans_obligation_total','total_obligation')`,
		`CREATE TRIGGER loans_remaining_aggregate_total BEFORE INSERT OR DELETE OR UPDATE OF remaining_balance ON loans FOR EACH ROW EXECUTE FUNCTION maintain_monetary_aggregate_total('loans_remaining_total','remaining_balance')`,
		`CREATE TRIGGER loan_repayments_aggregate_total BEFORE INSERT OR DELETE OR UPDATE OF amount ON loan_repayments FOR EACH ROW EXECUTE FUNCTION maintain_monetary_aggregate_total('loan_repayments_total','amount')`,
		`CREATE TRIGGER loan_installments_scheduled_aggregate_total BEFORE INSERT OR DELETE OR UPDATE OF scheduled_amount ON loan_installments FOR EACH ROW EXECUTE FUNCTION maintain_monetary_aggregate_total('loan_installments_scheduled_total','scheduled_amount')`,
		`CREATE TRIGGER loan_installments_paid_aggregate_total BEFORE INSERT OR DELETE OR UPDATE OF paid_amount ON loan_installments FOR EACH ROW EXECUTE FUNCTION maintain_monetary_aggregate_total('loan_installments_paid_total','paid_amount')`,
	}
}

func postgresLoanStateIntegrityStatements() []string {
	return []string{
		`CREATE FUNCTION validate_loan_request_origin_insert() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.legacy_terms IS DISTINCT FROM FALSE OR NEW.status<>'pending' OR NEW.current_approval_stage<>'manager' OR NEW.proposed_admin_fee_policy IS NOT NULL OR NEW.proposed_monthly_admin_fee IS NOT NULL OR NEW.proposed_total_admin_fee IS NOT NULL OR NEW.proposed_total_obligation IS NOT NULL OR NEW.proposed_approved_amount IS NOT NULL OR NEW.proposed_duration_months IS NOT NULL OR NEW.proposed_start_date<>'' THEN RAISE EXCEPTION 'new loan requests must begin nonlegacy at Manager stage without a snapshot'; END IF; RETURN NEW; END $$`,
		`CREATE TRIGGER validate_loan_request_origin_insert BEFORE INSERT ON loan_requests FOR EACH ROW EXECUTE FUNCTION validate_loan_request_origin_insert()`,
		`CREATE FUNCTION protect_loan_request_legacy_provenance() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF OLD.legacy_terms=FALSE AND NEW.legacy_terms<>FALSE THEN RAISE EXCEPTION 'legacy loan terms are migration-only'; END IF; RETURN NEW; END $$`,
		`CREATE TRIGGER protect_loan_request_legacy_provenance BEFORE UPDATE OF legacy_terms ON loan_requests FOR EACH ROW EXECUTE FUNCTION protect_loan_request_legacy_provenance()`,
		`CREATE FUNCTION protect_loan_legacy_provenance() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.legacy_terms<>FALSE THEN RAISE EXCEPTION 'legacy loan terms are migration-only'; END IF; RETURN NEW; END $$`,
		`CREATE TRIGGER protect_loan_legacy_provenance BEFORE INSERT ON loans FOR EACH ROW WHEN (NEW.legacy_terms<>FALSE) EXECUTE FUNCTION protect_loan_legacy_provenance()`,
		`CREATE FUNCTION validate_loan_request_state_integrity() RETURNS trigger LANGUAGE plpgsql AS $$ DECLARE approved_current BOOLEAN; approved_manager BOOLEAN; BEGIN
			IF OLD.legacy_terms=FALSE THEN
				IF NEW.legacy_terms<>FALSE THEN RAISE EXCEPTION 'legacy loan terms are migration-only'; END IF;
				IF NEW.status='pending' AND (NEW.current_approval_stage IS NULL OR NEW.current_approval_stage NOT IN ('manager','ketua_i','ketua_ii','ketua_utama') OR (NEW.current_approval_stage<>'manager' AND NEW.proposed_admin_fee_policy IS NULL)) THEN RAISE EXCEPTION 'invalid loan request approval state'; END IF;
				IF NEW.status='approved' AND (NEW.current_approval_stage IS NOT NULL OR NEW.proposed_admin_fee_policy IS NULL) THEN RAISE EXCEPTION 'invalid approved loan request state'; END IF;
				IF NEW.status IN ('rejected','cancelled') AND NEW.current_approval_stage IS NOT NULL THEN RAISE EXCEPTION 'invalid terminal loan request state'; END IF;
				SELECT EXISTS (SELECT 1 FROM loan_request_approvals a WHERE a.request_id=OLD.id AND a.stage=OLD.current_approval_stage AND a.decision='approved') INTO approved_current;
				IF NOT (
					(OLD.status='pending' AND NEW.status='pending' AND OLD.current_approval_stage IS NOT DISTINCT FROM NEW.current_approval_stage)
					OR (OLD.status='pending' AND NEW.status='pending' AND ((OLD.current_approval_stage='manager' AND NEW.current_approval_stage='ketua_ii') OR (OLD.current_approval_stage='ketua_ii' AND NEW.current_approval_stage='ketua_i') OR (OLD.current_approval_stage='ketua_i' AND NEW.current_approval_stage='ketua_utama')) AND approved_current)
					OR (OLD.status='pending' AND NEW.status='approved' AND OLD.current_approval_stage='ketua_utama' AND approved_current)
					OR (OLD.status='pending' AND NEW.status='rejected' AND EXISTS (SELECT 1 FROM loan_request_approvals a WHERE a.request_id=OLD.id AND a.stage=OLD.current_approval_stage AND a.decision='rejected'))
					OR (OLD.status='pending' AND NEW.status='cancelled')
					OR (OLD.status<>'pending' AND OLD.status=NEW.status AND OLD.current_approval_stage IS NOT DISTINCT FROM NEW.current_approval_stage)
				) THEN RAISE EXCEPTION 'invalid loan request state transition'; END IF;
				SELECT EXISTS (SELECT 1 FROM loan_request_approvals a WHERE a.request_id=NEW.id AND a.stage='manager' AND a.decision='approved') INTO approved_manager;
				IF NEW.proposed_admin_fee_policy IS NOT NULL AND (NEW.current_approval_stage<>'manager' OR NEW.status<>'pending') AND NOT approved_manager THEN RAISE EXCEPTION 'Manager approval is required for snapshotted terms'; END IF;
			END IF;
			RETURN NEW;
		END $$`,
		`CREATE TRIGGER validate_loan_request_state_integrity BEFORE UPDATE OF status,current_approval_stage,legacy_terms,proposed_admin_fee_policy,proposed_monthly_admin_fee,proposed_total_admin_fee,proposed_total_obligation,proposed_approved_amount,proposed_duration_months,proposed_start_date ON loan_requests FOR EACH ROW EXECUTE FUNCTION validate_loan_request_state_integrity()`,
		`CREATE FUNCTION validate_loan_request_provenance() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
			IF NEW.legacy_terms=FALSE AND (
				NOT EXISTS (SELECT 1 FROM loan_requests r WHERE r.id=NEW.loan_request_id AND r.status='approved' AND r.current_approval_stage IS NULL AND r.legacy_terms=FALSE AND r.member_id=NEW.member_id AND r.loan_type=NEW.loan_type AND r.proposed_approved_amount=NEW.approved_amount AND r.proposed_duration_months=NEW.duration_months AND r.proposed_start_date=NEW.start_date AND r.proposed_admin_fee_policy=NEW.admin_fee_policy AND r.proposed_monthly_admin_fee IS NOT DISTINCT FROM NEW.monthly_admin_fee AND r.proposed_total_admin_fee=NEW.total_admin_fee AND r.proposed_total_obligation=NEW.total_obligation)
				OR NEW.remaining_balance<>NEW.total_obligation
				OR (SELECT COUNT(*) FROM loan_request_approvals a WHERE a.request_id=NEW.loan_request_id AND a.decision='approved' AND a.stage IN ('manager','ketua_i','ketua_ii','ketua_utama'))<>4
				OR NOT EXISTS (SELECT 1 FROM loan_request_approvals a WHERE a.request_id=NEW.loan_request_id AND a.stage='ketua_utama' AND a.decision='approved' AND a.officer_id=NEW.approved_by)
			) THEN RAISE EXCEPTION 'loan must match a fully approved loan request'; END IF;
			RETURN NEW;
		END $$`,
		`CREATE TRIGGER validate_loan_request_provenance BEFORE INSERT ON loans FOR EACH ROW EXECUTE FUNCTION validate_loan_request_provenance()`,
	}
}

func changeLoanApprovalHierarchy(tx *sql.Tx, isSQLite bool) error {
	var loanTablesExist bool
	if isSQLite {
		if err := tx.QueryRow(`SELECT COUNT(*)=2 FROM sqlite_master WHERE type='table' AND name IN ('loan_requests','loan_request_approvals')`).Scan(&loanTablesExist); err != nil {
			return err
		}
	} else {
		if err := tx.QueryRow(`SELECT COUNT(*)=2 FROM information_schema.tables WHERE table_schema=current_schema() AND table_name IN ('loan_requests','loan_request_approvals')`).Scan(&loanTablesExist); err != nil {
			return err
		}
	}
	if !loanTablesExist {
		return nil
	}

	rows, err := tx.Query(`SELECT id FROM loan_requests WHERE status='pending' AND current_approval_stage='ketua_i' AND NOT EXISTS (SELECT 1 FROM loan_request_approvals a WHERE a.request_id=loan_requests.id AND a.stage='ketua_ii' AND a.decision='approved')`)
	if err != nil {
		return err
	}
	var remappedRequestIDs []string
	for rows.Next() {
		var requestID string
		if err := rows.Scan(&requestID); err != nil {
			_ = rows.Close()
			return err
		}
		remappedRequestIDs = append(remappedRequestIDs, requestID)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}

	var dropStatements []string
	var integrityStatements []string
	if isSQLite {
		dropStatements = []string{
			`DROP TRIGGER IF EXISTS loan_requests_state_integrity`,
		}
		statements := sqliteLoanStateIntegrityStatements()
		integrityStatements = []string{statements[3]}
	} else {
		dropStatements = []string{
			`DROP TRIGGER IF EXISTS validate_loan_request_state_integrity ON loan_requests`,
			`DROP FUNCTION IF EXISTS validate_loan_request_state_integrity()`,
		}
		statements := postgresLoanStateIntegrityStatements()
		integrityStatements = statements[6:8]
	}
	for _, statement := range dropStatements {
		if _, err := tx.Exec(statement); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`UPDATE loan_requests SET current_approval_stage='ketua_ii',updated_at=CURRENT_TIMESTAMP WHERE status='pending' AND current_approval_stage='ketua_i' AND NOT EXISTS (SELECT 1 FROM loan_request_approvals a WHERE a.request_id=loan_requests.id AND a.stage='ketua_ii' AND a.decision='approved')`); err != nil {
		return err
	}

	for _, statement := range integrityStatements {
		if _, err := tx.Exec(statement); err != nil {
			return err
		}
	}
	for _, requestID := range remappedRequestIDs {
		if err := resolveRequestNotifications(tx, "loan", requestID); err != nil {
			return err
		}
		if err := createStageNotification(tx, "loan", requestID, approvalStageKetuaII, "/admin/loan-requests"); err != nil {
			return err
		}
	}
	return nil
}

func enforceRequiredLoanType(tx *sql.Tx, isSQLite bool) error {
	if !isSQLite {
		if _, err := tx.Exec(`ALTER TABLE loan_requests ALTER COLUMN loan_type SET NOT NULL`); err != nil {
			return err
		}
		if _, err := tx.Exec(`ALTER TABLE loans ALTER COLUMN loan_type SET NOT NULL`); err != nil {
			return err
		}
		return nil
	}

	for _, statement := range []string{
		`CREATE TRIGGER require_loan_requests_loan_type_insert
		 BEFORE INSERT ON loan_requests
		 WHEN NEW.loan_type IS NULL
		 BEGIN SELECT RAISE(ABORT, 'loan_type is required'); END`,
		`CREATE TRIGGER require_loan_requests_loan_type_update
		 BEFORE UPDATE OF loan_type ON loan_requests
		 WHEN NEW.loan_type IS NULL
		 BEGIN SELECT RAISE(ABORT, 'loan_type is required'); END`,
		`CREATE TRIGGER require_loans_loan_type_insert
		 BEFORE INSERT ON loans
		 WHEN NEW.loan_type IS NULL
		 BEGIN SELECT RAISE(ABORT, 'loan_type is required'); END`,
		`CREATE TRIGGER require_loans_loan_type_update
		 BEFORE UPDATE OF loan_type ON loans
		 WHEN NEW.loan_type IS NULL
		 BEGIN SELECT RAISE(ABORT, 'loan_type is required'); END`,
	} {
		if _, err := tx.Exec(statement); err != nil {
			return err
		}
	}
	return nil
}

// PrepareLegacyOfficerMappings stores the explicit one-time mapping required
// before migration 13 can convert standalone Officer users into appointments.
// Keys may be legacy user IDs or email addresses; values are existing Member IDs.
func PrepareLegacyOfficerMappings(db *sql.DB, mappings map[string]string) error {
	if len(mappings) == 0 {
		return nil
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS legacy_officer_member_mappings (
		legacy_user_id TEXT PRIMARY KEY,
		member_id TEXT NOT NULL UNIQUE,
		created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (legacy_user_id) REFERENCES users(id),
		FOREIGN KEY (member_id) REFERENCES members(id)
	)`); err != nil {
		return fmt.Errorf("create legacy Officer mappings: %w", err)
	}
	isSQLite := strings.Contains(strings.ToLower(fmt.Sprintf("%T", db.Driver())), "sqlite")
	if !isSQLite {
		if _, err := db.Exec(`ALTER TABLE legacy_officer_member_mappings ENABLE ROW LEVEL SECURITY`); err != nil {
			return fmt.Errorf("secure legacy Officer mappings: %w", err)
		}
	}
	for key, memberID := range mappings {
		key = strings.TrimSpace(key)
		memberID = strings.TrimSpace(memberID)
		if key == "" || memberID == "" {
			return fmt.Errorf("legacy Officer mappings must use non-empty user/email and Member IDs")
		}
		var userID string
		if err := db.QueryRow(`SELECT id FROM users WHERE id=$1 OR LOWER(email)=LOWER($1)`, key).Scan(&userID); err != nil {
			return fmt.Errorf("resolve legacy Officer %q: %w", key, err)
		}
		if _, err := db.Exec(`INSERT INTO legacy_officer_member_mappings (legacy_user_id,member_id) VALUES ($1,$2)
			ON CONFLICT(legacy_user_id) DO UPDATE SET member_id=excluded.member_id`, userID, memberID); err != nil {
			return fmt.Errorf("store legacy Officer mapping for %q: %w", key, err)
		}
	}
	return nil
}

func addMemberBackedOfficerAppointments(tx *sql.Tx, isSQLite bool) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS legacy_officer_member_mappings (
			legacy_user_id TEXT PRIMARY KEY,
			member_id TEXT NOT NULL UNIQUE,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (legacy_user_id) REFERENCES users(id),
			FOREIGN KEY (member_id) REFERENCES members(id)
		)`,
		`ALTER TABLE users ADD COLUMN historical_identity BOOLEAN NOT NULL DEFAULT FALSE`,
		`CREATE TABLE officer_appointments (
			id TEXT PRIMARY KEY,
			member_id TEXT NOT NULL UNIQUE,
			role TEXT NOT NULL CHECK (role IN ('manager','ketua_i','ketua_ii','ketua_utama')),
			active BOOLEAN NOT NULL DEFAULT TRUE,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (member_id) REFERENCES members(id)
		)`,
		`CREATE INDEX idx_officer_appointments_role_active ON officer_appointments(role,active)`,
		`ALTER TABLE loan_request_approvals ADD COLUMN officer_member_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE loan_request_approvals ADD COLUMN officer_member_no TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE withdrawal_request_approvals ADD COLUMN officer_member_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE withdrawal_request_approvals ADD COLUMN officer_member_no TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE officer_audit_events ADD COLUMN actor_member_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE officer_audit_events ADD COLUMN actor_member_no TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE officer_audit_events ADD COLUMN target_member_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE officer_audit_events ADD COLUMN target_member_no TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE officer_audit_events ADD COLUMN target_appointment_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE notifications ADD COLUMN audience TEXT NOT NULL DEFAULT 'officer' CHECK (audience IN ('member','officer'))`,
		`UPDATE notifications SET audience=CASE WHEN link LIKE '/member/%' THEN 'member' ELSE 'officer' END`,
		`CREATE INDEX idx_notifications_user_audience_state ON notifications(user_id,audience,resolved_at,is_read,created_at)`,
	}
	for _, statement := range statements {
		if _, err := tx.Exec(statement); err != nil {
			return err
		}
	}

	rows, err := tx.Query(`SELECT id,role FROM users WHERE role <> 'member' AND historical_identity=FALSE ORDER BY id`)
	if err != nil {
		return err
	}
	type legacyOfficer struct {
		ID   string
		Role string
	}
	var legacy []legacyOfficer
	for rows.Next() {
		var officer legacyOfficer
		if err := rows.Scan(&officer.ID, &officer.Role); err != nil {
			_ = rows.Close()
			return err
		}
		legacy = append(legacy, officer)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, officer := range legacy {
		memberID := ""
		err := tx.QueryRow(`SELECT member_id FROM legacy_officer_member_mappings WHERE legacy_user_id=$1`, officer.ID).Scan(&memberID)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("legacy Officer user %s requires an explicit Member mapping", officer.ID)
		}
		if err != nil {
			return err
		}
		var memberNo, memberName, memberStatus string
		if err := tx.QueryRow(`SELECT member_no,full_name,status FROM members WHERE id=$1`, memberID).Scan(&memberNo, &memberName, &memberStatus); err != nil {
			return fmt.Errorf("load mapped Member %s: %w", memberID, err)
		}
		if memberStatus != "active" {
			return fmt.Errorf("mapped Member %s must be active", memberID)
		}
		canonicalUserID := officer.ID
		var existingUserID string
		err = tx.QueryRow(`SELECT id FROM users WHERE member_id=$1 AND id<>$2 AND historical_identity=FALSE ORDER BY created_at,id LIMIT 1`, memberID, officer.ID).Scan(&existingUserID)
		if err == nil {
			canonicalUserID = existingUserID
			if _, err := tx.Exec(`UPDATE users SET role='member',member_id=NULL,full_name=$1,active=FALSE,historical_identity=TRUE,password_hash='!historical!',updated_at=CURRENT_TIMESTAMP WHERE id=$2`, memberName, officer.ID); err != nil {
				return err
			}
			if _, err := tx.Exec(`UPDATE notifications SET user_id=$1 WHERE user_id=$2`, canonicalUserID, officer.ID); err != nil {
				return err
			}
		} else if errors.Is(err, sql.ErrNoRows) {
			if _, err := tx.Exec(`UPDATE users SET role='member',member_id=$1,full_name=$2,historical_identity=FALSE,updated_at=CURRENT_TIMESTAMP WHERE id=$3`, memberID, memberName, officer.ID); err != nil {
				return err
			}
		} else {
			return err
		}
		appointmentID := "appointment-" + officer.ID
		if _, err := tx.Exec(`INSERT INTO officer_appointments (id,member_id,role,active) VALUES ($1,$2,$3,TRUE)`, appointmentID, memberID, officer.Role); err != nil {
			return err
		}
		for _, table := range []string{"loan_request_approvals", "withdrawal_request_approvals"} {
			if _, err := tx.Exec(`UPDATE `+table+` SET officer_member_id=$1,officer_member_no=$2,officer_name=CASE WHEN officer_name='' THEN $3 ELSE officer_name END WHERE officer_id=$4`, memberID, memberNo, memberName, officer.ID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`UPDATE officer_audit_events SET actor_member_id=$1,actor_member_no=$2,actor_name=CASE WHEN actor_name='' THEN $3 ELSE actor_name END WHERE actor_id=$4`, memberID, memberNo, memberName, officer.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE officer_audit_events SET target_member_id=$1,target_member_no=$2,target_name=CASE WHEN target_name='' THEN $3 ELSE target_name END,target_appointment_id=$4 WHERE target_id=$5`, memberID, memberNo, memberName, appointmentID, officer.ID); err != nil {
			return err
		}
		_ = canonicalUserID
	}
	if _, err := tx.Exec(`CREATE UNIQUE INDEX idx_users_one_current_per_member ON users(member_id) WHERE member_id IS NOT NULL AND historical_identity=FALSE`); err != nil {
		return err
	}
	if isSQLite {
		statements := []string{
			`CREATE TRIGGER protect_last_ketua_utama_member_deactivation
			 BEFORE UPDATE OF status ON members
			 WHEN OLD.status='active' AND NEW.status<>'active'
			  AND EXISTS (SELECT 1 FROM officer_appointments WHERE member_id=OLD.id AND role='ketua_utama' AND active=TRUE)
			  AND (SELECT COUNT(*) FROM officer_appointments oa JOIN members m ON m.id=oa.member_id WHERE oa.role='ketua_utama' AND oa.active=TRUE AND m.status='active') <= 1
			 BEGIN SELECT RAISE(ABORT, 'at least one active Ketua Utama is required'); END`,
			`CREATE TRIGGER suspend_officer_on_member_deactivation
			 AFTER UPDATE OF status ON members
			 WHEN OLD.status='active' AND NEW.status<>'active'
			 BEGIN UPDATE officer_appointments SET active=FALSE,updated_at=CURRENT_TIMESTAMP WHERE member_id=NEW.id AND active=TRUE; END`,
			`CREATE TRIGGER protect_last_ketua_utama_appointment
			 BEFORE UPDATE OF role,active ON officer_appointments
			 WHEN OLD.role='ketua_utama' AND OLD.active=TRUE AND (NEW.role<>'ketua_utama' OR NEW.active=FALSE)
			  AND EXISTS (SELECT 1 FROM members WHERE id=OLD.member_id AND status='active')
			  AND (SELECT COUNT(*) FROM officer_appointments oa JOIN members m ON m.id=oa.member_id WHERE oa.role='ketua_utama' AND oa.active=TRUE AND m.status='active') <= 1
			 BEGIN SELECT RAISE(ABORT, 'at least one active Ketua Utama is required'); END`,
		}
		for _, statement := range statements {
			if _, err := tx.Exec(statement); err != nil {
				return err
			}
		}
	} else {
		statements := []string{
			`CREATE FUNCTION protect_last_ketua_utama_member_deactivation() RETURNS trigger LANGUAGE plpgsql AS $$
			 BEGIN
			  IF OLD.status='active' AND NEW.status<>'active'
			   AND EXISTS (SELECT 1 FROM officer_appointments WHERE member_id=OLD.id AND role='ketua_utama' AND active=TRUE)
			   AND (SELECT COUNT(*) FROM officer_appointments oa JOIN members m ON m.id=oa.member_id WHERE oa.role='ketua_utama' AND oa.active=TRUE AND m.status='active') <= 1
			  THEN RAISE EXCEPTION 'at least one active Ketua Utama is required'; END IF;
			  RETURN NEW;
			 END $$`,
			`CREATE TRIGGER protect_last_ketua_utama_member_deactivation BEFORE UPDATE OF status ON members FOR EACH ROW EXECUTE FUNCTION protect_last_ketua_utama_member_deactivation()`,
			`CREATE FUNCTION suspend_officer_on_member_deactivation() RETURNS trigger LANGUAGE plpgsql AS $$
			 BEGIN
			  IF OLD.status='active' AND NEW.status<>'active' THEN
			   UPDATE officer_appointments SET active=FALSE,updated_at=CURRENT_TIMESTAMP WHERE member_id=NEW.id AND active=TRUE;
			  END IF;
			  RETURN NEW;
			 END $$`,
			`CREATE TRIGGER suspend_officer_on_member_deactivation AFTER UPDATE OF status ON members FOR EACH ROW EXECUTE FUNCTION suspend_officer_on_member_deactivation()`,
			`CREATE FUNCTION protect_last_ketua_utama_appointment() RETURNS trigger LANGUAGE plpgsql AS $$
			 BEGIN
			  IF OLD.role='ketua_utama' AND OLD.active=TRUE AND (NEW.role<>'ketua_utama' OR NEW.active=FALSE)
			   AND EXISTS (SELECT 1 FROM members WHERE id=OLD.member_id AND status='active')
			   AND (SELECT COUNT(*) FROM officer_appointments oa JOIN members m ON m.id=oa.member_id WHERE oa.role='ketua_utama' AND oa.active=TRUE AND m.status='active') <= 1
			  THEN RAISE EXCEPTION 'at least one active Ketua Utama is required'; END IF;
			  RETURN NEW;
			 END $$`,
			`CREATE TRIGGER protect_last_ketua_utama_appointment BEFORE UPDATE OF role,active ON officer_appointments FOR EACH ROW EXECUTE FUNCTION protect_last_ketua_utama_appointment()`,
			`REVOKE EXECUTE ON FUNCTION protect_last_ketua_utama_member_deactivation() FROM PUBLIC`,
			`REVOKE EXECUTE ON FUNCTION suspend_officer_on_member_deactivation() FROM PUBLIC`,
			`REVOKE EXECUTE ON FUNCTION protect_last_ketua_utama_appointment() FROM PUBLIC`,
		}
		for _, statement := range statements {
			if _, err := tx.Exec(statement); err != nil {
				return err
			}
		}
		for _, table := range []string{"legacy_officer_member_mappings", "officer_appointments"} {
			if _, err := tx.Exec(`ALTER TABLE ` + table + ` ENABLE ROW LEVEL SECURITY`); err != nil {
				return err
			}
		}
	}
	return nil
}

func lockOfficerTriggerFunctionSearchPath(tx *sql.Tx) error {
	statements := []string{
		`ALTER FUNCTION protect_last_ketua_utama_member_deactivation() SET search_path = public, pg_temp`,
		`ALTER FUNCTION suspend_officer_on_member_deactivation() SET search_path = public, pg_temp`,
		`ALTER FUNCTION protect_last_ketua_utama_appointment() SET search_path = public, pg_temp`,
	}
	for _, statement := range statements {
		if _, err := tx.Exec(statement); err != nil {
			return err
		}
	}
	return nil
}

func addOfficerHierarchyAndApprovals(tx *sql.Tx, isSQLite bool) error {
	if isSQLite {
		if err := rebuildSQLiteUsersForOfficers(tx); err != nil {
			return fmt.Errorf("rebuild sqlite users: %w", err)
		}
		if err := rebuildSQLiteLoanRequestsForApprovals(tx); err != nil {
			return fmt.Errorf("rebuild sqlite loan requests: %w", err)
		}
		if err := rebuildSQLiteWithdrawalRequestsForApprovals(tx); err != nil {
			return fmt.Errorf("rebuild sqlite withdrawal requests: %w", err)
		}
	} else if err := alterPostgresForOfficerApprovals(tx); err != nil {
		return fmt.Errorf("alter postgres officer approvals: %w", err)
	}

	statements := []string{
		`CREATE TABLE loan_request_approvals (
			id TEXT PRIMARY KEY,
			request_id TEXT NOT NULL,
			stage TEXT NOT NULL CHECK (stage IN ('manager', 'ketua_i', 'ketua_ii', 'ketua_utama')),
			decision TEXT NOT NULL CHECK (decision IN ('approved', 'rejected')),
			officer_id TEXT NOT NULL,
			officer_name TEXT NOT NULL,
			officer_role TEXT NOT NULL CHECK (officer_role IN ('manager', 'ketua_i', 'ketua_ii', 'ketua_utama')),
			note TEXT NOT NULL DEFAULT '',
			reason TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE (request_id, stage),
			FOREIGN KEY (request_id) REFERENCES loan_requests(id),
			FOREIGN KEY (officer_id) REFERENCES users(id)
		)`,
		`CREATE INDEX idx_loan_request_approvals_request ON loan_request_approvals(request_id, created_at)`,
		`CREATE TABLE withdrawal_request_approvals (
			id TEXT PRIMARY KEY,
			request_id TEXT NOT NULL,
			stage TEXT NOT NULL CHECK (stage IN ('manager', 'ketua_i', 'ketua_ii', 'ketua_utama')),
			decision TEXT NOT NULL CHECK (decision IN ('approved', 'rejected')),
			officer_id TEXT NOT NULL,
			officer_name TEXT NOT NULL,
			officer_role TEXT NOT NULL CHECK (officer_role IN ('manager', 'ketua_i', 'ketua_ii', 'ketua_utama')),
			note TEXT NOT NULL DEFAULT '',
			reason TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE (request_id, stage),
			FOREIGN KEY (request_id) REFERENCES withdrawal_requests(id),
			FOREIGN KEY (officer_id) REFERENCES users(id)
		)`,
		`CREATE INDEX idx_withdrawal_request_approvals_request ON withdrawal_request_approvals(request_id, created_at)`,
		`CREATE TABLE withdrawal_reservations (
			id TEXT PRIMARY KEY,
			request_id TEXT NOT NULL UNIQUE,
			member_id TEXT NOT NULL,
			amount INTEGER NOT NULL CHECK (amount > 0),
			status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'released', 'consumed')),
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (request_id) REFERENCES withdrawal_requests(id),
			FOREIGN KEY (member_id) REFERENCES members(id)
		)`,
		`CREATE INDEX idx_withdrawal_reservations_member_status ON withdrawal_reservations(member_id, status)`,
		`CREATE TABLE officer_audit_events (
			id TEXT PRIMARY KEY,
			actor_id TEXT NOT NULL,
			actor_name TEXT NOT NULL,
			target_id TEXT NOT NULL,
			target_name TEXT NOT NULL,
			action TEXT NOT NULL CHECK (action IN ('created', 'role_changed', 'activated', 'deactivated', 'password_reset')),
			old_role TEXT NOT NULL DEFAULT '',
			new_role TEXT NOT NULL DEFAULT '',
			old_active BOOLEAN NULL,
			new_active BOOLEAN NULL,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (actor_id) REFERENCES users(id),
			FOREIGN KEY (target_id) REFERENCES users(id)
		)`,
		`CREATE INDEX idx_officer_audit_events_target ON officer_audit_events(target_id, created_at)`,
		`CREATE TABLE notification_events (
			id TEXT PRIMARY KEY,
			event_type TEXT NOT NULL,
			request_type TEXT NOT NULL DEFAULT '',
			request_id TEXT NOT NULL DEFAULT '',
			payload TEXT NOT NULL DEFAULT '{}',
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE notifications (
			id TEXT PRIMARY KEY,
			event_id TEXT NOT NULL,
			user_id TEXT NOT NULL,
			title_key TEXT NOT NULL,
			body_key TEXT NOT NULL,
			link TEXT NOT NULL DEFAULT '',
			is_read BOOLEAN NOT NULL DEFAULT FALSE,
			resolved_at TIMESTAMP NULL,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (event_id) REFERENCES notification_events(id),
			FOREIGN KEY (user_id) REFERENCES users(id)
		)`,
		`CREATE INDEX idx_notifications_user_state ON notifications(user_id, resolved_at, is_read, created_at)`,
		`INSERT INTO withdrawal_reservations (id, request_id, member_id, amount, status)
		 SELECT 'migration-' || id, id, member_id, amount, 'active' FROM withdrawal_requests WHERE status = 'pending'`,
	}
	for _, statement := range statements {
		if _, err := tx.Exec(statement); err != nil {
			return err
		}
	}
	if !isSQLite {
		for _, table := range []string{
			"loan_request_approvals",
			"withdrawal_request_approvals",
			"withdrawal_reservations",
			"officer_audit_events",
			"notification_events",
			"notifications",
		} {
			if _, err := tx.Exec(`ALTER TABLE ` + table + ` ENABLE ROW LEVEL SECURITY`); err != nil {
				return err
			}
		}
	}
	return nil
}

func rebuildSQLiteUsersForOfficers(tx *sql.Tx) error {
	statements := []string{
		`CREATE TABLE users_v12 (
			id TEXT PRIMARY KEY,
			email TEXT NOT NULL UNIQUE,
			password_hash TEXT NOT NULL,
			role TEXT NOT NULL CHECK (role IN ('member', 'manager', 'ketua_i', 'ketua_ii', 'ketua_utama')),
			member_id TEXT NULL,
			full_name TEXT NOT NULL DEFAULT '',
			active BOOLEAN NOT NULL DEFAULT TRUE,
			must_change_password BOOLEAN NOT NULL DEFAULT FALSE,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`INSERT INTO users_v12 (id, email, password_hash, role, member_id, full_name, active, must_change_password, created_at, updated_at)
		 SELECT id, email, password_hash, CASE WHEN role = 'admin' THEN 'manager' ELSE role END, member_id,
		 CASE WHEN role = 'admin' THEN email ELSE '' END, TRUE, FALSE, created_at, updated_at FROM users`,
		`DROP TABLE users`,
		`ALTER TABLE users_v12 RENAME TO users`,
	}
	for _, statement := range statements {
		if _, err := tx.Exec(statement); err != nil {
			return err
		}
	}
	return nil
}

func rebuildSQLiteLoanRequestsForApprovals(tx *sql.Tx) error {
	statements := []string{
		`DROP TRIGGER IF EXISTS loan_requests_duration_insert`,
		`DROP TRIGGER IF EXISTS loan_requests_duration_update`,
		`CREATE TABLE loan_requests_v12 (
			id TEXT PRIMARY KEY,
			member_id TEXT NOT NULL,
			requested_amount INTEGER NOT NULL CHECK (requested_amount > 0),
			duration_months INTEGER NOT NULL CHECK (duration_months > 0),
			purpose TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected', 'cancelled')),
			current_approval_stage TEXT NULL CHECK (current_approval_stage IS NULL OR current_approval_stage IN ('manager', 'ketua_i', 'ketua_ii', 'ketua_utama')),
			proposed_approved_amount INTEGER NULL CHECK (proposed_approved_amount IS NULL OR proposed_approved_amount > 0),
			proposed_duration_months INTEGER NULL CHECK (proposed_duration_months IS NULL OR proposed_duration_months BETWEEN 1 AND 120),
			proposed_start_date TEXT NOT NULL DEFAULT '',
			proposed_interest_rate_bps INTEGER NULL CHECK (proposed_interest_rate_bps IS NULL OR proposed_interest_rate_bps BETWEEN 0 AND 1000),
			reviewed_by TEXT NULL,
			reviewed_at TIMESTAMP NULL,
			rejection_reason TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (member_id) REFERENCES members(id),
			FOREIGN KEY (reviewed_by) REFERENCES users(id)
		)`,
		`INSERT INTO loan_requests_v12 (id, member_id, requested_amount, duration_months, purpose, status, current_approval_stage, reviewed_by, reviewed_at, rejection_reason, created_at, updated_at)
		 SELECT id, member_id, requested_amount, duration_months, purpose, status, CASE WHEN status = 'pending' THEN 'manager' ELSE NULL END, reviewed_by, reviewed_at, rejection_reason, created_at, updated_at FROM loan_requests`,
		`DROP TABLE loan_requests`,
		`ALTER TABLE loan_requests_v12 RENAME TO loan_requests`,
		`CREATE UNIQUE INDEX idx_loan_requests_one_pending_per_member ON loan_requests(member_id) WHERE status = 'pending'`,
		`CREATE TRIGGER loan_requests_duration_insert BEFORE INSERT ON loan_requests WHEN NEW.duration_months < 1 OR NEW.duration_months > 120 BEGIN SELECT RAISE(ABORT, 'loan request duration out of range'); END`,
		`CREATE TRIGGER loan_requests_duration_update BEFORE UPDATE OF duration_months ON loan_requests WHEN NEW.duration_months < 1 OR NEW.duration_months > 120 BEGIN SELECT RAISE(ABORT, 'loan request duration out of range'); END`,
	}
	for _, statement := range statements {
		if _, err := tx.Exec(statement); err != nil {
			return err
		}
	}
	return nil
}

func rebuildSQLiteWithdrawalRequestsForApprovals(tx *sql.Tx) error {
	statements := []string{
		`CREATE TABLE withdrawal_requests_v12 (
			id TEXT PRIMARY KEY,
			member_id TEXT NOT NULL,
			amount INTEGER NOT NULL CHECK (amount > 0),
			note TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected', 'cancelled')),
			current_approval_stage TEXT NULL CHECK (current_approval_stage IS NULL OR current_approval_stage IN ('manager', 'ketua_i', 'ketua_ii', 'ketua_utama')),
			reviewed_by TEXT NULL,
			reviewed_at TIMESTAMP NULL,
			rejection_reason TEXT NOT NULL DEFAULT '',
			saving_record_id TEXT NULL,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (member_id) REFERENCES members(id),
			FOREIGN KEY (reviewed_by) REFERENCES users(id),
			FOREIGN KEY (saving_record_id) REFERENCES saving_records(id)
		)`,
		`INSERT INTO withdrawal_requests_v12 (id, member_id, amount, note, status, current_approval_stage, reviewed_by, reviewed_at, rejection_reason, saving_record_id, created_at, updated_at)
		 SELECT id, member_id, amount, note, status, CASE WHEN status = 'pending' THEN 'manager' ELSE NULL END, reviewed_by, reviewed_at, rejection_reason, saving_record_id, created_at, updated_at FROM withdrawal_requests`,
		`DROP TABLE withdrawal_requests`,
		`ALTER TABLE withdrawal_requests_v12 RENAME TO withdrawal_requests`,
	}
	for _, statement := range statements {
		if _, err := tx.Exec(statement); err != nil {
			return err
		}
	}
	return nil
}

func alterPostgresForOfficerApprovals(tx *sql.Tx) error {
	statements := []string{
		`ALTER TABLE users ADD COLUMN full_name TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE users ADD COLUMN active BOOLEAN NOT NULL DEFAULT TRUE`,
		`ALTER TABLE users ADD COLUMN must_change_password BOOLEAN NOT NULL DEFAULT FALSE`,
		`ALTER TABLE users DROP CONSTRAINT IF EXISTS users_role_check`,
		`UPDATE users SET role = 'manager', full_name = CASE WHEN full_name = '' THEN email ELSE full_name END WHERE role = 'admin'`,
		`ALTER TABLE users ADD CONSTRAINT users_role_check CHECK (role IN ('member', 'manager', 'ketua_i', 'ketua_ii', 'ketua_utama'))`,
		`ALTER TABLE loan_requests ADD COLUMN current_approval_stage TEXT NULL`,
		`ALTER TABLE loan_requests ADD COLUMN proposed_approved_amount INTEGER NULL`,
		`ALTER TABLE loan_requests ADD COLUMN proposed_duration_months INTEGER NULL`,
		`ALTER TABLE loan_requests ADD COLUMN proposed_start_date TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE loan_requests ADD COLUMN proposed_interest_rate_bps INTEGER NULL`,
		`ALTER TABLE loan_requests DROP CONSTRAINT IF EXISTS loan_requests_status_check`,
		`ALTER TABLE loan_requests ADD CONSTRAINT loan_requests_status_check CHECK (status IN ('pending', 'approved', 'rejected', 'cancelled'))`,
		`ALTER TABLE loan_requests ADD CONSTRAINT loan_requests_approval_stage_check CHECK (current_approval_stage IS NULL OR current_approval_stage IN ('manager', 'ketua_i', 'ketua_ii', 'ketua_utama'))`,
		`ALTER TABLE loan_requests ADD CONSTRAINT loan_requests_proposed_amount_check CHECK (proposed_approved_amount IS NULL OR proposed_approved_amount > 0)`,
		`ALTER TABLE loan_requests ADD CONSTRAINT loan_requests_proposed_duration_check CHECK (proposed_duration_months IS NULL OR proposed_duration_months BETWEEN 1 AND 120)`,
		`ALTER TABLE loan_requests ADD CONSTRAINT loan_requests_proposed_rate_check CHECK (proposed_interest_rate_bps IS NULL OR proposed_interest_rate_bps BETWEEN 0 AND 1000)`,
		`UPDATE loan_requests SET current_approval_stage = CASE WHEN status = 'pending' THEN 'manager' ELSE NULL END`,
		`ALTER TABLE withdrawal_requests ADD COLUMN current_approval_stage TEXT NULL`,
		`ALTER TABLE withdrawal_requests DROP CONSTRAINT IF EXISTS withdrawal_requests_status_check`,
		`ALTER TABLE withdrawal_requests ADD CONSTRAINT withdrawal_requests_status_check CHECK (status IN ('pending', 'approved', 'rejected', 'cancelled'))`,
		`ALTER TABLE withdrawal_requests ADD CONSTRAINT withdrawal_requests_approval_stage_check CHECK (current_approval_stage IS NULL OR current_approval_stage IN ('manager', 'ketua_i', 'ketua_ii', 'ketua_utama'))`,
		`UPDATE withdrawal_requests SET current_approval_stage = CASE WHEN status = 'pending' THEN 'manager' ELSE NULL END`,
	}
	for _, statement := range statements {
		if _, err := tx.Exec(statement); err != nil {
			return err
		}
	}
	return nil
}

func enforceMaximumLoanTenor(tx *sql.Tx, isSQLite bool) error {
	var statements []string
	if isSQLite {
		statements = []string{
			`CREATE TRIGGER loan_requests_duration_insert BEFORE INSERT ON loan_requests WHEN NEW.duration_months < 1 OR NEW.duration_months > 120 BEGIN SELECT RAISE(ABORT, 'loan request duration out of range'); END`,
			`CREATE TRIGGER loan_requests_duration_update BEFORE UPDATE OF duration_months ON loan_requests WHEN NEW.duration_months < 1 OR NEW.duration_months > 120 BEGIN SELECT RAISE(ABORT, 'loan request duration out of range'); END`,
			`CREATE TRIGGER loans_duration_insert BEFORE INSERT ON loans WHEN NEW.duration_months < 1 OR NEW.duration_months > 120 BEGIN SELECT RAISE(ABORT, 'loan duration out of range'); END`,
			`CREATE TRIGGER loans_duration_update BEFORE UPDATE OF duration_months ON loans WHEN NEW.duration_months < 1 OR NEW.duration_months > 120 BEGIN SELECT RAISE(ABORT, 'loan duration out of range'); END`,
		}
	} else {
		// NOT VALID protects legacy rows while enforcing the limit for new writes.
		statements = []string{
			`ALTER TABLE loan_requests ADD CONSTRAINT loan_requests_duration_max CHECK (duration_months BETWEEN 1 AND 120) NOT VALID`,
			`ALTER TABLE loans ADD CONSTRAINT loans_duration_max CHECK (duration_months BETWEEN 1 AND 120) NOT VALID`,
		}
	}
	for _, statement := range statements {
		if _, err := tx.Exec(statement); err != nil {
			return err
		}
	}
	return nil
}

func applyLoanScheduleMigration(tx *sql.Tx, isSQLite bool) error {
	if isSQLite {
		if err := rebuildSQLiteLoansForSchedules(tx); err != nil {
			return fmt.Errorf("rebuild sqlite loans: %w", err)
		}
	} else if err := alterPostgresLoansForSchedules(tx); err != nil {
		return fmt.Errorf("alter postgres loans: %w", err)
	}

	for _, statement := range []string{
		`CREATE TABLE loan_installments (
			id TEXT PRIMARY KEY,
			loan_id TEXT NOT NULL,
			installment_no INTEGER NOT NULL CHECK (installment_no > 0),
			due_date TEXT NOT NULL,
			scheduled_amount INTEGER NOT NULL CHECK (scheduled_amount > 0),
			paid_amount INTEGER NOT NULL DEFAULT 0 CHECK (paid_amount >= 0 AND paid_amount <= scheduled_amount),
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE (loan_id, installment_no),
			FOREIGN KEY (loan_id) REFERENCES loans(id)
		)`,
		`CREATE INDEX idx_loan_installments_due ON loan_installments(loan_id, due_date)`,
		`CREATE TABLE loan_start_date_audits (
			id TEXT PRIMARY KEY,
			loan_id TEXT NOT NULL,
			old_start_date TEXT NOT NULL,
			new_start_date TEXT NOT NULL,
			changed_by TEXT NOT NULL,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (loan_id) REFERENCES loans(id),
			FOREIGN KEY (changed_by) REFERENCES users(id)
		)`,
	} {
		if _, err := tx.Exec(statement); err != nil {
			return err
		}
	}
	return backfillLoanSchedules(tx)
}

func rebuildSQLiteLoansForSchedules(tx *sql.Tx) error {
	if _, err := tx.Exec(`PRAGMA defer_foreign_keys = ON`); err != nil {
		return err
	}
	statements := []string{
		`CREATE TABLE loans_v9 (
			id TEXT PRIMARY KEY,
			loan_request_id TEXT NOT NULL UNIQUE,
			member_id TEXT NOT NULL,
			approved_amount INTEGER NOT NULL CHECK (approved_amount > 0),
			duration_months INTEGER NOT NULL CHECK (duration_months > 0),
			monthly_installment INTEGER NOT NULL CHECK (monthly_installment > 0),
			remaining_balance INTEGER NOT NULL CHECK (remaining_balance >= 0),
			status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'paid', 'cancelled', 'adjustment_due')),
			approved_by TEXT NOT NULL,
			approved_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			start_date TEXT NOT NULL DEFAULT '',
			interest_rate_bps INTEGER NOT NULL DEFAULT 100 CHECK (interest_rate_bps >= 0 AND interest_rate_bps <= 1000),
			total_interest INTEGER NOT NULL DEFAULT 0 CHECK (total_interest >= 0),
			total_obligation INTEGER NOT NULL DEFAULT 0 CHECK (total_obligation >= 0),
			next_due_date TEXT NOT NULL DEFAULT '',
			final_due_date TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (loan_request_id) REFERENCES loan_requests(id),
			FOREIGN KEY (member_id) REFERENCES members(id),
			FOREIGN KEY (approved_by) REFERENCES users(id)
		)`,
		`INSERT INTO loans_v9 (id, loan_request_id, member_id, approved_amount, duration_months, monthly_installment, remaining_balance, status, approved_by, approved_at, created_at, updated_at)
		 SELECT id, loan_request_id, member_id, approved_amount, duration_months, monthly_installment, remaining_balance, status, approved_by, approved_at, created_at, updated_at FROM loans`,
		`DROP TABLE loans`,
		`ALTER TABLE loans_v9 RENAME TO loans`,
		`CREATE UNIQUE INDEX idx_loans_one_active_per_member ON loans(member_id) WHERE status = 'active'`,
	}
	for _, statement := range statements {
		if _, err := tx.Exec(statement); err != nil {
			return err
		}
	}
	return nil
}

func alterPostgresLoansForSchedules(tx *sql.Tx) error {
	statements := []string{
		`ALTER TABLE loans DROP CONSTRAINT IF EXISTS loans_status_check`,
		`ALTER TABLE loans ADD CONSTRAINT loans_status_check CHECK (status IN ('active', 'paid', 'cancelled', 'adjustment_due'))`,
		`ALTER TABLE loans ADD COLUMN start_date TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE loans ADD COLUMN interest_rate_bps INTEGER NOT NULL DEFAULT 100 CHECK (interest_rate_bps >= 0 AND interest_rate_bps <= 1000)`,
		`ALTER TABLE loans ADD COLUMN total_interest INTEGER NOT NULL DEFAULT 0 CHECK (total_interest >= 0)`,
		`ALTER TABLE loans ADD COLUMN total_obligation INTEGER NOT NULL DEFAULT 0 CHECK (total_obligation >= 0)`,
		`ALTER TABLE loans ADD COLUMN next_due_date TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE loans ADD COLUMN final_due_date TEXT NOT NULL DEFAULT ''`,
	}
	for _, statement := range statements {
		if _, err := tx.Exec(statement); err != nil {
			return err
		}
	}
	return nil
}

func backfillLoanSchedules(tx *sql.Tx) error {
	rows, err := tx.Query(`SELECT id, approved_amount, duration_months, status, approved_at FROM loans ORDER BY id`)
	if err != nil {
		return err
	}
	type existingLoan struct {
		id, status string
		amount     int64
		duration   int
		approvedAt time.Time
	}
	var loans []existingLoan
	for rows.Next() {
		var loan existingLoan
		if err := rows.Scan(&loan.id, &loan.amount, &loan.duration, &loan.status, &loan.approvedAt); err != nil {
			_ = rows.Close()
			return err
		}
		loans = append(loans, loan)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}

	for _, loan := range loans {
		if loan.status == "cancelled" {
			if _, err := tx.Exec(`UPDATE loans SET start_date = '', interest_rate_bps = 0, total_interest = 0, total_obligation = 0, remaining_balance = 0, status = 'cancelled', next_due_date = '', final_due_date = '', updated_at = CURRENT_TIMESTAMP WHERE id = $1`, loan.id); err != nil {
				return err
			}
			continue
		}
		startDate := loan.approvedAt.In(jakartaLocation).Format("2006-01-02")
		schedule, err := calculateLegacyLoanSchedule(loan.amount, loan.duration, defaultLoanInterestRateBPS, startDate)
		if err != nil {
			return fmt.Errorf("calculate schedule for loan %s: %w", loan.id, err)
		}
		repaymentRows, err := tx.Query(`SELECT amount FROM loan_repayments WHERE loan_id = $1 ORDER BY record_date, created_at, id`, loan.id)
		if err != nil {
			return err
		}
		var repayments []int64
		for repaymentRows.Next() {
			var amount int64
			if err := repaymentRows.Scan(&amount); err != nil {
				_ = repaymentRows.Close()
				return err
			}
			repayments = append(repayments, amount)
		}
		if err := repaymentRows.Err(); err != nil {
			_ = repaymentRows.Close()
			return err
		}
		if err := repaymentRows.Close(); err != nil {
			return err
		}
		paid, err := allocateRepaymentsOldestFirst(schedule.Installments, repayments)
		if err != nil {
			return fmt.Errorf("allocate repayments for loan %s: %w", loan.id, err)
		}
		remaining := schedule.TotalObligation - paid
		status := loan.status
		if remaining == 0 {
			status = "paid"
		} else if status == "paid" {
			status = "adjustment_due"
		}
		nextDueDate := ""
		for _, installment := range schedule.Installments {
			if installment.PaidAmount < installment.ScheduledAmount {
				nextDueDate = installment.DueDate
				break
			}
		}
		finalDueDate := schedule.Installments[len(schedule.Installments)-1].DueDate
		monthlyInstallment := schedule.Installments[0].ScheduledAmount
		if _, err := tx.Exec(`UPDATE loans SET start_date = $1, interest_rate_bps = $2, total_interest = $3, total_obligation = $4, monthly_installment = $5, remaining_balance = $6, status = $7, next_due_date = $8, final_due_date = $9, updated_at = CURRENT_TIMESTAMP WHERE id = $10`,
			startDate, defaultLoanInterestRateBPS, schedule.TotalInterest, schedule.TotalObligation, monthlyInstallment, remaining, status, nextDueDate, finalDueDate, loan.id); err != nil {
			return err
		}
		for _, installment := range schedule.Installments {
			installmentID := fmt.Sprintf("%s-%03d", loan.id, installment.Number)
			if _, err := tx.Exec(`INSERT INTO loan_installments (id, loan_id, installment_no, due_date, scheduled_amount, paid_amount) VALUES ($1, $2, $3, $4, $5, $6)`,
				installmentID, loan.id, installment.Number, installment.DueDate, installment.ScheduledAmount, installment.PaidAmount); err != nil {
				return err
			}
		}
	}
	return nil
}
