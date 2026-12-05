// Command lanthra is the local Lanthra server. The parts are assembled in package lanthra; this
// command adds the maintenance subcommands (version, health, backup, restore).
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/yusufhazerhan/lanthra/server/internal/config"
	"github.com/yusufhazerhan/lanthra/server/lanthra"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "version", "--version":
			fmt.Println("lanthra", lanthra.Version())
			return
		case "health":
			os.Exit(health())
		case "backup":
			os.Exit(backupCmd(os.Args[2:]))
		case "restore":
			os.Exit(restoreCmd(os.Args[2:]))
		}
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if err := run(log); err != nil {
		log.Error("lanthra durdu", "hata", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := lanthra.LoadConfig()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv, err := lanthra.New(ctx, lanthra.Options{Config: cfg, Log: log})
	if err != nil {
		return err
	}
	return srv.Run(ctx)
}

// health checks the running server's /healthz; used by the container HEALTHCHECK, where no
// curl exists. It always asks the loopback address on the configured port.
func health() int {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	c := &http.Client{Timeout: 2 * time.Second}
	resp, err := c.Get("http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(cfg.Port)) + "/healthz")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
