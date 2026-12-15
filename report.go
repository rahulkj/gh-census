package main

import (
	"fmt"
	ht "html"
	"sort"
	"strings"
	"time"
)

type kv struct {
	label string
	val   int
}

func svgBars(pairs []kv) string {
	if len(pairs) == 0 {
		return "<p class='muted'>No data.</p>"
	}
	top := 0
	for _, p := range pairs {
		if p.val > top {
			top = p.val
		}
	}
	if top == 0 {
		top = 1
	}
	const width, rowH, labelW = 760, 22, 230
	scale := width - labelW - 90
	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="0 0 %d %d" width="100%%" style="max-width:%dpx" role="img">`, width, len(pairs)*rowH+4, width)
	for i, p := range pairs {
		y := i * rowH
		w := p.val * scale / top
		if w < 2 {
			w = 2
		}
		fmt.Fprintf(&b, `<text x="%d" y="%d" text-anchor="end" font-size="12">%s</text>`, labelW-8, y+15, ht.EscapeString(p.label))
		fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="%d" rx="3" fill="#2563eb"></rect>`, labelW, y+3, w, rowH-7)
		fmt.Fprintf(&b, `<text x="%d" y="%d" font-size="12" font-weight="600">%s</text>`, labelW+w+8, y+15, commas(p.val))
	}
	b.WriteString("</svg>")
	return b.String()
}

