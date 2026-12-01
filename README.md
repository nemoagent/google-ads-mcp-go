# google-ads-mcp-go

A Go Model Context Protocol server for the [Google Ads API](https://developers.google.com/google-ads/api/rest) (REST, v26). It lets Claude, Cursor, Codex, VS Code and other MCP clients inspect Google Ads accounts, read performance, build paused Search and Performance Max campaigns, manage ads and keywords, and upload offline click conversions.

It is a single static binary with 23 tools (11 in readonly mode), built on the official [go-sdk](https://github.com/modelcontextprotocol/go-sdk) v1.9.0. It calls the REST API directly, with no Google Ads client library. Changes: [en](docs/en/changelog.md), [ru](docs/ru/changelog.md).

Documentation: [English](docs/en/) | [Русский](docs/ru/)

## Install with an AI agent

Give your agent (Claude Code, Codex, Cursor and others) this instruction: it downloads the release for your platform, checks the checksum, installs the binary, helps you get credentials and registers the server in the MCP client.

```text
Install the google-ads-mcp MCP server following https://raw.githubusercontent.com/nemoagent/google-ads-mcp-go/main/docs/en/agent-install.md
```

The file can also be downloaded directly: [English](https://raw.githubusercontent.com/nemoagent/google-ads-mcp-go/main/docs/en/agent-install.md), [Русский](https://raw.githubusercontent.com/nemoagent/google-ads-mcp-go/main/docs/ru/agent-install.md).

## Quick start

Prebuilt binaries for Linux, macOS and Windows (amd64, arm64) are attached to [GitHub releases](https://github.com/nemoagent/google-ads-mcp-go/releases). To build from source (Go 1.25):

```bash
go build -o google-ads-mcp ./cmd/google-ads-mcp
# or: make build
# or: go install github.com/nemoagent/google-ads-mcp-go/cmd/google-ads-mcp@latest

export GOOGLE_ADS_CLIENT_ID="..."        # OAuth client of type Desktop app
export GOOGLE_ADS_CLIENT_SECRET="..."
export GOOGLE_ADS_REFRESH_TOKEN="..."    # from `google-ads-mcp login`
export GOOGLE_ADS_MCP_READONLY=1         # recommended for the first connection
./google-ads-mcp                         # stdio transport
./google-ads-mcp --version
```

Run `make test` (`go vet` and `go test -race`) to execute the tests.

## Authentication

Exactly one mode must be configured. Without credentials the server still starts and every tool returns a clear error. Details: [docs/en/auth.md](docs/en/auth.md).

- **Refresh token (user)**: `GOOGLE_ADS_CLIENT_ID`, `GOOGLE_ADS_CLIENT_SECRET` and `GOOGLE_ADS_REFRESH_TOKEN`. Create an OAuth client of type Desktop app in the Google Cloud project where the Google Ads API is enabled, then run `google-ads-mcp login`: it opens a loopback OAuth flow (PKCE) and prints the three variables.
- **Service account**: `GOOGLE_ADS_SERVICE_ACCOUNT_FILE` (path to the JSON key) or `GOOGLE_ADS_SERVICE_ACCOUNT_JSON` (the key content). Add the service account email as a user in Google Ads (Admin > Access and security).
- **Developer token** (`GOOGLE_ADS_DEVELOPER_TOKEN`) is optional: it is sent as the `developer-token` header only when set. Google's documentation says developer tokens were sunset on 2026-09-09 and access level now belongs to the Google Cloud project.
- **Manager (MCC) access**: set `GOOGLE_ADS_LOGIN_CUSTOMER_ID` to the manager account id (sent as `login-customer-id`).

## MCP client configuration

Claude Desktop / Cursor JSON (`claude_desktop_config.json`, `~/.cursor/mcp.json`, `.mcp.json`):

```json
{
  "mcpServers": {
    "google-ads": {
      "command": "/absolute/path/to/google-ads-mcp",
      "env": {
        "GOOGLE_ADS_CLIENT_ID": "your_client_id",
        "GOOGLE_ADS_CLIENT_SECRET": "your_client_secret",
        "GOOGLE_ADS_REFRESH_TOKEN": "your_refresh_token",
        "GOOGLE_ADS_CUSTOMER_ID": "1234567890",
        "GOOGLE_ADS_MCP_READONLY": "1"
      }
    }
  }
}
```

Claude Code CLI:

```bash
claude mcp add google-ads \
  -e GOOGLE_ADS_CLIENT_ID=your_client_id \
  -e GOOGLE_ADS_CLIENT_SECRET=your_client_secret \
  -e GOOGLE_ADS_REFRESH_TOKEN=your_refresh_token \
  -e GOOGLE_ADS_MCP_READONLY=1 \
  -- /absolute/path/to/google-ads-mcp
```

Codex (`~/.codex/config.toml`):

```toml
[mcp_servers.google-ads]
command = "/absolute/path/to/google-ads-mcp"
env = { GOOGLE_ADS_CLIENT_ID = "your_client_id", GOOGLE_ADS_CLIENT_SECRET = "your_client_secret", GOOGLE_ADS_REFRESH_TOKEN = "your_refresh_token", GOOGLE_ADS_MCP_READONLY = "1" }
```

Streamable HTTP (read-only by default, credentials come from the server environment, see [docs/en/http.md](docs/en/http.md)):

```bash
./google-ads-mcp --http   # listens on http://127.0.0.1:8080/mcp

claude mcp add --transport http google-ads http://127.0.0.1:8080/mcp
```

## Tools

23 tools; write tools are marked with `W` and are hidden in readonly mode (11 tools remain). Every tool takes an optional `customer_id` (10 digits, dashes allowed) that falls back to `GOOGLE_ADS_CUSTOMER_ID`. Full argument schemas are in [`internal/gads/schemas/`](internal/gads/schemas/), one JSON file per group.

**Account** (`account.json`)

| Tool | Description |
| --- | --- |
| `list_accessible_customers` | List the customer ids these credentials can access directly. Needs no `customer_id`; use it first to verify the credentials. |
| `get_customer` | Basic info of one account: name, currency, time zone, status, manager/test flags, auto-tagging. |

**Query** (`query.json`)

| Tool | Description |
| --- | --- |
| `search` | Run a read-only GAQL query (must start with `SELECT`); rows as the API sends them (money in micros), `max_rows` up to 10000, `next_page_token` for paging. |
| `get_fields` | Look up GAQL fields (`googleAdsFields:search`): category, selectable, filterable, sortable, data type. |

**Lists** (`lists.json`)

| Tool | Description |
| --- | --- |
| `list_campaigns` | Campaigns with status, channel type, bidding strategy type, dates, EU political advertising flag and budget. |
| `list_ad_groups` | Ad groups with status, type, default CPC bid and parent campaign. |
| `list_ads` | Ads with status, policy approval status, final URLs and responsive search ad text. |
| `list_keywords` | Ad group keywords with match type, status, CPC bid, quality score and negative flag. |

**Reports** (`reports.json`)

| Tool | Description |
| --- | --- |
| `get_performance` | Performance at customer, campaign, ad group, ad or keyword level; cost in account currency units, sorted by cost. |
| `get_search_terms` | Search terms report (`search_term_view`) with match type, targeting status and metrics. |

**Budgets** (`budgets.json`)

| Tool | Description |
| --- | --- |
| `manage_budgets` W | Create, update or remove a daily campaign budget, with the budget guard. |

**Campaigns** (`campaigns.json`)

| Tool | Description |
| --- | --- |
| `create_search_campaign` W | Create a paused Search campaign (budget, bidding, network settings, optional geo targets) in one atomic request. |
| `create_performance_max_campaign` W | Create a paused Performance Max campaign with its budget and an asset group (inline text assets, image assets by id). |
| `upload_image_asset` W | Create an image asset from a local JPEG, PNG or GIF file (up to 5120 KB). Disabled over HTTP. |
| `update_campaign` W | Update name, dates, network settings, EU political advertising declaration or bidding strategy. |
| `set_status` W | Pause or enable a campaign, ad group, ad or keyword. |
| `remove_entity` W | Remove a campaign, ad group, ad, keyword or budget (irreversible). |

**Ad groups** (`adgroups.json`)

| Tool | Description |
| --- | --- |
| `manage_ad_groups` W | Create (paused, `SEARCH_STANDARD`) or update name and CPC bid. |

**Ads** (`ads.json`)

| Tool | Description |
| --- | --- |
| `create_responsive_search_ad` W | Create a paused responsive search ad (3 to 15 headlines, 2 to 4 descriptions, optional pinning and paths). |
| `update_responsive_search_ad` W | Edit the text, final URLs or paths of an existing responsive search ad. |

**Keywords** (`keywords.json`)

| Tool | Description |
| --- | --- |
| `manage_keywords` W | `add` (paused), `update_bid`, `add_negative` (campaign or ad group level) and `remove`. |

**Conversions** (`conversions.json`)

| Tool | Description |
| --- | --- |
| `manage_conversions` | Read-only conversion diagnostics. `list_actions` lists conversion actions (id, name, status, type, category, origin, counting type); `get_stats` reports conversions and conversion value per conversion action at customer, campaign or ad group level; `upload_summary` shows offline upload diagnostics (status, event counts, alerts, daily summaries). |
| `upload_click_conversions` W | Upload offline click conversions (up to 2000 per call, `gclid`, `gbraid` or `wbraid`) with `partialFailure` enabled. Needs a `conversion_action` id: get it from `manage_conversions` with `action=list_actions`. |

## Safety model

1. Create tools (`create_search_campaign`, `create_performance_max_campaign`, `manage_ad_groups`, `create_responsive_search_ad`, `manage_keywords` `add`) create everything `PAUSED`. Enabling is a separate `set_status` call.
2. Budget-setting tools enforce `GOOGLE_ADS_BUDGET_CEILING_USD` (default 100) unless `confirm_budget=true`. Despite the name, amounts are in the account currency units (see `get_customer`), not USD; the server converts them to micros.
3. Every write tool accepts `validate_only=true` to check a request with Google without applying it.
4. `GOOGLE_ADS_MCP_READONLY=1` hides all write tools: they are absent from `tools/list` and cannot be called. 11 of the 23 tools remain.
5. Tools that can change spend or remove data (`manage_budgets`, `set_status`, `remove_entity`, `manage_keywords`) carry `destructiveHint: true`; read tools carry `readOnlyHint` and `idempotentHint`.
6. `upload_image_asset` reads a local file, so it is disabled over the HTTP transport.
7. The HTTP transport is read-only unless `GOOGLE_ADS_MCP_HTTP_ALLOW_WRITES=1`, which in turn requires `GOOGLE_ADS_MCP_HTTP_TOKEN`.
8. Click ids in conversion uploads are user data and are never logged.

## Notes and limits

- Search campaigns reject language criteria: `create_search_campaign` has no language argument, ads match the language of the ad copy and landing pages. `create_performance_max_campaign` accepts `language_ids`.
- Google restricts `uploadClickConversions` for new integrations (`NotAllowlistedError.CUSTOMER_NOT_ALLOWLISTED_FOR_THIS_FEATURE`); the Data Manager API replaces it for them, and this server does not call that API.
- Performance Max images are not created by `create_performance_max_campaign`: upload them first with `upload_image_asset` and pass the asset ids.
- `search` pages in fixed blocks of 10,000 rows; at most `max_rows` (default 200) are returned.
- Throttled calls (HTTP 429, 503 and `RESOURCE_TEMPORARILY_EXHAUSTED`) are retried up to 3 attempts with backoff.

## Out of scope

Not implemented: Display, Video and Shopping campaigns, recommendations, audiences and Customer Match, enhanced conversions `userIdentifiers`. Use `search` with GAQL to read anything the typed tools do not cover.

## Documentation

| | English | Русский |
| --- | --- | --- |
| Configuration | [docs/en/configuration.md](docs/en/configuration.md) | [docs/ru/configuration.md](docs/ru/configuration.md) |
| Authentication | [docs/en/auth.md](docs/en/auth.md) | [docs/ru/auth.md](docs/ru/auth.md) |
| HTTP transport | [docs/en/http.md](docs/en/http.md) | [docs/ru/http.md](docs/ru/http.md) |
| Agent install | [docs/en/agent-install.md](docs/en/agent-install.md) | [docs/ru/agent-install.md](docs/ru/agent-install.md) |
| Development | [docs/en/development.md](docs/en/development.md) | [docs/ru/development.md](docs/ru/development.md) |
| Changelog | [docs/en/changelog.md](docs/en/changelog.md) | [docs/ru/changelog.md](docs/ru/changelog.md) |

## License

MIT, see [LICENSE](LICENSE). Copyright (c) 2026 nemoagent.
