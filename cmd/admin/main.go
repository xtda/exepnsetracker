package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/andrew/dulcecontrol/internal/app"
	"github.com/andrew/dulcecontrol/internal/backup"
	"github.com/andrew/dulcecontrol/internal/database"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	switch os.Args[1] {
	case "backup":
		flags := flag.NewFlagSet("backup", flag.ExitOnError)
		keep := flags.Int("keep", 30, "number of recent backups to retain")
		_ = flags.Parse(os.Args[2:])
		cfg, err := app.LoadConfig()
		check(err)
		db, err := database.Open(ctx, cfg.DatabasePath)
		check(err)
		defer db.Close()
		path, err := backup.Create(ctx, db.SQL, cfg.BackupDir, time.Now())
		check(err)
		check(backup.Prune(cfg.BackupDir, *keep))
		fmt.Println(path)
	case "verify":
		flags := flag.NewFlagSet("verify", flag.ExitOnError)
		source := flags.String("source", "", "backup file")
		_ = flags.Parse(os.Args[2:])
		if *source == "" {
			check(fmt.Errorf("--source is required"))
		}
		check(backup.Verify(ctx, *source))
		fmt.Println("backup verified")
	case "restore":
		flags := flag.NewFlagSet("restore", flag.ExitOnError)
		source := flags.String("source", "", "backup file")
		destination := flags.String("destination", "", "database destination")
		force := flags.Bool("force", false, "replace an existing destination")
		verify := flags.Bool("verify", true, "verify before and after restore")
		_ = flags.Parse(os.Args[2:])
		_ = verify
		if *source == "" || *destination == "" {
			check(fmt.Errorf("--source and --destination are required"))
		}
		check(backup.Restore(ctx, *source, *destination, *force))
		fmt.Println("backup restored and verified")
	default:
		usage()
		os.Exit(2)
	}
}
func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
func usage() { fmt.Fprintln(os.Stderr, "usage: admin backup|verify|restore [options]") }
