# HTTP transport

[Русский](../ru/http.md) | [README](../../README.md)

The server speaks MCP streamable HTTP. It is stateless: every request is handled on its own and there are no sessions. Google credentials come from the server environment only; there are no per-request credential headers. Everyone who can reach the endpoint acts with those credentials, so protect it with a token.

```bash
export GOOGLE_ADS_MCP_TRANSPORT=http   # or pass --http
./google-ads-mcp
# google-ads-mcp listening on http://127.0.0.1:8080/mcp
```

## Read-only by default

HTTP mode forces readonly mode (write tools are hidden) unless `GOOGLE_ADS_MCP_HTTP_ALLOW_WRITES=1`. Enabling writes requires `GOOGLE_ADS_MCP_HTTP_TOKEN`; without it the server refuses to start with `GOOGLE_ADS_MCP_HTTP_TOKEN is required when GOOGLE_ADS_MCP_HTTP_ALLOW_WRITES=1.`

`upload_image_asset` reads a local file, so it is disabled over HTTP even when writes are allowed: it returns `file_path uploads are disabled over HTTP. Run the MCP server over stdio for local file uploads.` There is no setting to enable it.

## Authorization

| Header | Purpose |
| --- | --- |
| `Authorization: Bearer <token>` | Required when `GOOGLE_ADS_MCP_HTTP_TOKEN` is set. Compared in constant time. |

## Environment variables

| Variable | Default | Purpose |
| --- | --- | --- |
| `HOST` | `127.0.0.1` (`0.0.0.0` if `PORT` is set) | Listen host. |
| `PORT`, `GOOGLE_ADS_MCP_HTTP_PORT` | `8080` | Listen port. `PORT` wins. Invalid values fall back to `8080`. |
| `GOOGLE_ADS_MCP_HTTP_PATH` | `/mcp` | MCP endpoint path. |
| `GOOGLE_ADS_MCP_HEALTH_PATH` | `/healthz` | Health path. `/health` and `/ready` always work too. |
| `GOOGLE_ADS_MCP_HTTP_TOKEN` | none | Bearer token protecting the MCP endpoint. |
| `GOOGLE_ADS_MCP_HTTP_ALLOW_WRITES` | off | Expose write tools. Requires the token. |
| `GOOGLE_ADS_MCP_HTTP_BODY_MAX_BYTES` | `262144` | Maximum request body size. |
| `GOOGLE_ADS_MCP_HTTP_CORS_ORIGIN` | `*` | Value of `Access-Control-Allow-Origin`. Also an accepted `Origin`. |
| `GOOGLE_ADS_MCP_HTTP_ALLOWED_ORIGINS` | none | Comma-separated extra allowed `Origin` values (`*` allows any). |

Requests without an `Origin` header are accepted. A browser `Origin` is accepted if it matches the allowed list, the request host, or localhost/127.0.0.1/::1.

## Endpoints and status codes

| Request | Result |
| --- | --- |
| `GET` health path, `/health`, `/ready` | `200` JSON: `ok`, `name`, `transport`, `readonly`, `hosted_public` (always `false`), `disabled` |
| `OPTIONS` any path | `204` (CORS preflight) |
| other path than the MCP path | `404 not_found` |
| bad `Origin` | `403 forbidden_origin` |
| method other than GET, POST, DELETE | `405 method_not_allowed` |
| body over limit | `413 request_too_large` (with `max_bytes`) |
| missing or wrong bearer token | `401 unauthorized` |
| POST body is not valid JSON | `400 invalid_json` |

Error bodies are JSON: `{"error":"<code>"}`.

## Example

```bash
GOOGLE_ADS_MCP_HTTP_TOKEN=secret ./google-ads-mcp --http &

curl -s http://127.0.0.1:8080/healthz

curl -s http://127.0.0.1:8080/mcp \
  -H "Authorization: Bearer secret" \
  -H "Content-Type: application/json" \
  -H "Accept: application/json, text/event-stream" \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}'
```

MCP client (Claude Code):

```bash
claude mcp add --transport http google-ads http://127.0.0.1:8080/mcp \
  --header "Authorization: Bearer secret"
```

TLS and rate limiting are not built in. Terminate TLS and apply rate limits in a reverse proxy if you expose the server beyond localhost.
