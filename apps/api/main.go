package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path"
	"strings"
	"sync"
	"syscall"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed all:web/dist
var webFS embed.FS

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Jakarta has no DST, so a fixed zone avoids shipping tzdata in a scratch image.
var wib = time.FixedZone("WIB", 7*3600)

type config struct {
	port, dbPath, apiToken, appUser, appPassword, sessionSecret, fxURL, goldURL, cryptoURL string // appUser/appPassword: first account only
	tgAPI, tgToken, tgChat                                                                 string // Telegram notifications; off when token/chat empty
	insecureCookie                                                                         bool   // COOKIE_SECURE=false: allow login over plain HTTP (no PWA install/push then)
	hermesURL, hermesKey, chatModels                                                       string // AI chat via Hermes; off when the URL is empty
	dailyRecap                                                                             string // DAILY_RECAP: "HH:MM" WIB for the Telegram recap, "off" to disable
}

// version is set at build time (Dockerfile: -X main.version="<commit> <date>").
var version = "dev"

type app struct {
	cfg      config
	db       *sql.DB
	hub      *hub
	ownerID  int64 // first user; API_TOKEN calls act as this user
	logins   limiter
	fxMisses sync.Map // "cur date" -> fxMiss
}

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))
	if len(os.Args) > 1 {
		os.Exit(cli(os.Args[1:]))
	}
	cfg := config{
		port:           env("PORT", "8080"),
		dbPath:         env("DB_PATH", "/data/money.db"),
		apiToken:       os.Getenv("API_TOKEN"),
		appUser:        os.Getenv("APP_USER"),
		appPassword:    os.Getenv("APP_PASSWORD"),
		sessionSecret:  os.Getenv("SESSION_SECRET"),
		insecureCookie: os.Getenv("COOKIE_SECURE") == "false",
		fxURL:          env("FX_URL", "https://api.frankfurter.dev"),
		goldURL:        env("GOLD_URL", "https://api.gold-api.com"),
		cryptoURL:      env("CRYPTO_URL", "https://indodax.com"),
		tgAPI:          env("TELEGRAM_API", "https://api.telegram.org"),
		tgToken:        os.Getenv("TELEGRAM_BOT_TOKEN"),
		tgChat:         os.Getenv("TELEGRAM_CHAT_ID"),
		hermesURL:      os.Getenv("HERMES_API_URL"),
		hermesKey:      os.Getenv("HERMES_API_KEY"),
		chatModels:     os.Getenv("CHAT_MODELS"),
		dailyRecap:     env("DAILY_RECAP", "21:00"),
	}
	if cfg.apiToken == "" || len(cfg.sessionSecret) < 32 {
		slog.Error("API_TOKEN and SESSION_SECRET (>=32 chars) are required")
		os.Exit(1)
	}
	a, err := newApp(cfg)
	if err != nil {
		slog.Error("startup", "err", err)
		os.Exit(1)
	}
	defer a.db.Close()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	srv := &http.Server{
		Addr:              ":" + cfg.port,
		Handler:           a.routes(),
		ReadHeaderTimeout: 10 * time.Second,
		BaseContext:       func(_ net.Listener) context.Context { return ctx }, // cancels SSE streams on shutdown
	}
	go a.snapshotLoop(ctx)
	go a.backupLoop(ctx)
	if cfg.dailyRecap != "off" {
		go a.recapLoop(ctx, cfg.dailyRecap)
	}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(sctx)
	}()
	slog.Info("listening", "addr", srv.Addr, "db", cfg.dbPath)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		slog.Error("server", "err", err)
		os.Exit(1)
	}
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func newApp(cfg config) (*app, error) {
	db, err := openDB(cfg.dbPath)
	if err != nil {
		return nil, err
	}
	owner, err := bootstrapUsers(db, cfg.appUser, cfg.appPassword)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &app{cfg: cfg, db: db, hub: newHub(), ownerID: owner}, nil
}

func openDB(path string) (*sql.DB, error) {
	dsn := "file:" + path + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(ON)&_pragma=synchronous(NORMAL)&_txlock=immediate"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return db, nil
}

