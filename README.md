# Google Maps Scraper

<p align="center">
  <a href="https://github.com/gosom/google-maps-scraper/stargazers"><img src="https://img.shields.io/github/stars/gosom/google-maps-scraper?style=social" alt="GitHub Stars"></a>
  <a href="https://github.com/gosom/google-maps-scraper/network/members"><img src="https://img.shields.io/github/forks/gosom/google-maps-scraper?style=social" alt="GitHub Forks"></a>
  <a href="https://twitter.com/intent/tweet?text=Powerful%20open-source%20Google%20Maps%20scraper%20-%20extract%20business%20data%20at%20scale%20with%20CLI%2C%20Web%20UI%2C%20or%20REST%20API&url=https%3A%2F%2Fgithub.com%2Fgosom%2Fgoogle-maps-scraper&hashtags=golang,webscraping,googlemaps,opensource"><img src="https://img.shields.io/twitter/url/http/shields.io.svg?style=social" alt="Tweet"></a>
</p>

[![Build Status](https://github.com/gosom/google-maps-scraper/actions/workflows/build.yml/badge.svg)](https://github.com/gosom/google-maps-scraper/actions/workflows/build.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/gosom/google-maps-scraper)](https://goreportcard.com/report/github.com/gosom/google-maps-scraper)
[![GoDoc](https://godoc.org/github.com/gosom/google-maps-scraper?status.svg)](https://godoc.org/github.com/gosom/google-maps-scraper)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)
[![Discord](https://img.shields.io/badge/Discord-Join%20Chat-7289DA?logo=discord&logoColor=white)](https://discord.gg/fpaAVhNCCu)

<p align="center">
  <a href="#quick-start">Quick start</a> ·
  <a href="#use-with-an-mcp-client">MCP server</a> ·
  <a href="#use-an-ai-agent">Agent skill</a> ·
  <a href="#choose-a-mode">Modes & data</a> ·
  <a href="#documentation">Documentation</a> ·
  <a href="#sponsored-by">Sponsors</a> ·
  <a href="https://discord.gg/fpaAVhNCCu">Community</a>
</p>

**Turn Google Maps searches into business data you can use.**

Get names, phone numbers, websites, ratings, hours, and locations in CSV or JSON. Add website email extraction and reviews when you need more detail.

Run locally with the CLI, Web UI, REST API, or directly from an AI agent. Free and open source under the MIT license. No Google Maps API key required.

**Agent-ready with a local MCP server and an agent skill.** Ask Codex or Claude Code to find businesses by city, show a few listed contacts in chat, and save the full list as a CSV. The client starts the scraper itself, so you can leave the Web UI closed. [Set up MCP](#use-with-an-mcp-client) · [Get the skill](#use-an-ai-agent)

## Featured Sponsor

<p>
  <a href="https://go.gosom.dev/out?placement=readme-featured&amp;to=https%3A%2F%2Fwww.webshare.io%2F%3Freferral_code%3D0q3l81eet8mp">
    <img src="./img/webshare-mapsscraper-banner.png" alt="Webshare — Use MAPSSCRAPER20 for 20% off your first purchase" width="600">
  </a>
</p>

<p>The most affordable premium proxies across 195 countries &amp; 80+ million IPs, plus a FREE plan for new users.</p>

<p>Use code <code>MAPSSCRAPER20</code> for <strong>20% off your first purchase</strong>.</p>

<p><a href="https://go.gosom.dev/out?placement=readme-featured&amp;to=https%3A%2F%2Fwww.webshare.io%2F%3Freferral_code%3D0q3l81eet8mp">Visit Webshare →</a></p>

## Quick Start

*Sponsored by Scrap.io*

[**No time for code?** Extract ALL Google Maps listings of a country in 2 clicks, without keywords or limits. **Try it now for free**](https://go.gosom.dev/out?placement=readme-quick-start&to=https%3A%2F%2Fscrap.io%3Futm_medium%3Dads%26utm_source%3Dgithub_gosom_gmap_scraper%26utm_content%3Dquick_start)

<p>
  <a href="https://go.gosom.dev/out?placement=readme-quick-start&amp;to=https%3A%2F%2Fscrap.io%3Futm_medium%3Dads%26utm_source%3Dgithub_gosom_gmap_scraper%26utm_content%3Dquick_start">
    <img src="./img/scrap-io-banner.png" alt="Extract Google Maps listings with Scrap.io" width="600">
  </a>
</p>

### Use an AI Agent

In Codex or Claude Code, connect Google Maps Scraper once with the [setup prompt](#install-with-one-prompt). Then paste this into chat.

```text
Find up to 10 cafés within 2 km of central Athens, Greece. Show me three with their addresses and ratings, and give me the full CSV.
```

The agent shows up to three cafés in chat and links a local CSV with every result from the search. You can use MCP on its own. The optional agent skill also supports CLI and Docker. [More prompts to copy](#more-prompts-to-copy) · [Install the skill](INSTALL_FOR_AGENTS.md#install-the-agent-skill)

### Command Line

With Docker installed, paste these commands into a terminal on macOS, Linux, or Windows with WSL. Change `cafes in Athens, Greece` to your own search.

```bash
mkdir -p gmaps-output
printf '%s\n' 'cafes in Athens, Greece' > gmaps-queries.txt

docker run --rm \
  -v gmaps-playwright-cache:/opt \
  -v "$PWD/gmaps-queries.txt:/queries.txt:ro" \
  -v "$PWD/gmaps-output:/out" \
  gosom/google-maps-scraper \
  -input /queries.txt \
  -results /out/results.csv \
  -depth 1 \
  -exit-on-inactivity 3m
```

Open **`gmaps-output/results.csv`** in your spreadsheet app. The first run downloads the image and browser files. The command exits after three minutes without activity.

Add `-email` to collect emails from business websites. For JSON Lines output (one business per line), replace `-results /out/results.csv` with `-json -results /out/results.jsonl`. The file will be saved as `gmaps-output/results.jsonl`.

Email extraction checks the listed website page first. If it finds no usable email, it follows up to three same-site contact/about links from that page, prioritizing contact pages and stopping at the first page with usable emails. Each email page has a 10-second fetch timeout and a 2 MiB response limit. Failed pages do not discard the business result.

Email pages use HTTP fetching without executing website scripts or loading subresources. Requests are restricted to public IP addresses, and contact-page redirects must stay on the same site. Configured HTTP/HTTPS and SOCKS5 proxies are supported; HTTP/HTTPS proxies must allow CONNECT tunnels to website ports (usually 80 and 443). Sites that require JavaScript to expose their email may return no email.

**No Docker?** [Download a release binary](https://github.com/gosom/google-maps-scraper/releases/latest) and follow the [binary instructions](#installation). No Go installation is needed.

### Web UI

With Docker installed:

```bash
mkdir -p gmapsdata

docker run --rm \
  -v gmaps-playwright-cache:/opt \
  -v "$PWD/gmapsdata:/gmapsdata" \
  -p 8080:8080 \
  gosom/google-maps-scraper \
  -data-folder /gmapsdata
```

Open **http://localhost:8080**, create a job, and download its results. Your jobs are saved in `gmapsdata`.

## Use with an MCP Client

The server runs locally over stdio. City names resolve locally and the default search covers a grid around the city center. Results stay on your machine as CSV and JSONL. The agent can show three rows, share the whole file, or reconnect to a running job.

### Install with one prompt

Paste this into Codex or Claude Code. If you are trying an unreleased branch, open the client in that checkout first. For manual setup, use the [Codex CLI](#codex-cli) or [Claude Code](#claude-code) commands below.

```text
Set up Google Maps Scraper for this client. Use the current checkout if available,
or clone https://github.com/gosom/google-maps-scraper.
Follow the manual setup steps in the README and install the skill from the same checkout.
Verify the connection. If I need a new session, tell me how to open it.
Give me the Athens café prompt to paste when setup is complete.
```

### 1. Get an MCP-enabled binary

On macOS, Linux, or WSL, build from a checkout that contains this MCP section. Run these commands from the repository root with Go installed.

```bash
gmaps_bin="$HOME/.local/bin/google-maps-scraper-mcp"
mkdir -p "$(dirname "$gmaps_bin")"
go build -o "$gmaps_bin" .
"$gmaps_bin" -mcp -help
```

If you already have a release binary, set `gmaps_bin` to its absolute path and run the same help check. A compatible binary prints `Usage of -mcp:` and lists `-data-folder`. If your release predates MCP, build from the checkout.

For detailed mode, install the browser runtime once. Fast mode and website email lookup work without this step.

```bash
PLAYWRIGHT_INSTALL_ONLY=1 "$gmaps_bin"
```

### 2. Register the server

Run the block for your client in the same terminal. Both clients launch the binary over stdio.

#### Codex CLI

```bash
codex mcp add google-maps-scraper -- "$gmaps_bin" -mcp
codex mcp list
codex
```

#### Claude Code

```bash
claude mcp add --transport stdio --scope user google-maps-scraper -- "$gmaps_bin" -mcp
claude mcp list
claude
```

Claude Code's user scope makes the server available across your local projects. [Codex MCP documentation](https://learn.chatgpt.com/docs/extend/mcp?surface=cli) · [Claude Code MCP documentation](https://code.claude.com/docs/en/mcp)

### 3. Verify with a search

In the new session, enter `/mcp` and look for `google-maps-scraper`. Then paste this into chat.

```text
Find up to 10 cafés within 2 km of central Athens, Greece. Show me three with their addresses and ratings, and give me the full CSV.
```

Look for a `start_scrape` call. The agent should report how many cafés it found and link the finished CSV. A search can return fewer than 10. If the job stops early, the agent should tell you and label any saved results as partial.

### More prompts to copy

**See more of the same results**

```text
Show me the next three cafés from that Athens search, with their addresses and ratings.
```

**Get the file in a new chat**

```text
Find my most recent café search in Athens, Greece, and give me its CSV when it’s finished.
```

**Start a search with website emails**

```text
Find up to 10 cafés in Athens, Greece. Check their websites for public email addresses and give me the CSV.
```

**Start a search in the background**

```text
Start a background search for up to 30 cafés in Athens, Greece. Give me the job ID so I can check back later.
```

**Stop the running search**

```text
Stop my running Athens café search and give me the results collected so far.
```

The default search uses fast mode, including for email lookups. Ask for review text to open individual listings in detailed mode.

### Other stdio clients

For clients that accept an `mcpServers` JSON object, use the absolute path to the same binary.

```json
{
  "mcpServers": {
    "google-maps-scraper": {
      "command": "/path/to/google-maps-scraper",
      "args": ["-mcp"]
    }
  }
}
```

### Coverage and results

The city grid covers an approximate area and spreads the result limit across its cells. Ask for a nearby search or specify a radius for a centered search. Provide bounds to grid a specific area. The bundled city index uses GeoNames data under CC BY 4.0 and includes supplemental Cyprus locality names. [GeoNames](https://www.geonames.org/export/) · [License](https://creativecommons.org/licenses/by/4.0/) · [Cyprus locality names](https://data.gov.cy/el/resource/lau2-codes-and-names) · [Latsia coordinates](https://www.geonames.org/postal-codes/CY/04/nicosia-district.html)

<details>
<summary>MCP tool arguments for client developers</summary>

| What the user wants | How the MCP client can get it |
|---|---|
| A few businesses in chat | Call `start_scrape` with `response: "preview"`. It waits up to 20 seconds and returns up to three rows, the job status, and available export paths. Use `fields` to select columns. |
| Only the file | Use `response: "export"`. Counts and paths fit in one response when the job finishes within 20 seconds. |
| Results as they arrive | Use `response: "live"` for the first rows. Pass `next_offset` as `offset` to `get_scrape_results` with `wait_for: "rows"` for the next page. |
| A background job | Omit `response` to get the job ID immediately. You can close the client, reconnect, and find the job with `list_scrapes`. |

When the user asks for the finished file, pass the same `job_id` to `get_scrape_results` while the status is `queued` or `running`. Each call waits up to 20 seconds by default. Report `result_count` and link `csv_path` when the job completes. For a failed, interrupted, or cancelled job, label any available file as partial. Use `view: "export"` for paths only, `view: "full"` for full records within the page size limit, or `wait_for: "none"` for an immediate snapshot.

</details>

To change where jobs and exports are saved, add `"-data-folder", "/path/to/jobs"` to the client's arguments.

<a id="features"></a>

## Choose a Mode

The table describes CLI modes. The MCP server selects fast mode by default and can add a separate website email lookup to a fast search.

| What you need | Use | How it works |
|---|---|---|
| Business details, with optional reviews and emails | **Default mode** | Opens individual Google Maps listings. Add `-email` to visit business websites or `-extra-reviews` for more reviews. |
| Business lists without opening a browser | **Fast mode** | Fetches search results over HTTP. Use `-geo` for one center or `-grid-bbox` for an area. |

Both modes extract names, categories, addresses, phone numbers, websites, hours, ratings, review totals, coordinates, place IDs, listing links, and CIDs when available.

Fast mode includes descriptions, amenities, and booking or ordering links when available. It includes ratings and review totals, but not individual reviews, star-by-star breakdowns, or owner details. Add `-email` to check business websites. See [Fast Mode](#fast-mode) for an example.

Available fields and results depend on what Google returns. A search is not a complete directory of every business in an area.

<details>
<summary><strong>See the scraper in action</strong></summary>

![Google Maps Scraper demo](img/example.gif)

</details>

## Sponsored By

These sponsors help support development and maintenance of Google Maps Scraper.

<table width="100%">
  <tr>
    <td align="center" valign="middle" width="33%">
      <a href="https://go.gosom.dev/out?placement=readme-sponsor-grid&amp;to=https%3A%2F%2Fbyteful.com%2F">
        <img src="./img/sponsors/byteful.svg" alt="Byteful" width="250" height="100"><br>
        <strong>Byteful</strong>
      </a>
    </td>
    <td align="center" valign="middle" width="33%">
      <a href="https://go.gosom.dev/out?placement=readme-sponsor-grid&amp;to=https%3A%2F%2Fwww.coreclaw.com%2F%3Futm_source%3Dgithub%26utm_medium%3Dreferral%26utm_campaign%3Dgosom%26utm_term%3D%26utm_id%3Dgosom">
        <img src="./img/sponsors/coreclaw.svg" alt="Coreclaw" width="250" height="100"><br>
        <strong>Coreclaw</strong>
      </a>
    </td>
    <td align="center" valign="middle" width="33%">
      <a href="https://go.gosom.dev/out?placement=readme-sponsor-grid&amp;to=https%3A%2F%2Feveryinfra.com%2Fapp%3Fref%3Dgosom">
        <img src="./img/sponsors/everyinfra.svg" alt="EveryInfra" width="250" height="100"><br>
        <strong>EveryInfra</strong>
      </a>
    </td>
  </tr>
  <tr>
    <td align="center" valign="middle" width="33%">
      <a href="https://go.gosom.dev/out?placement=readme-sponsor-grid&amp;to=https%3A%2F%2Fevomi.com%3Futm_source%3Dgithub%26utm_medium%3Dbanner%26utm_campaign%3Dgosom-maps">
        <img src="./img/sponsors/evomi.svg" alt="Evomi" width="250" height="100"><br>
        <strong>Evomi</strong>
      </a>
    </td>
    <td align="center" valign="middle" width="33%">
      <a href="https://go.gosom.dev/out?placement=readme-sponsor-grid&amp;to=https%3A%2F%2Fgmapsextractor.com%3Futm_source%3Dgithub%26utm_medium%3Dbanner%26utm_campaign%3Dgosom">
        <img src="./img/sponsors/g-maps-extractor.svg" alt="G Maps Extractor" width="250" height="100"><br>
        <strong>G Maps Extractor</strong>
      </a>
    </td>
    <td align="center" valign="middle" width="33%">
      <a href="https://go.gosom.dev/out?placement=readme-sponsor-grid&amp;to=https%3A%2F%2Fhasdata.com%2Fscrapers%2Fgoogle-maps%3Futm_source%3Dgithub%26utm_medium%3Dsponsorship%26utm_campaign%3Dgosom">
        <img src="./img/sponsors/hasdata.svg" alt="HasData" width="250" height="100"><br>
        <strong>HasData</strong>
      </a>
    </td>
  </tr>
  <tr>
    <td align="center" valign="middle" width="33%">
      <a href="https://go.gosom.dev/out?placement=readme-sponsor-grid&amp;to=https%3A%2F%2Fgo.nodemaven.com%2FGoogleMapsScrapperoctober">
        <img src="./img/sponsors/nodemaven.svg" alt="NodeMaven" width="250" height="100"><br>
        <strong>NodeMaven</strong>
      </a>
    </td>
    <td align="center" valign="middle" width="33%">
      <a href="https://go.gosom.dev/out?placement=readme-sponsor-grid&amp;to=https%3A%2F%2Fproxylane.dev%2Fgo%2Fgmaps-gh">
        <img src="./img/proxylane-logo.png" alt="ProxyLane" width="250" height="100"><br>
        <strong>ProxyLane</strong>
      </a>
    </td>
    <td align="center" valign="middle" width="33%">
      <a href="https://go.gosom.dev/out?placement=readme-sponsor-grid&amp;to=https%3A%2F%2Fwww.rapidproxy.io%2F%3Fref%3Dgosom">
        <img src="./img/sponsors/rapidproxy.svg" alt="RapidProxy" width="250" height="100"><br>
        <strong>RapidProxy</strong>
      </a>
    </td>
  </tr>
  <tr>
    <td align="center" valign="middle" width="33%">
      <a href="https://go.gosom.dev/out?placement=readme-sponsor-grid&amp;to=https%3A%2F%2Fscrap.io%3Futm_medium%3Dads%26utm_source%3Dgithub_gosom_gmap_scraper">
        <img src="./img/sponsors/scrap-io.svg" alt="Scrap.io" width="250" height="100"><br>
        <strong>Scrap.io</strong>
      </a>
    </td>
    <td align="center" valign="middle" width="33%">
      <a href="https://go.gosom.dev/out?placement=readme-sponsor-grid&amp;to=https%3A%2F%2Fwww.searchapi.io%2Fgoogle-maps%3Fvia%3Dgosom%26utm_source%3Dgithub%26utm_medium%3Dsponsorship%26utm_campaign%3Dgosom">
        <img src="./img/sponsors/searchapi.svg" alt="SearchApi" width="250" height="100"><br>
        <strong>SearchApi</strong>
      </a>
    </td>
    <td align="center" valign="middle" width="33%">
      <a href="https://go.gosom.dev/out?placement=readme-sponsor-grid&amp;to=https%3A%2F%2Fserpapi.com%2F%3Futm_source%3Dgoogle-maps-scraper">
        <img src="./img/sponsors/serpapi.svg" alt="SerpApi" width="250" height="100"><br>
        <strong>SerpApi</strong>
      </a>
    </td>
  </tr>
  <tr>
    <td align="center" valign="middle" width="33%">
      <a href="https://go.gosom.dev/out?placement=readme-sponsor-grid&amp;to=https%3A%2F%2Ftalordata.com%2F%3Fcampaignid%3Df01u8cHondg2qA47%26utm_source%3Dgithub%26utm_term%3Dgooglemaps">
        <img src="./img/sponsors/talordata.svg" alt="TalorData" width="250" height="100"><br>
        <strong>TalorData</strong>
      </a>
    </td>
  </tr>
</table>

[View all sponsors and offers](SPONSORS.md) · [Become a sponsor](https://github.com/sponsors/gosom)

## Documentation

Open a topic below, or use the [recipes](docs/recipes.md) for common workflows.

<a id="installation"></a>

<details>
<summary><strong>Installation: native binary, Docker, or source</strong></summary>

### Download a Binary

1. Open the [latest release](https://github.com/gosom/google-maps-scraper/releases/latest) and expand **Assets**.
2. Download the file for your computer from the table below. Choose the executable, not “Source code”.
3. Put it in a folder for your scraping work. Rename it to `google-maps-scraper` on macOS/Linux or `google-maps-scraper.exe` on Windows.

| Your computer | Filename ends with |
|---|---|
| macOS — Apple Silicon (M1 or newer) | `darwin-arm64` |
| macOS — Intel | `darwin-amd64` |
| Linux — Intel/AMD 64-bit | `linux-amd64` |
| Linux — ARM64 | `linux-arm64` |
| Windows — Intel/AMD 64-bit | `windows-amd64.exe` |

Open a terminal in that folder. The commands below install the browser runtime and run a small search.

**macOS / Linux:**

```bash
chmod +x google-maps-scraper
PLAYWRIGHT_INSTALL_ONLY=1 ./google-maps-scraper
printf '%s\n' 'cafes in Athens, Greece' > queries.txt
./google-maps-scraper -input queries.txt -results results.csv -depth 1 -exit-on-inactivity 3m
```

**Windows PowerShell:**

```powershell
$env:PLAYWRIGHT_INSTALL_ONLY = "1"
.\google-maps-scraper.exe
Remove-Item Env:PLAYWRIGHT_INSTALL_ONLY
'cafes in Athens, Greece' | Set-Content -Encoding ascii queries.txt
.\google-maps-scraper.exe -input queries.txt -results results.csv -depth 1 -exit-on-inactivity 3m
```

Open `results.csv` in your spreadsheet app. To use the Web UI instead, run the executable without arguments and open **http://localhost:8080**.

Linux may need additional browser system libraries. The AI agent helpers require WSL on Windows; the commands above run the standalone Windows binary.

### Automatic Binary Installation (macOS/Linux)

Prefer to let the installer choose the right binary and verify its checksum?

Run these commands in a terminal. You need Bash and curl, plus `sha256sum` or `shasum`.

```bash
setup_dir=$(mktemp -d)
curl -fsSL https://raw.githubusercontent.com/gosom/google-maps-scraper/main/install.sh -o "$setup_dir/install.sh"
bash "$setup_dir/install.sh"
```

The installer downloads a compatible release, checks its SHA-256 checksum, and installs the browser runtime. It prints the executable path. Use that path in place of `./google-maps-scraper` in the examples below.

To choose a version or install folder, add `--version vX.Y.Z` or `--install-dir DIR` to the last command. Releases without matching binaries and checksums are not supported. Linux may need additional browser system libraries. See the [installation guide](INSTALL_FOR_AGENTS.md) for details.

### Using Docker

The published Docker image uses Playwright:

```bash
docker pull gosom/google-maps-scraper
```

### Build from Source

Requirements: Go 1.27.5+

```bash
git clone https://github.com/gosom/google-maps-scraper.git
cd google-maps-scraper
go mod download

go build
./google-maps-scraper -input example-queries.txt -results results.csv -exit-on-inactivity 3m
```

> First run downloads required browser libraries for Playwright.

</details>

<a id="rest-api"></a>

<details>
<summary><strong>REST API</strong></summary>

When running the web server, a full REST API is available:

| Endpoint | Method | Description |
|----------|--------|-------------|
| `/api/v1/jobs` | POST | Create a new scraping job |
| `/api/v1/jobs` | GET | List all jobs |
| `/api/v1/jobs/{id}` | GET | Get job details |
| `/api/v1/jobs/{id}` | DELETE | Delete a job |
| `/api/v1/jobs/{id}/download` | GET | Download results as CSV |

Full OpenAPI 3.0.3 documentation available at http://localhost:8080/api/docs

</details>

<a id="saas-edition"></a>

<details>
<summary><strong>Self-hosted multi-user platform</strong></summary>

Need a multi-user platform with API keys, admin UI, job queue, workers, and cloud provisioning? Use the optional self-hosted SaaS edition:

```bash
curl -fsSL https://raw.githubusercontent.com/gosom/google-maps-scraper/main/PROVISION | sh
```

See [SaaS documentation](docs/saas.md) for deployment and operations details.
There is also a [5-minute deployment walkthrough](https://gosom.dev/deploy-your-own-maps-scraping-api-in-5-minutes/) and a [YouTube video walkthrough](https://www.youtube.com/watch?v=STG9mZw_nac).

More examples are available in [Recipes](docs/recipes.md). If you need proxies for larger jobs, see [Proxy Sponsors](docs/proxies.md).

</details>

<a id="ai-agent-skill"></a>

<details>
<summary><strong>AI agent skill: setup and workflow</strong></summary>

The AI Agent Skill turns a natural-language lead request into a guided local scraping workflow. It is designed for nontechnical users as well as developers and keeps you in control of the search scope, proxy choice, and output.

If you have not installed it yet:

```bash
npx skills add gosom/google-maps-scraper
```

Paste this into chat.

```text
Find up to 10 cafés in Athens, Greece. Check their websites for public email addresses and give me the CSV.
```

With MCP connected, the agent runs the search directly. For a native CLI or Docker run, the skill walks through these steps.

1. Check setup and the latest skill; check the image when using Docker.
2. Infer sensible search defaults and ask only for missing essentials.
3. Let you use your own proxy, continue without one, or review one randomly selected proxy sponsor.
4. Collect proxy credentials through a masked local terminal prompt instead of chat.
5. Run a small validation scrape before the full job.
6. Start and monitor the native or Docker crawl in the background.
7. Present the results with options to save, filter, analyze, or export.

Proxy sponsor recommendations are clearly disclosed. One provider is selected per request: Webshare has a 50% chance, and the other active sponsors share the remaining 50% equally. If Webshare is inactive, active sponsors have equal chances; a sole active sponsor is always selected. Any discount or offer is displayed only when it is configured in the skill's [active sponsor registry](skills/google-maps-scraper/references/proxy-sponsors.json). You can always use another provider or no proxy.

The agent helpers require Node.js 20+ and either a native binary or Docker on macOS/Linux, or Windows through WSL. The standalone native installer does not require Node.js. See the [skill definition](skills/google-maps-scraper/SKILL.md) for details.

</details>

<a id="extracted-data-points"></a>

<details>
<summary><strong>Output fields: 38 CSV columns and JSON differences</strong></summary>

The table lists **CSV column names**. Fields may be empty when Google does not provide the data or the selected mode does not collect it.

With `-json`, output is **JSON Lines**: one business object per line, not a JSON array. JSON uses `web_site` instead of `website` and `description` instead of `descriptions`. It also includes `categories` and keeps the legacy `longtitude` key alongside `longitude`. Lists and objects remain structured JSON values; CSV stores them as text.

| # | CSV column | Description |
|---|-------|-------------|
| 1 | `input_id` | Internal identifier for the input query |
| 2 | `link` | Direct URL to the Google Maps listing |
| 3 | `title` | Business name |
| 4 | `category` | Business type (e.g., Restaurant, Hotel) |
| 5 | `address` | Street address |
| 6 | `open_hours` | Operating hours |
| 7 | `popular_times` | Visitor traffic patterns |
| 8 | `website` | Official business website |
| 9 | `phone` | Contact phone number |
| 10 | `plus_code` | Location shortcode |
| 11 | `review_count` | Total number of reviews |
| 12 | `review_rating` | Average star rating |
| 13 | `reviews_per_rating` | Breakdown by star rating |
| 14 | `latitude` | GPS latitude |
| 15 | `longitude` | GPS longitude |
| 16 | `cid` | Google Maps CID identifier |
| 17 | `status` | Business status (open/closed/temporary) |
| 18 | `descriptions` | Business description |
| 19 | `reviews_link` | Direct link to reviews |
| 20 | `thumbnail` | Thumbnail image URL |
| 21 | `timezone` | Business timezone |
| 22 | `price_range` | Price level ($, $$, $$$) |
| 23 | `data_id` | Internal Google Maps identifier |
| 24 | `street_view_url` | Street View URL |
| 25 | `place_id` | Google's unique place id |
| 26 | `images` | Associated image URLs |
| 27 | `reservations` | Reservation booking link |
| 28 | `order_online` | Online ordering link |
| 29 | `menu` | Menu link |
| 30 | `owner` | Owner profile ID, name, and link, when available |
| 31 | `complete_address` | Address parts: street, city, postal code, state, and country |
| 32 | `credit_cards_accepted` | Accepted credit card networks |
| 33 | `about` | Additional business info |
| 34 | `user_reviews` | Customer reviews (text, rating, timestamp) |
| 35 | `user_reviews_extended` | Additional anonymously available reviews (requires `-extra-reviews`) |
| 36 | `emails` | Extracted email addresses (requires `-email` flag) |
| 37 | `review_collection` | Collection status, method, collected/expected counts, and stopping reason (with `-extra-reviews`) |
| 38 | `social_links` | Social profile URLs found during website email extraction |

With `-extra-reviews`, the scraper observes the anonymous browser's own review responses and uses visible review cards as a fallback. It does not sign in. Google may expose only a small sample; increasing scroll depth or retrying cannot guarantee the full reported review count.

`review_collection.status` is `complete` when the collected count reaches the reported total, `limited` when Google explicitly serves a limited view, and `partial` for other stopping conditions. The object includes `method` (`browser`, `dom`, or `none`), `collected`, `expected`, and a `reason` when incomplete. The JSON field is omitted unless extra reviews were requested; the CSV column is appended after `emails`.

Resuming an older CSV preserves its existing columns. Start a new output file to include newer columns.

</details>

<details>
<summary><strong>Input formats: search queries, Maps URLs, and custom IDs</strong></summary>

Use one search query per line, such as `cafes in Athens, Greece`.

**Custom Input IDs:** Add your own ID after `#!#`:

```text
Matsuhisa Athens #!#MyCustomID
```

**Direct Google Maps URLs:** Input lines can be regular search queries or direct Google Maps URLs. Supported URL formats include:

```text
https://www.google.com/maps/search/pizza
https://www.google.com/maps/place/Empire+State+Building/@40.7484405,-73.9856632
https://maps.google.com/maps?z=16&q=Empire+State+Building
maps.app.goo.gl/abc123
```

URLs on `google.com` subdomains must include a scheme (`http://` or `https://`) and a `/maps` path. Short `maps.app.goo.gl` links are also supported without a scheme.

</details>

<a id="configuration"></a>
<a id="command-line-options"></a>

<details>
<summary><strong>Command Line Options</strong></summary>

```
Usage: google-maps-scraper [options]

Core Options:
  -input string       Path to input file with queries (one per line)
  -results string     Output file path (default: stdout)
  -json              Output JSON Lines (one business per line) instead of CSV
  -skip-existing     Skip places already saved in the SQLite database
  -sqlite            Save places to a SQLite database specified by -results
  -resume            Resume CLI searches (fast mode requires SQLite)
  -depth int         Max scrolls or fast-mode batches (default: 10)
  -c int             Concurrency level (default: half of CPU cores)

Email & Reviews:
  -email             Extract emails from business websites
  -extra-reviews     Collect anonymously available extra reviews and report status

Location Settings:
  -lang string       Language code, e.g., 'de' for German (default: "en")
  -geo string        Coordinates for search, e.g., '37.7749,-122.4194'
  -zoom int          Zoom level 0-21; fast mode requires 1-21 (default: 15)
  -radius float      Fast mode radius in meters for -geo (default: 10000)
  -grid-bbox string  Bounding box for grid scraping, format: "minLat,minLon,maxLat,maxLon"
  -grid-cell float   Grid cell size in km (default: 1.0, used with -grid-bbox)
  -grid-strict       Keep only places whose coordinates are inside -grid-bbox

Web Server:
  -web               Run web server mode
  -addr string       Server address (default: ":8080")
  -data-folder       Data folder for web runner (default: "webdata")

Database:
  -dsn string        PostgreSQL connection string
  -produce           Produce seed jobs only (requires -dsn)

Proxy:
  -proxies string    Comma-separated proxy list
                     Format: protocol://user:pass@host:port
  -proxies-file      Path to a file containing one proxy URL per line

Advanced:
  -exit-on-inactivity duration    Exit after inactivity (e.g., '5m')
  -fast-mode                      Fetch search results without opening a browser
  -debug                          Show browser window
  -writer string                  Custom writer plugin (format: 'dir:pluginName')
  -browser-pool-size int          Number of browser processes to launch (default: 0, derived from -c and -pages-per-browser)
  -pages-per-browser int          Max concurrent pages per browser process (default: 1)

Notes:
  -grid-bbox requires a valid zoom level (1-21)
  -fast-mode requires -geo or -grid-bbox
```

Run `./google-maps-scraper -h` for the complete list.

</details>

<details>
<summary><strong>SQLite output</strong></summary>

Use `-sqlite` with a local database file in standard or fast mode. Keep the flag on every run. Without it, the default CSV writer overwrites the output file.

```bash
./google-maps-scraper -input queries.txt -sqlite -results businesses.db
sqlite3 businesses.db "SELECT title, phone, city FROM places WHERE website = '';"
```

Each row in `places` contains the latest complete JSON result in `data` and searchable columns such as `google_place_id`, `rating`, `latitude` and `longitude`. By default, a later result replaces the previous JSON, so use separate databases if you want to keep detailed results and fast-mode results separately.

- `place_identities` maps Place IDs, data IDs, CIDs and normalized Maps links to `places.id`. A result without any stable key gets a new row.
- `place_inputs` links each input ID to its places. Use custom IDs such as `dentists in Nicosia #!#dentists` for readable labels. Otherwise the CLI generates deterministic IDs.

```sql
SELECT i.input_id, p.title, p.website
FROM place_inputs AS i
JOIN places AS p ON p.id = i.place_id
ORDER BY i.input_id, p.title;
```

Add `-skip-existing` to keep saved places and collect only new ones. For example, after searching for dentists, run a second list of related queries against the same database.

```bash
./google-maps-scraper -input dental-clinics.txt -sqlite -results businesses.db -skip-existing
```

Searches still run. When a result matches a saved place, the scraper links the new input in `place_inputs` and keeps the original data. Detailed mode skips opening recognized listings. Both modes skip website lookups for recognized places. Omit `-skip-existing` to refresh details or add emails to older results.

Overlapping searches can still fetch a place concurrently before the first result is saved. A listing without a recognizable ID or link may need to be opened first.

SQLite output requires a file and cannot be combined with `-json`, `-writer` or `-leadsdb-api-key`.

</details>

<a id="resuming-interrupted-cli-runs"></a>

<details>
<summary><strong>Resuming Interrupted CLI Runs</strong></summary>

Use `-resume` to continue a CLI file scrape after a crash or manual stop:

```bash
./google-maps-scraper \
  -resume \
  -input queries.txt \
  -results results.csv \
  -depth 10
```

For CSV and JSONL, resume requires detailed mode. The scraper reads the existing file, appends missing places and tracks completed queries in `<results>.resume.json`.

For SQLite, include `-resume` on the first run and repeat the same command after an interruption.

```bash
./google-maps-scraper -input queries.txt -sqlite -results businesses.db -resume
```

Fast mode also supports SQLite resume. Each query gets a checkpoint after the final batch and all earlier batches have been saved. An interrupted query starts at the first batch on the next run.

```bash
./google-maps-scraper -input queries.txt -sqlite -results businesses.db -resume \
  -fast-mode -geo 39.7392,-104.9903 -depth 5 -skip-existing
```

Grid searches with SQLite generate grid-cell searches in batches of up to 100 in fast and detailed modes. Each batch finishes fetching, enriching, and writing its results before the next batch starts. The `-c` flag controls concurrency within each batch.

SQLite records completed queries and individual grid cells in `completed_searches` after their results are committed. Unfinished searches restart from the beginning. Add `-skip-existing` from the first run to avoid fetching places already stored in the database, including those from other queries.

Changing the mode, query, input ID, search center, zoom, fast-mode radius, depth, language, strict grid bounds, or extraction options creates a separate checkpoint. Omit `-resume` to run all searches again.

`-resume` requires `-results` to be a file path and does not support `stdout` or `-writer`. Resume runs should use the same input and scrape options as the original run.

</details>
<a id="using-proxies"></a>

<details>
<summary><strong>Using Proxies</strong></summary>

For larger scraping jobs, proxies help avoid rate limiting. Here's how to configure them:

```bash
./google-maps-scraper \
  -input queries.txt \
  -results results.csv \
  -proxies 'socks5://user:pass@host:port,http://host2:port2' \
  -depth 1 -c 2
```

**Supported protocols:** `socks5`, `socks5h`, `http`, `https`

Current proxy sponsors are listed in [Proxy Sponsors](docs/proxies.md). Using those links helps fund project maintenance.

</details>
<a id="email-extraction"></a>

<details>
<summary><strong>Email Extraction</strong></summary>

Email extraction is **disabled by default**. When enabled, the scraper visits each business website to find email addresses.

```bash
./google-maps-scraper -input queries.txt -results results.csv -email
```

The same pages are checked for links to Facebook, Instagram, LinkedIn, X (Twitter), TikTok, and YouTube profiles. The scraper does not visit these profiles or verify ownership. `social_links` is a comma-separated list in CSV and an array in JSON and SQLite result data when links are found.

> **Note:** Email extraction increases processing time significantly.

</details>
<a id="fast-mode"></a>

<details>
<summary><strong>Fast Mode</strong></summary>

Fast mode gets business data without opening a browser. After installing the native binary, run this example to search for cafés within 2 km of central Athens. [Installation](#installation)

```bash
printf '%s\n' 'cafes in Athens, Greece' > queries.txt

./google-maps-scraper \
  -input queries.txt \
  -results results.csv \
  -fast-mode \
  -depth 3 \
  -zoom 15 \
  -radius 2000 \
  -geo '37.98376,23.72784'
```

- `-geo` sets the search center as latitude,longitude. For multiple centers, use [grid scraping](#grid-scraping-bbox).
- `-radius` keeps results within the given distance in meters. It applies only to fast mode with a single center.
- `-depth 3` requests up to three batches of about 20 results each. The default is 10 batches. Google may return fewer results.
- `-zoom` must be between 1 and 21. The default is 15.

Fast mode includes ratings and review totals, but not individual reviews, star-by-star breakdowns, or owner details.

Add `-email` to check business websites for public email addresses without launching a browser. This takes extra time. Businesses stay in the results even if their website fails to load.

When available, it also includes descriptions, amenities, booking and ordering links, and opening-status text. A status such as “Closed · Opens 9 AM” describes opening hours; it does not mean the business has closed permanently.

Repeated businesses are removed within each query. Pagination stops when a batch is short, empty, or contains no new businesses. Each batch is sorted by distance; the full output is not globally sorted by distance.

</details>
<a id="grid-scraping-bbox"></a>

<details>
<summary><strong>Grid Scraping (BBox)</strong></summary>

Grid mode splits a bounding box into cells and runs one search per cell. This is useful when a single search does not return enough places.

`queries.txt` example:

```text
cafes in Peristeri, Greece
```

Command example:

```bash
./google-maps-scraper \
  -input queries.txt \
  -results peristeri-cafes.csv \
  -grid-bbox "38.0077,23.6719,38.0257,23.6947" \
  -grid-cell 0.5 \
  -zoom 16 \
  -depth 1 \
  -c 4
```

Add `-fast-mode` to search each cell over HTTP. For example, to save progress in SQLite and resume interrupted searches, run the same command again.

```bash
./google-maps-scraper -input queries.txt -fast-mode \
  -grid-bbox "38.0077,23.6719,38.0257,23.6947" -grid-cell 0.5 -grid-strict \
  -zoom 16 -depth 3 -sqlite -results cafes.db -resume
```

- In fast mode, the grid supplies the search centers and uses `-grid-cell` as the radius in kilometers. This overrides `-geo` and `-radius`. The example searches within 500 m of each center, up to three batches per cell.
- Overlapping cells can find the same place. CSV and JSON output keep one copy. SQLite also records which cells found it.
- `-grid-bbox` guides where searches are launched from, but results are not strictly clipped to the box.
- Add `-grid-strict` to keep only places whose coordinates fall inside the box, including its edges. This applies to all output formats. Places outside the box are still fetched before filtering.
- When resuming, keep the same bounding box and strict-mode setting; use a fresh results file if you change either.

</details>
<a id="browser-page-concurrency"></a>

<details>
<summary><strong>Browser Page Concurrency</strong></summary>

With the default `-pages-per-browser 1`, each concurrent job (`-c`) effectively uses its own browser process with a single page tab. This can be inefficient because browser pages can be CPU- and memory-heavy, and each browser process adds overhead.

The `-pages-per-browser` flag lets you run multiple page tabs inside the same browser process, reducing overhead. Leave `-browser-pool-size` at `0` to derive the browser count from concurrency and pages per browser, or set it explicitly to cap the number of browser processes independently of concurrency.

**How the flags interact:**

| Flag | What it controls |
|------|------------------|
| `-c` | Total number of concurrent scrape jobs |
| `-browser-pool-size` | Number of browser processes to launch (default: `0`, derived from `-c` and `-pages-per-browser`) |
| `-pages-per-browser` | Number of page tabs per browser process (default: 1) |

When `-pages-per-browser` is greater than 1, the scraper opens multiple tabs within each browser process and routes jobs through a shared page pool. This can significantly increase job throughput on the same hardware.

**Example — 8 concurrent jobs across 2 browsers with 4 tabs each:**

```bash
./google-maps-scraper \
  -c 8 \
  -browser-pool-size 2 \
  -pages-per-browser 4 \
  -input queries.txt \
  -results results.csv \
  -depth 1
```

**Tuning guidance:**

- Start with `-c 4 -browser-pool-size 1 -pages-per-browser 4` for a 4:1 page-to-browser ratio.
- Monitor CPU and RAM usage with `htop` or `docker stats`; browser resource use varies significantly by workload, Chromium version, and page count.
- If memory is the bottleneck, keep `-browser-pool-size` low and reduce `-c` or `-pages-per-browser`.
- If CPU is the bottleneck, reduce the total number of active pages by lowering `-c` or `-pages-per-browser`.
- The product `-browser-pool-size × -pages-per-browser` should roughly equal or exceed `-c` to keep all jobs busy.
- Setting an explicit `-browser-pool-size` is most useful in containerized environments (Docker, Kubernetes) where you want predictable resource usage.

</details>

<a id="advanced-usage"></a>

<details>
<summary><strong>Advanced usage: PostgreSQL, Kubernetes, and plugins</strong></summary>

### PostgreSQL Database Provider

For distributed scraping across multiple machines:

**1. Start PostgreSQL:**
```bash
docker-compose -f docker-compose.dev.yaml up -d
```

**2. Seed the jobs:**
```bash
./google-maps-scraper \
  -dsn "postgres://postgres:postgres@localhost:5432/postgres" \
  -produce \
  -input example-queries.txt \
  -lang en
```

**3. Run scrapers (on multiple machines):**
```bash
./google-maps-scraper \
  -c 2 \
  -depth 1 \
  -dsn "postgres://postgres:postgres@localhost:5432/postgres"
```

### Kubernetes Deployment

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: google-maps-scraper
spec:
  replicas: 3  # Adjust based on needs
  selector:
    matchLabels:
      app: google-maps-scraper
  template:
    metadata:
      labels:
        app: google-maps-scraper
    spec:
      containers:
      - name: google-maps-scraper
        image: gosom/google-maps-scraper:latest
        args: ["-c", "1", "-depth", "10", "-dsn", "postgres://user:pass@host:5432/db"]
        resources:
          requests:
            memory: "512Mi"
            cpu: "500m"
```

> **Note:** The headless browser requires significant CPU/memory resources.

### Custom Writer Plugins

Create custom output handlers using Go plugins:

**1. Write the plugin** (see `examples/plugins/example_writer.go`)

**2. Build:**
```bash
go build -buildmode=plugin -tags=plugin -o myplugin.so myplugin.go
```

**3. Run:**
```bash
./google-maps-scraper -writer ~/plugins:MyWriter -input queries.txt
```

</details>

## Performance

Measured on 2026-11-22 with `cafes in Rhodes`, depth 3, and concurrency 4. Three runs per mode on an Intel Core Ultra 7 155H with 31 GiB RAM, Ubuntu 24.04.5. No proxies, email extraction, or extra review collection.

| Mode | Median time | Time range | Businesses per run |
|---|---:|---:|---:|
| **Fast** | **5.2 seconds** | 4.9–6.0 seconds | 54–55 |
| **Detailed (default)** | **22.6 seconds** | 22.6–24.9 seconds | 28 |

Times include process startup through CSV output and shutdown. Detailed mode also returned review samples, per-star review counts, and owner information. The modes return different businesses and fields; this is not an identical-output comparison.

Results vary by search, network, and machine. See [benchmark commands, conditions, and individual results](docs/benchmarks/README.md).

For larger jobs, increase `-c` gradually and monitor CPU, memory, and failures. Use the [PostgreSQL provider](#advanced-usage) to distribute work across machines.

<details>
<summary><strong>Telemetry and opt-out</strong></summary>

Usage telemetry is enabled by default. The scraper looks up your public IP address and hashes it with Go runtime details to create an identifier. Events include OS and platform information, job counts, duration and any error text.

To opt out, set this variable before starting the scraper.

```bash
export DISABLE_TELEMETRY=1
```

This skips telemetry events, the public IP lookup and collection of host information for telemetry.

</details>

## Support the Project

This project is free and open source. Stars, sponsorships, and sponsor referrals help fund maintenance.

- Star the repository: [github.com/gosom/google-maps-scraper](https://github.com/gosom/google-maps-scraper)
- Sponsor development: [GitHub Sponsors](https://github.com/sponsors/gosom)
- Paid setup and API integration: [Book a call with the maintainer](https://www.cal.eu/g-k-lsoknt/gosom)
- Need proxies? See [Proxy Sponsors](docs/proxies.md)
- Deploying the self-hosted platform? See [SaaS deployment options](docs/saas.md)

---

## Community

[![Discord](https://img.shields.io/badge/Discord-Join%20Our%20Server-7289DA?logo=discord&logoColor=white&style=for-the-badge)](https://discord.gg/fpaAVhNCCu)

Get setup help, share your results, and discuss ideas with other users.

---

## Contributing

Contributions are welcome! Please:

1. Open an issue to discuss your idea
2. Fork the repository
3. Create a pull request

See [AGENTS.md](AGENTS.md) for development guidelines.

---

<details>
<summary><strong>References</strong></summary>

- [How to Extract Data from Google Maps Using Golang](https://blog.gkomninos.com/how-to-extract-data-from-google-maps-using-golang)
- [Distributed Google Maps Scraping](https://blog.gkomninos.com/distributed-google-maps-scraping)
- [Deploy your own Maps scraping API in 5 minutes (includes video walkthrough)](https://gosom.dev/deploy-your-own-maps-scraping-api-in-5-minutes/)
- [Video walkthrough (YouTube)](https://www.youtube.com/watch?v=STG9mZw_nac)
- [scrapemate](https://github.com/gosom/scrapemate) - The underlying web crawling framework
- [omkarcloud/google-maps-scraper](https://github.com/omkarcloud/google-maps-scraper) - Inspiration for JS data extraction

</details>

## License

This project is licensed under the [MIT License](LICENSE).

---

<details>
<summary><strong>Star history</strong></summary>

<a href="https://www.star-history.com/?repos=gosom%2Fgoogle-maps-scraper&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=gosom/google-maps-scraper&type=date&theme=dark&legend=top-left&sealed_token=Yr-6oa5yTlmDhKxqKB2hmq1BmacSXwVftAnHxVCYmn7c4GiYaBtbLGZIZufr71ZfE4jkDpnt75NiAK4fBXP9FPuusVh3L0ofCigowkfI_OxlShvmkys9esorL4X5DRFPCCEVfdt0P0PV-52Qq61fiZSVkUKRjWYT8lhKUkwcXeCH8H8aIbc9NiLItTXz" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=gosom/google-maps-scraper&type=date&legend=top-left&sealed_token=Yr-6oa5yTlmDhKxqKB2hmq1BmacSXwVftAnHxVCYmn7c4GiYaBtbLGZIZufr71ZfE4jkDpnt75NiAK4fBXP9FPuusVh3L0ofCigowkfI_OxlShvmkys9esorL4X5DRFPCCEVfdt0P0PV-52Qq61fiZSVkUKRjWYT8lhKUkwcXeCH8H8aIbc9NiLItTXz" />
   <img alt="Star History Chart" src="https://api.star-history.com/chart?repos=gosom/google-maps-scraper&type=date&legend=top-left&sealed_token=Yr-6oa5yTlmDhKxqKB2hmq1BmacSXwVftAnHxVCYmn7c4GiYaBtbLGZIZufr71ZfE4jkDpnt75NiAK4fBXP9FPuusVh3L0ofCigowkfI_OxlShvmkys9esorL4X5DRFPCCEVfdt0P0PV-52Qq61fiZSVkUKRjWYT8lhKUkwcXeCH8H8aIbc9NiLItTXz" />
 </picture>
</a>

</details>

## Legal Notice

Please use this scraper responsibly and in accordance with applicable laws and regulations. Unauthorized scraping may violate terms of service.

---

<p align="center">
  <sub><strong>SPONSOR DISCLAIMER:</strong> Sponsor listings and referral links do not constitute an endorsement. This project and its maintainers are not responsible for sponsors' products, services, representations, conduct, or any resulting loss or damage. Users engage with sponsors at their own risk.</sub>
</p>
