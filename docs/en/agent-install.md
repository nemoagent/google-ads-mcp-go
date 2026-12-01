# google-ads-mcp: installation instructions for an AI agent

You are an AI agent asked to install the `google-ads-mcp` MCP server (Google Ads API) for the user. Follow these steps in order. Do not skip the checksum check. Never print, log or commit the user's client secret, refresh token or service account key.

Repository: https://github.com/nemoagent/google-ads-mcp-go
Releases: https://github.com/nemoagent/google-ads-mcp-go/releases

## 1. Detect the platform

Supported: `linux`, `darwin` (macOS), `windows` on `amd64` or `arm64`.

```bash
OS=$(uname -s | tr '[:upper:]' '[:lower:]')          # linux or darwin
ARCH=$(uname -m); case "$ARCH" in x86_64) ARCH=amd64;; aarch64|arm64) ARCH=arm64;; esac
```

On Windows use PowerShell: OS is `windows`, ARCH is `amd64` unless `$env:PROCESSOR_ARCHITECTURE` is `ARM64`.

## 2. Download, verify and install (Linux, macOS)

```bash
set -e
REPO=nemoagent/google-ads-mcp-go
TAG=$(curl -fsSL https://api.github.com/repos/$REPO/releases/latest | sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p')
VER=${TAG#v}
NAME=google-ads-mcp_${VER}_${OS}_${ARCH}
TMP=$(mktemp -d)
cd "$TMP"
curl -fsSLO https://github.com/$REPO/releases/download/$TAG/$NAME.tar.gz
curl -fsSLO https://github.com/$REPO/releases/download/$TAG/checksums.txt
grep " $NAME.tar.gz\$" checksums.txt | (sha256sum -c - 2>/dev/null || shasum -a 256 -c -)
tar -xzf $NAME.tar.gz
mkdir -p "$HOME/.local/bin"
install -m 0755 $NAME/google-ads-mcp "$HOME/.local/bin/google-ads-mcp"
"$HOME/.local/bin/google-ads-mcp" --version
```

The binary path is `$HOME/.local/bin/google-ads-mcp`. Use the absolute path (expand `$HOME`) in client configs.

## 2. Download, verify and install (Windows, PowerShell)

```powershell
$ErrorActionPreference = "Stop"
$Repo = "nemoagent/google-ads-mcp-go"
$Arch = if ($env:PROCESSOR_ARCHITECTURE -eq "ARM64") { "arm64" } else { "amd64" }
$Tag = (Invoke-RestMethod "https://api.github.com/repos/$Repo/releases/latest").tag_name
$Name = "google-ads-mcp_$($Tag.TrimStart('v'))_windows_$Arch"
$Tmp = New-Item -ItemType Directory -Path (Join-Path $env:TEMP ([guid]::NewGuid()))
Invoke-WebRequest "https://github.com/$Repo/releases/download/$Tag/$Name.zip" -OutFile "$Tmp\$Name.zip"
Invoke-WebRequest "https://github.com/$Repo/releases/download/$Tag/checksums.txt" -OutFile "$Tmp\checksums.txt"
$Expected = ((Get-Content "$Tmp\checksums.txt") -match " $Name.zip$").Split(" ")[0]
if ((Get-FileHash "$Tmp\$Name.zip" -Algorithm SHA256).Hash.ToLower() -ne $Expected) { throw "checksum mismatch" }
Expand-Archive "$Tmp\$Name.zip" -DestinationPath $Tmp
$Dir = "$env:LOCALAPPDATA\Programs\google-ads-mcp"
New-Item -ItemType Directory -Force -Path $Dir | Out-Null
Copy-Item "$Tmp\$Name\google-ads-mcp.exe" "$Dir\google-ads-mcp.exe" -Force
& "$Dir\google-ads-mcp.exe" --version
```

The binary path is `%LOCALAPPDATA%\Programs\google-ads-mcp\google-ads-mcp.exe`. In JSON configs escape backslashes (`\\`).

## 3. Get the credentials

Ask the user which authentication mode they want. Details are in https://github.com/nemoagent/google-ads-mcp-go/blob/main/docs/en/auth.md.