func migrate(db *sql.DB) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (version TEXT PRIMARY KEY)`); err != nil {
		return err
	}
	entries, err := fs.ReadDir(migrationsFS, "migrations") // sorted by name
	if err != nil {
		return err
	}
	for _, e := range entries {
		var n int
		db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version = ?`, e.Name()).Scan(&n)
		if n > 0 {
			continue
		}
		body, err := migrationsFS.ReadFile("migrations/" + e.Name())
		if err != nil {
			return err
		}
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(string(body)); err != nil {
			tx.Rollback()
			return fmt.Errorf("%s: %w", e.Name(), err)
		}
		if _, err := tx.Exec(`INSERT INTO schema_migrations (version) VALUES (?)`, e.Name()); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		slog.Info("migrated", "file", e.Name())
	}
	return nil
}

func (a *app) routes() http.Handler {
	api := http.NewServeMux()
	api.HandleFunc("POST /api/transactions", a.createTx)
	api.HandleFunc("GET /api/transactions", a.listTx)
	api.HandleFunc("PATCH /api/transactions/{id}", a.patchTx)
	api.HandleFunc("POST /api/transactions/{id}/split", a.splitTx)
	api.HandleFunc("DELETE /api/transactions/{id}", a.deleteTx)
	api.HandleFunc("POST /api/source-refs/check", a.checkRefs)
	api.HandleFunc("GET /api/summary", a.summary)
	api.HandleFunc("GET /api/categories", a.listCategories)
	api.HandleFunc("POST /api/categories", a.createCategory)
	api.HandleFunc("PATCH /api/categories/{id}", a.patchCategory)
	api.HandleFunc("DELETE /api/categories/{id}", a.deleteCategory)
	api.HandleFunc("GET /api/rules", a.listRules)
	api.HandleFunc("POST /api/rules", a.createRule)
	api.HandleFunc("PATCH /api/rules/{id}", a.patchRule)
	api.HandleFunc("DELETE /api/rules/{id}", a.deleteRule)
	api.HandleFunc("GET /api/events", a.events)
	api.HandleFunc("GET /api/budget", a.budget)
	api.HandleFunc("PUT /api/budget", a.setBudget)
	api.HandleFunc("GET /api/recurring", a.listRecurring)
	api.HandleFunc("POST /api/recurring", a.createRecurring)
	api.HandleFunc("PATCH /api/recurring/{id}", a.patchRecurring)
	api.HandleFunc("DELETE /api/recurring/{id}", a.deleteRecurring)
	api.HandleFunc("POST /api/recurring/{id}/advance", a.advanceRecurring)
	api.HandleFunc("GET /api/export", a.exportSummary)
	api.HandleFunc("GET /api/export.xlsx", a.exportXLSX)
	api.HandleFunc("GET /api/assets", a.listAssets)
	api.HandleFunc("GET /api/assets/history", a.assetHistory)
	api.HandleFunc("GET /api/assets/{id}/activity", a.assetActivity)
	api.HandleFunc("POST /api/assets", a.createAsset)
	api.HandleFunc("PATCH /api/assets/{id}", a.patchAsset)
	api.HandleFunc("DELETE /api/assets/{id}", a.deleteAsset)
	api.HandleFunc("GET /api/shared", a.listShared)
	api.HandleFunc("POST /api/shared", a.createShared)
	api.HandleFunc("POST /api/shared/{id}/members", a.addMember)
	api.HandleFunc("DELETE /api/shared/{id}/members/{uid}", a.removeMember)
	api.HandleFunc("POST /api/shared/{id}/leave", a.leaveShared)
	api.HandleFunc("DELETE /api/shared/{id}", a.deleteShared)
	api.HandleFunc("POST /api/orders", a.createOrder)
	api.HandleFunc("PATCH /api/orders/{ref}", a.patchOrder)
	api.HandleFunc("GET /api/chat", a.getChat)
	api.HandleFunc("POST /api/chat", a.postChat)
	api.HandleFunc("GET /api/chat/{id}", a.getChatSession)
	api.HandleFunc("DELETE /api/chat/{id}", a.deleteChatSession)
	api.HandleFunc("POST /api/insight", a.postInsight)
	api.HandleFunc("POST /api/budget/suggest", a.postBudgetSuggest)
	api.HandleFunc("POST /api/receipt", a.postReceipt)
	api.HandleFunc("GET /api/recap", a.getRecap)
	api.HandleFunc("POST /api/recap/send", a.postRecapSend)
	api.HandleFunc("GET /api/push", a.getPush)
	api.HandleFunc("POST /api/push", a.postPush)
	api.HandleFunc("DELETE /api/push", a.deletePush)
	api.HandleFunc("POST /api/push/test", a.postPushTest)
	api.HandleFunc("GET /api/me", a.getMe)
	api.HandleFunc("PUT /api/me/telegram", a.setTelegram)
	api.HandleFunc("PUT /api/me/password", a.changePassword)
	api.HandleFunc("GET /api/sessions", a.listSessions)
	api.HandleFunc("DELETE /api/sessions/{id}", a.deleteSession)
	api.HandleFunc("POST /api/sessions/revoke", a.revokeSessions)
	api.HandleFunc("GET /api/fx", func(w http.ResponseWriter, r *http.Request) {
		c, ok := normCurrency(r.URL.Query().Get("currency"))
		if !ok {
			writeErr(w, http.StatusBadRequest, "currency must be a 3-letter ISO code or coin symbol")
			return
		}
		var rate float64
		var err error
		if at := r.URL.Query().Get("at"); at != "" { // a coin's price at that moment (RFC3339)
			ts, perr := time.Parse(time.RFC3339, at)
			if perr != nil {
				writeErr(w, http.StatusBadRequest, "at must be RFC3339")
				return
			}
			rate, err = a.cryptoPriceAt(r.Context(), c, ts)
		} else {
			rate, err = a.idrRate(r.Context(), c, r.URL.Query().Get("date"))
		}
		if err != nil {
			writeErr(w, http.StatusBadGateway, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"currency": c, "idr": rate})
	})

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })
	mux.HandleFunc("POST /api/login", a.login)
	mux.HandleFunc("POST /api/logout", a.logout)
	mux.Handle("/api/", a.auth(api))
	mux.Handle("/", spa())
	return mux
}

