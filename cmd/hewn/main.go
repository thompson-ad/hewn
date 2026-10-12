// Command hewn is the Hewn MCP server and its operator CLI.
//
//	hewn serve                     run the MCP server (migrates first)
//	hewn migrate                   apply pending migrations and exit
//	hewn user add --subject <sub> --name <name>
//	hewn user list
//	hewn user remove --subject <sub>
//	hewn version                   print the build's VCS revision, or "dev"
//
// Configuration comes from the environment (design §10.1).
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime/debug"
)

func main() {
	if err := run(context.Background(), os.Args[1:], os.Getenv, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "hewn:", err)
		os.Exit(1)
	}
}

const usage = `usage: hewn <command>

commands:
  serve                                  run the MCP server (migrates first)
  migrate                                apply pending migrations and exit
  user add --subject <sub> --name <name> enable an AuthKit subject
  user list                              list enabled users
  user remove --subject <sub>            remove a user who has no data
  version                                print the build's revision`

// errUsage is returned for a missing or unknown command.
var errUsage = errors.New("unknown command\n" + usage)

// run is the whole program. It takes everything from the outside world as an
// argument so tests can run it in-process (design §3, §11.1 CLI).
// args excludes the program name.
func run(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return errUsage
	}
	switch args[0] {
	case "version":
		_, err := fmt.Fprintln(stdout, version())
		return err
	case "help", "-h", "--help":
		_, err := fmt.Fprintln(stdout, usage)
		return err
	}
	cfg, err := loadConfig(getenv)
	if err != nil {
		return fmt.Errorf("configuration: %w", err)
	}
	switch args[0] {
	case "serve":
		if len(args) > 1 {
			return errors.New("usage: hewn serve")
		}
		return runServe(ctx, cfg, stderr)
	case "migrate":
		if len(args) > 1 {
			return errors.New("usage: hewn migrate")
		}
		return runMigrate(ctx, cfg, stdout)
	case "user":
		return runUser(ctx, args[1:], cfg, stdout, stderr)
	default:
		return errUsage
	}
}

// version is the VCS revision Go stamped into the binary, with "-dirty" when
// the tree had uncommitted changes, or "dev" when there is none (go test, go run).
func version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "dev"
	}
	var rev string
	var modified bool
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			modified = s.Value == "true"
		}
	}
	if rev == "" {
		return "dev"
	}
	if modified {
		return rev + "-dirty"
	}
	return rev
}
