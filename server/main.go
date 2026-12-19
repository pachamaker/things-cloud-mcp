package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	things "github.com/arthursoares/things-cloud-sdk"
	"github.com/arthursoares/things-cloud-sdk/sync"
)

// version is set at build time: go build -ldflags "-X main.version=v2.0.0" (KI-16).
var version = "dev"

var (
	client   *things.Client
	mirrorDB *mirrorFile
	mirror   *syncGate
	history  *things.History
)

type shutdownServer interface {
	ListenAndServe() error
	Shutdown(context.Context) error
}

const shutdownTimeout = 10 * time.Second

const (
	defaultPort    = "8080"
	defaultDataDir = "/data"
	// syncDBFile differs from the embedded SDK's things.db (schema v4):
	// upstream migrate() treats v4 as newer than its own v2 and would skip its
	// migrations on that file (spike report B5). The cache is disposable.
	syncDBFile = "things-upstream.db"
)

func syncDBPath(dataDir string) string {
	if dataDir == "" {
		dataDir = defaultDataDir
	}
	return filepath.Join(dataDir, syncDBFile)
}

func jsonResponse(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(data)
}

func jsonError(w http.ResponseWriter, msg string, code int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func writesEnabled(raw string) (bool, error) {
	return parseSwitch("ENABLE_WRITES", raw)
}

// newRouter serves authenticated MCP and the public health check and OAuth metadata.
func newRouter(g gate, writes bool) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			jsonError(w, "not found", 404)
			return
		}
		jsonResponse(w, map[string]string{"service": "things-cloud-api", "status": "ok", "version": version})
	})
	g.registerPublic(mux)
	mux.Handle("/mcp", g.protect(limitMCPBody(newMCPHandler(writes))))
	return mux
}

// newThingsClient never sets Client.Debug: upstream dumps whole requests,
// including "Authorization: Password <plaintext>", and offers no redaction
// hook (spike report B7, KI-09).
func newThingsClient(endpoint, username, password string) *things.Client {
	return things.New(endpoint, username, password)
}

// connectThings sets the package globals the handlers use (KI-17): the
// client, the mirror under dataDir, synced onto the account's current history
// (rebuilt first if it follows another one, KI-28), and the write history. The
// sandbox e2e harness starts the server through it too.
func connectThings(username, password, dataDir string) (closeMirror func() error, err error) {
	return connectThingsAt(things.APIEndpoint, username, password, dataDir)
}

func connectThingsAt(endpoint, username, password, dataDir string) (closeMirror func() error, err error) {
	client = newThingsClient(endpoint, username, password)

	dbPath := syncDBPath(dataDir)
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
		return nil, fmt.Errorf("failed to create data directory: %w", err)
	}
	log.Printf("Sync database: %s", dbPath)

	file, err := openMirrorFile(dbPath, client)
	if err != nil {
		return nil, fmt.Errorf("failed to open sync database: %w", err)
	}
	guard := newHistoryGuard(file, client)
	if err := guard.resync(); err != nil {
		file.Close()
		return nil, err
	}
	mirrorDB = file
	mirror = newSyncGate(file, time.Now)
	mirror.guard = guard
	mirror.lastCheck = time.Now()
	log.Println("History ready for writes")
	return file.Close, nil
}

// mirrorState is the read side of the current mirror.
func mirrorState() *sync.State {
	return mirrorDB.State()
}

func runInitialSync(s changeSyncer) error {
	log.Println("Performing initial sync...")
	changes, err := s.Sync()
	logSkippedItems(changes)
	if err != nil {
		return fmt.Errorf("initial sync failed: %w", redactRequestURL(err))
	}
	log.Printf("Initial sync complete: %d changes", len(changes))
	return nil
}

