// Command worker runs the job queue: run engine, outbound messages and digests.
//
// It claims jobs from the Eurobase jobs table (polling ~1/s when idle, woken
// early by realtime inserts) and stops cleanly on SIGINT/SIGTERM: jobs in
// flight are handed back to the queue.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/STGime/laamo/backend/internal/bricks"
	"github.com/STGime/laamo/backend/internal/bricks/look"
	"github.com/STGime/laamo/backend/internal/catalog"
	"github.com/STGime/laamo/backend/internal/chat"
	"github.com/STGime/laamo/backend/internal/config"
	"github.com/STGime/laamo/backend/internal/crypto"
	"github.com/STGime/laamo/backend/internal/engine"
	"github.com/STGime/laamo/backend/internal/engine/tmpl"
	eb "github.com/STGime/laamo/backend/internal/eurobase"
	"github.com/STGime/laamo/backend/internal/holidu"
	"github.com/STGime/laamo/backend/internal/images"
	"github.com/STGime/laamo/backend/internal/llm"
	"github.com/STGime/laamo/backend/internal/mail"
	"github.com/STGime/laamo/backend/internal/osm"
	"github.com/STGime/laamo/backend/internal/posta"
	"github.com/STGime/laamo/backend/internal/push"
	"github.com/STGime/laamo/backend/internal/queue"
	qeb "github.com/STGime/laamo/backend/internal/queue/eurobase"
	"github.com/STGime/laamo/backend/internal/search"
	"github.com/STGime/laamo/backend/internal/store"
	sebs "github.com/STGime/laamo/backend/internal/store/eurobase"
	"github.com/STGime/laamo/backend/internal/web"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("worker exited", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if cfg.EurobaseSecretKey == "" {
		return fmt.Errorf("EUROBASE_PRIVATE_KEY is required for the worker")
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	client := eb.New(cfg.EurobaseURL, cfg.EurobaseSecretKey)
	// Notifications: every new Feed card also goes to the owner's browsers.
	notifier := push.New(sebs.New(client), cfg.VAPIDPublicKey, cfg.VAPIDPrivateKey, cfg.VAPIDSubject, log)
	if notifier == nil {
		log.Warn("no VAPID_PUBLIC_KEY/VAPID_PRIVATE_KEY: notifications are off")
	}
	st := push.Wrap(sebs.New(client), notifier)
	if cfg.LLMAPIKey == "" {
		log.Warn("no LLM key (FAL_KEY, FAL_AI_API_KEY or LLM_API_KEY): Think bricks will fail")
	}
	eng := &engine.Engine{
		Store:   st,
		Catalog: catalog.Default(),
		Bricks:  bricks.All(brickDeps(cfg, log, st)),
		Brain: &llm.Brain{
			Chat:  &llm.Client{BaseURL: cfg.LLMBaseURL, APIKey: cfg.LLMAPIKey, Auth: cfg.LLMAuth, Model: cfg.LLMModel, Log: log},
			Model: cfg.LLMModel,
			Store: st,
		},
		Log: log,
		// Large card fields (page text) go to project storage.
		Blobs:   eb.Blobs{Client: client, Prefix: "laamo/"},
		Resolve: tmpl.Config,
	}

	host, _ := os.Hostname()
	w := &queue.Worker{
		Queue:    qeb.New(client),
		ID:       fmt.Sprintf("%s-%d", host, os.Getpid()),
		Handlers: handlers(log, eng),
		Wake:     qeb.Wakeups(ctx, cfg.EurobaseURL, cfg.EurobaseSecretKey, log),
		Log:      log,
		OnFailed: func(ctx context.Context, j queue.Job, cause error) {
			if j.Kind == engine.JobKind {
				eng.JobFailed(ctx, j, cause)
			}
		},
	}
	if addr := os.Getenv("HEALTH_ADDR"); addr != "" {
		go serveHealth(ctx, addr, log)
	}
	return w.Run(ctx)
}

// serveHealth answers GET /healthz: Serverless Containers need a port to
// check, though the worker takes no requests (HEALTH_ADDR, e.g. ":8080").
func serveHealth(ctx context.Context, addr string, log *slog.Logger) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("health listener", "err", err)
	}
}

func brickDeps(cfg config.Config, log *slog.Logger, st store.Store) bricks.Deps {
	d := bricks.Deps{SearchCostEUR: cfg.SearchCostEUR, Store: st, Chat: &chat.Sender{}, Pages: &web.Fetcher{},
		Businesses: businessFinder(cfg), Homes: &holidu.Client{Limit: search.NewLimiter(4)}, Posta: posta.New(cfg.PostaPartnerKey, cfg.PostaURL),
		PostaHookURL: cfg.SiteURL + posta.HookPath}
	if d.Posta == nil {
		log.Warn("no POSTA_PARTNER_KEY: Post to social is off")
	}
	if cfg.ResendAPIKey != "" {
		d.Mail, d.MailFrom = &mail.Resend{APIKey: cfg.ResendAPIKey, From: cfg.MailFrom}, cfg.MailFrom
	} else {
		log.Warn("no RESEND_API_KEY: Put in my calendar is off")
	}
	if cfg.FalKey != "" {
		d.Images = &images.Client{APIKey: cfg.FalKey, Model: cfg.ImageModel}
	} else {
		log.Warn("no fal.ai key: Draw a picture is off")
	}
	if keys, err := crypto.ParseKeyring(cfg.MasterKeys, cfg.MasterKeyActive); err == nil {
		d.Keys = keys
	} else {
		log.Warn("no usable LAAMO_MASTER_KEYS: Post to chat is off", "err", err)
	}
	if cfg.BraveSearchAPIKey == "" {
		log.Warn("no BRAVE_SEARCH_API_KEY: Search the web is off")
		return d
	}
	var p search.Provider = &search.Brave{APIKey: cfg.BraveSearchAPIKey, Limit: search.NewLimiter(cfg.BraveRPS)}
	if cfg.SearchCacheDir != "" {
		p = &search.Cached{Provider: p, Dir: cfg.SearchCacheDir, TTL: 24 * time.Hour}
	}
	d.Search = p
	return d
}

// businessFinder: Geoapify when there's a key, else the Overpass servers.
func businessFinder(cfg config.Config) look.BusinessFinder {
	if cfg.GeoapifyAPIKey != "" {
		return &osm.Geoapify{APIKey: cfg.GeoapifyAPIKey}
	}
	return &osm.Client{NominatimURL: cfg.OSMNominatimURL, OverpassURL: cfg.OSMOverpassURL}
}

// handlers maps job kinds to handlers.
func handlers(log *slog.Logger, eng *engine.Engine) map[string]queue.Handler {
	return map[string]queue.Handler{
		engine.JobKind: eng.HandleJob,
		// ping: smoke test for the queue (enqueue {"kind":"ping"} and watch it finish).
		"ping": func(_ context.Context, j queue.Job) error {
			log.Info("pong", "job", j.ID, "attempt", j.Attempts)
			return nil
		},
	}
}
