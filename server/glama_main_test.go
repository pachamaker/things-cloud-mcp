//go:build glama

package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
)

func TestOfflineCloudRejectsNetwork(t *testing.T) {
	c := &offlineCloud{}
	for _, url := range []string{"https://cloud.culturedcode.com", "https://things.invalid.example", "http://things.invalid", "http://127.0.0.1", "https://things.invalid:443"} {
		req, err := http.NewRequest(http.MethodGet, url+"/version/1/account/demo", nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.RoundTrip(req); err == nil {
			t.Fatalf("accepted %s", url)
		}
	}
}

func TestOfflineRegistryMatchesHTTP(t *testing.T) {
	var out bytes.Buffer
	in := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}
`)
	if err := serveDemo(in, &out); err != nil {
		t.Fatal(err)
	}
	var response struct {
		Result struct{ Tools []struct{ Name string } }
	}
	if err := json.Unmarshal(out.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range response.Result.Tools {
		names = append(names, tool.Name)
	}
	want := listToolNames(t, true)
	slices.Sort(names)
	slices.Sort(want)
	if !slices.Equal(names, want) {
		t.Fatalf("stdio tools %v differ from HTTP %v", names, want)
	}
}