func serveWithGracefulShutdown(ctx context.Context, srv shutdownServer, timeout time.Duration) error {
	serverStopped := make(chan struct{})
	shutdownErrCh := make(chan error, 1)

	go func() {
		select {
		case <-ctx.Done():
			shutdownCtx, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()
			shutdownErrCh <- srv.Shutdown(shutdownCtx)
		case <-serverStopped:
		}
	}()

	err := srv.ListenAndServe()
	close(serverStopped)

	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}

	select {
	case shutdownErr := <-shutdownErrCh:
		if shutdownErr != nil && !errors.Is(shutdownErr, http.ErrServerClosed) {
			log.Printf("graceful shutdown failed: %v", shutdownErr)
		}
	case <-ctx.Done():
		shutdownErr := <-shutdownErrCh
		if shutdownErr != nil && !errors.Is(shutdownErr, http.ErrServerClosed) {
			log.Printf("graceful shutdown failed: %v", shutdownErr)
		}
	default:
	}

	return nil
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		if err := runHealthcheck(os.Getenv, &http.Client{Timeout: healthcheckTimeout}); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	authCfg, err := loadAuthConfig(os.Getenv)
	if err != nil {
		log.Fatal(err)
	}

	username := os.Getenv("THINGS_USERNAME")
	password := os.Getenv("THINGS_PASSWORD")
	if username == "" || password == "" {
		log.Fatal("THINGS_USERNAME and THINGS_PASSWORD must be set")
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = defaultPort
	}

	writes, err := writesEnabled(os.Getenv("ENABLE_WRITES"))
	if err != nil {
		log.Fatal(err)
	}
	if writes {
		log.Println("Writes enabled (ENABLE_WRITES=true)")
	} else {
		log.Println("Read-only: write tools are off; set ENABLE_WRITES=true to enable them")
	}

	tz := os.Getenv("THINGS_TIMEZONE")
	if ownerZone, err = ownerTimezone(tz); err != nil {
		log.Fatal(err)
	}
	if tz == "" {
		log.Println("THINGS_TIMEZONE is not set: \"today\" is the UTC day; set the owner's IANA zone, e.g. Europe/Moscow (ADR-0003)")
	}
	log.Printf("Timezone %s, today is %s", ownerZone, ownerToday())

	closeMirror, err := connectThings(username, password, os.Getenv("DATA_DIR"))
	if err != nil {
		log.Fatal(err)
	}
	defer closeMirror()

	shutdownCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var g gate
	if authCfg.LocalOnly {
		log.Println("Auth: WARNING: no authentication (INSECURE_NO_AUTH_LOCAL_ONLY=true); listening on 127.0.0.1 only")
		g = localGate{}
	} else {
		og, err := newOAuthGate(authCfg.OAuth, writes, newAuthHTTPClient(), time.Now)
		if err != nil {
			log.Fatal(err)
		}
		log.Printf("Auth: OAuth access tokens for %s from %s", authCfg.OAuth.Resource, authCfg.OAuth.Issuer)
		og.warmUp(shutdownCtx)
		g = og
	}

	server := &http.Server{ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute, Addr: listenAddr(authCfg, port), Handler: newRouter(g, writes)}

	log.Printf("Starting server %s on %s", version, server.Addr)
	if err := serveWithGracefulShutdown(shutdownCtx, server, shutdownTimeout); err != nil {
		log.Fatal(err)
	}
}

// Bound the JSON message before mcp-go decodes it. Keep the response stream
// unbuffered and free of a server-wide write deadline.
func limitMCPBody(next http.Handler) http.Handler {
	const maxBytes = 1 << 20
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			if r.ContentLength > maxBytes {
				jsonError(w, "MCP request exceeds 1 MiB", http.StatusRequestEntityTooLarge)
				return
			}
			body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBytes))
			if err != nil {
				var limit *http.MaxBytesError
				if errors.As(err, &limit) {
					jsonError(w, "MCP request exceeds 1 MiB", http.StatusRequestEntityTooLarge)
				} else {
					jsonError(w, "cannot read MCP request", http.StatusBadRequest)
				}
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
		}
		next.ServeHTTP(w, r)
	})
}
