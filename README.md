# Circle Lens download numbers

Read on 2027-01-02 (UTC) by the [stats workflow](https://github.com/fauzulkc/circle-lens/blob/main/.github/workflows/stats.yml), once a day. GitHub keeps only lifetime totals, so the CSV files here are the history, which starts on 2026-10-11.

## Downloads

| | Last 7 days | Last 30 days | All time |
|---|--:|--:|--:|
| Windows app, from the download links | 25 | 100 | 456 |
| Browser extension, from the download links | 7 | 43 | 134 |
| Website script, from the releases | 0 | 0 | 3 |
| Website package, from npm | 16 | 125 | 1,001 |
| Website script, loads through jsDelivr | 144 | 843 | 2,520 |

- **The download links** are `releases/latest/download/CircleLens-Setup.exe` and `circle-lens-extension.zip`, the ones the website, README and llms.txt give: someone getting it, or getting it again.
- The release rows show a week or a month once the history goes back that far.
- npm counts include mirrors and bots. jsDelivr counts loads of the script on other sites' pages, not sites. Both report a day or two late.

## Installed apps still in use

A copy with "Update automatically" on (the default) downloads each new version once, as `CircleLens-Setup-<version>.exe`. So once a version has been the latest for a week or so, its update downloads are about the number of copies used that week. A copy that skips a version, because it was off or a newer one came out first, isn't in that version's count. The counts also include winget installs, winget's validation bots, downloads from the release page and the maintainer's own copy.

| Version | Released | Latest for | Update downloads | App, from the links | Extension, from the links |
|---|---|--:|--:|--:|--:|
| v1.3.0-preview.2 | 2026-10-13 | 82 days so far | 0 | 0 | 0 |
| v1.3.0-preview.1 | 2026-10-12 | 2 h | 0 | 0 | 0 |
| v1.2.3 | 2026-10-11 | 25 h | 68 | 405 | 125 |
| v1.2.2 | 2026-10-11 | under 1 h | 11 | 7 | 2 |
| v1.2.1 | 2026-10-11 | under 1 h | 7 | 12 | 2 |
| v1.2.0 | 2026-10-11 | 1 h | 7 | 8 | 2 |
| v1.1.0 | 2026-10-11 | under 1 h | 6 | 4 | 0 |
| v1.0.0 | 2026-10-11 | under 1 h | 5 | 4 | 0 |
| v0.9.0 | 2026-10-11 | under 1 h | 5 | 7 | 1 |
| v0.8.0 | 2026-10-11 | under 1 h | 6 | 3 | 0 |

## Repository

33 stars, 1 fork, 0 watching.

Traffic (views, visitors, referrers) isn't saved: it needs the `TRAFFIC_TOKEN` secret ([RELEASING.md](https://github.com/fauzulkc/circle-lens/blob/main/RELEASING.md#download-numbers)).
