//go:build e2e

package main

import (
	"encoding/json"
	"testing"
)

func TestSandboxReadInbox(t *testing.T) {
	h := startSandboxHarness(t, harnessReadOnly)
	raw := h.mustCall(t, "things_list_inbox", map[string]any{"limit": 5})
	var page struct {
		Items    []json.RawMessage `json:"items"`
		Returned int               `json:"returned"`
		Total    int               `json:"total"`
	}
	if json.Unmarshal([]byte(raw), &page) != nil || page.Items == nil ||
		page.Returned != len(page.Items) || page.Returned > 5 || page.Total < page.Returned {
		t.Fatal("unexpected Inbox page")
	}
	if h.cloud.stats().CommitPosts != 0 {
		t.Fatal("read-only Inbox run attempted a Things Cloud commit")
	}
	t.Logf("INBOX_OK returned=%d total=%d commits=0", page.Returned, page.Total)
}
