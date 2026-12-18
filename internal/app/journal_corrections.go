package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

// Cash vouchers also use transaction_type=manual. Older non-cash journals
// have no draft transaction link because they never produced a cash row.
const generalJournalOrigin = `e.transaction_type='manual' AND e.reversal_of IS NULL AND (
 EXISTS (SELECT 1 FROM manual_cash_transaction_drafts d WHERE d.entry_type='journal' AND d.status='approved'
 AND (d.posted_journal_id=e.id OR d.transaction_id=e.transaction_id))
 OR EXISTS (SELECT 1 FROM journal_corrections j WHERE j.replacement_id=e.id)
 OR (NOT EXISTS (SELECT 1 FROM manual_cash_transactions m WHERE m.id=e.transaction_id)
 AND EXISTS (SELECT 1 FROM financial_journal_lines l WHERE l.journal_id=e.id AND l.component='manual')
 AND NOT EXISTS (SELECT 1 FROM financial_journal_lines l WHERE l.journal_id=e.id AND l.component<>'manual')))`

const correctableJournal = generalJournalOrigin + ` AND e.status='posted' AND NOT EXISTS
 (SELECT 1 FROM financial_journal_entries r WHERE r.reversal_of=e.id)`

type journalChange struct {
	ID, Original, Reference, Action, Reason, Reversal, Replacement, Status, Requester string
	Proposed                                                                          manualCashTransactionRequest
}

func (s *Server) loadJournalCorrections(c *gin.Context, data gin.H, role string) bool {
	if err := s.journalCorrectionData(c, data, role); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			respondError(c, 404, "NOT_FOUND", translate(languageFromRequest(c), "journal_unavailable"))
		} else {
			respondError(c, 500, "INTERNAL_SERVER_ERROR", translate(languageFromRequest(c), "error.Internal server error"))
		}
		return false
	}
	return true
}

