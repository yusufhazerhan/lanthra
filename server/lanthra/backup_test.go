// Backup and restore through the package, with an embedder's own file (extra.db).
package lanthra

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestBackupRestoreWithExtraFile(t *testing.T) {
	data := t.TempDir()
	t.Setenv("LANTHRA_DATA_DIR", data)
	t.Setenv("LANTHRA_PORT", "4499") // nothing listens here
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	srv, err := New(ctx, Options{Config: cfg})
	if err != nil {
		t.Fatal(err)
	}
	srv.Close()
	if err := os.WriteFile(filepath.Join(data, "extra.db"), []byte("ek"), 0o600); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "yedek")
	if err := Backup(ctx, cfg, dst); err != nil {
		t.Fatal(err)
	}
	if err := Backup(ctx, cfg, dst); err == nil {
		t.Error("backup into a non-empty folder")
	}
	// The embedder adds its own file to the backup.
	if err := os.WriteFile(filepath.Join(dst, "extra.db"), []byte("yedekteki ek"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Restore(ctx, cfg, dst, false, "extra.db"); err == nil {
		t.Error("restore over data without force")
	}
	r, err := Restore(ctx, cfg, dst, true, "extra.db")
	if err != nil || r.Schema == 0 || r.Aside == "" {
		t.Fatalf("restore: %+v %v", r, err)
	}
	if b, _ := os.ReadFile(filepath.Join(data, "extra.db")); string(b) != "yedekteki ek" {
		t.Errorf("extra.db after restore: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(r.Aside, "extra.db")); string(b) != "ek" {
		t.Errorf("extra.db set aside: %q", b)
	}
}
