package main

// lanthra backup <folder> and lanthra restore <folder> (F12.20, docs/12 §14.1); the work is in
// package lanthra, so programs that embed the server share it.

import (
	"context"
	"fmt"
	"os"

	"github.com/yusufhazerhan/lanthra/server/lanthra"
)

func backupCmd(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "kullanım: lanthra backup <yeni-klasör>")
		return 2
	}
	cfg, err := lanthra.LoadConfig()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err := lanthra.Backup(context.Background(), cfg, args[0]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Printf("Yedek alındı: %s\n", args[0])
	return 0
}

func restoreCmd(args []string) int {
	force := len(args) == 2 && args[1] == "--force"
	if len(args) < 1 || (len(args) == 2 && !force) {
		fmt.Fprintln(os.Stderr, "kullanım: lanthra restore <yedek-klasörü> [--force]")
		return 2
	}
	cfg, err := lanthra.LoadConfig()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	r, err := lanthra.Restore(context.Background(), cfg, args[0], force)
	if r.Aside != "" {
		fmt.Printf("Mevcut veri kenara alındı: %s\n", r.Aside)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Printf("Geri yüklendi (şema %d): %s\n", r.Schema, cfg.DataDir)
	return 0
}