**A. Refresh token (the user's own Google login).** Ask for the OAuth client ID and client secret of a client of type Desktop app, created in a Google Cloud project with the Google Ads API enabled. If they have none, point them to the auth guide and stop. Then get the refresh token:

```bash
GOOGLE_ADS_CLIENT_ID=CLIENT_ID GOOGLE_ADS_CLIENT_SECRET=CLIENT_SECRET /ABS/PATH/google-ads-mcp login
```

On Windows PowerShell set `$env:GOOGLE_ADS_CLIENT_ID` and `$env:GOOGLE_ADS_CLIENT_SECRET` first, then run the binary with `login`. The command prints an authorization URL to stderr (add `--no-browser` if no browser should be opened) and waits up to 5 minutes. Show the URL to the user, ask them to sign in with the Google account that has access to the Google Ads accounts and approve. It then prints `GOOGLE_ADS_CLIENT_ID=...`, `GOOGLE_ADS_CLIENT_SECRET=...` and `GOOGLE_ADS_REFRESH_TOKEN=...` to stdout. Keep them for the client config below and do not show them back.

**B. Service account.** Ask for the path to the service account JSON key (`GOOGLE_ADS_SERVICE_ACCOUNT_FILE`). The service account email must be added as a user in Google Ads (Admin > Access and security > Users). If it is not, tell the user and stop.

Then ask:

1. The default customer id (10 digits, dashes allowed) for `GOOGLE_ADS_CUSTOMER_ID`. Optional: tools also take `customer_id`.
2. The manager (MCC) account id for `GOOGLE_ADS_LOGIN_CUSTOMER_ID`, if the accounts are reached through a manager account. Skip it otherwise.
3. A developer token (`GOOGLE_ADS_DEVELOPER_TOKEN`) only if the user has one and needs it; it is optional.

Write all of this only into the MCP client config below.

Recommend read-only mode (`GOOGLE_ADS_MCP_READONLY=1`) for the first connection: only read tools are exposed and nothing can be changed or spent. Remove it only if the user explicitly wants write access.

## 4. Register the server in the MCP client

Use the client you are running in, or ask the user which one. Replace `/ABS/PATH/google-ads-mcp` with the absolute binary path and the placeholders with the values from step 3 (for a service account, replace the three OAuth variables with `GOOGLE_ADS_SERVICE_ACCOUNT_FILE`). Add `GOOGLE_ADS_CUSTOMER_ID` and `GOOGLE_ADS_LOGIN_CUSTOMER_ID` only if you have them. If the config file already exists, add the `google-ads` entry and keep the other servers.

Claude Code:

```bash
claude mcp add --scope user google-ads \
  -e GOOGLE_ADS_CLIENT_ID=CLIENT_ID -e GOOGLE_ADS_CLIENT_SECRET=CLIENT_SECRET \
  -e GOOGLE_ADS_REFRESH_TOKEN=REFRESH_TOKEN -e GOOGLE_ADS_CUSTOMER_ID=1234567890 \
  -e GOOGLE_ADS_MCP_READONLY=1 \
  -- /ABS/PATH/google-ads-mcp
```

Claude Desktop (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows), Cursor (`~/.cursor/mcp.json`) and other clients with the `mcpServers` format:

```json
{
  "mcpServers": {
    "google-ads": {
      "command": "/ABS/PATH/google-ads-mcp",
      "env": {
        "GOOGLE_ADS_CLIENT_ID": "CLIENT_ID",
        "GOOGLE_ADS_CLIENT_SECRET": "CLIENT_SECRET",
        "GOOGLE_ADS_REFRESH_TOKEN": "REFRESH_TOKEN",
        "GOOGLE_ADS_CUSTOMER_ID": "1234567890",
        "GOOGLE_ADS_MCP_READONLY": "1"
      }
    }
  }
}
```

Codex (`~/.codex/config.toml`):

```toml
[mcp_servers.google-ads]
command = "/ABS/PATH/google-ads-mcp"
env = { GOOGLE_ADS_CLIENT_ID = "CLIENT_ID", GOOGLE_ADS_CLIENT_SECRET = "CLIENT_SECRET", GOOGLE_ADS_REFRESH_TOKEN = "REFRESH_TOKEN", GOOGLE_ADS_CUSTOMER_ID = "1234567890", GOOGLE_ADS_MCP_READONLY = "1" }
```

## 5. Check and report

1. Run `/ABS/PATH/google-ads-mcp --version` and confirm it prints the release version.
2. Tell the user to restart the MCP client (or reload MCP servers), then call the `list_accessible_customers` tool to confirm the credentials work, and `get_customer` for the account currency.
3. Report: installed version, binary path, config file changed, auth mode, whether read-only mode is on. Do not include the secret, refresh token or key.

If a call fails with HTTP 401, run `google-ads-mcp login` again; with HTTP 403 check that the account is accessible to the credentials, `GOOGLE_ADS_LOGIN_CUSTOMER_ID` for manager access and the API access level of the Cloud project.

Optional settings (for example `GOOGLE_ADS_BUDGET_CEILING_USD`) are described in https://github.com/nemoagent/google-ads-mcp-go/blob/main/docs/en/configuration.md.

## Uninstall

Delete the binary and remove the `google-ads` entry from the client config (`claude mcp remove google-ads` for Claude Code). To revoke a refresh token, remove the app at https://myaccount.google.com/permissions.
