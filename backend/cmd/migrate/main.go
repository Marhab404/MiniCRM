package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
	"github.com/Marhab404/MiniCRM/backend/migrations"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: migrate <up|down|status>")
		os.Exit(2)
	}

	cfg, err := core.LoadConfig()
	if err != nil {
		fmt.Fprintf(os.Stderr, "config error: %v\n", err)
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := core.NewPool(ctx, cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "database error: %v\n", err)
		os.Exit(1)
	}
	defer pool.Close()

	switch os.Args[1] {
	case "up":
		applied, err := core.MigrateUp(ctx, pool, migrations.FS)
		if err != nil {
			fmt.Fprintf(os.Stderr, "migrate up failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("applied %d migration(s): %v\n", len(applied), applied)
	case "down":
		reverted, err := core.MigrateDown(ctx, pool, migrations.FS)
		if err != nil {
			fmt.Fprintf(os.Stderr, "migrate down failed: %v\n", err)
			os.Exit(1)
		}
		if reverted == "" {
			fmt.Println("no migrations to revert")
		} else {
			fmt.Printf("reverted migration: %s\n", reverted)
		}
	case "status":
		versions, err := core.MigrationStatus(ctx, pool)
		if err != nil {
			fmt.Fprintf(os.Stderr, "migrate status failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("applied migrations: %v\n", versions)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q: expected up, down, or status\n", os.Args[1])
		os.Exit(2)
	}
}
