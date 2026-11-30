// Package cli holds Conn's Cobra commands. Commands parse input, call an
// injected operation, and render the result. They contain no domain,
// database, or HTTP behavior.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/Juanqu261/conn/internal/account"
	"github.com/Juanqu261/conn/internal/analyzer"
	"github.com/Juanqu261/conn/internal/credentials"
	"github.com/Juanqu261/conn/internal/devenv"
	"github.com/Juanqu261/conn/internal/envvalue"
	"github.com/Juanqu261/conn/internal/secret"
)

// Streams are the process standard streams.
type Streams struct {
	In  io.Reader
	Out io.Writer
	Err io.Writer
}

// ServerConfig configures `conn server`. The database URL contains a
// credential, so it comes from the environment and never from a flag.
type ServerConfig struct {
	ListenAddress  string
	DatabaseURL    string
	GitHubClientID string
	// GitHubClientSecret enables Conn Lab browser sign-in with the same
	// OAuth client. It stays on the server (decision 0013).
	GitHubClientSecret secret.String
	// PublicURL is the origin users open for Conn Lab, such as
	// http://127.0.0.1:8080. Empty when unset.
	PublicURL string
	// SecretKey seals bridge webhook URLs; SecretKeyPrevious holds earlier
	// keys during rotation (decision 0014). Bridges are unavailable without
	// SecretKey.
	SecretKey         secret.String
	SecretKeyPrevious secret.String
	// Demo offers "Try the demo" on the Conn Lab sign-in page (CONN_DEMO):
	// anyone who can reach the server can start a seeded demo visitor.
	Demo bool
}

// ProjectEnv selects the default project for `conn mcp`.
const ProjectEnv = "CONN_PROJECT"

// MCPConfig configures `conn mcp`.
type MCPConfig struct {
	ServerURL string
	// DefaultProject is CONN_PROJECT; tool input may override it.
	DefaultProject string
}

// Dependencies are the operations commands invoke. The process entry point
// constructs them, so commands never build adapters themselves.
type Dependencies struct {
	Version     string
	DevSettings *devenv.Result

	// LookupEnv reads configuration from the environment.
	LookupEnv func(key string) (string, bool)

	// Environ returns the process environment that check commands inherit,
	// minus every CONN_ variable. Nil uses os.Environ.
	Environ func() []string

	// Serve runs the backend HTTP service until ctx is cancelled.
	Serve func(ctx context.Context, cfg ServerConfig, log *slog.Logger) error

	// ServeMCP runs the Kiro MCP adapter over standard input and output
	// until the client disconnects or ctx is cancelled.
	ServeMCP func(ctx context.Context, cfg MCPConfig, log *slog.Logger) error

	// Account returns local account operations against serverURL.
	Account func(serverURL string) (*account.Service, error)

	// Analyzer resolves the local TypeScript analyzer and Node.js. Nil
	// treats local analysis as unavailable.
	Analyzer func() analyzer.Location

	// HookStore returns the operating-system credential store entry hooks
	// read for a canonical server URL. Nil lets hooks use only CONN_TOKEN.
	HookStore func(serverURL string) credentials.Store

	// Executable returns the absolute path of the running conn executable,
	// which the Kiro bundle renders into its command hooks.
	Executable func() (string, error)

	// RunApp starts the interactive terminal application against serverURL.
	RunApp func(ctx context.Context, in io.Reader, out, err io.Writer, serverURL string) error

	// GitHubAPIURL overrides https://api.github.com for GitHub issue import
	// and CI comments. Empty uses GitHub.
	GitHubAPIURL string

	// SetGitHubSecret stores a CI token as the CONN_CI_TOKEN secret of a
	// GitHub repository. Nil runs gh secret set with the token on its
	// standard input.
	SetGitHubSecret func(ctx context.Context, repo string, token secret.String) error
}

// exitWith ends a command with a specific exit code and no diagnostic. Hooks
// use it for their non-blocking warning code.
type exitWith struct{ code int }

func (e exitWith) Error() string { return fmt.Sprintf("exit %d", e.code) }

