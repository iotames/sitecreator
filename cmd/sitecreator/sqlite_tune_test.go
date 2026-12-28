package main

import (
	"context"
	"database/sql"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/iotames/easyadmin/infra/db"
)

func TestTuneSQLiteEnablesWALAndSerializesConcurrentAccess(t *testing.T) {
	database, err := db.Open("sqlite", filepath.Join(t.TempDir(), "tune.db"), nil)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	if err := tuneSQLite(database); err != nil {
		t.Fatalf("tuneSQLite: %v", err)
	}
	sqlDB := database.EasyDB().GetSqlDB()
	var mode string
	if err := sqlDB.QueryRow(`PRAGMA journal_mode`).Scan(&mode); err != nil {
		t.Fatalf("读取 journal_mode: %v", err)
	}
	if mode != "wal" {
		t.Fatalf("journal_mode = %q, 期望 wal", mode)
	}
	var timeout int
	if err := sqlDB.QueryRow(`PRAGMA busy_timeout`).Scan(&timeout); err != nil {
		t.Fatalf("读取 busy_timeout: %v", err)
	}
	if timeout != 5000 {
		t.Fatalf("busy_timeout = %d, 期望 5000", timeout)
	}
	if _, err := sqlDB.Exec(`CREATE TABLE IF NOT EXISTS tune_probe (id INTEGER PRIMARY KEY AUTOINCREMENT, note TEXT NOT NULL)`); err != nil {
		t.Fatalf("建表: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	errs := make(chan error, 24)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			for round := 0; round < 15; round++ {
				err := database.WithTx(ctx, func(tx *sql.Tx) error {
					_, err := tx.ExecContext(ctx, `INSERT INTO tune_probe (note) VALUES (?)`, "probe")
					return err
				})
				if err != nil {
					errs <- err
					return
				}
			}
		}(i)
	}
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for round := 0; round < 15; round++ {
				var count int
				row, err := database.QueryRowContext(ctx, `SELECT COUNT(*) FROM tune_probe`)
				if err == nil {
					err = row.Scan(&count)
				}
				if err != nil {
					errs <- err
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("并发读写出现错误: %v", err)
	}
}

func TestTuneSQLiteLeavesNonSQLiteUntouched(t *testing.T) {
	if err := tuneSQLite(nil); err != nil {
		t.Fatalf("tuneSQLite(nil): %v", err)
	}
}
