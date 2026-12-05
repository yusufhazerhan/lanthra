// Backup and restore of a data folder (F12.20, docs/12 §14.1). A backup is a folder: lanthra.db
// (a consistent copy, taken while the server runs), the user-id salt (without it, deletion by user
// cannot find old data) and the uploaded source maps. Code that keeps files of its own in the
// data folder (for example its own database) adds them: it writes its own copy into the backup and
// names it to Restore.
package lanthra

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/yusufhazerhan/lanthra/server/internal/store"
)

// Backup writes a backup of cfg's data folder into dst, a new or empty folder.
func Backup(ctx context.Context, cfg Config, dst string) error {
	if entries, err := os.ReadDir(dst); err == nil && len(entries) > 0 {
		return fmt.Errorf("%s boş değil; yedek için yeni bir klasör ver", dst)
	}
	st, err := store.OpenSQLite(ctx, cfg.DataDir)
	if err != nil {
		return fmt.Errorf("depolama açılamadı: %w", err)
	}
	defer st.Close()
	if err := st.BackupTo(ctx, filepath.Join(dst, "lanthra.db")); err != nil {
		return fmt.Errorf("yedek alınamadı: %w", err)
	}
	if err := copyFile(filepath.Join(cfg.DataDir, "kullanici-tuzu"), filepath.Join(dst, "kullanici-tuzu")); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("tuz kopyalanamadı: %w", err)
	}
	if err := copyTree(filepath.Join(cfg.DataDir, "sourcemaps"), filepath.Join(dst, "sourcemaps")); err != nil {
		return fmt.Errorf("kaynak haritaları kopyalanamadı: %w", err)
	}
	return nil
}

// Restored says what Restore did.
type Restored struct {
	Schema int    // the database's schema version after any migrations
	Aside  string // where the data that was there went ("" when the folder was empty)
}

// Restore loads the backup in src into cfg's data folder. The server must not be running. When
// the folder holds data, force moves it aside first. extra names more files of the backup to
// restore (and to move aside), such as "extra.db"; a missing one is skipped.
func Restore(ctx context.Context, cfg Config, src string, force bool, extra ...string) (Restored, error) {
	var out Restored
	if Running(cfg) {
		return out, errors.New("Lanthra çalışıyor; geri yüklemeden önce durdur")
	}
	if _, err := os.Stat(filepath.Join(src, "lanthra.db")); err != nil {
		return out, fmt.Errorf("%s içinde lanthra.db yok; bu bir Lanthra yedeği değil", src)
	}
	db := filepath.Join(cfg.DataDir, "lanthra.db")
	names := []string{"lanthra.db", "lanthra.db-wal", "lanthra.db-shm", "kullanici-tuzu", "sourcemaps"}
	for _, e := range extra {
		names = append(names, e, e+"-wal", e+"-shm")
	}
	if _, err := os.Stat(db); err == nil {
		if !force {
			return out, fmt.Errorf("%s dolu; mevcut veriyi kenara alıp yüklemek için --force ver", cfg.DataDir)
		}
		out.Aside = filepath.Join(cfg.DataDir, "geri-yukleme-oncesi-"+time.Now().Format("20060102-150405"))
		if err := os.MkdirAll(out.Aside, 0o755); err != nil {
			return out, err
		}
		for _, name := range names {
			if err := os.Rename(filepath.Join(cfg.DataDir, name), filepath.Join(out.Aside, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return out, err
			}
		}
	}
	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		return out, err
	}
	steps := []error{
		copyFile(filepath.Join(src, "lanthra.db"), db),
		ignoreMissing(copyFile(filepath.Join(src, "kullanici-tuzu"), filepath.Join(cfg.DataDir, "kullanici-tuzu"))),
		copyTree(filepath.Join(src, "sourcemaps"), filepath.Join(cfg.DataDir, "sourcemaps")),
	}
	for _, e := range extra {
		steps = append(steps, ignoreMissing(copyFile(filepath.Join(src, e), filepath.Join(cfg.DataDir, e))))
	}
	if err := errors.Join(steps...); err != nil {
		return out, fmt.Errorf("geri yükleme yarım kaldı: %w", err)
	}
	// Opening runs any migrations a newer version needs (with its own pre-upgrade copy).
	st, err := store.OpenSQLite(ctx, cfg.DataDir)
	if err != nil {
		return out, fmt.Errorf("geri yüklenen veri açılamadı: %w", err)
	}
	out.Schema, _ = st.SchemaVersion(ctx)
	return out, st.Close()
}

// Running reports whether a server answers on cfg's port on this machine.
func Running(cfg Config) bool {
	c := &http.Client{Timeout: time.Second}
	r, err := c.Get("http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(cfg.Port)) + "/healthz")
	if err != nil {
		return false
	}
	r.Body.Close()
	return r.StatusCode == http.StatusOK
}

func ignoreMissing(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// copyTree copies a folder; a missing source is fine (nothing uploaded yet).
func copyTree(src, dst string) error {
	if _, err := os.Stat(src); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		return copyFile(p, filepath.Join(dst, rel))
	})
}
