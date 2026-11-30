package main

import (
	"database/sql"
	"encoding/hex"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/dawoodalbarakani/momken-terminal/services/api/internal/httpapi"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal("DATABASE_URL is required")
	}
	key, err := hex.DecodeString(os.Getenv("CREDENTIAL_ENCRYPTION_KEY"))
	if err != nil || len(key) != 32 {
		log.Fatal("CREDENTIAL_ENCRYPTION_KEY must be 32 bytes encoded as hex")
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)
	if err := db.Ping(); err != nil {
		log.Fatalf("database connection failed: %v", err)
	}
	if _, err := db.Exec(`UPDATE terminal_sessions SET state = 'closed', ended_at = COALESCE(ended_at, now()) WHERE state IN ('connecting', 'active')`); err != nil {
		log.Fatalf("could not recover stale terminal sessions: %v", err)
	}
	if _, err := db.Exec(`UPDATE remote_jobs SET status = 'interrupted', error = 'API restarted while the job was running', finished_at = COALESCE(finished_at, now()), updated_at = now() WHERE status IN ('running', 'stopping')`); err != nil {
		log.Fatalf("could not recover interrupted background jobs: %v", err)
	}

	addr := os.Getenv("API_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8081"
	}
	userEmail := os.Getenv("LOCAL_USER_EMAIL")
	if userEmail == "" {
		userEmail = "admin@momken.com"
	}
	server := &http.Server{
		Addr: addr, Handler: httpapi.NewWithDB(db, key, userEmail),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("Momken Terminal API listening on %s", addr)
	log.Fatal(server.ListenAndServe())
}
