# gh-census

> A periodic census of any GitHub user or organization — traffic, clones, and downloads, snapshotted daily.

Pulls GitHub Insights (traffic, clones, release downloads, package pulls)
for **all repositories owned by any GitHub user or organization** and builds a report.
The target is selected with `--owner`/`--org` (or the `GH_ANALYSIS_OWNER` env var);
listing and package endpoints adapt to the owner kind (own user account, other user, or org).

## Run

```bash
# Token scopes needed: repo, read:packages (plus org membership for private org repos)
export GITHUB_TOKEN=<your-token>     # or rely on `gh auth token` if gh is installed

go build -o gh-census .                                   # single static binary, stdlib only
./gh-census --owner <user-or-org>                          # -> ./output
GH_ANALYSIS_OWNER=<org> ./gh-census                        # env var works too
./gh-census --org <org> --limit 3                          # smoke test on 3 repos
./gh-census --owner <user> --out <dir> --workers 10
./gh-census --owner <user-or-org> --include-archived       # default: archived repos are excluded
./gh-census --owner <user-or-org> --public-only            # default: public+private where accessible
./gh-census --owner <user-or-org> --archive-old --dry-run  # preview repos idle >3 years
./gh-census --owner <user-or-org> --archive-old            # archive them (token needs repo write access)
./gh-census --version
# short aliases: -u/--owner  -o/--out  -w/--workers  -l/--limit  -i/--include-archived
#                -p/--public-only  -a/--archive-old  -d/--dry-run  -v/--version  -h/--help
```

Or download a prebuilt binary from the [Releases page](https://github.com/<owner>/gh-census/releases)
(macOS/Linux/Windows, amd64/arm64) — no Go or Python required at runtime.

**Releasing:** Actions → *Release* → Run workflow and enter a version (e.g. `v1.2.3`) to tag and publish
a GitHub Release with binaries + checksums, or simply push a `v*` tag.

## Outputs (`output/`)

| File | Contents |
|---|---|
| `report.html` | Self-contained dashboard (open in any browser; charts are inline SVG; light/dark mode via the toggle button, follows the OS preference by default) |
| `REPORT.md` | Markdown summary of the headline numbers |
| `repos.csv` | One row per public repo: stars/forks, 14d views & clones (+uniques), lifetime release downloads |
| `traffic_daily.csv` | One row per repo per day (views/clones + uniques) — for pivots/trends |
| `releases.csv` | One row per release with summed asset downloads |
| `release_downloads_daily.csv` / `release_asset_downloads_daily.csv` | Daily release downloads (per repo / per asset) from snapshot diffs — accrues from the run after the baseline |
| `release_snapshots.jsonl` | Append-only per-asset cumulative download counts, one snapshot per run |
| `packages.csv` | One row per package version with its download/pull count |
| `insights.json` | Full payload incl. daily series, popular referrers & paths |

## How the numbers are defined

- **Views / clones (14 days)** — GitHub Traffic API. GitHub only retains 14 days,
  so there is no lifetime view/clone history via API. `uniques` are per-repo:
  summing across repos counts a visitor once *per repo*, hence totals are
  labelled "sum of per-repo uniques", not distinct people. Clone counts also
  include CI/automation/mirrors.
- **Release downloads (lifetime)** — sum of `download_count` over every asset
  of every release of the repo.
- **Release downloads (daily)** — GitHub exposes only lifetime cumulative counts per asset, with no
  historical daily breakdown, so daily numbers are tracked going forward: every run appends a snapshot
  of per-asset counts to `output/release_snapshots.jsonl`, and consecutive snapshots are diffed into
  `release_downloads_daily.csv` (per repo per day) and `release_asset_downloads_daily.csv` (per asset).
  The first run is a baseline; run the script daily (e.g. cron/launchd) for daily granularity.
- **Package pulls (lifetime)** — GitHub Packages API per-version
  `downloads_count`, summed over versions (container pulls count per
  tag/platform as GitHub reports them). Needs the `read:packages` scope;
  without it the script falls back to the public package pages and flags the
  source as `web_scrape` in the report/`insights.json`.
- **Scope** — by default all *non-archived* repos are analysed: public + private when run for your
  own account (pass `--public-only` for public only; the excluded archived count is recorded in
  `insights.json` as `archived_excluded_count`, pass `--include-archived` to include archived repos).
  Each repo's visibility is recorded (`private` flag in JSON/`repos.csv`, separate tables in the HTML) — note the
  generated report therefore contains private repo names, so keep `output/` local/private.
- **Repo tables / highlighting (HTML)** — repos are shown in separate **Public** and **Private**
  sections, each split into three non-overlapping tables (each sorted by last push desc):
  *newer* (last push ≥ 2020‑01‑01, not archived), *archived* (any date), *older* (last push
  < 2020‑01‑01, not archived) — archived takes precedence so every repo appears exactly once.
  Rows are highlighted *active* (green, ≤90 days since last
  push at snapshot time) or *recent* (pale yellow, ≤365 days); archived repos are never highlighted.
  Repos are also flagged for archive review (advisory, in the HTML "Flagged for archive" table and
  in `REPORT.md`): *archive candidate* (red) = not archived, no push >3 years; *stale — review*
  (orange) = no push 1–3 years. With `--archive-old` the CLI archives the >3-year candidates itself
  (after a live pre-check per repo; `--dry-run` only lists them). Archiving is reversible via the API.

## Snapshot in `output/`

Generated 2026-12-14 — see `output/REPORT.md` for the headline numbers.
Re-running the script refreshes everything (traffic is a rolling 14-day window).
