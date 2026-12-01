# Разработка

[English](../en/development.md) | [README](../../README.md)

Go 1.25, модуль `github.com/nemoagent/google-ads-mcp-go`. Зависимости: `github.com/modelcontextprotocol/go-sdk` v1.9.0 и `golang.org/x/oauth2`. Клиентской библиотеки Google Ads нет: сервер вызывает REST API обычным HTTP.

```bash
go build ./...
make build        # бинарник ./google-ads-mcp с CGO_ENABLED=0
make test         # go vet ./... и go test -race -count=1 ./...
make dist         # архивы релиза и checksums.txt в dist/
go install ./cmd/google-ads-mcp
```

## Структура

| Путь | Содержимое |
| --- | --- |
| `cmd/google-ads-mcp/main.go` | Точка входа: `--version`, `login`, выбор транспорта, обработка сигналов. |
| `internal/gads/server.go` | Инструкции сервера, типы `Tool` и `Handler`, регистрация инструментов, фильтр readonly, аннотации, `AllTools()`. |
| `internal/gads/config.go` | `Config` и `ConfigFromEnv`. |
| `internal/gads/auth.go` | Источник токенов для режимов refresh token и сервисного аккаунта. |
| `internal/gads/login.go` | Loopback OAuth flow команды `login` (PKCE). |
| `internal/gads/client.go` | HTTP-клиент: заголовки, версия, проверка base URL, повторы, оформление ошибок. |
| `internal/gads/errors.go`, `response.go` | Детали Google Ads failure, сводка partial failure, сжатие и обрезка ответов. |
| `internal/gads/core.go`, `gaql.go`, `mutate.go` | Помощники аргументов, защита бюджета, выполнение GAQL и перевод микроединиц, сборка mutate-запросов. |
| `internal/gads/account.go`, `query.go`, `lists.go`, `reports.go`, `budgets.go`, `campaigns.go`, `adgroups.go`, `ads.go`, `keywords.go`, `conversions.go` | Обработчики инструментов, по файлу на группу. |
| `internal/gads/schemas/*.json` | Встроенные имена, описания и входные схемы инструментов, по файлу на группу. |
| `internal/gads/version.go` | `Version`. |
| `internal/httpserver/` | Обёртка streamable HTTP: авторизация, CORS, проверка origin, лимиты, health. |

## Схемы инструментов

Имена, описания и входные схемы инструментов лежат в `internal/gads/schemas/<группа>.json`, по одному файлу на каждый Go-файл в `internal/gads` (`account.json`, `query.json`, `lists.json`, `reports.json`, `budgets.json`, `campaigns.json`, `adgroups.json`, `ads.json`, `keywords.json`, `conversions.json`). Они встраиваются через `//go:embed schemas/*.json`; каждый файл — массив `{name, description, inputSchema}`.

`AllTools()` регистрирует группы в таком порядке: account, query, lists, reports, budgets, campaigns, ad groups, ads, keywords, conversions. При старте `Server.MCP()` загружает все файлы схем, регистрирует каждый разрешённый конфигурацией инструмент (инструменты записи пропускаются в режиме readonly) и вычисляет аннотации в Go по флагам `Tool`. Инструмент без записи в схемах вызывает панику при старте. `TestSchemasMatchTools` (`internal/gads/server_test.go`) падает, если у инструмента нет схемы, у схемы нет инструмента, имена дублируются, описание пустое или входная схема не объект.

## Добавление инструмента

1. Добавьте запись `{name, description, inputSchema}` в подходящий `internal/gads/schemas/<группа>.json` (у `inputSchema` должно быть `"type": "object"`).
2. Напишите `Handler` (`func(ctx, *Server, Args) (string, error)`) в подходящем файле в `internal/gads/`. Возврат ошибки даёт `{"error":true,...}` с `isError`. Используйте помощники из `core.go` и `mutate.go`.
3. Добавьте запись `Tool{Name, Writes, Destructive, Handler}` в список инструментов этого файла (`accountTools`, `campaignTools`, ...). Для всего, что меняет состояние, ставьте `Writes: true`: такие инструменты скрыты в режиме readonly. `Destructive: true` ставьте для инструментов, способных запустить расходы или удалить данные.
4. Для новой группы добавьте список в `AllTools()` в `server.go` и новый `schemas/<группа>.json`.
5. Напишите тесты, обновите `wantToolCount` в `server_test.go` и таблицы инструментов в README и документации.

## Тесты

`make test` запускает `go vet` и `go test -race -count=1 ./...` по двум пакетам:

- `internal/gads`: порядок и число инструментов, согласованность схем (`TestSchemasMatchTools`), режим readonly, аннотации, защита бюджета, ошибки и повторы клиента, постраничность GAQL, тела запросов каждого инструмента, сборка URL для login и режимы авторизации. `Server.NewClient` заменяется фейковым `API`, который записывает вызовы и отдаёт заготовленные ответы, поэтому тесты не ходят в сеть.
- `internal/httpserver`: запись требует токен, коды ответа и тела ошибок, флаг `readonly` в health, заголовки CORS, разбор окружения, полная MCP-сессия и отказ `upload_image_asset` по HTTP.

CI (`.github/workflows/ci.yml`) проверяет `gofmt -l .` и запускает `make test` при пушах в `main` и в pull request.

## Версионирование

Проект использует [семантическое версионирование](https://semver.org/lang/ru/). Пока мажорная версия равна `0`, минорный бамп может ломать имена или аргументы инструментов.

Версия задана в `internal/gads/version.go` и видна в `--version`, в ответе MCP `initialize` и в заголовке `User-Agent`. Чтобы выпустить версию:

1. Обновить `Version` в `internal/gads/version.go`.
2. Добавить запись в `docs/en/changelog.md` и `docs/ru/changelog.md`.
3. Закоммитить как `Bump version to X.Y.Z` и поставить тег: `git tag -a vX.Y.Z -m "vX.Y.Z"`.
4. Запушить тег: `git push origin main vX.Y.Z`. Workflow `Release` на GitHub проверит, что тег совпадает с `Version`, прогонит тесты, соберёт архивы для linux, darwin и windows (amd64, arm64) через `make dist` и опубликует релиз с записью из журнала изменений и `checksums.txt`.

`make dist` называет архивы `google-ads-mcp_<версия>_<os>_<arch>.tar.gz` (`.zip` для windows); в каждом лежат бинарник, `LICENSE` и `README.md`.
