//go:build !glama

package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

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