func (s *Server) journalCorrectionData(c *gin.Context, data gin.H, role string) error {
	rows, err := s.db.Query(`SELECT j.id,j.journal_id,e.reference_no,j.action,j.reason,j.payload,j.status,COALESCE(j.reversal_id,''),COALESCE(j.replacement_id,''),COALESCE(NULLIF(u.full_name,''),u.email)
 FROM journal_corrections j JOIN financial_journal_entries e ON e.id=j.journal_id JOIN users u ON u.id=j.requested_by
 WHERE j.status<>'cancelled' ORDER BY j.requested_at`)
	if err != nil {
		return err
	}
	defer rows.Close()
	history := map[string][]journalChange{}
	pending := map[string]bool{}
	var requests []journalChange
	for rows.Next() {
		var j journalChange
		var payload string
		if err := rows.Scan(&j.ID, &j.Original, &j.Reference, &j.Action, &j.Reason, &payload, &j.Status, &j.Reversal, &j.Replacement, &j.Requester); err != nil {
			return err
		}
		if j.Status == "pending" {
			if err := json.Unmarshal([]byte(payload), &j.Proposed); err != nil {
				return err
			}
			pending[j.Original] = true
			requests = append(requests, j)
		} else {
			for _, id := range []string{j.Original, j.Reversal, j.Replacement} {
				if id != "" {
					history[id] = append(history[id], j)
				}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	data["CorrectionHistory"], data["PendingCorrections"], data["CorrectionRequests"] = history, pending, requests
	data["CanDeleteGenerated"] = role == "super_admin"
	if target := c.Query("edit_generated"); target != "" {
		if role != "super_admin" || pending[target] || c.Query("delete_generated") != "" {
			return sql.ErrNoRows
		}
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		edit, err := s.generatedEditTx(tx, target)
		_ = tx.Rollback()
		if err != nil {
			return err
		}
		data["GeneratedEdit"] = edit
	}
	if target := c.Query("delete_generated"); target != "" {
		if role != "super_admin" || pending[target] {
			return sql.ErrNoRows
		}
		plan, err := s.previewGeneratedDeletion(target)
		if err != nil {
			return err
		}
		data["DeletionPreview"] = plan
	}
	id := c.Query("edit")
	if id == "" {
		return nil
	}
	if !hasPermission(role, PermissionJournalsCorrect) || pending[id] || c.Query("draft") != "" {
		return sql.ErrNoRows
	}
	var d ManualCashTransactionDraftView
	var originalPayload string
	err = s.db.QueryRow(`SELECT e.reference_no,e.description,e.transaction_date,COALESCE(m.note,''),COALESCE(m.category_id,''),COALESCE(j.payload,d.payload,'')
 FROM financial_journal_entries e LEFT JOIN manual_cash_transactions m ON m.id=e.transaction_id
 LEFT JOIN manual_cash_transaction_drafts d ON d.posted_journal_id=e.id
 LEFT JOIN journal_corrections j ON j.replacement_id=e.id WHERE e.id=$1 AND `+correctableJournal, id).Scan(&d.ReferenceNo, &d.Description, &d.TransactionDate, &d.Note, &d.CategoryID, &originalPayload)
	if err != nil {
		return err
	}
	if originalPayload != "" {
		var original manualCashTransactionRequest
		if err := json.Unmarshal([]byte(originalPayload), &original); err != nil {
			return err
		}
		d.Note = original.Note
		d.CategoryID = original.CategoryID
	}
	lines, err := s.db.Query(`SELECT coa_code,CASE WHEN side='debit' THEN amount ELSE 0 END,CASE WHEN side='credit' THEN amount ELSE 0 END FROM financial_journal_lines WHERE journal_id=$1 ORDER BY created_at,id`, id)
	if err != nil {
		return err
	}
	defer lines.Close()
	for lines.Next() {
		var l manualCashJournalLineRequest
		if err := lines.Scan(&l.COACode, &l.Debit, &l.Credit); err != nil {
			return err
		}
		d.Lines = append(d.Lines, l)
	}
	data["CorrectionID"], data["JournalEditDraft"], data["JournalFormLines"] = id, d, d.Lines
	return lines.Err()
}

func (s *Server) journalMutation(c *gin.Context, run func(*sql.Tx, string) error) {
	user, _ := currentUser(c)
	s.financialMu.Lock()
	defer s.financialMu.Unlock()
	tx, err := s.db.Begin()
	if err == nil {
		defer tx.Rollback()
		err = run(tx, user.ID)
		if err == nil {
			err = tx.Commit()
		}
	}
	var blocked deletionBlock
	if errors.As(err, &blocked) {
		respondError(c, 409, "BUSINESS_RULE_VIOLATION", translate(languageFromRequest(c), string(blocked)))
		return
	}
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, errJournalAlreadyReversed) || isJournalConflict(err) {
		respondError(c, 409, "BUSINESS_RULE_VIOLATION", translate(languageFromRequest(c), "journal_unavailable"))
		return
	}
	respondManualCashTransactionResult(c, "journal", gin.H{"id": c.Param("id")}, err)
}

func isJournalConflict(err error) bool {
	return err != nil && isUniqueViolation(err) && (strings.Contains(err.Error(), "journal_corrections") || strings.Contains(err.Error(), "journal_one_active_correction"))
}

func journalPayload(c *gin.Context) (manualCashTransactionRequest, error) {
	req, err := manualCashTransactionRequestFromContext(c)
	if err != nil {
		return req, errInvalidManualCashTransaction
	}
	if err = validateManualCashTransactionRequest(req, "journal"); err != nil {
		return req, err
	}
	var debit, credit int64
	for _, l := range req.Lines {
		if strings.TrimSpace(l.COACode) == "" || l.Debit < 0 || l.Credit < 0 || (l.Debit == 0) == (l.Credit == 0) || l.Debit > math.MaxInt64-debit || l.Credit > math.MaxInt64-credit {
			return req, errInvalidManualCashTransaction
		}
		debit += l.Debit
		credit += l.Credit
	}
	if debit != credit {
		return req, errUnbalancedFinancialJournal
	}
	return req, nil
}

func (s *Server) changeJournalDraft(c *gin.Context) {
	s.journalMutation(c, func(tx *sql.Tx, actor string) error {
		id := c.Param("id")
		var previous, author string
		if err := tx.QueryRow(`SELECT payload,recorded_by FROM manual_cash_transaction_drafts WHERE id=$1 AND entry_type='journal' AND status='pending'`+rowLockClause(s.db), id).Scan(&previous, &author); err != nil {
			return err
		}
		var next any
		if !strings.HasSuffix(c.FullPath(), "/cancel") {
			req, err := journalPayload(c)
			if err != nil {
				return err
			}
			raw, err := json.Marshal(req)
			if err != nil {
				return err
			}
			next = string(raw)
		}
		if _, err := tx.Exec(`INSERT INTO journal_draft_history(id,draft_id,original_author,previous_payload,new_payload,actor_id) VALUES($1,$2,$3,$4,$5,$6)`, newID(), id, author, previous, next, actor); err != nil {
			return err
		}
		if next == nil {
			_, err := tx.Exec(`DELETE FROM manual_cash_transaction_drafts WHERE id=$1 AND status='pending'`, id)
			return err
		}
		_, err := tx.Exec(`UPDATE manual_cash_transaction_drafts SET payload=$1,updated_at=CURRENT_TIMESTAMP WHERE id=$2 AND status='pending'`, next, id)
		return err
	})
}

func (s *Server) requestJournalCorrection(c *gin.Context) {
	s.journalMutation(c, func(tx *sql.Tx, actor string) error {
		id := c.Param("id")
		var ref string
		if err := tx.QueryRow(`SELECT e.reference_no FROM financial_journal_entries e WHERE e.id=$1 AND `+correctableJournal+rowLockClause(s.db), id).Scan(&ref); err != nil {
			return err
		}
		// Recheck after acquiring the entry lock in case a concurrent reversal just committed.
		var reversed bool
		if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM financial_journal_entries WHERE reversal_of=$1)`, id).Scan(&reversed); err != nil {
			return err
		}
		if reversed {
			return errJournalAlreadyReversed
		}
		action := "edit"
		var req manualCashTransactionRequest
		if strings.HasSuffix(c.FullPath(), "/delete") {
			action = "delete"
			var input struct {
				Reason string `form:"reason" json:"reason"`
			}
			if err := c.ShouldBind(&input); err != nil {
				return errInvalidManualCashTransaction
			}
			req.Reason = input.Reason
		} else {
			var err error
			req, err = journalPayload(c)
			if err != nil {
				return err
			}
			if strings.TrimSpace(req.ReferenceNo) == ref {
				req.ReferenceNo = ""
			}
		}
		reason := strings.TrimSpace(req.Reason)
		if reason == "" || utf8.RuneCountInString(reason) > 500 {
			return errInvalidManualCashTransaction
		}
		payload, err := json.Marshal(req)
		if err != nil {
			return err
		}
		_, err = tx.Exec(`INSERT INTO journal_corrections(id,journal_id,action,reason,payload,requested_by) VALUES($1,$2,$3,$4,$5,$6)`, newID(), id, action, reason, string(payload), actor)
		return err
	})
}

func (s *Server) decideJournalCorrection(c *gin.Context) {
	s.journalMutation(c, func(tx *sql.Tx, actor string) error {
		id := c.Param("id")
		var original, action, reason, payload, requester string
		if err := tx.QueryRow(`SELECT journal_id,action,reason,payload,requested_by FROM journal_corrections WHERE id=$1 AND status='pending'`+rowLockClause(s.db), id).Scan(&original, &action, &reason, &payload, &requester); err != nil {
			return err
		}
		if strings.HasSuffix(c.FullPath(), "/cancel") {
			_, err := tx.Exec(`UPDATE journal_corrections SET status='cancelled',decided_by=$1,decided_at=CURRENT_TIMESTAMP WHERE id=$2`, actor, id)
			return err
		}
		var date string
		if err := tx.QueryRow(`SELECT e.transaction_date FROM financial_journal_entries e WHERE e.id=$1 AND `+correctableJournal+rowLockClause(s.db), original).Scan(&date); err != nil {
			return err
		}
		if action == "delete" {
			return deleteGeneralJournalTx(tx, original, id, actor)
		}
		if err := s.reverseFinancialJournalWithinTx(tx, original, actor, date, reason); err != nil {
			return err
		}
		var replacement any
		if action == "edit" {
			var req manualCashTransactionRequest
			if err := json.Unmarshal([]byte(payload), &req); err != nil {
				return err
			}
			posted, err := s.insertManualCashTransactionTx(tx, req, requester, "journal")
			if err != nil {
				return err
			}
			var journalID string
			if err := tx.QueryRow(`SELECT id FROM financial_journal_entries WHERE transaction_type='manual' AND transaction_id=$1 AND status='posted'`, posted["id"]).Scan(&journalID); err != nil {
				return err
			}
			replacement = journalID
		}
		_, err := tx.Exec(`UPDATE journal_corrections SET status='approved',decided_by=$1,decided_at=CURRENT_TIMESTAMP,reversal_id=(SELECT id FROM financial_journal_entries WHERE reversal_of=$2),replacement_id=$3 WHERE id=$4`, actor, original, replacement, id)
		return err
	})
}
