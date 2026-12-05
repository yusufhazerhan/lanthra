package store

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBackupIsCompleteAndUpgradeKeepsACopy(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s, err := OpenSQLite(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveOccurrence(ctx, "p", "yerel", "aa000000000000000000000000000000", occ("11111111111111111111111111111111", time.Now())); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "yedek", "lanthra.db")
	if err := s.BackupTo(ctx, out); err != nil {
		t.Fatal(err)
	}
	if err := s.BackupTo(ctx, out); err == nil {
		t.Error("backup overwrote an existing file")
	}
	s.Close()

	b, err := OpenSQLite(ctx, filepath.Dir(out))
	if err != nil {
		t.Fatal(err)
	}
	list, _ := b.Issues(ctx, "p", "yerel", time.Now())
	b.Close()
	if len(list) != 1 {
		t.Fatalf("backup has %d issues, want 1", len(list))
	}

	// A newer version with one more migration: the old data is copied aside first.
	saved := migrations
	migrations = append(migrations[:len(migrations):len(migrations)], `CREATE TABLE gelecek_tablo (a INTEGER)`)
	defer func() { migrations = saved }()
	s2, err := OpenSQLite(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	v, _ := s2.SchemaVersion(ctx)
	s2.Close()
	if v != len(migrations) {
		t.Errorf("schema = %d, want %d", v, len(migrations))
	}
	pre := filepath.Join(dir, "lanthra-yukseltme-oncesi-v"+itoa(len(saved))+".db")
	if _, err := os.Stat(pre); err != nil {
		t.Errorf("no pre-upgrade copy: %v", err)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}
