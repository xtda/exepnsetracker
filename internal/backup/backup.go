package backup

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/uptrace/bun/driver/sqliteshim"
)

func Create(ctx context.Context, db *sql.DB, directory string, now time.Time) (string, error) {
	if err := os.MkdirAll(directory, 0o750); err != nil {
		return "", fmt.Errorf("create backup directory: %w", err)
	}
	path := filepath.Join(directory, "dulce-control-"+now.Format("20060102-150405")+".db")
	escaped := strings.ReplaceAll(path, "'", "''")
	if _, err := db.ExecContext(ctx, "VACUUM INTO '"+escaped+"'"); err != nil {
		return "", fmt.Errorf("create sqlite backup: %w", err)
	}
	if err := Verify(ctx, path); err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return path, nil
}

func Verify(ctx context.Context, path string) error {
	db, err := sql.Open(sqliteshim.ShimName, "file:"+path+"?mode=ro&_pragma=foreign_keys(1)")
	if err != nil {
		return fmt.Errorf("open backup: %w", err)
	}
	defer db.Close()
	var result string
	if err := db.QueryRowContext(ctx, "PRAGMA quick_check").Scan(&result); err != nil {
		return fmt.Errorf("verify backup: %w", err)
	}
	if result != "ok" {
		return fmt.Errorf("backup integrity check failed: %s", result)
	}
	var version int
	if err := db.QueryRowContext(ctx, "SELECT COALESCE(MAX(version_id),0) FROM goose_db_version WHERE is_applied=1").Scan(&version); err != nil {
		return fmt.Errorf("read backup schema: %w", err)
	}
	if version < 1 {
		return fmt.Errorf("backup has no application schema")
	}
	return nil
}

func Restore(ctx context.Context, source, destination string, force bool) error {
	if err := Verify(ctx, source); err != nil {
		return err
	}
	if !force {
		if _, err := os.Stat(destination); err == nil {
			return fmt.Errorf("destination already exists; use --force to replace it")
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0o750); err != nil {
		return err
	}
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	temp := destination + ".restore.tmp"
	output, err := os.OpenFile(temp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(output, input)
	syncErr := output.Sync()
	closeErr := output.Close()
	if copyErr != nil {
		_ = os.Remove(temp)
		return copyErr
	}
	if syncErr != nil {
		_ = os.Remove(temp)
		return syncErr
	}
	if closeErr != nil {
		_ = os.Remove(temp)
		return closeErr
	}
	if err := Verify(ctx, temp); err != nil {
		_ = os.Remove(temp)
		return err
	}
	previous := destination + ".restore.previous"
	hadPrevious := false
	if force {
		if _, statErr := os.Stat(destination); statErr == nil {
			_ = os.Remove(previous)
			if err := os.Rename(destination, previous); err != nil {
				_ = os.Remove(temp)
				return err
			}
			hadPrevious = true
		}
	}
	if err := os.Rename(temp, destination); err != nil {
		if hadPrevious {
			_ = os.Rename(previous, destination)
		}
		_ = os.Remove(temp)
		return err
	}
	if hadPrevious {
		_ = os.Remove(previous)
	}
	return nil
}

func Prune(directory string, keep int) error {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return err
	}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasPrefix(entry.Name(), "dulce-control-") && strings.HasSuffix(entry.Name(), ".db") {
			names = append(names, entry.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	for _, name := range names[minimum(keep, len(names)):] {
		if err := os.Remove(filepath.Join(directory, name)); err != nil {
			return err
		}
	}
	return nil
}
func minimum(a, b int) int {
	if a < b {
		return a
	}
	return b
}
