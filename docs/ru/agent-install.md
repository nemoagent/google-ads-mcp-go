# google-ads-mcp: инструкция по установке для ИИ-агента

Ты ИИ-агент, и тебя попросили установить MCP-сервер `google-ads-mcp` (Google Ads API) для пользователя. Выполни шаги по порядку. Не пропускай проверку контрольной суммы. Никогда не выводи, не логируй и не коммить client secret, refresh token и ключ сервисного аккаунта пользователя.

Репозиторий: https://github.com/nemoagent/google-ads-mcp-go
Релизы: https://github.com/nemoagent/google-ads-mcp-go/releases

## 1. Определи платформу

Поддерживаются `linux`, `darwin` (macOS) и `windows` на `amd64` или `arm64`.

```bash
OS=$(uname -s | tr '[:upper:]' '[:lower:]')          # linux or darwin
ARCH=$(uname -m); case "$ARCH" in x86_64) ARCH=amd64;; aarch64|arm64) ARCH=arm64;; esac
```

В Windows используй PowerShell: OS — `windows`, ARCH — `amd64`, если только `$env:PROCESSOR_ARCHITECTURE` не равен `ARM64`.

## 2. Скачай, проверь и установи (Linux, macOS)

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

Путь к бинарнику: `$HOME/.local/bin/google-ads-mcp`. В конфигах клиентов используй абсолютный путь (раскрой `$HOME`).

## 2. Скачай, проверь и установи (Windows, PowerShell)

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

Путь к бинарнику: `%LOCALAPPDATA%\Programs\google-ads-mcp\google-ads-mcp.exe`. В JSON-конфигах экранируй обратные слеши (`\\`).

## 3. Получи учётные данные

Спроси у пользователя, какой режим авторизации нужен. Подробности: https://github.com/nemoagent/google-ads-mcp-go/blob/main/docs/ru/auth.md.

**A. Refresh token (собственный вход пользователя в Google).** Спроси OAuth client ID и client secret клиента типа Desktop app, созданного в проекте Google Cloud с включённым Google Ads API. Если их нет, отправь пользователя к руководству по авторизации и остановись. Затем получи refresh token:

```bash
GOOGLE_ADS_CLIENT_ID=CLIENT_ID GOOGLE_ADS_CLIENT_SECRET=CLIENT_SECRET /ABS/PATH/google-ads-mcp login
```

В Windows PowerShell сначала задай `$env:GOOGLE_ADS_CLIENT_ID` и `$env:GOOGLE_ADS_CLIENT_SECRET`, затем запусти бинарник с `login`. Команда печатает в stderr URL авторизации (добавь `--no-browser`, если браузер открывать не нужно) и ждёт до 5 минут. Покажи URL пользователю, попроси войти в Google-аккаунт с доступом к аккаунтам Google Ads и подтвердить доступ. После этого в stdout появятся `GOOGLE_ADS_CLIENT_ID=...`, `GOOGLE_ADS_CLIENT_SECRET=...` и `GOOGLE_ADS_REFRESH_TOKEN=...`. Сохрани их для конфига клиента ниже и не показывай обратно.

**B. Сервисный аккаунт.** Спроси путь к JSON-ключу сервисного аккаунта (`GOOGLE_ADS_SERVICE_ACCOUNT_FILE`). Email сервисного аккаунта должен быть добавлен пользователем в Google Ads (Admin > Access and security > Users). Если нет, скажи об этом пользователю и остановись.

Затем спроси:

1. Id клиента по умолчанию (10 цифр, дефисы допустимы) для `GOOGLE_ADS_CUSTOMER_ID`. Необязательно: инструменты принимают и `customer_id`.
2. Id менеджерского аккаунта (MCC) для `GOOGLE_ADS_LOGIN_CUSTOMER_ID`, если к аккаунтам доступ идёт через менеджерский. Иначе пропусти.
3. Developer token (`GOOGLE_ADS_DEVELOPER_TOKEN`) только если он у пользователя есть и нужен; он необязателен.

Записывай всё это только в конфиг MCP-клиента ниже.

Для первого подключения рекомендуй режим только для чтения (`GOOGLE_ADS_MCP_READONLY=1`): доступны только инструменты чтения, ничего нельзя изменить и потратить. Убирай его, только если пользователь явно хочет права на запись.

## 4. Зарегистрируй сервер в MCP-клиенте

Используй клиент, в котором работаешь, или спроси пользователя. Замени `/ABS/PATH/google-ads-mcp` на абсолютный путь к бинарнику, а заглушки на значения из шага 3 (для сервисного аккаунта замени три OAuth-переменные на `GOOGLE_ADS_SERVICE_ACCOUNT_FILE`). `GOOGLE_ADS_CUSTOMER_ID` и `GOOGLE_ADS_LOGIN_CUSTOMER_ID` добавляй, только если они есть. Если файл конфига уже есть, добавь запись `google-ads` и сохрани остальные серверы.

Claude Code:

```bash
claude mcp add --scope user google-ads \
  -e GOOGLE_ADS_CLIENT_ID=CLIENT_ID -e GOOGLE_ADS_CLIENT_SECRET=CLIENT_SECRET \
  -e GOOGLE_ADS_REFRESH_TOKEN=REFRESH_TOKEN -e GOOGLE_ADS_CUSTOMER_ID=1234567890 \
  -e GOOGLE_ADS_MCP_READONLY=1 \
  -- /ABS/PATH/google-ads-mcp
```

Claude Desktop (`~/Library/Application Support/Claude/claude_desktop_config.json` в macOS, `%APPDATA%\Claude\claude_desktop_config.json` в Windows), Cursor (`~/.cursor/mcp.json`) и другие клиенты с форматом `mcpServers`:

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

## 5. Проверь и отчитайся

1. Запусти `/ABS/PATH/google-ads-mcp --version` и убедись, что выводится версия релиза.
2. Попроси пользователя перезапустить MCP-клиент (или перезагрузить MCP-серверы), затем вызови инструмент `list_accessible_customers`, чтобы проверить учётные данные, и `get_customer`, чтобы узнать валюту аккаунта.
3. Сообщи: установленную версию, путь к бинарнику, изменённый файл конфига, режим авторизации, включён ли режим только для чтения. Secret, refresh token и ключ не указывай.

Если вызов завершается HTTP 401, запусти `google-ads-mcp login` заново; при HTTP 403 проверь, что аккаунт доступен этим учётным данным, `GOOGLE_ADS_LOGIN_CUSTOMER_ID` для доступа через менеджера и уровень доступа API проекта Cloud.

Дополнительные настройки (например, `GOOGLE_ADS_BUDGET_CEILING_USD`) описаны в https://github.com/nemoagent/google-ads-mcp-go/blob/main/docs/ru/configuration.md.

## Удаление

Удали бинарник и запись `google-ads` из конфига клиента (`claude mcp remove google-ads` для Claude Code). Чтобы отозвать refresh token, удали приложение на https://myaccount.google.com/permissions.