func svgArea(points []kv, color string) string {
	if len(points) == 0 {
		return "<p class='muted'>No data.</p>"
	}
	if color == "" {
		color = "#16a34a"
	}
	const width, height = 760, 180
	mx := 0
	for _, p := range points {
		if p.val > mx {
			mx = p.val
		}
	}
	if mx == 0 {
		mx = 1
	}
	step := float64(width) / float64(max(1, len(points)-1))
	coords := make([][2]float64, len(points))
	for i, p := range points {
		coords[i] = [2]float64{float64(i) * step, float64(height) - 18 - float64(p.val)/float64(mx)*float64(height-42)}
	}
	var pathStr strings.Builder
	pathStr.WriteString("M")
	for i, c := range coords {
		if i > 0 {
			pathStr.WriteString(" L")
		}
		fmt.Fprintf(&pathStr, "%.1f,%.1f", c[0], c[1])
	}
	area := pathStr.String() + fmt.Sprintf(" L%.1f,%d L0,%d Z", float64(width), height-18, height-18)
	var labels, dots strings.Builder
	stride := len(points) / 7
	if stride < 1 {
		stride = 1
	}
	for i := 0; i < len(points); i += stride {
		lbl := points[i].label
		if len(lbl) > 5 {
			lbl = lbl[5:]
		}
		fmt.Fprintf(&labels, `<text x="%.0f" y="%d" font-size="10" text-anchor="middle">%s</text>`, coords[i][0], height-3, ht.EscapeString(lbl))
	}
	for _, c := range coords {
		fmt.Fprintf(&dots, `<circle cx="%.1f" cy="%.1f" r="3" fill="%s"/>`, c[0], c[1], color)
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="0 0 %d %d" width="100%%" style="max-width:%dpx" role="img">`, width, height, width)
	fmt.Fprintf(&b, `<path d="%s" fill="%s" opacity="0.15"/><path d="%s" fill="none" stroke="%s" stroke-width="2"/>%s%s</svg>`,
		area, color, pathStr.String(), color, dots.String(), labels.String())
	return b.String()
}

func topPairs(records []*RepoRecord, fn func(*RepoRecord) int, n int) []kv {
	sorted := append([]*RepoRecord{}, records...)
	sort.Slice(sorted, func(i, j int) bool { return fn(sorted[i]) > fn(sorted[j]) })
	var out []kv
	for _, r := range sorted {
		if len(out) >= n {
			break
		}
		if v := fn(r); v > 0 {
			out = append(out, kv{r.Name, v})
		}
	}
	return out
}

// idleDaysAt returns whole days between ref and the repo's last push.
func idleDaysAt(r *RepoRecord, ref time.Time) int {
	pd, ok := parseDate(r.PushedAt)
	if !ok {
		return 0
	}
	return int(ref.Sub(pd).Hours() / 24)
}

// archiveTierAt classifies idle repos relative to ref: "archive" (>3 years),
// "stale" (1-3 years), "" otherwise. Archived repos are never classified.
func archiveTierAt(r *RepoRecord, ref time.Time) string {
	if r.Archived {
		return ""
	}
	days := idleDaysAt(r, ref)
	if days > 3*365 {
		return "archive"
	}
	if days > 365 {
		return "stale"
	}
	return ""
}

// archiveCandidates returns non-archived repos idle >3 years, oldest first.
func archiveCandidates(records []*RepoRecord, ref time.Time) []*RepoRecord {
	var out []*RepoRecord
	for _, r := range records {
		if archiveTierAt(r, ref) == "archive" {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PushedAt < out[j].PushedAt })
	return out
}

func parseDate(s string) (time.Time, bool) {
	if len(s) < 10 {
		return time.Time{}, false
	}
	t, err := time.Parse("2006-01-02", s[:10])
	return t, err == nil
}

const headThemeScript = `<script>try{var t=localStorage.getItem('gh-theme');if(t){document.documentElement.dataset.theme=t;}}catch(e){}</script>` + "\n"

const bottomScript = `<script>
document.querySelectorAll('.repos-table').forEach(function(table){
  table.querySelectorAll('th').forEach(function(th, idx){
    th.addEventListener('click', function(){
      var rows = Array.from(table.querySelectorAll('tr')).slice(1);
      var dir = th.dataset.dir === 'desc' ? 'asc' : 'desc'; th.dataset.dir = dir;
      rows.sort(function(a,b){
        var x=a.children[idx].innerText.replace(/,/g,''), y=b.children[idx].innerText.replace(/,/g,'');
        var nx=parseFloat(x), ny=parseFloat(y);
        var cmp = (!isNaN(nx)&&!isNaN(ny)) ? nx-ny : x.localeCompare(y);
        return dir==='desc' ? -cmp : cmp;
      });
      rows.forEach(function(r){table.appendChild(r);});
    });
  });
});
// Light/dark toggle: explicit choice persisted in localStorage; otherwise follow OS preference.
(function(){
  var btn=document.getElementById('theme-toggle');
  var mq=window.matchMedia('(prefers-color-scheme: dark)');
  function isDark(){
    var ex=document.documentElement.dataset.theme;
    return ex ? ex==='dark' : mq.matches;
  }
  function sync(){
    var dark=isDark();
    if(btn){btn.textContent=dark?'Switch to light mode':'Switch to dark mode';
             btn.setAttribute('aria-pressed',dark?'true':'false');}
  }
  if(btn){
    btn.addEventListener('click',function(){
      var next=isDark()?'light':'dark';
      document.documentElement.dataset.theme=next;
      try{localStorage.setItem('gh-theme',next);}catch(e){}
      sync();
    });
  }
  if(mq.addEventListener){mq.addEventListener('change',sync);}else if(mq.addListener){mq.addListener(sync);}
  sync();
})();
</script>`

func buildHTML(agg *Aggregates, records []*RepoRecord, packages []PackageOut, pkgSource, pkgNote string, relHist ReleaseHist) string {
	byClones := topPairs(records, func(r *RepoRecord) int { return r.Clones.Count }, 15)
	byViews := topPairs(records, func(r *RepoRecord) int { return r.Views.Count }, 15)
	byDownloads := topPairs(records, func(r *RepoRecord) int { return r.Releases.TotalDownloads }, 15)

	refDate, ok := parseDate(agg.GeneratedAt)
	if !ok {
		refDate = time.Now().UTC().Truncate(24 * time.Hour)
		for _, r := range records {
			if t, ok2 := parseDate(r.PushedAt); ok2 && t.After(refDate) {
				refDate = t
			}
		}
	}
	refStr := refDate.Format("2006-01-02")
	activity := func(r *RepoRecord) string {
		if r.Archived {
			return ""
		}
		pd, ok := parseDate(r.PushedAt)
		if !ok {
			return ""
		}
		days := int(refDate.Sub(pd).Hours() / 24)
		if days >= 0 && days <= 90 {
			return "active"
		}
		if days >= 0 && days <= 365 {
			return "recent"
		}
		return ""
	}
	archiveFlag := func(r *RepoRecord) string { return archiveTierAt(r, refDate) }
	idleAge := func(r *RepoRecord) int { return idleDaysAt(r, refDate) }
	repoRow := func(r *RepoRecord) string {
		act, fl := activity(r), archiveFlag(r)
		cls := ""
		if fl != "" {
			cls = fmt.Sprintf(" class='%s-row'", fl)
		} else if act != "" {
			cls = fmt.Sprintf(" class='%s-row'", act)
		}
		return fmt.Sprintf("<tr%s><td><a href='%s'>%s</a></td><td class='num'>%d</td><td class='num'>%d</td>"+
			"<td class='num'>%d</td><td class='num'>%d</td><td class='num'>%d</td><td class='num'>%d</td>"+
			"<td class='num'>%s</td><td class='num'>%d</td><td>%s</td></tr>\n",
			cls, ht.EscapeString(r.HTMLURL), ht.EscapeString(r.Name), r.Stars, r.Forks,
			r.Views.Count, r.Views.Uniques, r.Clones.Count, r.Clones.Uniques,
			commas(r.Releases.TotalDownloads), r.Releases.Count, r.PushedAt[:10])
	}

	activeCount, recentCount, archiveCount, staleCount := 0, 0, 0, 0
	for _, r := range records {
		switch activity(r) {
		case "active":
			activeCount++
		case "recent":
			recentCount++
		}
		switch archiveFlag(r) {
		case "archive":
			archiveCount++
		case "stale":
			staleCount++
		}
	}
	ageGroups := []struct {
		title, desc string
		pred        func(*RepoRecord) bool
	}{
		{"Newer repositories", "last push on or after 2020-01-01, not archived", func(r *RepoRecord) bool { return !r.Archived && r.PushedAt >= "2020-01-01" }},
		{"Archived repositories", "archived on GitHub (any last-push date)", func(r *RepoRecord) bool { return r.Archived }},
		{"Older repositories", "last push before 2020-01-01, not archived", func(r *RepoRecord) bool { return !r.Archived && r.PushedAt < "2020-01-01" }},
	}
	visibilityGroups := []struct {
		title string
		pred  func(*RepoRecord) bool
	}{
		{"Public repositories", func(r *RepoRecord) bool { return !r.Private }},
		{"Private repositories", func(r *RepoRecord) bool { return r.Private }},
	}
	repoHeader := "<tr><th>Repo</th><th>Stars</th><th>Forks</th><th>Views 14d</th><th>View uniques</th>" +
		"<th>Clones 14d</th><th>Clone uniques</th><th>Release downloads (lifetime)</th><th>Releases</th>" +
		`<th data-dir="desc">Last push ▼</th></tr>` + "\n"
	var tablesB strings.Builder
	for _, vg := range visibilityGroups {
		var vrecs []*RepoRecord
		for _, r := range records {
			if vg.pred(r) {
				vrecs = append(vrecs, r)
			}
		}
		if len(vrecs) == 0 {
			continue
		}
		sum := func(fn func(*RepoRecord) int) int {
			s := 0
			for _, r := range vrecs {
				s += fn(r)
			}
			return s
		}
		fmt.Fprintf(&tablesB, "<h3>%s — %d repos</h3>\n", ht.EscapeString(vg.title), len(vrecs))
		fmt.Fprintf(&tablesB, "<p class='muted group-summary'>%s clones (14d) · %s release downloads (lifetime) · %s stars</p>\n",
			commas(sum(func(r *RepoRecord) int { return r.Clones.Count })),
			commas(sum(func(r *RepoRecord) int { return r.Releases.TotalDownloads })),
			commas(sum(func(r *RepoRecord) int { return r.Stars })))
		for _, g := range ageGroups {
			var grepos []*RepoRecord
			for _, r := range vrecs {
				if g.pred(r) {
					grepos = append(grepos, r)
				}
			}
			if len(grepos) == 0 {
				continue
			}
			sort.Slice(grepos, func(i, j int) bool { return grepos[i].PushedAt > grepos[j].PushedAt })
			gc, gd, gs := 0, 0, 0
			var grows strings.Builder
			for _, r := range grepos {
				gc += r.Clones.Count
				gd += r.Releases.TotalDownloads
				gs += r.Stars
				grows.WriteString(repoRow(r))
			}
			fmt.Fprintf(&tablesB, "<h4>%s — %d repos</h4>\n", ht.EscapeString(g.title), len(grepos))
			fmt.Fprintf(&tablesB, "<p class='muted group-summary'>%s · %s clones (14d) · %s release downloads (lifetime) · %s stars</p>\n",
				ht.EscapeString(g.desc), commas(gc), commas(gd), commas(gs))
			fmt.Fprintf(&tablesB, "<table class='repos-table'>%s%s</table>\n", repoHeader, grows.String())
		}
	}

	// Flagged-for-archive section
	var flagged []*RepoRecord
	for _, r := range records {
		if archiveFlag(r) != "" {
			flagged = append(flagged, r)
		}
	}
	sort.Slice(flagged, func(i, j int) bool { return flagged[i].PushedAt < flagged[j].PushedAt })
	var flagRows strings.Builder
	for _, r := range flagged {
		fl := archiveFlag(r)
		tier := "Stale — review"
		if fl == "archive" {
			tier = "Archive candidate"
		}
		fmt.Fprintf(&flagRows, "<tr class='%s-row'><td><a href='%s'>%s</a></td><td>%s</td><td>%s</td><td class='num'>%.1fy (%s)</td><td class='num'>%d</td><td class='num'>%d</td><td class='num'>%s</td></tr>\n",
			fl, ht.EscapeString(r.HTMLURL), ht.EscapeString(r.Name), tier, r.PushedAt[:10],
			float64(idleAge(r))/365.0, commas(idleAge(r)), r.Clones.Count, r.Views.Count, commas(r.Releases.TotalDownloads))
	}
	flagRowsStr := flagRows.String()
	if flagRowsStr == "" {
		flagRowsStr = "<tr><td colspan=\"7\">None.</td></tr>"
	}
	flagSection := fmt.Sprintf(`<h2>Flagged for archive — %d repos (%d archive candidates · %d stale — review)</h2>
<p class="muted">Not archived, relative to snapshot date %s: <span class="pill pill-archive">archive candidate</span> = no push for &gt;3 years ·
<span class="pill pill-stale">stale — review</span> = no push for 1–3 years. Sorted oldest first.
Check the usage columns before acting — archiving is reversible, and clone counts include CI/bot traffic.</p>
<table><tr><th>Repo</th><th>Flag</th><th>Last push</th><th>Idle for</th><th>Clones 14d</th><th>Views 14d</th><th>Release downloads (lifetime)</th></tr>
%s</table>
`, len(flagged), archiveCount, staleCount, refStr, flagRowsStr)

	// Packages rows
	pkgs := append([]PackageOut{}, packages...)
	sort.Slice(pkgs, func(i, j int) bool { return pkgTotalOf(pkgs[i]) > pkgTotalOf(pkgs[j]) })
	var pkgRows strings.Builder
	for _, p := range pkgs {
		var vers []string
		for _, v := range p.Versions {
			if len(vers) >= 12 {
				break
			}
			if v.Downloads != nil {
				vers = append(vers, fmt.Sprintf("%s: %s", v.Version, commas(*v.Downloads)))
			} else {
				vers = append(vers, fmt.Sprintf("%s: n/a (API)", v.Version))
			}
		}
		fmt.Fprintf(&pkgRows, "<tr><td><a href='%s'>%s</a></td><td>%s</td><td>%s</td><td class='num'>%s</td><td style='white-space:normal'>%s</td></tr>\n",
			ht.EscapeString(p.HTMLURL), ht.EscapeString(p.Name), ht.EscapeString(p.Type), ht.EscapeString(p.Visibility),
			commas(pkgTotalOf(p)), ht.EscapeString(strings.Join(vers, ", ")))
	}

	var dailyClones, dailyViews []kv
	for _, d := range agg.DailyTotals {
		dailyClones = append(dailyClones, kv{d.Date, d.Clones})
		dailyViews = append(dailyViews, kv{d.Date, d.Views})
	}
	window := "n/a"
	if len(agg.TrafficWindow) > 0 {
		window = agg.TrafficWindow[0] + " → " + agg.TrafficWindow[len(agg.TrafficWindow)-1]
	}
	pkgWarn := ""
	if pkgNote != "" {
		pkgWarn = fmt.Sprintf("<div class='warn'>%s</div>", ht.EscapeString(pkgNote))
	}
	hasPrivate := false
	for _, r := range records {
		if r.Private {
			hasPrivate = true
		}
	}
	scopeLabel := "public, non-archived"
	if hasPrivate {
		scopeLabel = "public + private, non-archived"
	}

	// Release daily section
	var releaseSection string
	if len(relHist.DailyTotals) > 0 {
		var pts []kv
		for _, d := range relHist.DailyTotals {
			pts = append(pts, kv{d.Date, d.Downloads})
		}
		var rows strings.Builder
		for i := len(pts) - 1; i >= 0 && i >= len(pts)-14; i-- {
			fmt.Fprintf(&rows, "<tr><td>%s</td><td class='num'>%s</td></tr>\n", pts[i].label, commas(pts[i].val))
		}
		releaseSection = fmt.Sprintf(`<h2>Release downloads per day (tracked by snapshots)</h2>
<div class="panel">%s
<table><tr><th>Date</th><th>Downloads (all analysed repos)</th></tr>
%s</table>
<p class="muted">From diffing per-asset cumulative counts between runs (%d snapshots since %s; run daily for daily granularity). Full per-repo/per-asset series: <code>release_downloads_daily.csv</code>, <code>release_asset_downloads_daily.csv</code>.</p></div>
`, svgArea(pts, ""), rows.String(), relHist.SnapshotCount, relHist.BaselineAt[:10])
	} else if relHist.SnapshotCount > 0 {
		releaseSection = fmt.Sprintf(`<h2>Release downloads per day (tracked by snapshots)</h2>
<div class="panel"><p class="muted">Baseline captured %s (%d snapshot(s)).
GitHub's API only gives lifetime cumulative counts per asset — there is no historical daily breakdown to fetch — so daily deltas appear here from the <b>next run onwards</b> (run daily for daily granularity). Lifetime total today: %s.</p></div>
`, relHist.BaselineAt, relHist.SnapshotCount, commas(agg.TotalReleaseDownloads))
	} else {
		releaseSection = "<h2>Release downloads per day (tracked by snapshots)</h2>\n<div class=\"panel\"><p class=\"muted\">Not tracked yet — snapshots are written on each run and daily deltas are computed between consecutive snapshots.</p></div>\n"
	}
	pkgRowsStr := pkgRows.String()
	if pkgRowsStr == "" {
		pkgRowsStr = "<tr><td colspan=\"5\">No packages found.</td></tr>"
	}
	archivedNote := ""
	if agg.ArchivedExcludedCount > 0 {
		archivedNote = fmt.Sprintf(", %d archived excluded — pass --include-archived to include them", agg.ArchivedExcludedCount)
	}
	archivedCardNote := ""
	if agg.ArchivedExcludedCount > 0 {
		archivedCardNote = "<br>(archived excluded)"
	}

	var b strings.Builder
	b.WriteString("<!DOCTYPE html><html lang=\"en\"><head><meta charset=\"utf-8\">\n<meta name=\"viewport\" content=\"width=device-width,initial-scale=1\">\n")
	fmt.Fprintf(&b, "<title>GitHub Insights — @%s repositories</title>\n", ht.EscapeString(agg.Owner))
	b.WriteString(headThemeScript)
	b.WriteString("<style>")
	b.WriteString(cssText)
	b.WriteString("</style></head>\n<body><div class=\"wrap\">\n")
	fmt.Fprintf(&b, "<div class=\"header-row\"><h1>GitHub Insights — @%s</h1>\n", ht.EscapeString(agg.Owner))
	b.WriteString("<button class=\"theme-toggle\" id=\"theme-toggle\" type=\"button\" aria-pressed=\"false\">Switch to dark mode</button></div>\n")
	fmt.Fprintf(&b, "<p class=\"muted\">All <b>%s</b> repositories (%d analysed%s) · generated %s ·\ntraffic window %s (GitHub keeps 14 days) · release &amp; package downloads are lifetime totals</p>\n\n",
		scopeLabel, agg.RepoCount, archivedNote, agg.GeneratedAt, window)
	b.WriteString("<div class=\"cards\">\n")
	cards := []struct{ n, l string }{
		{commas(agg.RepoCount), "repos analysed" + archivedCardNote},
		{commas(agg.TotalStars), "stars (all repos)"},
		{commas(agg.TotalForks), "forks (all repos)"},
		{commas(agg.TotalViews14d), fmt.Sprintf("repo views · 14d (sum)<br>%s sum of per-repo uniques", commas(agg.TotalViewsUniques14dSum))},
		{commas(agg.TotalClones14d), fmt.Sprintf("git clones · 14d (sum)<br>%s sum of per-repo uniques", commas(agg.TotalClonesUniques14dSum))},
		{commas(agg.TotalReleaseDownloads), fmt.Sprintf("release asset downloads · lifetime<br>across %d repos", agg.ReposWithDownloads)},
		{commas(agg.TotalPackageDownloads), fmt.Sprintf("package pulls/downloads · lifetime<br>%d package(s) · source: %s", agg.PackageCount, ht.EscapeString(pkgSource))},
	}
	for _, c := range cards {
		fmt.Fprintf(&b, " <div class=\"card\"><div class=\"n\">%s</div><div class=\"l\">%s</div></div>\n", c.n, c.l)
	}
	b.WriteString("</div>\n")
	if pkgWarn != "" {
		b.WriteString(pkgWarn + "\n")
	}
	fmt.Fprintf(&b, "\n<div class=\"panel\"><h2 style=\"margin-top:0\">Clones per day — all repos summed</h2>%s\n<h2>Views per day — all repos summed</h2>%s</div>\n\n",
		svgArea(dailyClones, ""), svgArea(dailyViews, "#9333ea"))
	fmt.Fprintf(&b, "<h2>Top repositories by git clones (14 days)</h2>\n<div class=\"panel\">%s</div>\n\n", svgBars(byClones))
	fmt.Fprintf(&b, "<h2>Top repositories by repo views (14 days)</h2>\n<div class=\"panel\">%s</div>\n\n", svgBars(byViews))
	fmt.Fprintf(&b, "<h2>Top repositories by release downloads (lifetime)</h2>\n<div class=\"panel\">%s</div>\n\n", svgBars(byDownloads))
	b.WriteString(releaseSection)
	fmt.Fprintf(&b, "<h2>Packages — pulls / downloads (lifetime)</h2>\n<div class=\"panel\"><table><tr><th>Package</th><th>Type</th><th>Visibility</th><th>Total downloads</th><th>Versions (newest first)</th></tr>\n%s</table>\n", pkgRowsStr)
	fmt.Fprintf(&b, "<p class=\"muted\">Source: %s. “Downloads” for container packages = pulls of that image\n(all platforms/tags count separately, as GitHub reports them).</p></div>\n\n", ht.EscapeString(pkgSource))
	b.WriteString(flagSection)
	b.WriteString(`<h2>Every repository — public and private shown separately</h2>
<p class="muted">Public and private repos are in separate sections, each further split into newer / archived / older tables.
Each table is sorted by last push, newest first (click a column header in a table to sort that table).
Archived repos are grouped separately regardless of date, so every repo appears exactly once.
`)
	fmt.Fprintf(&b, "<span class=\"pill pill-active\">active</span> = not archived, pushed within 90 days of %s (%d repos, green row) ·\n", refStr, activeCount)
	fmt.Fprintf(&b, "<span class=\"pill pill-recent\">recent</span> = within 365 days (%d repos, pale-yellow row) ·\n", recentCount)
	fmt.Fprintf(&b, "<span class=\"pill pill-archive\">archive candidate</span> = not archived, no push &gt;3 years (%d repos, red row) ·\n", archiveCount)
	fmt.Fprintf(&b, "<span class=\"pill pill-stale\">stale — review</span> = no push 1–3 years (%d repos, orange row).</p>\n", staleCount)
	b.WriteString(tablesB.String())
	b.WriteString(`<h2>How to read this</h2>
<div class="panel" style="font-size:15px;line-height:1.6">
<ul>
<li><b>Views / clones</b> — GitHub Traffic API, last 14 days only; older history is not available via API.
Clones include CI systems and mirrors, not just humans. “Uniques” are per-repo: the same visitor
cloning 3 repos counts 3× in cross-repo sums, so totals are <i>sums of per-repo uniques</i>, not people.</li>
<li><b>Release downloads</b> — lifetime count of release-asset downloads (binaries, tarballs, installers…). <i>Per day:</i> GitHub offers no historical daily breakdown, so per-asset counts are snapshotted each run (<code>release_snapshots.jsonl</code>) and diffed — daily deltas in <code>release_downloads_daily.csv</code> accrue from the run after the baseline.</li>
<li><b>Package pulls</b> — GitHub Packages lifetime downloads/pulls per version, summed over versions.</li>
<li><b>Active / recent highlight</b> — based on last-push date relative to the snapshot date: <i>active</i> = pushed ≤90 days ago (green), <i>recent</i> = ≤365 days (pale yellow); archived repos are never highlighted. Tables are nested by visibility (public, then private), each split into newer (≥2020, not archived), archived (any date), older (&lt;2020, not archived).</li>
<li><b>Archive flags</b> — <i>archive candidate</i> = not archived and no push for &gt;3 years (red); <i>stale — review</i> = no push for 1–3 years (orange). Flags are advisory only: check the clones/views/download columns in the flagged table before archiving (archiving is reversible).</li>
<li>Companion files: <code>repos.csv</code>, <code>traffic_daily.csv</code>, <code>releases.csv</code>,
<code>packages.csv</code>, <code>insights.json</code> (full payload incl. daily series, referrers &amp; paths).</li>
</ul></div>

`)
	fmt.Fprintf(&b, "<footer>Generated by gh-census %s · owner @%s · %s</footer>\n", version, ht.EscapeString(agg.Owner), agg.GeneratedAt)
	b.WriteString("</div>\n")
	b.WriteString(bottomScript)
	b.WriteString("\n</body></html>")
	return b.String()
}

func pkgTotalOf(p PackageOut) int {
	if p.TotalDownloads == nil {
		return 0
	}
	return *p.TotalDownloads
}

func buildMD(agg *Aggregates, records []*RepoRecord, packages []PackageOut, pkgSource string, relHist ReleaseHist) string {
	ranked := func(fn func(*RepoRecord) int, n int) []kv {
		sorted := append([]*RepoRecord{}, records...)
		sort.Slice(sorted, func(i, j int) bool { return fn(sorted[i]) > fn(sorted[j]) })
		var out []kv
		for _, r := range sorted {
			if len(out) >= n {
				break
			}
			if v := fn(r); v > 0 {
				out = append(out, kv{r.Name, v})
			}
		}
		return out
	}
	scopeWord := "public repositories"
	for _, r := range records {
		if r.Private {
			scopeWord = "public + private repositories"
			break
		}
	}
	var L []string
	L = append(L, fmt.Sprintf("# GitHub Insights — @%s (%s)", agg.Owner, scopeWord), "")
	scopeLine := fmt.Sprintf("Generated: %s · Repos analysed: **%d**", agg.GeneratedAt, agg.RepoCount)
	if agg.ArchivedExcludedCount > 0 {
		listed := agg.ListedRepoCount
		if listed == 0 {
			listed = agg.PublicRepoCount
		}
		scopeLine += fmt.Sprintf(" (%d archived repos excluded; %d listed total)", agg.ArchivedExcludedCount, listed)
	}
	window := "? → ?"
	if len(agg.TrafficWindow) > 0 {
		window = agg.TrafficWindow[0] + " → " + agg.TrafficWindow[len(agg.TrafficWindow)-1]
	}
	L = append(L, scopeLine+" · Traffic window: "+window+" (GitHub keeps 14 days)", "")
	L = append(L, "## Headline numbers", "",
		"| Metric | Total |", "|---|---|",
		fmt.Sprintf("| Stars (all repos) | %s |", commas(agg.TotalStars)),
		fmt.Sprintf("| Forks (all repos) | %s |", commas(agg.TotalForks)),
		fmt.Sprintf("| Repo views, 14d (sum; %d repos had any) | %s |", agg.ReposWithViews14d, commas(agg.TotalViews14d)),
		fmt.Sprintf("| ↳ sum of per-repo view uniques, 14d | %s |", commas(agg.TotalViewsUniques14dSum)),
		fmt.Sprintf("| Git clones, 14d (sum; %d repos had any) | %s |", agg.ReposWithClones14d, commas(agg.TotalClones14d)),
		fmt.Sprintf("| ↳ sum of per-repo clone uniques, 14d | %s |", commas(agg.TotalClonesUniques14dSum)),
		fmt.Sprintf("| Release asset downloads, lifetime (%d repos) | %s |", agg.ReposWithDownloads, commas(agg.TotalReleaseDownloads)),
		fmt.Sprintf("| Package pulls/downloads, lifetime (%d pkgs, source `%s`) | %s |", agg.PackageCount, pkgSource, commas(agg.TotalPackageDownloads)))
	addRanked := func(title string, pairs []kv) {
		L = append(L, "", title, "")
		if len(pairs) == 0 {
			L = append(L, "(none)")
			return
		}
		for i, p := range pairs {
			L = append(L, fmt.Sprintf("%d. `%s` — %s", i+1, p.label, commas(p.val)))
		}
	}
	addRanked("## Top by git clones (14 days)", ranked(func(r *RepoRecord) int { return r.Clones.Count }, 10))
	addRanked("## Top by repo views (14 days)", ranked(func(r *RepoRecord) int { return r.Views.Count }, 10))
	addRanked("## Top by release downloads (lifetime)", ranked(func(r *RepoRecord) int { return r.Releases.TotalDownloads }, 10))

	L = append(L, "", "## Release downloads per day (tracked by snapshots)", "")
	if len(relHist.DailyTotals) > 0 {
		L = append(L, fmt.Sprintf("Snapshots: %d since %s (per-asset cumulative counts diffed between runs; run daily for daily granularity).", relHist.SnapshotCount, relHist.BaselineAt[:10]), "",
			"| Date | Downloads (all analysed repos) |", "|---|---|")
		for i := len(relHist.DailyTotals) - 1; i >= 0 && i >= len(relHist.DailyTotals)-14; i-- {
			d := relHist.DailyTotals[i]
			L = append(L, fmt.Sprintf("| %s | %s |", d.Date, commas(d.Downloads)))
		}
		L = append(L, "", "Full per-repo/per-asset series: `release_downloads_daily.csv`, `release_asset_downloads_daily.csv`.")
	} else if relHist.SnapshotCount > 0 {
		L = append(L, fmt.Sprintf("Baseline captured %s — GitHub gives only lifetime cumulative asset counts (no historical daily breakdown), so daily deltas appear from the next run onwards. Lifetime total today: %s.", relHist.BaselineAt, commas(agg.TotalReleaseDownloads)), "")
	} else {
		L = append(L, "Not tracked yet — snapshots are written on each run.")
	}

	L = append(L, "", "## Packages (lifetime pulls/downloads)", "")
	if len(packages) > 0 {
		L = append(L, "| Package | Type | Visibility | Downloads |", "|---|---|---|---|")
		sorted := append([]PackageOut{}, packages...)
		sort.Slice(sorted, func(i, j int) bool { return pkgTotalOf(sorted[i]) > pkgTotalOf(sorted[j]) })
		for _, p := range sorted {
			L = append(L, fmt.Sprintf("| [%s](%s) | %s | %s | %s |", p.Name, p.HTMLURL, p.Type, p.Visibility, commas(pkgTotalOf(p))))
		}
	} else {
		L = append(L, "No packages found.")
	}

	// Archive flags
	refDate, ok := parseDate(agg.GeneratedAt)
	if !ok {
		refDate = time.Now().UTC()
	}
	idle := func(r *RepoRecord) int { return idleDaysAt(r, refDate) }
	var cands, stale []*RepoRecord
	for _, r := range records {
		if r.Archived {
			continue
		}
		switch {
		case idle(r) > 3*365:
			cands = append(cands, r)
		case idle(r) > 365:
			stale = append(stale, r)
		}
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].PushedAt < cands[j].PushedAt })
	sort.Slice(stale, func(i, j int) bool { return stale[i].PushedAt < stale[j].PushedAt })
	L = append(L, "", fmt.Sprintf("## Flagged for archive — %d repos (%d archive candidates · %d stale — review)", len(cands)+len(stale), len(cands), len(stale)), "",
		"Advisory only (relative to snapshot date above): **archive candidate** = not archived, no push for >3 years; **stale — review** = no push for 1–3 years. Check usage before archiving; cloning counts include CI/bot traffic.", "")
	for _, sec := range []struct {
		title string
		list  []*RepoRecord
	}{
		{"Archive candidates (>3 years idle)", cands},
		{"Stale — review (1–3 years idle)", stale},
	} {
		L = append(L, fmt.Sprintf("### %s — %d", sec.title, len(sec.list)), "")
		if len(sec.list) > 0 {
			L = append(L, "| Repo | Last push | Idle | Clones 14d | Views 14d | Release downloads |", "|---|---|---|---|---|---|")
			for _, r := range sec.list {
				L = append(L, fmt.Sprintf("| [%s](%s) | %s | %.1fy | %d | %d | %s |",
					r.Name, r.HTMLURL, r.PushedAt[:10], float64(idle(r))/365.0, r.Clones.Count, r.Views.Count, commas(r.Releases.TotalDownloads)))
			}
		} else {
			L = append(L, "(none)")
		}
		L = append(L, "")
	}
	L = append(L, "## Notes", "",
		"- Traffic (views/clones) is only retained for 14 days by GitHub; release & package downloads are lifetime cumulative.",
		"- “Uniques” are per-repo — cross-repo sums count a visitor once per repo visited, they are not counts of distinct people.",
		"- Clone counts include CI/automation and mirrors, not only interactive human clones.",
		"- Full per-repo table, daily series and referrers/paths: see `report.html`, `repos.csv`, `traffic_daily.csv`, `insights.json`.",
		"")
	return strings.Join(L, "\n")
}
