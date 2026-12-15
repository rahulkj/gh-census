package main

import (
	"bufio"
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
)

// Release-download daily tracking: snapshot per-asset cumulative counts on
// every run and diff consecutive snapshots (GitHub has no historical daily API).

type SnapshotAsset struct {
	Repo      string `json:"repo"`
	Tag       string `json:"tag"`
	Asset     string `json:"asset"`
	AssetID   int64  `json:"asset_id"`
	Downloads int    `json:"downloads"`
	CreatedAt string `json:"created_at"`
}

type Snapshot struct {
	CapturedAt string          `json:"captured_at"`
	Assets     []SnapshotAsset `json:"assets"`
}

type DailyTotal struct {
	Date      string `json:"date"`
	Downloads int    `json:"downloads"`
}

type ReleaseHist struct {
	SnapshotCount    int          `json:"snapshot_count"`
	BaselineAt       string       `json:"baseline_at"`
	LastSnapshotAt   string       `json:"last_snapshot_at"`
	IntervalCount    int          `json:"interval_count"`
	TrackedDownloads int          `json:"tracked_downloads"`
	DailyTotals      []DailyTotal `json:"daily_totals"`
	UnknownAssets    int          `json:"unknown_assets"`
	DroppedAssets    int          `json:"dropped_assets"`
	Anomalies        int          `json:"anomalies"`
}

func writeReleaseHistory(out string, records []*RepoRecord, generatedAt string) ReleaseHist {
	var assets []SnapshotAsset
	for _, r := range records {
		for _, rel := range r.Releases.List {
			for _, a := range rel.AssetsDetail {
				assets = append(assets, SnapshotAsset{
					Repo: r.FullName, Tag: rel.Tag, Asset: a.Name,
					AssetID: a.ID, Downloads: a.DownloadCount, CreatedAt: a.CreatedAt,
				})
			}
		}
	}
	if assets == nil {
		assets = []SnapshotAsset{}
	}
	snap := Snapshot{CapturedAt: generatedAt, Assets: assets}

	path := filepath.Join(out, "release_snapshots.jsonl")
	var snaps []Snapshot
	if f, err := os.Open(path); err == nil {
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 1024*1024), 1024*1024)
		for sc.Scan() {
			line := sc.Bytes()
			if len(line) == 0 {
				continue
			}
			var s Snapshot
			if json.Unmarshal(line, &s) == nil {
				snaps = append(snaps, s)
			}
		}
		f.Close()
	}
	kept := snaps[:0]
	for _, s := range snaps {
		if s.CapturedAt != generatedAt {
			kept = append(kept, s)
		}
	}
	snaps = append(kept, snap)
	sort.Slice(snaps, func(i, j int) bool { return snaps[i].CapturedAt < snaps[j].CapturedAt })

	var buf []byte
	for _, s := range snaps {
		b, _ := json.Marshal(s)
		buf = append(buf, b...)
		buf = append(buf, '\n')
	}
	_ = os.WriteFile(path, buf, 0o644)

	keyOf := func(a SnapshotAsset) string { return a.Repo + "\x1f" + a.Tag + "\x1f" + a.Asset }
	type dayRepo struct{ date, repo string }
	type slot struct {
		delta      int
		start, end string
	}
	dailyRepo := map[dayRepo]*slot{}
	byDate := map[string]int{}
	type assetRow struct {
		date, repo, tag, asset string
		delta                  int
		start, end             string
	}
	var assetRows []assetRow
	unknown, dropped, anomalies := 0, 0, 0

	for i := 1; i < len(snaps); i++ {
		prev, curr := snaps[i-1], snaps[i]
		prevMap := map[string]SnapshotAsset{}
		for _, a := range prev.Assets {
			prevMap[keyOf(a)] = a
		}
		currKeys := map[string]bool{}
		for _, a := range curr.Assets {
			k := keyOf(a)
			currKeys[k] = true
			var d int
			if p, ok := prevMap[k]; ok {
				d = a.Downloads - p.Downloads
				if d < 0 { // asset replaced/reset: treat current count as new downloads
					d = a.Downloads
					anomalies++
				}
			} else if a.CreatedAt != "" && a.CreatedAt > prev.CapturedAt {
				d = a.Downloads // asset appeared after previous snapshot
			} else {
				unknown++
				continue
			}
			if d == 0 {
				continue
			}
			day := curr.CapturedAt[:10]
			kr := dayRepo{day, a.Repo}
			s, ok := dailyRepo[kr]
			if !ok {
				s = &slot{start: prev.CapturedAt, end: curr.CapturedAt}
				dailyRepo[kr] = s
			}
			s.delta += d
			if prev.CapturedAt < s.start {
				s.start = prev.CapturedAt
			}
			if curr.CapturedAt > s.end {
				s.end = curr.CapturedAt
			}
			byDate[day] += d
			assetRows = append(assetRows, assetRow{day, a.Repo, a.Tag, a.Asset, d, prev.CapturedAt, curr.CapturedAt})
		}
		for k := range prevMap {
			if !currKeys[k] {
				dropped++
			}
		}
	}

	// release_downloads_daily.csv
	if f, err := os.Create(filepath.Join(out, "release_downloads_daily.csv")); err == nil {
		w := csv.NewWriter(f)
		_ = w.Write([]string{"date", "repo", "downloads_delta", "interval_start", "interval_end"})
		keys := make([]dayRepo, 0, len(dailyRepo))
		for k := range dailyRepo {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool {
			if keys[i].date != keys[j].date {
				return keys[i].date < keys[j].date
			}
			return keys[i].repo < keys[j].repo
		})
		for _, k := range keys {
			s := dailyRepo[k]
			_ = w.Write([]string{k.date, k.repo, itoa(s.delta), s.start, s.end})
		}
		w.Flush()
		f.Close()
	}
	// release_asset_downloads_daily.csv
	if f, err := os.Create(filepath.Join(out, "release_asset_downloads_daily.csv")); err == nil {
		w := csv.NewWriter(f)
		_ = w.Write([]string{"date", "repo", "tag", "asset", "downloads_delta", "interval_start", "interval_end"})
		sort.Slice(assetRows, func(i, j int) bool {
			a, b := assetRows[i], assetRows[j]
			if a.date != b.date {
				return a.date < b.date
			}
			if a.repo != b.repo {
				return a.repo < b.repo
			}
			if a.tag != b.tag {
				return a.tag < b.tag
			}
			return a.asset < b.asset
		})
		for _, r := range assetRows {
			_ = w.Write([]string{r.date, r.repo, r.tag, r.asset, itoa(r.delta), r.start, r.end})
		}
		w.Flush()
		f.Close()
	}

	dates := make([]string, 0, len(byDate))
	for d := range byDate {
		dates = append(dates, d)
	}
	sort.Strings(dates)
	dailyTotals := []DailyTotal{}
	tracked := 0
	for _, d := range dates {
		dailyTotals = append(dailyTotals, DailyTotal{d, byDate[d]})
		tracked += byDate[d]
	}
	hist := ReleaseHist{
		SnapshotCount: len(snaps), IntervalCount: len(snaps) - 1,
		TrackedDownloads: tracked, DailyTotals: dailyTotals,
		UnknownAssets: unknown, DroppedAssets: dropped, Anomalies: anomalies,
	}
	if len(snaps) > 0 {
		hist.BaselineAt = snaps[0].CapturedAt
		hist.LastSnapshotAt = snaps[len(snaps)-1].CapturedAt
	}
	if hist.IntervalCount < 0 {
		hist.IntervalCount = 0
	}
	return hist
}
