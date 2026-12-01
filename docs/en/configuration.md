# Configuration

[Русский](../ru/configuration.md) | [README](../../README.md)

All settings come from environment variables. There are no config files; the command line only selects the transport, prints the version or runs `login`.

## Command line

| Command | Purpose |
| --- | --- |
| `google-ads-mcp` | Run the server over stdio (default). |
| `google-ads-mcp --http` | Run over streamable HTTP. `http` and `--transport=http` work too, as does `GOOGLE_ADS_MCP_TRANSPORT=http`. See [http.md](http.md). |
| `google-ads-mcp --version` | Print the version and exit. |
| `google-ads-mcp login [--no-browser]` | Get a refresh token with the OAuth loopback flow. See [auth.md](auth.md). |

## Environment variables

| Variable | Default | Purpose |
| --- | --- | --- |
| `GOOGLE_ADS_CLIENT_ID`, `GOOGLE_ADS_CLIENT_SECRET`, `GOOGLE_ADS_REFRESH_TOKEN` | none | Refresh token auth. All three are required together. Also used by `login` (id and secret). |
| `GOOGLE_ADS_SERVICE_ACCOUNT_FILE` | none | Path to a service account JSON key. |
| `GOOGLE_ADS_SERVICE_ACCOUNT_JSON` | none | Content of a service account JSON key. Wins over the file if both are set. |
| `GOOGLE_ADS_IMPERSONATE_EMAIL` | none | Optional `subject` for the service account token (domain-wide delegation). Passed through as is. |
| `GOOGLE_ADS_DEVELOPER_TOKEN` | none | Optional. Sent as the `developer-token` header when set. |
| `GOOGLE_ADS_LOGIN_CUSTOMER_ID` | none | Manager (MCC) account id, 10 digits, dashes allowed. Sent as `login-customer-id`. |
| `GOOGLE_ADS_CUSTOMER_ID` | none | Default customer for tools. Every tool also accepts `customer_id`. |
| `GOOGLE_ADS_API_VERSION` | `v26` | API version, must look like `v26`. |
| `GOOGLE_ADS_API_BASE_URL` | `https://googleads.googleapis.com` | Override for tests or proxies. Must be `https`, with a hostname, no credentials, no query or fragment. |
| `GOOGLE_ADS_MCP_READONLY` | off | `1`, `true`, `yes` or `on` registers read tools only. |
| `GOOGLE_ADS_BUDGET_CEILING_USD` | `100` | Budget guard, in account currency units. Invalid or non-positive values fall back to `100`. |
| `GOOGLE_ADS_MCP_UPSTREAM_TIMEOUT_MS` | `120000` | Timeout of upstream API requests. Invalid values fall back to the default. |
| `GOOGLE_ADS_MCP_UPSTREAM_RESPONSE_MAX_BYTES` | none | Maximum size of an upstream response body. Unset or invalid means no limit. |
| `GOOGLE_ADS_MCP_TRANSPORT` | `stdio` | Set to `http` to serve streamable HTTP. |

Variables that only affect HTTP are listed in [http.md](http.md).

Customer ids are normalised: `123-456-7890` becomes `1234567890`, and a `customer_id` that is not 10 digits is rejected.

## Authentication modes

Set either the refresh token variables or a service account, not both: the client then reports `Set either ... or a service account, not both.` If neither is set, the server still starts and tools return `No credentials. ...`. The OAuth scope is `https://www.googleapis.com/auth/adwords`. See [auth.md](auth.md).

## Safety model

1. Create tools default to paused. Enabling is a separate `set_status` call.
2. Budget-setting tools (`manage_budgets`, `create_search_campaign`, `create_performance_max_campaign`) enforce `GOOGLE_ADS_BUDGET_CEILING_USD` unless `confirm_budget=true`. Despite the name of the variable, amounts are in the account currency units, as returned by `get_customer`.
3. Every write tool accepts `validate_only=true`.
4. In readonly mode write tools are hidden from `tools/list`. 11 of 23 tools stay.
5. `manage_budgets`, `set_status`, `remove_entity` and `manage_keywords` carry `destructiveHint: true`. Read tools carry `readOnlyHint` and `idempotentHint`.
6. Conversion uploads never log user data (click ids).

Money you pass and read is in currency units; the server converts to and from micros. `search` is the exception: rows come back as the API sends them, with `metrics.costMicros` in micros.

Recommended workflow: `list_accessible_customers`, `get_customer`, then lists and `get_performance`, then build new campaigns paused with `validate_only=true` first, review them, and enable each layer explicitly.

## Upstream behaviour

Calls go to `{GOOGLE_ADS_API_BASE_URL}/{GOOGLE_ADS_API_VERSION}/...` with `Authorization: Bearer`, `developer-token` (if set), `login-customer-id` (if set) and `User-Agent: google-ads-mcp-go/<version>`. Redirects are not followed. HTTP 429, 503 and `RESOURCE_TEMPORARILY_EXHAUSTED` are retried up to 3 attempts with exponential backoff. Errors are rendered with the Google Ads failure details and the `request-id` header.

## Proxy

Outgoing requests to `googleads.googleapis.com` and `oauth2.googleapis.com` (tokens) use the standard proxy variables:

| Variable | Example |
| --- | --- |
| `HTTPS_PROXY` | `http://proxy:3128`, `http://user:pass@proxy:3128`, `socks5://user:pass@proxy:1080` |
| `HTTP_PROXY` | used only for `http://` URLs, so it does not affect the API calls |
| `NO_PROXY` | comma-separated hosts that bypass the proxy |

Lowercase names (`https_proxy`, `no_proxy`) work too. Supported schemes: `http`, `https`, `socks5`, `socks5h`. With `socks5` the proxy resolves host names. The variables do not affect the server's own `--http` listener.
