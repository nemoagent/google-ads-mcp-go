# Конфигурация

[English](../en/configuration.md) | [README](../../README.md)

Все настройки задаются переменными окружения. Файлов конфигурации нет; командная строка только выбирает транспорт, выводит версию или запускает `login`.

## Командная строка

| Команда | Назначение |
| --- | --- |
| `google-ads-mcp` | Запустить сервер по stdio (по умолчанию). |
| `google-ads-mcp --http` | Запустить по streamable HTTP. Также работают `http`, `--transport=http` и `GOOGLE_ADS_MCP_TRANSPORT=http`. См. [http.md](http.md). |
| `google-ads-mcp --version` | Вывести версию и выйти. |
| `google-ads-mcp login [--no-browser]` | Получить refresh token через OAuth loopback flow. См. [auth.md](auth.md). |

## Переменные окружения

| Переменная | По умолчанию | Назначение |
| --- | --- | --- |
| `GOOGLE_ADS_CLIENT_ID`, `GOOGLE_ADS_CLIENT_SECRET`, `GOOGLE_ADS_REFRESH_TOKEN` | нет | Авторизация по refresh token. Нужны все три вместе. `login` использует id и secret. |
| `GOOGLE_ADS_SERVICE_ACCOUNT_FILE` | нет | Путь к JSON-ключу сервисного аккаунта. |
| `GOOGLE_ADS_SERVICE_ACCOUNT_JSON` | нет | Содержимое JSON-ключа сервисного аккаунта. Если заданы оба, приоритет у JSON. |
| `GOOGLE_ADS_IMPERSONATE_EMAIL` | нет | Необязательный `subject` токена сервисного аккаунта (domain-wide delegation). Передаётся как есть. |
| `GOOGLE_ADS_DEVELOPER_TOKEN` | нет | Необязательно. Если задан, отправляется заголовком `developer-token`. |
| `GOOGLE_ADS_LOGIN_CUSTOMER_ID` | нет | Id менеджерского аккаунта (MCC), 10 цифр, дефисы допустимы. Отправляется как `login-customer-id`. |
| `GOOGLE_ADS_CUSTOMER_ID` | нет | Клиент по умолчанию для инструментов. Каждый инструмент также принимает `customer_id`. |
| `GOOGLE_ADS_API_VERSION` | `v26` | Версия API, формат `v26`. |
| `GOOGLE_ADS_API_BASE_URL` | `https://googleads.googleapis.com` | Переопределение для тестов или прокси. Только `https`, с именем хоста, без учётных данных, query и fragment. |
| `GOOGLE_ADS_MCP_READONLY` | выкл. | `1`, `true`, `yes` или `on` регистрирует только инструменты чтения. |
| `GOOGLE_ADS_BUDGET_CEILING_USD` | `100` | Защита бюджета, в единицах валюты аккаунта. Неверные или неположительные значения заменяются на `100`. |
| `GOOGLE_ADS_MCP_UPSTREAM_TIMEOUT_MS` | `120000` | Таймаут запросов к API. Неверное значение заменяется значением по умолчанию. |
| `GOOGLE_ADS_MCP_UPSTREAM_RESPONSE_MAX_BYTES` | нет | Максимальный размер тела ответа API. Не задано или неверно: без ограничения. |
| `GOOGLE_ADS_MCP_TRANSPORT` | `stdio` | `http` включает streamable HTTP. |

Переменные, влияющие только на HTTP, описаны в [http.md](http.md).

Id клиентов нормализуются: `123-456-7890` превращается в `1234567890`, а `customer_id` не из 10 цифр отклоняется.

## Режимы авторизации

Задайте либо переменные refresh token, либо сервисный аккаунт, но не оба: иначе клиент сообщит `Set either ... or a service account, not both.` Если не задано ничего, сервер всё равно запускается, а инструменты возвращают `No credentials. ...`. OAuth scope: `https://www.googleapis.com/auth/adwords`. См. [auth.md](auth.md).

## Модель безопасности

1. Инструменты создания по умолчанию создают объекты на паузе. Включение выполняется отдельным вызовом `set_status`.
2. Инструменты, задающие бюджет (`manage_budgets`, `create_search_campaign`, `create_performance_max_campaign`), применяют `GOOGLE_ADS_BUDGET_CEILING_USD`, если не передан `confirm_budget=true`. Несмотря на название переменной, суммы указываются в единицах валюты аккаунта, которую возвращает `get_customer`.
3. Каждый инструмент записи принимает `validate_only=true`.
4. В режиме только для чтения инструменты записи скрыты из `tools/list`. Остаётся 11 из 23 инструментов.
5. `manage_budgets`, `set_status`, `remove_entity` и `manage_keywords` помечены `destructiveHint: true`. Инструменты чтения помечены `readOnlyHint` и `idempotentHint`.
6. Загрузка конверсий не пишет пользовательские данные (click id) в логи.

Деньги, которые вы передаёте и читаете, указываются в единицах валюты; сервер сам переводит их в микроединицы и обратно. Исключение: `search` возвращает строки так, как их отдаёт API, с `metrics.costMicros` в микроединицах.

Рекомендуемый порядок: `list_accessible_customers`, `get_customer`, затем списки и `get_performance`, затем новые кампании на паузе, сначала с `validate_only=true`, проверка и явное включение каждого уровня.

## Поведение при обращении к API

Запросы идут на `{GOOGLE_ADS_API_BASE_URL}/{GOOGLE_ADS_API_VERSION}/...` с `Authorization: Bearer`, `developer-token` (если задан), `login-customer-id` (если задан) и `User-Agent: google-ads-mcp-go/<версия>`. Редиректы не выполняются. HTTP 429, 503 и `RESOURCE_TEMPORARILY_EXHAUSTED` повторяются до 3 попыток с экспоненциальной задержкой. Ошибки выводятся вместе с деталями Google Ads failure и заголовком `request-id`.

## Прокси

Исходящие запросы к `googleads.googleapis.com` и `oauth2.googleapis.com` (токены) идут через стандартные переменные прокси:

| Переменная | Пример |
| --- | --- |
| `HTTPS_PROXY` | `http://proxy:3128`, `http://user:pass@proxy:3128`, `socks5://user:pass@proxy:1080` |
| `HTTP_PROXY` | используется только для `http://`-адресов, на запросы к API не влияет |
| `NO_PROXY` | хосты через запятую, которые идут мимо прокси |

Имена в нижнем регистре (`https_proxy`, `no_proxy`) тоже работают. Поддерживаются схемы `http`, `https`, `socks5`, `socks5h`. При `socks5` имена хостов резолвит прокси. На собственный HTTP-сервер (`--http`) переменные не влияют.
