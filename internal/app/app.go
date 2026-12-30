// Package app is the shared entry point for the repository and release commands.
package app

import (
	"context"
	"crypto/subtle"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"yukinoticer/internal/admin"
	"yukinoticer/internal/config"
	"yukinoticer/internal/crypto"
	"yukinoticer/internal/db"
	"yukinoticer/internal/metrics"
	"yukinoticer/internal/middleware"
	"yukinoticer/internal/notifier"
	"yukinoticer/internal/onebot"
	"yukinoticer/internal/renderer"
	"yukinoticer/internal/server"
	"yukinoticer/internal/settings"
	"yukinoticer/internal/webhook"
	webui "yukinoticer/web"
)

func Main(version, commit, buildDate string) {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--version", "-v", "version":
			fmt.Printf("yukinoticer %s (commit=%s, built=%s)\n", version, commit, buildDate)
			return
		case "init-config":
			initFS := flag.NewFlagSet("init-config", flag.ContinueOnError)
			force := initFS.Bool("force", false, "overwrite existing config file")
			if err := initFS.Parse(os.Args[2:]); err != nil {
				os.Exit(1)
			}
			target := ""
			if initFS.NArg() > 0 {
				target = initFS.Arg(0)
			}
			created, err := config.WriteDefaultConfig(target, *force)
			if err != nil {
				fmt.Fprintf(os.Stderr, "failed to write config: %v\n", err)
				os.Exit(1)
			}
			fmt.Printf("wrote default config to %s\n", created)
			return
		}
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg, cfgPath, err := config.Load(os.Args[1:])
	if err != nil {
		logger.Error("failed to load config", "err", err)
		os.Exit(1)
	}
	if cfgPath != "" {
		logger.Info("loaded config file", "path", cfgPath)
	} else {
		logger.Info("using built-in default config (no config file loaded)")
	}

	webDir := cfg.Server.WebDir
	embeddedUI := webui.DistFS()
	if version == "dev" && embeddedUI == nil && webDir == "" && cfg.Server.WebProxy == "" {
		webDir = localWebUI(logger)
	}
	uiMode := server.ResolveWebUIMode(webDir, cfg.Server.WebProxy, embeddedUI)
	if uiMode == "none" {
		logger.Warn("WebUI not built; serving API and setup instructions only")
	}
	spa := server.NewSPAHandlerWithFS(webDir, cfg.Server.WebProxy, embeddedUI)

	cipher, err := crypto.NewCipher(cfg.Security.MasterKey)
	if err != nil {
		logger.Error("failed to initialize encryption cipher", "err", err)
		os.Exit(1)
	}

	store, err := db.Open(cfg.Database)
	if err != nil {
		logger.Error("failed to open database", "driver", cfg.Database.Driver, "err", err)
		os.Exit(1)
	}
	defer func() { _ = store.Close() }()
	store.SetCipher(cipher)

	ctx := context.Background()
	if err := store.Migrate(ctx); err != nil {
		logger.Error("database migration failed", "err", err)
		os.Exit(1)
	}
	if err := store.Seed(ctx, cfg); err != nil {
		logger.Error("database seed failed", "err", err)
		os.Exit(1)
	}
	_ = store.CleanupExpiredSessions(ctx)

	policies, err := settings.New(ctx, store)
	if err != nil {
		logger.Error("failed to load runtime settings", "err", err)
		os.Exit(1)
	}
	corsMgr := middleware.NewCORSManager(config.Default().CORS)
	if err := admin.LoadStoredCORS(ctx, store, corsMgr); err != nil {
		logger.Error("failed to load CORS settings", "err", err)
		os.Exit(1)
	}

	auth := middleware.NewAuthenticator(store)
	limiter := middleware.NewRateLimiter()
	cards := renderer.NewCardRenderer(cfg.Storage.FontsDir)
	collector := metrics.NewCollector()

	obMgr := onebot.NewManager(store, logger, time.Duration(cfg.Worker.OneBotTimeoutMs)*time.Millisecond)
	if err := obMgr.Start(ctx); err != nil {
		logger.Error("failed to start OneBot manager", "err", err)
		os.Exit(1)
	}
	defer obMgr.Shutdown()

	notifReg := notifier.NewRegistry(store, obMgr, collector, time.Duration(cfg.Worker.OneBotTimeoutMs)*time.Millisecond)
	dispatcher := webhook.NewDispatcherWithNotifier(store, notifReg, cards, collector, cfg.Worker.Concurrency, policies, logger)
	dispatcher.Start()

	whHandler := webhook.NewHandler(store, dispatcher, limiter, cfg.Server.MaxBodyBytes)
	whHandler.SetMetrics(collector)

	srvMgr := server.NewManager(cfg, store, corsMgr, whHandler, logger)
	srvMgr.SetVersion(version)
	collector.SetCallbacks(
		func() int64 {
			n, _ := store.CountDeliveryJobsByStatus(context.Background(), db.JobStatusDeadLetter)
			return n
		},
		func() int64 { return int64(obMgr.OnlineCount()) },
		func() int64 { return int64(srvMgr.ActiveWebhookPortCount()) },
	)
	srvMgr.SetMetricsHandler(wrapMetricsAuth(collector, auth, cfg.Security.MetricsToken))

	api := admin.NewAPI(cfg, store, auth, corsMgr, obMgr, notifReg, collector, cards, dispatcher, srvMgr, policies)
	primaryHandler := srvMgr.BuildPrimaryHandler(api.Handler(), obMgr.HandleWSServer, obMgr.HandleHTTPPost, spa)

	if err := srvMgr.StartPrimary(primaryHandler); err != nil {
		logger.Error("failed to start primary server", "err", err)
		os.Exit(1)
	}
	if err := srvMgr.StartExtras(ctx); err != nil {
		logger.Error("failed to start extra webhook listeners", "err", err)
		os.Exit(1)
	}

	// Background retention cleaner for audit logs, succeeded jobs, and expired sessions
	cleanerCtx, stopCleaner := context.WithCancel(context.Background())
	go runRetentionCleaner(cleanerCtx, store, policies, logger)

	displayURL := localURL(srvMgr.PrimaryAddr())
	share, source := srvMgr.ShareWebhookStatus()

	logger.Info("YukiNoticer started",
		"version", version,
		"commit", commit,
		"listen", srvMgr.PrimaryAddr(),
		"webui_url", displayURL,
		"webui_mode", uiMode,
		"share_webhook_on_admin", share,
		"share_webhook_source", source,
		"active_webhook_ports", srvMgr.ActiveWebhookPortCount(),
		"db_driver", cfg.Database.Driver,
		"delivery_workers", dispatcher.Concurrency(),
		"encryption_enabled", cipher.Enabled(),
	)
	fmt.Printf("\n  YukiNoticer WebUI: %s\n  Press Ctrl+C to stop.\n\n", displayURL)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	sig := <-sigCh
	logger.Info("shutting down YukiNoticer", "signal", sig.String())

	stopCleaner()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	srvMgr.ShutdownAll(shutdownCtx)
	dispatcher.Shutdown(shutdownCtx)
	logger.Info("YukiNoticer stopped cleanly")
}

