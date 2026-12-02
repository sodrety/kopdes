package app_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sodrety/kopdes/internal/app"
)

func TestMemberDeactivationApprovalOrderUpdatesOngoingRequests(t *testing.T) {
	fixture := newTestFixture(t)
	managerToken := fixture.login(t, "admin@coop.test", "password")
	ketuaIIToken := fixture.login(t, "ketua-ii@coop.test", "password")

	newMember := fixture.createMember(t, managerToken, `{"member_no":"DEACT-ORDER-NEW","full_name":"New Order Member","join_date":"2026-07-01","status":"active"}`)
	createRequest := httptest.NewRequest(http.MethodPost, "/api/admin/members/"+newMember.ID+"/deactivation-requests", bytes.NewBufferString(`{"reason":"Member moved"}`))
	createRequest.Header.Set("Authorization", "Bearer "+managerToken)
	createRequest.Header.Set("Content-Type", "application/json")
	createResponse := httptest.NewRecorder()
	fixture.server.ServeHTTP(createResponse, createRequest)
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create deactivation request: got %d: %s", createResponse.Code, createResponse.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(createResponse.Body.Bytes(), &created); err != nil || created.ID == "" {
		t.Fatalf("decode created request: id=%q err=%v body=%s", created.ID, err, createResponse.Body.String())
	}

	postApproval := func(token, requestID, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/admin/member-deactivation-requests/"+requestID+"/approve", bytes.NewBufferString(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		fixture.server.ServeHTTP(rec, req)
		return rec
	}
	managerApproval := postApproval(managerToken, created.ID, `{"payout_source":"cash"}`)
	if managerApproval.Code != http.StatusOK {
		t.Fatalf("Manager approval: got %d: %s", managerApproval.Code, managerApproval.Body.String())
	}
	assertDeactivationStage(t, fixture, created.ID, "ketua_ii")
	ketuaIIApproval := postApproval(ketuaIIToken, created.ID, `{"note":"Second stage"}`)
	if ketuaIIApproval.Code != http.StatusOK {
		t.Fatalf("Ketua II approval: got %d: %s", ketuaIIApproval.Code, ketuaIIApproval.Body.String())
	}
	assertDeactivationStage(t, fixture, created.ID, "ketua_i")

	managerID := ""
	if err := fixture.db.QueryRow(`SELECT id FROM users WHERE email='admin@coop.test'`).Scan(&managerID); err != nil {
		t.Fatalf("find Manager user: %v", err)
	}

	legacyMember := fixture.createMember(t, managerToken, `{"member_no":"DEACT-ORDER-LEGACY-1","full_name":"Legacy Member One","join_date":"2026-07-01","status":"active"}`)
	if _, err := fixture.db.Exec(`INSERT INTO member_deactivation_requests (id,member_id,reason,status,current_approval_stage,requested_by) VALUES ('deactivation-legacy-ketua-i',$1,'Member moved','pending','ketua_i',$2)`, legacyMember.ID, managerID); err != nil {
		t.Fatalf("seed legacy request awaiting Ketua I: %v", err)
	}
	if _, err := fixture.db.Exec(`INSERT INTO member_deactivation_approvals (id,request_id,stage,decision,officer_id,officer_name,officer_role) VALUES ('deactivation-legacy-manager-decision','deactivation-legacy-ketua-i','manager','approved',$1,'Manager','manager')`, managerID); err != nil {
		t.Fatalf("seed legacy Manager decision: %v", err)
	}

	completedKetuaIMember := fixture.createMember(t, managerToken, `{"member_no":"DEACT-ORDER-LEGACY-2","full_name":"Legacy Member Two","join_date":"2026-07-01","status":"active"}`)
	if _, err := fixture.db.Exec(`INSERT INTO member_deactivation_requests (id,member_id,reason,status,current_approval_stage,payout_source,requested_by) VALUES ('deactivation-legacy-ketua-ii',$1,'Member moved','pending','ketua_ii','cash',$2)`, completedKetuaIMember.ID, managerID); err != nil {
		t.Fatalf("seed legacy request awaiting Ketua II: %v", err)
	}
	for _, decision := range []struct {
		id, stage, officerID, officerName, officerRole string
	}{
		{"deactivation-legacy-manager-decision-2", "manager", managerID, "Manager", "manager"},
		{"deactivation-legacy-ketua-i-decision", "ketua_i", "ketua-i-user-id", "Ketua I", "ketua_i"},
	} {
		if _, err := fixture.db.Exec(`INSERT INTO member_deactivation_approvals (id,request_id,stage,decision,officer_id,officer_name,officer_role) VALUES ($1,'deactivation-legacy-ketua-ii',$2,'approved',$3,$4,$5)`, decision.id, decision.stage, decision.officerID, decision.officerName, decision.officerRole); err != nil {
			t.Fatalf("seed legacy %s decision: %v", decision.stage, err)
		}
	}

	if _, err := fixture.db.Exec(`DELETE FROM schema_migrations WHERE version=58`); err != nil {
		t.Fatalf("reset approval-order migration marker: %v", err)
	}
	if err := app.MigrateTo(fixture.db, 58); err != nil {
		t.Fatalf("reapply approval-order migration: %v", err)
	}
	assertDeactivationStage(t, fixture, "deactivation-legacy-ketua-i", "ketua_ii")
	assertDeactivationStage(t, fixture, "deactivation-legacy-ketua-ii", "ketua_ii")

	legacyKetuaIIApproval := postApproval(ketuaIIToken, "deactivation-legacy-ketua-ii", `{"note":"Already approved by Ketua I"}`)
	if legacyKetuaIIApproval.Code != http.StatusOK {
		t.Fatalf("legacy Ketua II approval: got %d: %s", legacyKetuaIIApproval.Code, legacyKetuaIIApproval.Body.String())
	}
	assertDeactivationStage(t, fixture, "deactivation-legacy-ketua-ii", "ketua_utama")
}

func assertDeactivationStage(t *testing.T, fixture testFixture, requestID, want string) {
	t.Helper()
	var got string
	if err := fixture.db.QueryRow(`SELECT current_approval_stage FROM member_deactivation_requests WHERE id=$1`, requestID).Scan(&got); err != nil {
		t.Fatalf("read current stage for %s: %v", requestID, err)
	}
	if got != want {
		t.Fatalf("request %s current stage = %q, want %q", requestID, got, want)
	}
}
