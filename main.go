// gh-census: GitHub Insights for any user or organization — traffic,
// clones, release downloads (lifetime + daily snapshot tracking) and
// package pulls, rendered as CSV/JSON/Markdown/HTML reports.
//
// Usage: gh-census --owner <user> | --org <org>
// (or $GH_ANALYSIS_OWNER / $GITHUB_OWNER). Token from
// $GITHUB_TOKEN/$GH_TOKEN, else `gh auth token` if gh is installed.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// var (not const) so tests can point the client at a local server.
var apiBase = "https://api.github.com"

// version is stamped at release time via
// -ldflags "-X main.version=vX.Y.Z" (defaults to "dev" for local builds).
var version = "dev"

var packageTypes = []string{"container", "npm", "maven", "nuget", "rubygems"}

// ---------- API types ----------

type License struct {
	SPDXID string `json:"spdx_id"`
}

type RepoList struct {
	Name            string   `json:"name"`
	FullName        string   `json:"full_name"`
	HTMLURL         string   `json:"html_url"`
	Description     string   `json:"description"`
	Language        string   `json:"language"`
	License         *License `json:"license"`
	StargazersCount int      `json:"stargazers_count"`
	ForksCount      int      `json:"forks_count"`
	WatchersCount   int      `json:"watchers_count"`
	OpenIssuesCount int      `json:"open_issues_count"`
	Size            int      `json:"size"`
	Archived        bool     `json:"archived"`
	Fork            bool     `json:"fork"`
	Private         bool     `json:"private"`
	CreatedAt       string   `json:"created_at"`
	PushedAt        string   `json:"pushed_at"`
	Topics          []string `json:"topics"`
}

type TrafficDay struct {
	Timestamp string `json:"timestamp"`
	Count     int    `json:"count"`
	Uniques   int    `json:"uniques"`
}

type trafficResp struct {
	Count   int          `json:"count"`
	Uniques int          `json:"uniques"`
	Views   []TrafficDay `json:"views"`
	Clones  []TrafficDay `json:"clones"`
}

type Asset struct {
	ID                 int64  `json:"id"`
	Name               string `json:"name"`
	DownloadCount      int    `json:"download_count"`
	Size               int64  `json:"size"`
	CreatedAt          string `json:"created_at"`
	UpdatedAt          string `json:"updated_at"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

type releaseAPI struct {
	TagName     string  `json:"tag_name"`
	Name        string  `json:"name"`
	PublishedAt string  `json:"published_at"`
	Draft       bool    `json:"draft"`
	Prerelease  bool    `json:"prerelease"`
	HTMLURL     string  `json:"html_url"`
	Assets      []Asset `json:"assets"`
}

// ---------- Output types ----------

type TrafficOut struct {
	Count    int          `json:"count"`
	Uniques  int          `json:"uniques"`
	Daily    []TrafficDay `json:"-"`
	DailyKey string       `json:"-"`
}

func (t TrafficOut) MarshalJSON() ([]byte, error) {
	daily := t.Daily
	if daily == nil {
		daily = []TrafficDay{}
	}
	return json.Marshal(map[string]any{"count": t.Count, "uniques": t.Uniques, "daily": daily})
}

type TopAsset struct {
	Name          string `json:"name"`
	DownloadCount int    `json:"download_count"`
}

type ReleaseOut struct {
	Tag          string  `json:"tag"`
	Name         string  `json:"name"`
	PublishedAt  string  `json:"published_at"`
	IsDraft      bool    `json:"is_draft"`
	IsPrerelease bool    `json:"is_prerelease"`
	Assets       int     `json:"assets"`
	Downloads    int     `json:"downloads"`
	HTMLURL      string  `json:"html_url"`
	AssetsDetail []Asset `json:"assets_detail"`
}

type ReleasesOut struct {
	Count             int          `json:"count"`
	AssetCount        int          `json:"asset_count"`
	TotalDownloads    int          `json:"total_downloads"`
	LatestTag         string       `json:"latest_tag"`
	LatestPublishedAt string       `json:"latest_published_at"`
	TopAsset          *TopAsset    `json:"top_asset"`
	List              []ReleaseOut `json:"list"`
}

type RepoRecord struct {
	Name        string            `json:"name"`
	FullName    string            `json:"full_name"`
	HTMLURL     string            `json:"html_url"`
	Description string            `json:"description"`
	Language    string            `json:"language"`
	License     string            `json:"license"`
	Stars       int               `json:"stars"`
	Forks       int               `json:"forks"`
	Watchers    int               `json:"watchers"`
	OpenIssues  int               `json:"open_issues"`
	SizeKB      int               `json:"size_kb"`
	Archived    bool              `json:"archived"`
	IsFork      bool              `json:"is_fork"`
	Private     bool              `json:"private"`
	CreatedAt   string            `json:"created_at"`
	PushedAt    string            `json:"pushed_at"`
	Topics      []string          `json:"topics"`
	Errors      map[string]string `json:"errors"`
	Views       TrafficOut        `json:"views"`
	Clones      TrafficOut        `json:"clones"`
	Referrers   []json.RawMessage `json:"referrers"`
	Paths       []json.RawMessage `json:"paths"`
	Releases    ReleasesOut       `json:"releases"`
}

type packageAPI struct {
	Name         string `json:"name"`
	PackageType  string `json:"package_type"`
	Visibility   string `json:"visibility"`
	HTMLURL      string `json:"html_url"`
	VersionCount *int   `json:"version_count"`
}

type versionAPI struct {
	Name      string `json:"name"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
	Metadata  struct {
		Container struct {
			Tags []string `json:"tags"`
		} `json:"container"`
	} `json:"metadata"`
	Stats *struct {
		DownloadsCount *int `json:"downloads_count"`
	} `json:"stats"`
}