// Wildcard listeners may report [::] even when configured as 0.0.0.0.
func localURL(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err == nil {
		ip := net.ParseIP(host)
		if host == "" || ip.IsUnspecified() || host == "127.0.0.1" || host == "::1" {
			addr = net.JoinHostPort("localhost", port)
		}
	}
	return "http://" + addr
}

func wrapMetricsAuth(metricsHdlr http.Handler, auth *middleware.Authenticator, token string) http.Handler {
	expected := strings.TrimSpace(token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if expected != "" {
			got := ""
			ah := strings.TrimSpace(r.Header.Get("Authorization"))
			if strings.HasPrefix(strings.ToLower(ah), "bearer ") {
				got = strings.TrimSpace(ah[7:])
			}
			if subtle.ConstantTimeCompare([]byte(got), []byte(expected)) == 1 {
				metricsHdlr.ServeHTTP(w, r)
				return
			}
		}
		if user, _, err := auth.ResolveUser(r); err == nil && (user.Role == "root" || user.Role == "admin") {
			metricsHdlr.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"detail":"Unauthorized"}`))
	})
}

func runRetentionCleaner(ctx context.Context, store *db.Store, policies *settings.Manager, logger *slog.Logger) {
	policies.RunCleaner(ctx, func() {
		logs, jobs, err := policies.Prune(ctx)
		if err != nil && ctx.Err() == nil {
			logger.Error("retention cleanup failed", "err", err)
		}
		if logs > 0 || jobs > 0 {
			logger.Info("pruned old records", "audit_logs", logs, "succeeded_jobs", jobs)
		}
		if err := store.CleanupExpiredSessions(ctx); err != nil && ctx.Err() == nil {
			logger.Error("session cleanup failed", "err", err)
		}
	})
}
