//go:build postgres_integration

package app_test

import (
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/sodrety/kopdes/internal/app"
	"os"
	"testing"
	"time"
)

func TestJournalCorrectionsPostgres(t *testing.T) {
	withJournalPostgres(t, exerciseJournalCorrections)
}

func TestGeneratedJournalDeletionPostgres(t *testing.T) {
	withJournalPostgres(t, func(t *testing.T, f testFixture) {
		if err := app.EnsureAdminUser(f.db, "admin@coop.test", "password"); err != nil {
			t.Fatal(err)
		}
		seedUser(t, f.db, "ketua-ii-user-id", "ketua-ii@coop.test", "password", "ketua_ii")
		exerciseGeneratedDeletion(t, f)
	})
}

func withJournalPostgres(t *testing.T, run func(*testing.T, testFixture)) {
	url := os.Getenv("KOPDES_POSTGRES_TEST_URL")
	if url == "" {
		t.Skip("set KOPDES_POSTGRES_TEST_URL")
	}
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	schema := fmt.Sprintf("journal_test_%d", time.Now().UnixNano())
	admin := stdlib.OpenDB(*cfg)
	defer admin.Close()
	if _, err := admin.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec("DROP SCHEMA " + schema + " CASCADE")
	cfg.RuntimeParams["search_path"] = schema
	db := stdlib.OpenDB(*cfg)
	defer db.Close()
	if err := app.Migrate(db); err != nil {
		t.Fatal(err)
	}
	// The loan disbursement fixture temporarily changes an appointment.
	// Production pins this trigger to public. Keep its reads in our test schema.
	if _, err := db.Exec("ALTER FUNCTION protect_last_ketua_utama_appointment() SET search_path = " + schema + ", pg_temp"); err != nil {
		t.Fatal(err)
	}
	seedUser(t, db, "ketua-i-user-id", "ketua-i@coop.test", "password", "ketua_i")
	run(t, testFixture{db: db, server: app.NewServer(app.Config{JWTSecret: "0123456789abcdef0123456789abcdef"}, db)})
}
