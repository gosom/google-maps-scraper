# Proxy Sponsors

Google Maps scraping can trigger rate limits or blocking, especially with larger jobs or higher concurrency. Proxies can help, but they are not a guarantee. Proxy quality, geography, concurrency, query volume, and Google behavior all affect reliability.

This page lists current proxy sponsors and supporters of this project. Using these links helps fund maintenance.

## Configure Proxies

Use `-proxies` with a comma-separated list:

```bash
./google-maps-scraper \
  -input queries.txt \
  -results results.csv \
  -proxies "socks5://user:pass@host:port,http://host2:port2" \
  -depth 1
```

Supported protocols: `socks5`, `socks5h`, `http`, `https`.

For AI-agent and automation workflows, prefer `-proxies-file` so credentials do not appear in generated commands or process arguments. Store one proxy URL per line; blank lines and `#` comments are ignored:

```bash
chmod 600 ~/.config/google-maps-scraper/proxies.txt

./google-maps-scraper \
  -input queries.txt \
  -results results.csv \
  -proxies-file ~/.config/google-maps-scraper/proxies.txt \
  -depth 1
```

`-proxies` and `-proxies-file` cannot be used together. Keep the credentials file outside project repositories and remove it when it is no longer needed.

## Docker Example

```bash
mkdir -p gmaps-output

docker run \
  -v gmaps-playwright-cache:/opt \
  -v "$PWD/example-queries.txt:/queries.txt:ro" \
  -v "$PWD/gmaps-output:/out" \
  gosom/google-maps-scraper \
  -input /queries.txt \
  -results /out/results.csv \
  -depth 1 \
  -proxies "http://user:pass@host:port,socks5://host:port" \
  -exit-on-inactivity 3m
```

## Current Proxy Sponsors

When a user asks for a proxy recommendation, the bundled AI Agent Skill selects one active provider from its [sponsor registry](../skills/google-maps-scraper/references/proxy-sponsors.json). When Webshare and other sponsors are active, Webshare has a 50% chance and the other sponsors share the remaining 50% equally. The skill discloses the sponsorship and shows any configured offer. Users can choose another provider or continue without a proxy.

| Provider | Notes | Link |
|---|---|---|
| RapidProxy | Residential proxy provider supporting this project | [Visit RapidProxy](https://go.gosom.dev/out?placement=proxy-docs&to=https%3A%2F%2Fwww.rapidproxy.io%2F%3Fref%3Dgosom) |
| Webshare | Proxy provider with HTTP and SOCKS5 support. Use code `MAPSSCRAPER20` for 20% off your first purchase. | [Visit Webshare](https://go.gosom.dev/out?placement=proxy-docs&to=https%3A%2F%2Fwww.webshare.io%2F%3Freferral_code%3D0q3l81eet8mp) |
| NodeMaven | The most efficient proxy provider for Web Scraping and Automation with the Highest Quality IP on the market. Codes: `MAPS2X` for 2X traffic for Black Friday, `MAPS35` for 35% off to Mobile and Residential Proxies, `MAPS40` for 40% off to ISP (Static) Proxies | [Visit NodeMaven](https://go.gosom.dev/out?placement=proxy-docs&to=https%3A%2F%2Fgo.nodemaven.com%2FGoogleMapsScrapperoctober) |
| Evomi | Proxy provider supporting this project | [Visit Evomi](https://go.gosom.dev/out?placement=proxy-docs&to=https%3A%2F%2Fevomi.com%3Futm_source%3Dgithub%26utm_medium%3Dbanner%26utm_campaign%3Dgosom-maps) |
| Byteful | Byteful supplies ethical residential, mobile, ISP, and datacenter proxies, plus scraping and AI automation tools. Use code `MAPSSCRAPER10`: 10% off residential proxies. | [Visit Byteful](https://go.gosom.dev/out?placement=proxy-docs&to=https%3A%2F%2Fbyteful.com%2F) |
| ProxyLane | City- and ZIP-level residential and 4G/5G mobile proxies across 195 countries, with sticky SOCKS5 sessions up to 72 hours and one proxy URL per line in `-proxies-file`. Dedicated static ISP IPs start at $4.90 per month. Pay-as-you-go traffic never expires and has no monthly commitment. ProxyLane reports 98.7% low-risk IPs on Scamalytics and offers a [native MCP server](https://proxylane.dev/mcp). Use code `GMAPS40` for 40% off residential and mobile proxies or 30% off static ISP proxies. Pay-as-you-go starts at $1.95. | [Visit ProxyLane](https://go.gosom.dev/out?placement=proxy-docs&to=https%3A%2F%2Fproxylane.dev%2Fgo%2Fgmaps-gh) |

## Practical Notes

- Test with a small input file before running a large job.
- Increase concurrency gradually.
- If results become less reliable, reduce `-c` before assuming the proxy provider is the only issue.
- Keep proxy URLs private. Do not commit credentials.