type PackageVersionOut struct {
	Version   string `json:"version"`
	Digest    string `json:"digest,omitempty"`
	Downloads *int   `json:"downloads"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type PackageOut struct {
	Name            string              `json:"name"`
	Type            string              `json:"type"`
	Visibility      string              `json:"visibility"`
	HTMLURL         string              `json:"html_url"`
	VersionCountAPI *int                `json:"version_count_api"`
	TotalDownloads  *int                `json:"total_downloads"`
	TotalSource     string              `json:"total_source,omitempty"`
	Versions        []PackageVersionOut `json:"versions"`
}

// ---------- HTTP client ----------

type Client struct {
	token    string
	http     *http.Client
	mu       sync.Mutex
	rateLeft string
}

func getToken() (string, error) {
	if t := strings.TrimSpace(os.Getenv("GITHUB_TOKEN")); t != "" {
		return t, nil
	}
	if t := strings.TrimSpace(os.Getenv("GH_TOKEN")); t != "" {
		return t, nil
	}
	out, err := exec.Command("gh", "auth", "token").Output()
	if err != nil || strings.TrimSpace(string(out)) == "" {
		return "", fmt.Errorf("no GitHub token: set GITHUB_TOKEN/GH_TOKEN or run `gh auth login` (scopes: repo, read:packages)")
	}
	return strings.TrimSpace(string(out)), nil
}

func (c *Client) doRaw(method, url string, auth bool, body []byte) (int, []byte) {
	var bodyReader io.Reader
	if body != nil {
		bodyReader = strings.NewReader(string(body))
	}
	req, err := http.NewRequest(method, url, bodyReader)
	if err != nil {
		return 0, nil
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "gh-census")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if auth {
		req.Header.Set("Authorization", "Bearer "+c.token)
		req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil
	}
	defer resp.Body.Close()
	if v := resp.Header.Get("X-RateLimit-Remaining"); v != "" {
		c.mu.Lock()
		c.rateLeft = v
		c.mu.Unlock()
	}
	respBody, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, respBody
}

func (c *Client) getRaw(url string, auth bool) (int, []byte) {
	return c.doRaw("GET", url, auth, nil)
}

func (c *Client) getJSON(url string, out any) int {
	status, body := c.getRaw(url, true)
	if status == 0 { // one retry on network error
		time.Sleep(2 * time.Second)
		status, body = c.getRaw(url, true)
	}
	if status == 200 && out != nil && len(body) > 0 {
		_ = json.Unmarshal(body, out)
	}
	return status
}

// archiveRepo archives one repo after a live pre-check that it exists and is
// not already archived. Returns (ok, detail).
func (c *Client) archiveRepo(fullName string) (bool, string) {
	var before struct {
		Archived bool `json:"archived"`
		Private  bool `json:"private"`
	}
	if st := c.getJSON(apiBase+"/repos/"+fullName, &before); st != 200 {
		return false, fmt.Sprintf("pre-check GET HTTP %d", st)
	}
	if before.Archived {
		return true, "already archived"
	}
	payload, _ := json.Marshal(map[string]bool{"archived": true})
	status, body := c.doRaw("PATCH", apiBase+"/repos/"+fullName, true, payload)
	if status != 200 {
		var e struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(body, &e)
		return false, fmt.Sprintf("PATCH HTTP %d %s", status, e.Message)
	}
	var after struct {
		Archived bool `json:"archived"`
	}
	_ = json.Unmarshal(body, &after)
	if !after.Archived {
		return false, "PATCH response did not confirm archived=true"
	}
	return true, ""
}

func (c *Client) RateRemaining() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.rateLeft
}

func paginate[T any](c *Client, p string, perPage int) (int, []T) {
	var items []T
	sep := "?"
	if strings.Contains(p, "?") {
		sep = "&"
	}
	for page := 1; page <= 20; page++ {
		u := fmt.Sprintf("%s%s%sper_page=%d&page=%d", apiBase, p, sep, perPage, page)
		var data []T
		status := c.getJSON(u, &data)
		if status != 200 {
			return status, items
		}
		items = append(items, data...)
		if len(data) < perPage {
			break
		}
	}
	return 200, items
}

func (c *Client) publicText(url string) string {
	_, body := c.getRaw(url, false)
	return string(body)
}

func intPtr(v int) *int { return &v }

// ---------- Per-repo insights ----------

func repoInsights(c *Client, repo RepoList) *RepoRecord {
	lic := ""
	if repo.License != nil {
		lic = repo.License.SPDXID
	}
	topics := repo.Topics
	if topics == nil {
		topics = []string{}
	}
	rec := &RepoRecord{
		Name: repo.Name, FullName: repo.FullName, HTMLURL: repo.HTMLURL,
		Description: repo.Description, Language: repo.Language, License: lic,
		Stars: repo.StargazersCount, Forks: repo.ForksCount, Watchers: repo.WatchersCount,
		OpenIssues: repo.OpenIssuesCount, SizeKB: repo.Size,
		Archived: repo.Archived, IsFork: repo.Fork, Private: repo.Private,
		CreatedAt: repo.CreatedAt, PushedAt: repo.PushedAt, Topics: topics,
		Errors:    map[string]string{},
		Referrers: []json.RawMessage{}, Paths: []json.RawMessage{},
	}
	base := "/repos/" + repo.FullName
	type trafficTarget struct {
		key, suffix string
		out         *TrafficOut
		daily       func(*trafficResp) []TrafficDay
	}
	for _, tt := range []trafficTarget{
		{"views", "traffic/views", &rec.Views, func(r *trafficResp) []TrafficDay { return r.Views }},
		{"clones", "traffic/clones", &rec.Clones, func(r *trafficResp) []TrafficDay { return r.Clones }},
	} {
		tt.out.Daily = []TrafficDay{}
		tt.out.DailyKey = tt.key
		var resp trafficResp
		status := c.getJSON(apiBase+base+"/"+tt.suffix, &resp)
		if status == 200 {
			tt.out.Count = resp.Count
			tt.out.Uniques = resp.Uniques
			if d := tt.daily(&resp); d != nil {
				tt.out.Daily = d
			}
		} else {
			rec.Errors[tt.key] = fmt.Sprintf("HTTP %d", status)
		}
	}
	for _, tt := range []struct {
		key, suffix string
		dst         *[]json.RawMessage
	}{
		{"referrers", "traffic/popular/referrers", &rec.Referrers},
		{"paths", "traffic/popular/paths", &rec.Paths},
	} {
		var data []json.RawMessage
		status := c.getJSON(apiBase+base+"/"+tt.suffix, &data)
		if status == 200 && data != nil {
			*tt.dst = data
		} else if status != 200 {
			rec.Errors[tt.key] = fmt.Sprintf("HTTP %d", status)
		}
	}

	status, releases := paginate[releaseAPI](c, base+"/releases", 100)
	var relRows []ReleaseOut
	totalDL, assetCount := 0, 0
	var topAsset *TopAsset
	for _, rel := range releases {
		relDL := 0
		for _, a := range rel.Assets {
			relDL += a.DownloadCount
			if topAsset == nil || a.DownloadCount > topAsset.DownloadCount {
				cp := a
				topAsset = &TopAsset{Name: cp.Name, DownloadCount: cp.DownloadCount}
			}
		}
		totalDL += relDL
		assetCount += len(rel.Assets)
		detail := rel.Assets
		if detail == nil {
			detail = []Asset{}
		}
		relRows = append(relRows, ReleaseOut{
			Tag: rel.TagName, Name: rel.Name, PublishedAt: rel.PublishedAt,
			IsDraft: rel.Draft, IsPrerelease: rel.Prerelease,
			Assets: len(rel.Assets), Downloads: relDL, HTMLURL: rel.HTMLURL,
			AssetsDetail: detail,
		})
	}
	sort.Slice(relRows, func(i, j int) bool { return relRows[i].PublishedAt > relRows[j].PublishedAt })
	if relRows == nil {
		relRows = []ReleaseOut{}
	}
	latestTag, latestAt := "", ""
	if len(relRows) > 0 {
		latestTag, latestAt = relRows[0].Tag, relRows[0].PublishedAt
	}
	rec.Releases = ReleasesOut{
		Count: len(releases), AssetCount: assetCount, TotalDownloads: totalDL,
		LatestTag: latestTag, LatestPublishedAt: latestAt, TopAsset: topAsset, List: relRows,
	}
	if status != 200 {
		rec.Errors["releases"] = fmt.Sprintf("HTTP %d", status)
	}
	return rec
}

// ---------- Packages ----------

var (
	totalDownloadsRe1   = regexp.MustCompile(`Total downloads\s*</[^>]+>\s*<[^>]+>\s*([0-9,]+)`)
	totalDownloadsRe2   = regexp.MustCompile(`Total downloads[^0-9]{0,300}([0-9]{2,})`)
	versionDownloadsRe1 = regexp.MustCompile(`([0-9,]+)\s*<span class="sr-only">Version downloads</span>`)
	versionDownloadsRe2 = regexp.MustCompile(`([0-9,]+)\s*(?:</[^>]+>\s*){0,3}Version downloads`)
	packageLinkRe       = regexp.MustCompile(`href="/(?:users|orgs)/[^/"]+/packages/([a-z]+)/package/([^"/]+)"`)
	containerLinkRe     = regexp.MustCompile(`href="/(?:users|orgs)/[^/"]+/packages/container/package/([^"/]+)"`)
)

func scrapeTotalDownloads(page string) (int, bool) {
	m := totalDownloadsRe1.FindStringSubmatch(page)
	if m == nil {
		m = totalDownloadsRe2.FindStringSubmatch(page)
	}
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(strings.ReplaceAll(m[1], ",", ""))
	return n, err == nil
}

func fetchPackages(c *Client, owner, ownerType string, isSelf bool) ([]PackageOut, string, string) {
	var apiPrefix string
	switch {
	case isSelf:
		apiPrefix = "/user"
	case ownerType == "Organization":
		apiPrefix = "/orgs/" + url.PathEscape(owner)
	default:
		apiPrefix = "/users/" + url.PathEscape(owner)
	}
	webBase := "https://github.com/users/" + owner
	if ownerType == "Organization" {
		webBase = "https://github.com/orgs/" + owner
	}

	var packages []PackageOut
	scopeMissing := false
	for _, ptype := range packageTypes {
		status, data := paginate[packageAPI](c, fmt.Sprintf("%s/packages?package_type=%s", apiPrefix, ptype), 100)
		if status == 403 {
			scopeMissing = true
			continue
		}
		if status != 200 {
			continue
		}
		for _, pkg := range data {
			vstatus, vdata := paginate[versionAPI](c,
				fmt.Sprintf("%s/packages/%s/%s/versions", apiPrefix, ptype, url.PathEscape(pkg.Name)), 100)
			versions := []PackageVersionOut{}
			vtotal, known := 0, false
			if vstatus == 200 {
				for _, v := range vdata {
					var dl *int
					if v.Stats != nil && v.Stats.DownloadsCount != nil {
						dl = v.Stats.DownloadsCount
						known = true
						vtotal += *dl
					}
					ver := v.Name
					if len(v.Metadata.Container.Tags) > 0 {
						ver = strings.Join(v.Metadata.Container.Tags, ", ")
					}
					versions = append(versions, PackageVersionOut{
						Version: ver, Digest: v.Name, Downloads: dl,
						CreatedAt: v.CreatedAt, UpdatedAt: v.UpdatedAt,
					})
				}
			}
			sort.Slice(versions, func(i, j int) bool { return versions[i].CreatedAt > versions[j].CreatedAt })
			var total *int
			if known {
				total = intPtr(vtotal)
			}
			packages = append(packages, PackageOut{
				Name: pkg.Name, Type: ptype, Visibility: pkg.Visibility,
				HTMLURL: pkg.HTMLURL, VersionCountAPI: pkg.VersionCount,
				TotalDownloads: total, Versions: versions,
			})
		}
	}
	if len(packages) > 0 {
		// Enrich totals the API doesn't expose (containers: stats is null).
		var enriched []string
		for i := range packages {
			if packages[i].TotalDownloads == nil {
				page := c.publicText(packages[i].HTMLURL)
				if n, ok := scrapeTotalDownloads(page); ok {
					packages[i].TotalDownloads = intPtr(n)
					packages[i].TotalSource = "public_package_page"
					enriched = append(enriched, packages[i].Name)
				} else {
					packages[i].TotalDownloads = intPtr(0)
					packages[i].TotalSource = "unavailable"
				}
			}
		}
		if len(enriched) > 0 {
			var totals []string
			for _, p := range packages {
				for _, n := range enriched {
					if p.Name == n {
						totals = append(totals, strconv.Itoa(*p.TotalDownloads))
					}
				}
			}
			return packages, "packages_api+web_scrape",
				fmt.Sprintf("REST Packages API returns no download stats for container packages (%s: stats are null per version) — their lifetime totals (%s) are taken from the public package page; version/tag lists are from the API.",
					strings.Join(enriched, ", "), strings.Join(totals, ", "))
		}
		if packages == nil {
			packages = []PackageOut{}
		}
		return packages, "packages_api", ""
	}
	if !scopeMissing {
		return []PackageOut{}, "packages_api", fmt.Sprintf("No packages found in the @%s namespace via the API.", owner)
	}

	note := "Packages API unavailable (token lacks the read:packages scope) — totals scraped from the public package pages. Run: gh auth refresh -h github.com -s read:packages  and re-run for exact API numbers."
	listing := c.publicText(webBase + "/packages?tab=packages")
	found := map[[2]string]string{}
	for _, m := range packageLinkRe.FindAllStringSubmatch(listing, -1) {
		name, _ := url.PathUnescape(m[2])
		found[[2]string{m[1], name}] = webBase + "/packages/" + m[1] + "/package/" + path.Base(m[2])
	}
	if len(found) == 0 {
		for _, m := range containerLinkRe.FindAllStringSubmatch(listing, -1) {
			found[[2]string{"container", m[1]}] = webBase + "/packages/container/package/" + m[1]
		}
	}
	keys := make([][2]string, 0, len(found))
	for k := range found {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i][0] != keys[j][0] {
			return keys[i][0] < keys[j][0]
		}
		return keys[i][1] < keys[j][1]
	})
	out := []PackageOut{}
	for _, k := range keys {
		url := found[k]
		page := c.publicText(url)
		var vers []int
		for _, m := range versionDownloadsRe1.FindAllStringSubmatch(page, -1) {
			if n, err := strconv.Atoi(strings.ReplaceAll(m[1], ",", "")); err == nil {
				vers = append(vers, n)
			}
		}
		if len(vers) == 0 {
			for _, m := range versionDownloadsRe2.FindAllStringSubmatch(page, -1) {
				if n, err := strconv.Atoi(strings.ReplaceAll(m[1], ",", "")); err == nil {
					vers = append(vers, n)
				}
			}
		}
		total := 0
		if n, ok := scrapeTotalDownloads(page); ok {
			total = n
		} else {
			for _, v := range vers {
				total += v
			}
		}
		vouts := []PackageVersionOut{}
		for _, v := range vers {
			vv := v
			vouts = append(vouts, PackageVersionOut{Version: "(per-version)", Downloads: &vv})
		}
		out = append(out, PackageOut{
			Name: k[1], Type: k[0], Visibility: "public", HTMLURL: url,
			TotalDownloads: intPtr(total), Versions: vouts,
		})
	}
	src := "web_scrape"
	if len(out) == 0 {
		src = "unavailable"
	}
	return out, src, note
}

// ---------- main ----------

type ownerInfo struct {
	Login string `json:"login"`
	Type  string `json:"type"`
}

func main() {
	var ownerFlag, orgFlag, outDir string
	var workers, limit int
	var includeArchived, publicOnly, showVersion, archiveOld, archiveDryRun, helpFlag bool
	// Every flag is registered under both its long (--out) and short (-o)
	// names, sharing one destination variable; usage below prints -- forms.
	flag.StringVar(&ownerFlag, "owner", "", "GitHub user to analyse (required: via --owner/--org or $GH_ANALYSIS_OWNER / $GITHUB_OWNER)")
	flag.StringVar(&ownerFlag, "u", "", "alias of --owner")
	flag.StringVar(&orgFlag, "org", "", "GitHub organization to analyse (alias of --owner)")
	flag.StringVar(&outDir, "out", "output", "output directory")
	flag.StringVar(&outDir, "o", "output", "alias of --out")
	flag.IntVar(&workers, "workers", 25, "parallel repo workers")
	flag.IntVar(&workers, "w", 25, "alias of --workers")
	flag.BoolVar(&includeArchived, "include-archived", false, "also analyse archived repos (default: exclude them)")
	flag.BoolVar(&includeArchived, "i", false, "alias of --include-archived")
	flag.BoolVar(&publicOnly, "public-only", false, "analyse only public repos (default: public+private where accessible)")
	flag.BoolVar(&publicOnly, "p", false, "alias of --public-only")
	flag.IntVar(&limit, "limit", 0, "debug: analyse only first N repos")
	flag.IntVar(&limit, "l", 0, "alias of --limit")
	flag.BoolVar(&showVersion, "version", false, "print version and exit")
	flag.BoolVar(&showVersion, "v", false, "alias of --version")
	flag.BoolVar(&archiveOld, "archive-old", false, "archive analysed repos idle >3 years (use with --dry-run to preview)")
	flag.BoolVar(&archiveOld, "a", false, "alias of --archive-old")
	flag.BoolVar(&archiveDryRun, "dry-run", false, "with --archive-old: list repos that would be archived, change nothing")
	flag.BoolVar(&archiveDryRun, "d", false, "alias of --dry-run")
	flag.BoolVar(&helpFlag, "help", false, "show help")
	flag.BoolVar(&helpFlag, "h", false, "alias of --help")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s [options]\n\n", os.Args[0])
		fmt.Fprint(os.Stderr, `  -u, --owner string    GitHub user to analyse (required: via --owner/--org or $GH_ANALYSIS_OWNER / $GITHUB_OWNER)
      --org string      GitHub organization to analyse (alias of --owner)
  -o, --out string      output directory (default "output")
  -w, --workers int     parallel repo workers (default 25)
  -l, --limit int       debug: analyse only first N repos
  -i, --include-archived
                        also analyse archived repos (default: exclude them)
  -p, --public-only     analyse only public repos (default: public+private where accessible)
  -a, --archive-old     archive analysed repos idle >3 years (use with --dry-run to preview)
  -d, --dry-run         with --archive-old: list repos that would be archived, change nothing
  -v, --version         print version and exit
  -h, --help            show help
`)
	}
	flag.Parse()
	if helpFlag {
		flag.Usage()
		return
	}
	if showVersion {
		fmt.Printf("gh-census %s\n", version)
		return
	}

	owner := ownerFlag
	if owner == "" {
		owner = orgFlag
	}
	if owner == "" {
		owner = os.Getenv("GH_ANALYSIS_OWNER")
	}
	if owner == "" {
		owner = os.Getenv("GITHUB_OWNER")
	}
	if owner == "" {
		fmt.Fprintln(os.Stderr, "error: an owner is required: pass --owner/--org <name> or set GH_ANALYSIS_OWNER")
		os.Exit(2)
	}
	if strings.Contains(owner, "/") || strings.Contains(owner, " ") {
		fmt.Fprintln(os.Stderr, "error: owner must be a single GitHub user/org login")
		os.Exit(2)
	}

	token, err := getToken()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	gh := &Client{token: token, http: &http.Client{Timeout: 60 * time.Second}}
	generatedAt := time.Now().UTC().Format("2006-01-02T15:04:05Z")

	var oi ownerInfo
	otype := "?"
	if gh.getJSON(apiBase+"/users/"+url.PathEscape(owner), &oi) == 200 {
		otype = oi.Type
	}
	fmt.Printf("Owner @%s (type: %s)\n", owner, otype)

	// Listing strategy by owner kind:
	//  * your own user account  -> /user/repos?visibility=all (public+private)
	//  * an organization        -> /orgs/{org}/repos (private too, if a member token)
	//  * any other user         -> /users/{user}/repos (public only)
	var viewer ownerInfo
	vstatus := gh.getJSON(apiBase+"/user", &viewer)
	isSelfUser := vstatus == 200 && viewer.Login == owner && otype == "User"
	isOrg := otype == "Organization"
	useOwnListing := isSelfUser && !publicOnly

	var status int
	var repos []RepoList
	switch {
	case useOwnListing:
		status, repos = paginate[RepoList](gh, "/user/repos?visibility=all&affiliation=owner&sort=pushed&direction=desc", 100)
	case isOrg:
		p := "/orgs/" + url.PathEscape(owner) + "/repos?sort=pushed&direction=desc"
		if publicOnly {
			p += "&type=public"
		}
		status, repos = paginate[RepoList](gh, p, 100)
	default:
		if !publicOnly {
			fmt.Println("Note: private repos are only listable for your own account or an org you belong to — falling back to public repos only.")
		}
		status, repos = paginate[RepoList](gh, "/users/"+url.PathEscape(owner)+"/repos?type=owner&sort=pushed&direction=desc", 100)
	}
	if status != 200 {
		fmt.Fprintf(os.Stderr, "Listing repos failed: HTTP %d\n", status)
		os.Exit(1)
	}
	listedTotal := len(repos)
	publicListed, privateListed := 0, 0
	for _, r := range repos {
		if r.Private {
			privateListed++
		} else {
			publicListed++
		}
	}
	if publicOnly || (!useOwnListing && !isOrg) {
		filtered := repos[:0]
		for _, r := range repos {
			if !r.Private {
				filtered = append(filtered, r)
			}
		}
		repos = filtered
	}
	beforeArchived := len(repos)
	if !includeArchived {
		filtered := repos[:0]
		for _, r := range repos {
			if !r.Archived {
				filtered = append(filtered, r)
			}
		}
		repos = filtered
	}
	archivedExcluded := beforeArchived - len(repos)
	if limit > 0 && len(repos) > limit {
		repos = repos[:limit]
	}
	fmt.Printf("%d repos to analyse (%d public + %d private listed; %d archived excluded, %d listed total; rate remaining: %s)\n",
		len(repos), publicListed, privateListed, archivedExcluded, listedTotal, gh.RateRemaining())

	if workers < 1 {
		workers = 1
	}
	records := make([]*RepoRecord, len(repos))
	progress := newProgress(len(repos))
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup
	for i, repo := range repos {
		wg.Add(1)
		go func(i int, repo RepoList) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			records[i] = repoInsights(gh, repo)
			progress.inc()
		}(i, repo)
	}
	wg.Wait()
	progress.finish()
	sort.Slice(records, func(i, j int) bool { return records[i].Name < records[j].Name })

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	archivedNow := 0
	if archiveOld {
		refForArchive, _ := parseDate(generatedAt)
		candidates := archiveCandidates(records, refForArchive)
		if archiveDryRun {
			fmt.Printf("DRY RUN --archive-old: would archive %d repos idle >3 years:\n", len(candidates))
			for _, r := range candidates {
				fmt.Printf("  would archive %s (last push %s, idle %.1fy)\n", r.FullName, r.PushedAt[:10], float64(idleDaysAt(r, refForArchive))/365.0)
			}
		} else if len(candidates) > 0 {
			fmt.Printf("Archiving %d repos idle >3 years:\n", len(candidates))
			succeeded := map[*RepoRecord]bool{}
			sem2 := make(chan struct{}, workers)
			var wg2 sync.WaitGroup
			var mu sync.Mutex
			for _, r := range candidates {
				wg2.Add(1)
				go func(r *RepoRecord) {
					defer wg2.Done()
					sem2 <- struct{}{}
					defer func() { <-sem2 }()
					ok, detail := gh.archiveRepo(r.FullName)
					mu.Lock()
					if ok {
						succeeded[r] = true
					}
					mu.Unlock()
					if ok {
						fmt.Printf("  archived %s\n", r.FullName)
					} else {
						fmt.Printf("  FAILED to archive %s: %s\n", r.FullName, detail)
					}
				}(r)
			}
			wg2.Wait()
			archivedNow = len(succeeded)
			fmt.Printf("Archived %d/%d repos\n", archivedNow, len(candidates))
			if includeArchived {
				for r := range succeeded {
					r.Archived = true
				}
			} else if archivedNow > 0 {
				kept := records[:0]
				for _, r := range records {
					if !succeeded[r] {
						kept = append(kept, r)
					}
				}
				records = kept
				archivedExcluded += archivedNow
			}
		} else {
			fmt.Println("Archiving: no repos idle >3 years")
		}
	}

	packages, pkgSource, pkgNote := fetchPackages(gh, owner, otype, isSelfUser)
	pkgTotal := 0
	for _, p := range packages {
		if p.TotalDownloads != nil {
			pkgTotal += *p.TotalDownloads
		}
	}
	fmt.Printf("Packages: %d via %s, %s downloads", len(packages), pkgSource, commas(pkgTotal))
	if pkgNote != "" {
		fmt.Printf("\nNOTE: %s", pkgNote)
	}
	fmt.Println()

	relHist := writeReleaseHistory(outDir, records, generatedAt)
	fmt.Printf("Release snapshots: %d (%d interval(s), %s tracked downloads)\n",
		relHist.SnapshotCount, relHist.IntervalCount, commas(relHist.TrackedDownloads))

	agg := aggregate(records, packages, owner, generatedAt)
	agg.ReleaseTracking = relHist
	agg.OwnerType = otype
	agg.PackageSource = pkgSource
	agg.ListedRepoCount = listedTotal
	agg.PublicRepoCount = publicListed
	agg.PrivateRepoCount = privateListed
	agg.ArchivedExcludedCount = archivedExcluded
	agg.IncludeArchived = includeArchived
	agg.IncludePrivate = useOwnListing || (isOrg && !publicOnly)
	agg.ArchiveOldRequested = archiveOld
	agg.ArchiveDryRun = archiveDryRun
	agg.ArchivedNowCount = archivedNow

	payload := map[string]any{
		"generated_at": generatedAt, "owner": owner, "owner_type": otype,
		"aggregates": agg, "packages": orEmptyPackages(packages),
		"packages_note": pkgNote, "repositories": records,
	}
	writeOutputs(outDir, records, packages, agg, payload, pkgSource, pkgNote, relHist)
	fmt.Printf("\nDone. Views(14d)=%s  Clones(14d)=%s  ReleaseDownloads=%s  PackageDownloads=%s\n",
		commas(agg.TotalViews14d), commas(agg.TotalClones14d), commas(agg.TotalReleaseDownloads), commas(agg.TotalPackageDownloads))
	fmt.Printf("Written to %s/ : report.html, REPORT.md, repos.csv, traffic_daily.csv, releases.csv, packages.csv, release_downloads_daily.csv, insights.json\n", outDir)
	fmt.Printf("Rate remaining: %s\n", gh.RateRemaining())
}

func orEmptyPackages(p []PackageOut) []PackageOut {
	if p == nil {
		return []PackageOut{}
	}
	return p
}
