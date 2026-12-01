# HTTP-транспорт

[English](../en/http.md) | [README](../../README.md)

Сервер поддерживает MCP streamable HTTP. Он stateless: каждый запрос обрабатывается независимо, сессий нет. Учётные данные Google берутся только из окружения сервера; заголовков с учётными данными в запросе нет. Каждый, кто достучится до endpoint, работает с этими учётными данными, поэтому защитите его токеном.

```bash
export GOOGLE_ADS_MCP_TRANSPORT=http   # или флаг --http
./google-ads-mcp
# google-ads-mcp listening on http://127.0.0.1:8080/mcp
```

## По умолчанию только чтение

HTTP-режим принудительно включает режим только для чтения (инструменты записи скрыты), если не задано `GOOGLE_ADS_MCP_HTTP_ALLOW_WRITES=1`. Для записи нужен `GOOGLE_ADS_MCP_HTTP_TOKEN`; без него сервер не запустится с ошибкой `GOOGLE_ADS_MCP_HTTP_TOKEN is required when GOOGLE_ADS_MCP_HTTP_ALLOW_WRITES=1.`

`upload_image_asset` читает локальный файл, поэтому по HTTP он отключён, даже если запись разрешена: он возвращает `file_path uploads are disabled over HTTP. Run the MCP server over stdio for local file uploads.` Настройки, которая это включает, нет.

## Авторизация

| Заголовок | Назначение |
| --- | --- |
| `Authorization: Bearer <token>` | Обязателен, если задан `GOOGLE_ADS_MCP_HTTP_TOKEN`. Сравнивается за постоянное время. |

## Переменные окружения

| Переменная | По умолчанию | Назначение |
| --- | --- | --- |
| `HOST` | `127.0.0.1` (`0.0.0.0`, если задан `PORT`) | Хост для прослушивания. |
| `PORT`, `GOOGLE_ADS_MCP_HTTP_PORT` | `8080` | Порт. `PORT` приоритетнее. Неверные значения заменяются на `8080`. |
| `GOOGLE_ADS_MCP_HTTP_PATH` | `/mcp` | Путь MCP endpoint. |
| `GOOGLE_ADS_MCP_HEALTH_PATH` | `/healthz` | Путь проверки состояния. `/health` и `/ready` работают всегда. |
| `GOOGLE_ADS_MCP_HTTP_TOKEN` | нет | Bearer-токен, защищающий MCP endpoint. |
| `GOOGLE_ADS_MCP_HTTP_ALLOW_WRITES` | выкл. | Открыть инструменты записи. Требует токен. |
| `GOOGLE_ADS_MCP_HTTP_BODY_MAX_BYTES` | `262144` | Максимальный размер тела запроса. |
| `GOOGLE_ADS_MCP_HTTP_CORS_ORIGIN` | `*` | Значение `Access-Control-Allow-Origin`. Также разрешённый `Origin`. |
| `GOOGLE_ADS_MCP_HTTP_ALLOWED_ORIGINS` | нет | Дополнительные разрешённые `Origin` через запятую (`*` разрешает любой). |

Запросы без заголовка `Origin` принимаются. Браузерный `Origin` принимается, если он есть в списке разрешённых, совпадает с хостом запроса или это localhost/127.0.0.1/::1.

## Endpoint и коды ответа

| Запрос | Результат |
| --- | --- |
| `GET` на путь health, `/health`, `/ready` | `200` JSON: `ok`, `name`, `transport`, `readonly`, `hosted_public` (всегда `false`), `disabled` |
| `OPTIONS` на любой путь | `204` (CORS preflight) |
| путь, отличный от пути MCP | `404 not_found` |
| неверный `Origin` | `403 forbidden_origin` |
| метод не GET, POST, DELETE | `405 method_not_allowed` |
| тело больше лимита | `413 request_too_large` (с `max_bytes`) |
| нет или неверный bearer-токен | `401 unauthorized` |
| тело POST не является корректным JSON | `400 invalid_json` |

Тела ошибок: JSON `{"error":"<code>"}`.

## Пример

```bash
GOOGLE_ADS_MCP_HTTP_TOKEN=secret ./google-ads-mcp --http &

curl -s http://127.0.0.1:8080/healthz

curl -s http://127.0.0.1:8080/mcp \
  -H "Authorization: Bearer secret" \
  -H "Content-Type: application/json" \
  -H "Accept: application/json, text/event-stream" \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}'
```

MCP-клиент (Claude Code):

```bash
claude mcp add --transport http google-ads http://127.0.0.1:8080/mcp \
  --header "Authorization: Bearer secret"
```

TLS и ограничение частоты запросов не встроены. Если сервер доступен не только с localhost, завершайте TLS и ограничивайте частоту в обратном прокси.
