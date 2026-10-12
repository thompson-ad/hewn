package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"text/tabwriter"
	"time"

	"github.com/thompson-ad/hewn/internal/sqlite"
	"github.com/thompson-ad/hewn/internal/training"
)

// snapshotDir is where pre-migration snapshots go: <dir of the db>/snapshots.
func snapshotDir(dbPath string) string {
	return filepath.Join(filepath.Dir(dbPath), "snapshots")
}

// runMigrate applies pending migrations. Unlike serve, it refuses a database
// that is ahead of the binary.
func runMigrate(ctx context.Context, cfg config, stdout io.Writer) error {
	db, err := sqlite.Open(ctx, cfg.DBPath)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	res, err := db.Migrate(ctx, snapshotDir(cfg.DBPath))
	if err != nil {
		return err
	}
	if res.From == res.To {
		_, err = fmt.Fprintf(stdout, "schema already at version %d\n", res.To)
		return err
	}
	_, err = fmt.Fprintf(stdout, "migrated schema from version %d to %d\n", res.From, res.To)
	if err == nil && res.Snapshot != "" {
		_, err = fmt.Fprintf(stdout, "snapshot: %s\n", res.Snapshot)
	}
	return err
}

// openMigrated opens the database for the user commands, which never migrate:
// the schema must already be at least this binary's version.
func openMigrated(ctx context.Context, cfg config) (*sqlite.DB, error) {
	db, err := sqlite.Open(ctx, cfg.DBPath)
	if err != nil {
		return nil, err
	}
	v, err := db.SchemaVersion(ctx)
	if err == nil && v < sqlite.Latest() {
		err = fmt.Errorf("database %s is at schema version %d, this binary needs %d: run hewn migrate (or start hewn serve) first",
			cfg.DBPath, v, sqlite.Latest())
	}
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func runUser(ctx context.Context, args []string, cfg config, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return errUsage
	}
	switch args[0] {
	case "add":
		fs := flag.NewFlagSet("user add", flag.ContinueOnError)
		fs.SetOutput(stderr)
		subject := fs.String("subject", "", "the AuthKit subject (the JWT sub), from the server log line \"unknown subject <sub>\"")
		name := fs.String("name", "", "the user's display name")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *subject == "" || *name == "" || fs.NArg() > 0 {
			return errors.New("usage: hewn user add --subject <sub> --name <name>")
		}
		db, err := openMigrated(ctx, cfg)
		if err != nil {
			return err
		}
		defer func() { _ = db.Close() }()
		var u sqlite.User
		err = db.Write(ctx, func(tx *sqlite.Tx) (err error) {
			u, err = tx.AddUser(*subject, *name, training.Timestamp(time.Now()))
			return err
		})
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(stdout, "enabled %s (subject %s) as %s\n", u.Name, u.Subject, u.ID)
		return err

	case "list":
		if len(args) > 1 {
			return errors.New("usage: hewn user list")
		}
		db, err := openMigrated(ctx, cfg)
		if err != nil {
			return err
		}
		defer func() { _ = db.Close() }()
		var users []sqlite.User
		if err := db.Read(ctx, func(tx *sqlite.Tx) (err error) { users, err = tx.ListUsers(); return }); err != nil {
			return err
		}
		w := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, "ID\tSUBJECT\tNAME\tCREATED")
		for _, u := range users {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", u.ID, u.Subject, u.Name, u.CreatedAt)
		}
		return w.Flush()

	case "remove":
		fs := flag.NewFlagSet("user remove", flag.ContinueOnError)
		fs.SetOutput(stderr)
		subject := fs.String("subject", "", "the AuthKit subject to disable")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *subject == "" || fs.NArg() > 0 {
			return errors.New("usage: hewn user remove --subject <sub>")
		}
		db, err := openMigrated(ctx, cfg)
		if err != nil {
			return err
		}
		defer func() { _ = db.Close() }()
		if err := db.Write(ctx, func(tx *sqlite.Tx) error { return tx.RemoveUser(*subject) }); err != nil {
			return err
		}
		_, err = fmt.Fprintf(stdout, "removed subject %s\n", *subject)
		return err

	default:
		return errUsage
	}
}
