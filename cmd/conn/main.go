// Command conn is Conn's single executable. It constructs adapters and hands
// them to the CLI; it holds no command or product behavior itself.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/Juanqu261/conn/internal/account"
	"github.com/Juanqu261/conn/internal/analyzer"
	"github.com/Juanqu261/conn/internal/application"
	"github.com/Juanqu261/conn/internal/auth/github"
	"github.com/Juanqu261/conn/internal/bridge"
	"github.com/Juanqu261/conn/internal/cli"
	"github.com/Juanqu261/conn/internal/credentials"
	"github.com/Juanqu261/conn/internal/demo"
	"github.com/Juanqu261/conn/internal/devenv"
	"github.com/Juanqu261/conn/internal/eventstream"
	"github.com/Juanqu261/conn/internal/httpapi"
	"github.com/Juanqu261/conn/internal/httpclient"
	"github.com/Juanqu261/conn/internal/mcp"
	"github.com/Juanqu261/conn/internal/migrations"
	"github.com/Juanqu261/conn/internal/postgres"
	"github.com/Juanqu261/conn/internal/tui"
	"github.com/Juanqu261/conn/internal/webui"
)

var version = "dev"

func main() {
	devSettings := loadDevSettings()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := cli.Execute(ctx, os.Args[1:], cli.Streams{
		In:  os.Stdin,
		Out: os.Stdout,
		Err: os.Stderr,
	}, dependencies(devSettings))
	stop()
	os.Exit(code)
}

func dependencies(devSettings *devenv.Result) cli.Dependencies {
	return cli.Dependencies{
		Version:     version,
		DevSettings: devSettings,
		LookupEnv:   os.LookupEnv,
		Environ:     os.Environ,
		Serve:       serve,
		ServeMCP: func(ctx context.Context, cfg cli.MCPConfig, log *slog.Logger) error {
			// Some agent hosts (Kiro CLI) start a power's MCP server in the
			// power's install folder, not the repository. CONN_WORKSPACE_ROOT
			// names the trusted worktree explicitly; unset keeps the process folder.
			if root, ok := os.LookupEnv("CONN_WORKSPACE_ROOT"); ok && strings.TrimSpace(root) != "" {
				if err := os.Chdir(root); err != nil {
					return fmt.Errorf("CONN_WORKSPACE_ROOT: %w", err)
				}
			}
			service, err := accountService(cfg.ServerURL)
			if err != nil {
				return err
			}
			// Standard output belongs to MCP alone. Hand the real stream to the
			// transport and point os.Stdout at standard error, so an accidental
			// print elsewhere in the process cannot corrupt the protocol.
			protocolOut := os.Stdout
			os.Stdout = os.Stderr
			location := analyzer.LocateProcess()
			return mcp.Serve(ctx, os.Stdin, protocolOut, mcp.Config{
				Version:          version,
				Account:          service,
				Client:           service.Client,
				DefaultProject:   cfg.DefaultProject,
				AnalyzerLocation: analyzer.LocateProcess,
				Analyzer:         location.Config,
				Log:              log,
			})
		},
		Account:  accountService,
		Analyzer: analyzer.LocateProcess,
		// Hooks read the session stored for the canonical server URL, the
		// same keyring entry conn login writes.
		HookStore:  func(serverURL string) credentials.Store { return credentials.NewKeyring(serverURL) },
		Executable: os.Executable,
		RunApp: func(ctx context.Context, in io.Reader, out, _ io.Writer, serverURL string) error {
			service, err := accountService(serverURL)
			if err != nil {
				return err
			}
			return tui.Run(ctx, tui.Config{In: in, Out: out, Client: service.Client})
		},
	}
}

// accountService returns local account operations against serverURL.
func accountService(serverURL string) (*account.Service, error) {
	httpClient := httpclient.NewHTTPClient()
	server, err := httpclient.New(serverURL, httpClient)
	if err != nil {
		return nil, err
	}
	return &account.Service{
		Server:    server,
		Store:     credentials.NewKeyring(server.URL()),
		LookupEnv: os.LookupEnv,
		GitHub:    github.Production,
		HTTP:      httpClient,
	}, nil
}

func loadDevSettings() *devenv.Result {
	if version != "dev" {
		return nil
	}
	result, err := devenv.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "conn: warning: %v\n", err)
		return nil
	}
	if result != nil {
		for _, warning := range result.Warnings {
			fmt.Fprintf(os.Stderr, "conn: warning: %s\n", warning)
		}
	}
	return result
}

