package store

// Backup and upgrade safety (F12.20, F12.21; docs/12 §14). SQLite's VACUUM INTO writes a
// consistent, compacted copy while the server keeps running, so backups need no downtime.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// keepPreUpgrade is how many pre-upgrade copies stay next to the database.
const keepPreUpgrade = 3

// BackupTo writes a consistent copy of the database to path (which must not exist).
func (s *SQLite) BackupTo(ctx context.Context, path string) error {
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%s zaten var; yedek üzerine yazılmaz", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	_, err := s.w.ExecContext(ctx, `VACUUM INTO ?`, path)
	return err
}

func (s *SQLite) preUpgradeCopy(ctx context.Context, from int) error {
	dir := filepath.Dir(s.path)
	name := filepath.Join(dir, fmt.Sprintf("lanthra-yukseltme-oncesi-v%d.db", from))
	_ = os.Remove(name) // an older attempt at the same upgrade
	if err := s.BackupTo(ctx, name); err != nil {
		return err
	}
	matches, _ := filepath.Glob(filepath.Join(dir, "lanthra-yukseltme-oncesi-v*.db"))
	sort.Slice(matches, func(i, j int) bool {
		a, _ := os.Stat(matches[i])
		b, _ := os.Stat(matches[j])
		return a != nil && b != nil && a.ModTime().After(b.ModTime())
	})
	for _, old := range matches[min(len(matches), keepPreUpgrade):] {
		if !strings.HasSuffix(old, filepath.Base(name)) {
			_ = os.Remove(old)
		}
	}
	return nil
}