// spa serves the embedded PWA, falling back to index.html for client-side routes.
func spa() http.Handler {
	mime.AddExtensionType(".webmanifest", "application/manifest+json")
	dist, _ := fs.Sub(webFS, "web/dist")
	files := http.FileServerFS(dist)
	gz := gzipText(dist)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if strings.HasPrefix(p, "assets/") { // content-hashed by Vite
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache") // index.html, sw.js, manifest must revalidate
		}
		name := p
		if p == "" {
			name = "index.html"
		} else if _, err := fs.Stat(dist, p); err != nil {
			name = "index.html"
		}
		w.Header().Add("Vary", "Accept-Encoding")
		// p == "index.html" falls through: FileServer redirects /index.html to /
		if b, ok := gz[name]; ok && p != "index.html" && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			w.Header().Set("Content-Encoding", "gzip")
			w.Header().Set("Content-Type", mime.TypeByExtension(path.Ext(name)))
			http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(b))
			return
		}
		if name != p {
			http.ServeFileFS(w, r, dist, name)
			return
		}
		files.ServeHTTP(w, r)
	})
}

// gzipText compresses the embedded text assets once at startup (~70% smaller JS/CSS on the wire).
func gzipText(dist fs.FS) map[string][]byte {
	out := map[string][]byte{}
	fs.WalkDir(dist, ".", func(p string, d fs.DirEntry, err error) error {
		switch path.Ext(p) {
		case ".js", ".css", ".html", ".webmanifest", ".svg":
		default:
			return err
		}
		b, err := fs.ReadFile(dist, p)
		if err != nil {
			return err
		}
		var buf bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
		zw.Write(b)
		zw.Close()
		out[p] = buf.Bytes()
		return nil
	})
	return out
}