func serve(ctx context.Context, cfg cli.ServerConfig, log *slog.Logger) error {
	if cfg.DatabaseURL == "" {
		return errors.New("CONN_DATABASE_URL is required")
	}
	if cfg.GitHubClientID == "" {
		log.Warn("CONN_GITHUB_CLIENT_ID is not set; conn login is unavailable")
	}
	pool, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	// conn server never changes the schema. It reports an incompatible schema
	// through readiness until deployment automation migrates the database.
	ready := func(ctx context.Context) error { return migrations.Check(ctx, pool) }
	if err := ready(ctx); err != nil {
		log.Warn("server is not ready; apply Conn migrations (pnpm db:migrate in development)", "error", err)
	} else {
		log.Info("database schema is compatible")
	}

	web, err := webConfig(cfg, log)
	if err != nil {
		return err
	}
	// The listener wakes browser streams on committed events; it stops with
	// the server.
	go postgres.ListenEvents(ctx, pool, web.Streams, log)
	if cfg.Demo {
		web.Demo = &demo.Service{Pool: pool}
		if web.PublicURL == nil {
			log.Warn("CONN_DEMO is set but CONN_PUBLIC_URL is not; the demo is unavailable")
		} else {
			log.Warn("CONN_DEMO is on: anyone who can open the Lab can start a demo visitor without GitHub")
		}
	}

	bridges, err := bridgeSettings(cfg, web, log)
	if err != nil {
		return err
	}
	projects := &application.Projects{Store: postgres.ProjectStore{Pool: pool}, Bridges: bridges}
	if bridges.Keys != nil && bridges.LabURL != "" {
		// One delivery worker per instance; it stops with the server.
		worker := &bridge.Worker{Store: application.BridgeDeliveries{Projects: projects}, Keys: bridges.Keys, Sender: bridges.Sender, Log: log}
		go worker.Run(ctx)
	}

	githubAPI := &github.API{HTTP: httpclient.NewHTTPClient(), Endpoints: github.Production}
	handler := httpapi.NewHandler(httpapi.Config{
		Ready:          ready,
		Auth:           &application.Auth{Store: postgres.AuthStore{Pool: pool}, VerifyToken: githubAPI.Verify},
		Projects:       projects,
		GitHubClientID: cfg.GitHubClientID,
		Web:            web,
		Log:            log,
	})
	return httpapi.Serve(ctx, cfg.ListenAddress, handler, log)
}

// bridgeSettings builds the outbound bridge configuration (decision 0014).
// Without CONN_SECRET_KEY or CONN_PUBLIC_URL, bridges are unavailable and no
// worker runs; the Séance and the Bell tower work either way.
func bridgeSettings(cfg cli.ServerConfig, web httpapi.WebConfig, log *slog.Logger) (application.BridgeSettings, error) {
	settings := application.BridgeSettings{}
	if web.PublicURL != nil {
		settings.LabURL = web.PublicURL.String()
	}
	if cfg.SecretKey.IsZero() {
		log.Warn("CONN_SECRET_KEY is not set; Slack and Discord bridges are unavailable")
		return settings, nil
	}
	keys, err := bridge.ParseKeyring(cfg.SecretKey, cfg.SecretKeyPrevious)
	if err != nil {
		return settings, err
	}
	settings.Keys = keys
	if settings.LabURL == "" {
		log.Warn("CONN_PUBLIC_URL is not set; Slack and Discord bridges are unavailable because messages link to Conn Lab")
	}
	return settings, nil
}

// webConfig builds Conn Lab's configuration (decision 0013). Browser sign-in
// needs the OAuth client ID, its secret, and the public origin; without
// them the server still serves the API and the Lab names what is missing.
func webConfig(cfg cli.ServerConfig, log *slog.Logger) (httpapi.WebConfig, error) {
	web := httpapi.WebConfig{
		Assets:  webui.Assets(),
		Streams: eventstream.New(eventstream.DefaultPerSession, eventstream.DefaultTotal),
	}
	if cfg.PublicURL != "" {
		publicURL, err := httpapi.ParsePublicURL(cfg.PublicURL)
		if err != nil {
			return httpapi.WebConfig{}, err
		}
		web.PublicURL = publicURL
	}
	if cfg.GitHubClientID == "" {
		web.MissingSettings = append(web.MissingSettings, "CONN_GITHUB_CLIENT_ID")
	}
	if cfg.GitHubClientSecret.Reveal() == "" {
		web.MissingSettings = append(web.MissingSettings, "CONN_GITHUB_CLIENT_SECRET")
	}
	if web.PublicURL == nil {
		web.MissingSettings = append(web.MissingSettings, "CONN_PUBLIC_URL")
	}
	if len(web.MissingSettings) == 0 {
		web.GitHub = &github.WebFlow{
			Device:       github.DeviceFlow{HTTP: httpclient.NewHTTPClient(), Endpoints: github.Production, ClientID: cfg.GitHubClientID},
			ClientSecret: cfg.GitHubClientSecret,
		}
	}

	switch {
	case web.Assets == nil:
		log.Warn("this build has no Conn Lab assets; build them with pnpm --filter @conn/web build, then rebuild conn")
	case web.GitHub == nil:
		log.Warn("Conn Lab sign-in is unavailable", "missing", strings.Join(web.MissingSettings, ", "))
	default:
		log.Info("Conn Lab is served", "url", web.PublicURL.String(),
			"github_callback_url", web.PublicURL.String()+"/v1/auth/github/web/callback")
	}
	return web, nil
}