// Execute runs one command line and returns the process exit code.
// Results go to streams.Out; diagnostics always go to streams.Err.
func Execute(ctx context.Context, args []string, streams Streams, deps Dependencies) int {
	root := newRoot(streams, deps)
	started := false
	markStarted(root, &started)
	root.SetArgs(args)
	err := root.ExecuteContext(ctx)
	var exit exitWith
	switch {
	case err == nil:
		return ExitOK
	case hookCommand(args):
		return silenceHookFailure(err)
	case trailerCommand(args):
		// A commit hook must never block the commit.
		fmt.Fprintf(streams.Err, "conn: warning: %v; the commit has no Conn-Intent trailer\n", explain(err))
		return ExitOK
	case errors.As(err, &exit):
		return exit.code
	case errors.Is(err, errReported):
		return ExitFailure
	}
	code := exitCode(err, started)
	if code == ExitInterrupted {
		fmt.Fprintln(streams.Err, "conn: interrupted")
	} else {
		fmt.Fprintf(streams.Err, "conn: %v\n", explain(err))
	}
	return code
}

// markStarted wraps every command's RunE to record that the command's own
// logic began. Errors raised before that come from Cobra's parsing of
// commands, arguments, and flags, and are usage errors.
func markStarted(cmd *cobra.Command, started *bool) {
	if run := cmd.RunE; run != nil {
		cmd.RunE = func(c *cobra.Command, args []string) error {
			*started = true
			return run(c, args)
		}
	}
	for _, child := range cmd.Commands() {
		markStarted(child, started)
	}
}

func newRoot(streams Streams, deps Dependencies) *cobra.Command {
	root := &cobra.Command{
		Use:   "conn",
		Short: "Warn coding agents before they edit when other in-progress work changes the same behavior",
		Long: "Conn tells a coding agent, before it edits, when other in-progress work changes the same\n" +
			"behavior, contract, or data, and gives the reviewer proof of what each change intended.\n\n" +
			"Structured commands accept --json and then print {\"data\": ..., \"as_of_event\": n}\n" +
			"on standard output. Diagnostics always go to standard error.\n\n" + exitCodeHelp,
		Version:       deps.Version,
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	root.SetIn(streams.In)
	root.SetOut(streams.Out)
	root.SetErr(streams.Err)
	root.CompletionOptions.DisableDefaultCmd = true

	logger := slog.New(slog.NewTextHandler(streams.Err, nil))
	root.AddCommand(
		newLoginCommand(deps, streams),
		newLogoutCommand(deps, streams),
		newWhoAmICommand(deps, streams),
		newProjectCommand(deps, streams),
		newRepositoryCommand(deps, streams),
		newIntentCommand(deps, streams),
		newObjectiveCommand(deps, streams),
		newBlueprintCommand(deps, streams),
		newCharterCommand(deps, streams),
		newStatusCommand(deps, streams),
		newRadarCommand(deps, streams),
		newConceptsCommand(deps, streams),
		newConflictsCommand(deps, streams),
		newExplainCommand(deps, streams),
		newConflictCommand(deps, streams),
		newResolutionCommand(deps, streams),
		newEvidenceCommand(deps, streams),
		newReviewCommand(deps, streams),
		newTrailerCommand(deps, streams),
		newGitHookCommand(deps, streams),
		newSyncCommand(deps, streams),
		newDoctorCommand(deps, streams),
		newKiroCommand(deps, streams),
		newHookCommand(deps, streams),
		newVerifyPairCommand(deps, streams),
		newCICommand(deps, streams),
		newAgentsCommand(deps, streams),
		newStartCommand(deps, streams),
		newSpecKitCommand(deps, streams),
		newInsightsCommand(deps, streams),
		newAppCommand(deps, streams),
		newServerCommand(deps, logger),
		newMCPCommand(deps, streams, logger),
	)
	return root
}

func newAppCommand(deps Dependencies, streams Streams) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "app",
		Short: "Open the interactive Conn terminal application",
		Long: "Open Conn's keyboard-first terminal application. It reads your projects, plan, team,\n" +
			"updates, and account from the Conn server. Use the regular conn commands for scripts.\n\n" +
			"The app requires an interactive input and output terminal.",
		Args: cobra.NoArgs,
	}
	server := serverFlag(cmd, deps)
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		if deps.RunApp == nil {
			return errors.New("the interactive Conn application is not configured")
		}
		return deps.RunApp(cmd.Context(), streams.In, streams.Out, streams.Err, server())
	}
	return cmd
}

