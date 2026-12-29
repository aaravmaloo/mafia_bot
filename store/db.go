package store

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	waStore "go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/store/sqlstore"
	waLog "go.mau.fi/whatsmeow/util/log"
	_ "modernc.org/sqlite"
)

func OpenDeviceStore(ctx context.Context, driver, dsn, logLevel string) (*sqlstore.Container, *waStore.Device, error) {
	dbLog := waLog.Stdout("Database", logLevel, true)
	trimmedDriver := strings.ToLower(strings.TrimSpace(driver))

	var (
		container *sqlstore.Container
		err       error
	)

	if trimmedDriver == "" || trimmedDriver == "sqlite3" || trimmedDriver == "sqlite" {
		resolvedDSN, err := resolvePureSQLiteDSN(dsn)
		if err != nil {
			return nil, nil, fmt.Errorf("resolve session database path: %w", err)
		}
		log.Printf("opening whatsmeow store driver=sqlite dsn=%q", resolvedDSN)

		db, err := sql.Open("sqlite", resolvedDSN)
		if err != nil {
			return nil, nil, fmt.Errorf("open sqlite database: %w", err)
		}
		db.SetMaxOpenConns(1)

		container = sqlstore.NewWithDB(db, "sqlite3", dbLog)
		if err := container.Upgrade(ctx); err != nil {
			_ = db.Close()
			return nil, nil, fmt.Errorf("upgrade whatsmeow schema: %w", err)
		}
	} else {
		log.Printf("opening whatsmeow store driver=%s dsn=%q", driver, dsn)
		container, err = sqlstore.New(ctx, driver, dsn, dbLog)
		if err != nil {
			return nil, nil, fmt.Errorf("open session database: %w", err)
		}
	}

	deviceStore, err := container.GetFirstDevice(ctx)
	if err != nil {
		_ = container.Close()
		return nil, nil, fmt.Errorf("load device store: %w", err)
	}

	return container, deviceStore, nil
}

func resolvePureSQLiteDSN(dsn string) (string, error) {
	trimmed := strings.TrimSpace(dsn)
	if trimmed == "" {
		trimmed = "mafia-bot.db"
	}
	if trimmed == ":memory:" || strings.Contains(trimmed, "mode=memory") {
		return "file::memory:?_pragma=foreign_keys(1)&_pragma=busy_timeout(10000)", nil
	}

	filename := trimmed
	if idx := strings.Index(trimmed, "?"); idx >= 0 {
		filename = trimmed[:idx]
	}
	filename = strings.TrimPrefix(filename, "file:")
	filename = strings.TrimSpace(filename)
	if filename == "" {
		filename = "mafia-bot.db"
	}

	absPath, err := filepath.Abs(filename)
	if err != nil {
		return "", err
	}
	if err = os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
		return "", err
	}

	return fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)", absPath), nil
}
