package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestArchiveCandidates(t *testing.T) {
	ref, _ := time.Parse("2006-01-02", "2026-12-14")
	records := []*RepoRecord{
		{Name: "old", FullName: "o/old", PushedAt: "2020-01-01T00:00:00Z"},
		{Name: "stale", FullName: "o/stale", PushedAt: "2025-01-01T00:00:00Z"},
		{Name: "recent", FullName: "o/recent", PushedAt: "2026-12-01T00:00:00Z"},
		{Name: "already", FullName: "o/already", PushedAt: "2019-01-01T00:00:00Z", Archived: true},
	}
	got := archiveCandidates(records, ref)
	if len(got) != 1 || got[0].Name != "old" {
		t.Fatalf("candidates = %v, want only [old]", got)
	}
}

func TestArchiveRepo(t *testing.T) {
	patches := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/owner/demo" {
			http.NotFound(w, r)
			return
		}
		switch r.Method {
		case http.MethodGet:
			_ = json.NewEncoder(w).Encode(map[string]any{"archived": false, "private": true})
		case http.MethodPatch:
			patches++
			var body map[string]bool
			_ = json.NewDecoder(r.Body).Decode(&body)
			if !body["archived"] {
				t.Errorf("PATCH body = %v, want archived=true", body)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"archived": true})
		}
	}))
	defer srv.Close()
	old := apiBase
	apiBase = srv.URL
	defer func() { apiBase = old }()

	c := &Client{token: "test", http: srv.Client()}
	ok, detail := c.archiveRepo("owner/demo")
	if !ok || patches != 1 {
		t.Fatalf("archiveRepo ok=%v detail=%q patches=%d, want ok with 1 PATCH", ok, detail, patches)
	}
}
