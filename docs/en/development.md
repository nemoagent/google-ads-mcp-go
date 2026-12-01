# Development

[Русский](../ru/development.md) | [README](../../README.md)

Go 1.25, module `github.com/nemoagent/google-ads-mcp-go`. Dependencies: `github.com/modelcontextprotocol/go-sdk` v1.9.0 and `golang.org/x/oauth2`. There is no Google Ads client library: the server calls the REST API with plain HTTP.

```bash
go build ./...
make build        # CGO_ENABLED=0 binary ./google-ads-mcp
make test         # go vet ./... and go test -race -count=1 ./...
make dist         # release archives and checksums.txt in dist/
go install ./cmd/google-ads-mcp
```

## Layout

| Path | Contents |
| --- | --- |
| `cmd/google-ads-mcp/main.go` | Entrypoint: `--version`, `login`, transport selection, signal handling. |
| `internal/gads/server.go` | Server instructions, `Tool` and `Handler` types, tool registration, readonly filtering, annotations, `AllTools()`. |
| `internal/gads/config.go` | `Config` and `ConfigFromEnv`. |
| `internal/gads/auth.go` | Token source for the refresh token and service account modes. |
| `internal/gads/login.go` | The `login` loopback OAuth flow (PKCE). |
| `internal/gads/client.go` | Upstream HTTP client: headers, version, base URL validation, retries, error rendering. |
| `internal/gads/errors.go`, `response.go` | Google Ads failure details, partial failure summaries, response compaction and trimming. |
| `internal/gads/core.go`, `gaql.go`, `mutate.go` | Argument helpers, budget guard, GAQL execution and micros conversion, mutate request builders. |
| `internal/gads/account.go`, `query.go`, `lists.go`, `reports.go`, `budgets.go`, `campaigns.go`, `adgroups.go`, `ads.go`, `keywords.go`, `conversions.go` | Tool handlers, one file per group. |
| `internal/gads/schemas/*.json` | Embedded tool names, descriptions and input schemas, one file per group. |
| `internal/gads/version.go` | `Version`. |
| `internal/httpserver/` | Streamable HTTP wrapper: auth, CORS, origin check, limits, health. |

## Tool schemas

Tool names, descriptions and input schemas live in `internal/gads/schemas/<group>.json`, one file per Go file in `internal/gads` (`account.json`, `query.json`, `lists.json`, `reports.json`, `budgets.json`, `campaigns.json`, `adgroups.json`, `ads.json`, `keywords.json`, `conversions.json`). They are embedded with `//go:embed schemas/*.json`; each file is an array of `{name, description, inputSchema}`.

`AllTools()` registers the groups in this order: account, query, lists, reports, budgets, campaigns, ad groups, ads, keywords, conversions. At startup `Server.MCP()` loads all schema files, registers every tool the configuration allows (write tools are skipped in readonly mode) and computes annotations in Go from the `Tool` flags. A tool without a schema entry panics at startup. `TestSchemasMatchTools` (`internal/gads/server_test.go`) fails on a tool without a schema, a schema without a tool, duplicate names, an empty description or a non-object input schema.

## Adding a tool

1. Add an entry `{name, description, inputSchema}` to the matching `internal/gads/schemas/<group>.json` (`inputSchema` must have `"type": "object"`).
2. Write a `Handler` (`func(ctx, *Server, Args) (string, error)`) in the matching file in `internal/gads/`. Returning an error produces `{"error":true,...}` with `isError`. Reuse the helpers in `core.go` and `mutate.go`.
3. Add a `Tool{Name, Writes, Destructive, Handler}` entry to that file's tool list (`accountTools`, `campaignTools`, ...). Set `Writes: true` for anything that changes state: such tools are hidden in readonly mode. Set `Destructive: true` for tools that can start spending or remove data.
4. For a new group, add the list to `AllTools()` in `server.go` and a new `schemas/<group>.json`.
5. Write tests, update `wantToolCount` in `server_test.go` and the tool tables in the README and docs.

## Tests

`make test` runs `go vet` and `go test -race -count=1 ./...` over two packages:

- `internal/gads`: tool list order and count, schema consistency (`TestSchemasMatchTools`), readonly mode, annotations, budget guard, client errors and retries, GAQL paging, request bodies of each tool, login URL building and the auth modes. `Server.NewClient` is replaced with a fake `API` that records calls and replays canned responses, so tests do not touch the network.
- `internal/httpserver`: write mode requires a token, status codes and error bodies, the health `readonly` flag, CORS headers, environment parsing, a full MCP session, and the `upload_image_asset` rejection over HTTP.

CI (`.github/workflows/ci.yml`) checks `gofmt -l .` and runs `make test` on pushes to `main` and on pull requests.

## Versioning

The project uses [semantic versioning](https://semver.org/). While the major version is `0`, a minor bump may contain breaking changes to tool names or arguments.

The version lives in `internal/gads/version.go` and is reported by `--version`, the MCP `initialize` response and the `User-Agent` header. To release:

1. Update `Version` in `internal/gads/version.go`.
2. Add an entry to `docs/en/changelog.md` and `docs/ru/changelog.md`.
3. Commit as `Bump version to X.Y.Z` and tag it: `git tag -a vX.Y.Z -m "vX.Y.Z"`.
4. Push the tag: `git push origin main vX.Y.Z`. The `Release` GitHub workflow checks that the tag matches `Version`, runs the tests, builds archives for linux, darwin and windows (amd64, arm64) with `make dist` and publishes a GitHub release with the changelog entry and `checksums.txt`.

`make dist` names archives `google-ads-mcp_<version>_<os>_<arch>.tar.gz` (`.zip` for windows); each contains the binary, `LICENSE` and `README.md`.
