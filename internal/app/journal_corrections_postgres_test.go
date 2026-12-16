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
	seedUser(t, db, "ketua-i-user-id", "ketua-i@coop.test", "password", "ketua_i")
	exerciseJournalCorrections(t, testFixture{db: db, server: app.NewServer(app.Config{JWTSecret: "0123456789abcdef0123456789abcdef"}, db)})
}