func newServerCommand(deps Dependencies, logger *slog.Logger) *cobra.Command {
	cfg := ServerConfig{}
	cmd := &cobra.Command{
		Use:   "server",
		Short: "Run the Conn backend HTTP service",
		Long: "Run the Conn backend HTTP service.\n\n" +
			"Environment:\n" +
			"  CONN_DATABASE_URL      PostgreSQL connection URL (required)\n" +
			"  CONN_GITHUB_CLIENT_ID      public GitHub OAuth client ID that enables conn login\n" +
			"  CONN_GITHUB_CLIENT_SECRET  secret of the same OAuth client; enables Conn Lab sign-in\n" +
			"  CONN_PUBLIC_URL            origin users open for Conn Lab, for example\n" +
			"                             http://127.0.0.1:8080 (plain http only on loopback)\n" +
			"  CONN_SECRET_KEY            32 random bytes in base64 that encrypt Slack and Discord\n" +
			"                             bridge URLs; generate with: openssl rand -base64 32\n" +
			"  CONN_SECRET_KEY_PREVIOUS   comma-separated earlier keys, kept during rotation\n" +
			"  CONN_DEMO                  true offers \"Try the demo\" on the sign-in page: a fresh\n" +
			"                             visitor with a seeded Project, without GitHub (demos only)\n\n" +
			"Conn Lab, the web application, is served on the same origin as the API.\n\n" +
			"The server never changes the database schema. GET /readyz reports\n" +
			"not ready until the schema matches this build.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg.DatabaseURL, _ = deps.LookupEnv("CONN_DATABASE_URL")
			cfg.GitHubClientID, _ = deps.LookupEnv("CONN_GITHUB_CLIENT_ID")
			if value, ok := envvalue.Lookup(deps.LookupEnv, "CONN_GITHUB_CLIENT_SECRET"); ok {
				cfg.GitHubClientSecret = secret.New(value)
			}
			cfg.PublicURL, _ = envvalue.Lookup(deps.LookupEnv, "CONN_PUBLIC_URL")
			if value, ok := envvalue.Lookup(deps.LookupEnv, "CONN_SECRET_KEY"); ok {
				cfg.SecretKey = secret.New(value)
			}
			if value, ok := envvalue.Lookup(deps.LookupEnv, "CONN_SECRET_KEY_PREVIOUS"); ok {
				cfg.SecretKeyPrevious = secret.New(value)
			}
			if value, ok := envvalue.Lookup(deps.LookupEnv, "CONN_DEMO"); ok {
				demo, err := strconv.ParseBool(value)
				if err != nil {
					return fmt.Errorf("CONN_DEMO must be true or false, not %q", value)
				}
				cfg.Demo = demo
			}
			return deps.Serve(cmd.Context(), cfg, logger)
		},
	}
	cmd.Flags().StringVar(&cfg.ListenAddress, "listen", "127.0.0.1:8080", "TCP address to listen on")
	return cmd
}

func newMCPCommand(deps Dependencies, streams Streams, logger *slog.Logger) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Run the MCP adapter for Kiro and other coding agents over standard input and output",
		Long: "Run the MCP adapter over standard input and output for Kiro or another MCP coding agent.\n" +
			"Clients other than Kiro are attributed with participant adapter mcp. Print client\n" +
			"configuration with `conn mcp config`.\n\n" +
			"It exposes session and Project diagnostics, the concept catalog, pre-edit claim\n" +
			"suggestions, focused coordination reads, guided start/sync/resolve/finish/handoff prompts,\n" +
			"participant-owned Intent and evidence writes, non-binding proposals, bounded local\n" +
			"TypeScript analysis, and the CI workflow file. It cannot perform Charter, Objective, Blueprint,\n" +
			"membership, risk, or binding resolution decisions, create credentials, run checks, or run\n" +
			"pair verification.\n\n" +
			"Authentication uses conn login, interactive MCP login, or an explicit CONN_TOKEN.\n" +
			"Project selection is process-local and never grants backend access.\n\n" +
			"Environment:\n" +
			"  CONN_SERVER_URL     Conn server URL\n" +
			"  CONN_PROJECT        optional default project ID\n" +
			"  CONN_TOKEN          explicit non-persistent session override\n" +
			"  CONN_ANALYZER_PATH  optional TypeScript analyzer script (default: beside conn, then cwd)\n" +
			"  CONN_NODE_PATH      optional Node.js executable (default: node on PATH)\n\n" +
			"Standard output carries only MCP messages; diagnostics go to standard error.\n" +
			"Normal startup never edits Kiro configuration.",
		Args: cobra.NoArgs,
	}
	server := serverFlag(cmd, deps)
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		project, _ := deps.LookupEnv(ProjectEnv)
		return deps.ServeMCP(cmd.Context(), MCPConfig{ServerURL: server(), DefaultProject: project}, logger)
	}
	cmd.AddCommand(newMCPConfigCommand(deps, streams))
	return cmd
}
