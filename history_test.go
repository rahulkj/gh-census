package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testRecords(assets []Asset) []*RepoRecord {
	return []*RepoRecord{{
		FullName: "owner/demo",
		Releases: ReleasesOut{List: []ReleaseOut{{
			Tag: "v1", AssetsDetail: assets,
		}}},
	}}
}

func asset(name string, dl int, created string) Asset {
	return Asset{Name: name, DownloadCount: dl, CreatedAt: created, UpdatedAt: created}
}

func TestReleaseHistoryDailyDeltas(t *testing.T) {
	out := t.TempDir()
	created := "2026-01-01T00:00:00Z"
	h1 := writeReleaseHistory(out, testRecords([]Asset{
		asset("app.bin", 10, created), asset("old.bin", 5, created),
	}), "2026-12-14T00:00:00Z")
	if h1.SnapshotCount != 1 || h1.IntervalCount != 0 || len(h1.DailyTotals) != 0 {
		t.Fatalf("baseline: %+v", h1)
	}
	// app +7; new.bin created after baseline +3; mystery.bin pre-existing
	// unseen asset (99) must be excluded as unattributable.
	h2 := writeReleaseHistory(out, testRecords([]Asset{
		asset("app.bin", 17, created), asset("old.bin", 5, created),
		asset("new.bin", 3, "2026-12-14T12:00:00Z"), asset("mystery.bin", 99, created),
	}), "2026-12-15T00:00:00Z")
	if h2.SnapshotCount != 2 || h2.TrackedDownloads != 10 || h2.UnknownAssets != 1 {
		t.Fatalf("second snapshot: %+v", h2)
	}
	if len(h2.DailyTotals) != 1 || h2.DailyTotals[0].Date != "2026-12-15" || h2.DailyTotals[0].Downloads != 10 {
		t.Fatalf("daily totals: %+v", h2.DailyTotals)
	}
	b, err := os.ReadFile(filepath.Join(out, "release_downloads_daily.csv"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "2026-12-15,owner/demo,10,") {
		t.Fatalf("daily csv:\n%s", b)
	}
	if _, err := os.Stat(filepath.Join(out, "release_snapshots.jsonl")); err != nil {
		t.Fatal(err)
	}
}
