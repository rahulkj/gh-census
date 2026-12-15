package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

func itoa(n int) string { return strconv.Itoa(n) }

// commas formats an int with thousands separators (7099 -> "7,099").
func commas(n int) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := strconv.Itoa(n)
	var parts []string
	for len(s) > 3 {
		parts = append([]string{s[len(s)-3:]}, parts...)
		s = s[:len(s)-3]
	}
	parts = append([]string{s}, parts...)
	out := strings.Join(parts, ",")
	if neg {
		return "-" + out
	}
	return out
}

func pyBool(b bool) string {
	if b {
		return "True"
	}
	return "False"
}

type DailyAgg struct {
	Date          string `json:"date"`
	Views         int    `json:"views"`
	ViewsUniques  int    `json:"views_uniques"`
	Clones        int    `json:"clones"`
	ClonesUniques int    `json:"clones_uniques"`
}

type Aggregates struct {
	Owner                    string      `json:"owner"`
	GeneratedAt              string      `json:"generated_at"`
	RepoCount                int         `json:"repo_count"`
	AnalysedPublicCount      int         `json:"analysed_public_count"`
	AnalysedPrivateCount     int         `json:"analysed_private_count"`
	TotalStars               int         `json:"total_stars"`
	TotalForks               int         `json:"total_forks"`
	TotalViews14d            int         `json:"total_views_14d"`
	TotalViewsUniques14dSum  int         `json:"total_views_uniques_14d_sum"`
	TotalClones14d           int         `json:"total_clones_14d"`
	TotalClonesUniques14dSum int         `json:"total_clones_uniques_14d_sum"`
	TotalReleaseDownloads    int         `json:"total_release_downloads"`
	ReposWithClones14d       int         `json:"repos_with_clones_14d"`
	ReposWithViews14d        int         `json:"repos_with_views_14d"`
	ReposWithReleases        int         `json:"repos_with_releases"`
	ReposWithDownloads       int         `json:"repos_with_downloads"`
	PackageCount             int         `json:"package_count"`
	TotalPackageDownloads    int         `json:"total_package_downloads"`
	TrafficWindow            []string    `json:"traffic_window"`
	DailyTotals              []DailyAgg  `json:"daily_totals"`
	ReleaseTracking          ReleaseHist `json:"release_tracking"`
	OwnerType                string      `json:"owner_type"`
	PackageSource            string      `json:"package_source"`
	ListedRepoCount          int         `json:"listed_repo_count"`
	PublicRepoCount          int         `json:"public_repo_count"`
	PrivateRepoCount         int         `json:"private_repo_count"`
	ArchivedExcludedCount    int         `json:"archived_excluded_count"`
	IncludeArchived          bool        `json:"include_archived"`
	IncludePrivate           bool        `json:"include_private"`
	ArchiveOldRequested      bool        `json:"archive_old_requested"`
	ArchiveDryRun            bool        `json:"archive_dry_run"`
	ArchivedNowCount         int         `json:"archived_now_count"`
}

func aggregate(records []*RepoRecord, packages []PackageOut, owner, generatedAt string) *Aggregates {
	daily := map[string]*DailyAgg{}
	ensure := func(date string) *DailyAgg {
		d, ok := daily[date]
		if !ok {
			d = &DailyAgg{Date: date}
			daily[date] = d
		}
		return d
	}
	agg := &Aggregates{Owner: owner, GeneratedAt: generatedAt, RepoCount: len(records), TrafficWindow: []string{}, DailyTotals: []DailyAgg{}}
	for _, p := range packages {
		if p.TotalDownloads != nil {
			agg.TotalPackageDownloads += *p.TotalDownloads
		}
	}
	agg.PackageCount = len(packages)
	for _, r := range records {
		if r.Private {
			agg.AnalysedPrivateCount++
		} else {
			agg.AnalysedPublicCount++
		}
		agg.TotalStars += r.Stars
		agg.TotalForks += r.Forks
		agg.TotalViews14d += r.Views.Count
		agg.TotalViewsUniques14dSum += r.Views.Uniques
		agg.TotalClones14d += r.Clones.Count
		agg.TotalClonesUniques14dSum += r.Clones.Uniques
		agg.TotalReleaseDownloads += r.Releases.TotalDownloads
		if r.Clones.Count > 0 {
			agg.ReposWithClones14d++
		}
		if r.Views.Count > 0 {
			agg.ReposWithViews14d++
		}
		if r.Releases.Count > 0 {
			agg.ReposWithReleases++
		}
		if r.Releases.TotalDownloads > 0 {
			agg.ReposWithDownloads++
		}
		for _, d := range r.Views.Daily {
			day := ensure(d.Timestamp[:10])
			day.Views += d.Count
			day.ViewsUniques += d.Uniques
		}
		for _, d := range r.Clones.Daily {
			day := ensure(d.Timestamp[:10])
			day.Clones += d.Count
			day.ClonesUniques += d.Uniques
		}
	}
	dates := make([]string, 0, len(daily))
	for d := range daily {
		dates = append(dates, d)
	}
	sort.Strings(dates)
	agg.TrafficWindow = dates
	for _, d := range dates {
		agg.DailyTotals = append(agg.DailyTotals, *daily[d])
	}
	return agg
}

