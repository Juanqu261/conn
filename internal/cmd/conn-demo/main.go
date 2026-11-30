// Command conn-demo seeds the guided demo described in docs/demo.md. It is
// development and pitch tooling, like conn-migrate, and is not part of the
// end-user conn CLI. It only adds records through the application layer; it
// never changes or deletes an existing Project.
//
// Usage:
//
//	conn-demo [--dev] seed  --owner <login> [--name <project>] [--member <login>]...
//	conn-demo [--dev] alive --owner <login> [--name <project>]
//
// --dev targets the local Docker Compose database; otherwise CONN_DATABASE_URL.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/Juanqu261/conn/internal/demo"
	"github.com/Juanqu261/conn/internal/devenv"
	"github.com/Juanqu261/conn/internal/postgres"
)

const databaseURLEnv = "CONN_DATABASE_URL"

var errUsage = errors.New(`usage:
  conn-demo [--dev] seed  --owner <github-login> [--name <project>] [--member <github-login>]...
  conn-demo [--dev] alive --owner <github-login> [--name <project>]`)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	switch {
	case errors.Is(err, errUsage):
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	case err != nil:
		fmt.Fprintf(os.Stderr, "conn-demo: %v\n", err)
		os.Exit(1)
	}
}

type logins []string

func (l *logins) String() string     { return strings.Join(*l, ",") }
func (l *logins) Set(v string) error { *l = append(*l, v); return nil }

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	global := flag.NewFlagSet("conn-demo", flag.ContinueOnError)
	global.SetOutput(stderr)
	dev := global.Bool("dev", false, "target the local development database from compose.yaml")
	if err := global.Parse(args); err != nil || global.NArg() == 0 {
		return errUsage
	}
	command, rest := global.Arg(0), global.Args()[1:]

	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(stderr)
	owner := flags.String("owner", "", "the presenter's GitHub login; they must have signed in to Conn once")
	name := flags.String("name", demo.DefaultProjectName, "the demo Project's name")
	var members logins
	if command == "seed" {
		flags.Var(&members, "member", "a GitHub login to add as a member (repeatable); they must have signed in once")
	}
	if (command != "seed" && command != "alive") || flags.Parse(rest) != nil || flags.NArg() != 0 || *owner == "" {
		return errUsage
	}

	databaseURL, err := targetURL(*dev, stderr)
	if err != nil {
		return err
	}
	pool, err := postgres.Open(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if command == "alive" {
		projectID, err := demo.ProjectNamed(ctx, pool, *owner, *name)
		if err != nil {
			return err
		}
		title, err := demo.Alive(ctx, pool, projectID)
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "The last proof landed on %q. Watch it come alive on the Slab.\n", title)
		return nil
	}

	summary, err := demo.Seed(ctx, pool, demo.Options{Owner: *owner, ProjectName: *name, Members: members})
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Seeded %q, owned by @%s, with nine days of history.\n\nThe cast:\n", summary.ProjectName, strings.TrimPrefix(summary.Owner, "@"))
	for _, line := range summary.Cast {
		fmt.Fprintf(stdout, "  @%s\n", strings.TrimPrefix(line, "@"))
	}
	fmt.Fprintf(stdout, "\nOpen the Lab and follow docs/demo.md. When the script says so, run:\n  conn-demo%s alive --owner %s",
		map[bool]string{true: " --dev", false: ""}[*dev], strings.TrimPrefix(*owner, "@"))
	if *name != demo.DefaultProjectName {
		fmt.Fprintf(stdout, " --name %q", *name)
	}
	fmt.Fprintln(stdout)
	return nil
}

// targetURL requires exactly one explicit target, as conn-migrate does.
func targetURL(dev bool, stderr io.Writer) (string, error) {
	fromEnv := os.Getenv(databaseURLEnv)
	switch {
	case dev && fromEnv != "":
		return "", fmt.Errorf("--dev and %s are both set; choose one target", databaseURLEnv)
	case dev:
		result, err := devenv.Load()
		if err != nil {
			return "", err
		}
		if result != nil {
			for _, warning := range result.Warnings {
				fmt.Fprintf(stderr, "conn-demo: warning: %s\n", warning)
			}
		}
		return postgres.DevelopmentURL(), nil
	case fromEnv != "":
		return fromEnv, nil
	default:
		return "", fmt.Errorf("set %s or pass --dev", databaseURLEnv)
	}
}
