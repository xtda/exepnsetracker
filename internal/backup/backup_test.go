package backup_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/andrew/dulcecontrol/internal/backup"
	"github.com/andrew/dulcecontrol/internal/database"
)

func TestCreateVerifyAndRestore(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	source := filepath.Join(root, "source.db")
	db, err := database.Open(ctx, source)
	if err != nil {
		t.Fatal(err)
	}
	path, err := backup.Create(ctx, db.SQL, filepath.Join(root, "backups"), time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	if err := backup.Verify(ctx, path); err != nil {
		t.Fatal(err)
	}
	restored := filepath.Join(root, "restored.db")
	if err := backup.Restore(ctx, path, restored, false); err != nil {
		t.Fatal(err)
	}
	restoredDB, err := database.Open(ctx, restored)
	if err != nil {
		t.Fatal(err)
	}
	defer restoredDB.Close()
	var name string
	if err := restoredDB.SQL.QueryRowContext(ctx, "SELECT business_name FROM settings WHERE id=1").Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name != "Dulce Control" {
		t.Fatalf("business name = %q", name)
	}
}