func writeOutputs(out string, records []*RepoRecord, packages []PackageOut, agg *Aggregates, payload map[string]any, pkgSource, pkgNote string, relHist ReleaseHist) {
	writeJSON := func(name string, v any) {
		b, _ := json.MarshalIndent(v, "", "  ")
		_ = os.WriteFile(filepath.Join(out, name), append(b, '\n'), 0o644)
	}
	writeJSON("insights.json", payload)
	writeCSVFile(filepath.Join(out, "repos.csv"),
		[]string{"repo", "visibility", "url", "description", "language", "license", "stars", "forks", "watchers", "open_issues", "archived", "fork", "created_at", "pushed_at", "views_14d", "views_uniques_14d", "clones_14d", "clones_uniques_14d", "releases", "release_assets", "release_downloads_total", "latest_release", "latest_release_at", "top_asset", "top_asset_downloads"},
		func(w *csv.Writer) {
			sorted := append([]*RepoRecord{}, records...)
			sort.Slice(sorted, func(i, j int) bool { return sorted[i].Name < sorted[j].Name })
			for _, r := range sorted {
				topName, topDL := "", ""
				if r.Releases.TopAsset != nil {
					topName = r.Releases.TopAsset.Name
					topDL = itoa(r.Releases.TopAsset.DownloadCount)
				}
				vis := "public"
				if r.Private {
					vis = "private"
				}
				_ = w.Write([]string{r.FullName, vis, r.HTMLURL, r.Description, r.Language, r.License,
					itoa(r.Stars), itoa(r.Forks), itoa(r.Watchers), itoa(r.OpenIssues), pyBool(r.Archived), pyBool(r.IsFork),
					r.CreatedAt, r.PushedAt, itoa(r.Views.Count), itoa(r.Views.Uniques),
					itoa(r.Clones.Count), itoa(r.Clones.Uniques), itoa(r.Releases.Count), itoa(r.Releases.AssetCount),
					itoa(r.Releases.TotalDownloads), r.Releases.LatestTag, r.Releases.LatestPublishedAt, topName, topDL})
			}
		})
	writeCSVFile(filepath.Join(out, "traffic_daily.csv"),
		[]string{"repo", "date", "views", "views_uniques", "clones", "clones_uniques"},
		func(w *csv.Writer) {
			for _, r := range records {
				v := map[string]TrafficDay{}
				c := map[string]TrafficDay{}
				daySet := map[string]bool{}
				for _, d := range r.Views.Daily {
					v[d.Timestamp[:10]] = d
					daySet[d.Timestamp[:10]] = true
				}
				for _, d := range r.Clones.Daily {
					c[d.Timestamp[:10]] = d
					daySet[d.Timestamp[:10]] = true
				}
				days := make([]string, 0, len(daySet))
				for d := range daySet {
					days = append(days, d)
				}
				sort.Strings(days)
				for _, day := range days {
					_ = w.Write([]string{r.FullName, day, itoa(v[day].Count), itoa(v[day].Uniques), itoa(c[day].Count), itoa(c[day].Uniques)})
				}
			}
		})
	writeCSVFile(filepath.Join(out, "releases.csv"),
		[]string{"repo", "tag", "name", "published_at", "draft", "prerelease", "assets", "downloads", "url"},
		func(w *csv.Writer) {
			for _, r := range records {
				for _, rel := range r.Releases.List {
					_ = w.Write([]string{r.FullName, rel.Tag, rel.Name, rel.PublishedAt, pyBool(rel.IsDraft), pyBool(rel.IsPrerelease), itoa(rel.Assets), itoa(rel.Downloads), rel.HTMLURL})
				}
			}
		})
	writeCSVFile(filepath.Join(out, "packages.csv"),
		[]string{"package", "type", "visibility", "version", "downloads", "created_at", "updated_at", "package_page_total_downloads", "url"},
		func(w *csv.Writer) {
			for _, p := range packages {
				total := ""
				if p.TotalDownloads != nil {
					total = itoa(*p.TotalDownloads)
				}
				if len(p.Versions) > 0 {
					for _, v := range p.Versions {
						dl := ""
						if v.Downloads != nil {
							dl = itoa(*v.Downloads)
						}
						_ = w.Write([]string{p.Name, p.Type, p.Visibility, v.Version, dl, v.CreatedAt, v.UpdatedAt, total, p.HTMLURL})
					}
				} else {
					_ = w.Write([]string{p.Name, p.Type, p.Visibility, "", total, "", "", total, p.HTMLURL})
				}
			}
		})
	_ = os.WriteFile(filepath.Join(out, "report.html"), []byte(buildHTML(agg, records, packages, pkgSource, pkgNote, relHist)), 0o644)
	_ = os.WriteFile(filepath.Join(out, "REPORT.md"), []byte(buildMD(agg, records, packages, pkgSource, relHist)), 0o644)
}

func writeCSVFile(path string, header []string, fill func(*csv.Writer)) {
	f, err := os.Create(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: %v\n", err)
		return
	}
	defer f.Close()
	w := csv.NewWriter(f)
	_ = w.Write(header)
	fill(w)
	w.Flush()
}
