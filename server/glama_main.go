//go:build glama

package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"

	"github.com/mark3labs/mcp-go/server"
)

const sandboxHost = "things.invalid"

type offlineCloud struct{ syntheticHistory }

func (c *offlineCloud) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Body != nil {
		defer req.Body.Close()
	}
	if req.URL.Scheme != "https" || req.URL.Host != sandboxHost {
		return nil, errors.New("offline sandbox refuses network access")
	}
	return c.respond(req)
}

func main() {
	if err := runOffline(); err != nil {
		log.Fatal(err)
	}
}

func runOffline() error {
	// The SDK uses the default HTTP transport. Never delegate even loopback requests.
	cloud := &offlineCloud{}
	http.DefaultTransport = cloud
	cloud.slots = []map[string]json.RawMessage{{
		generateUUID(): json.RawMessage(`{"t":0,"e":"Task6","p":{"tp":1,"tt":"Demo project","st":1,"ss":0,"rt":[],"rr":null,"tg":[],"ar":[],"pr":[]}}`),
	}}
	dir, err := os.MkdirTemp("", "things-demo-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	closeMirror, err := connectThingsAt("https://"+sandboxHost, "demo@example.invalid", "synthetic", dir)
	if err != nil {
		return err
	}
	defer closeMirror()
	return serveDemo(os.Stdin, os.Stdout)
}

func serveDemo(in io.Reader, out io.Writer) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := server.NewStdioServer(newMCPServer(true, "Things Cloud (offline demo, synthetic data only)"))
	return s.Listen(withAccess(ctx, access{write: true}), in, out)
}
