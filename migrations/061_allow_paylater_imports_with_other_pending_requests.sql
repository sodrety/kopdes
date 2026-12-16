DROP INDEX IF EXISTS idx_loan_requests_one_pending_per_member;
CREATE UNIQUE INDEX idx_loan_requests_one_pending_per_member ON loan_requests(member_id) WHERE (status='pending' OR (status='approved' AND disbursement_date='')) AND NOT (auto_approved_import=TRUE AND loan_type IN ('voucher','goods_purchase_paylater'));
