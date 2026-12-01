# Авторизация

[English](../en/auth.md) | [README](../../README.md)

Серверу нужны OAuth-учётные данные с доступом к Google Ads API. Выберите ровно один режим:

| Режим | Переменные | Подходит для |
| --- | --- | --- |
| Refresh token (пользователь) | `GOOGLE_ADS_CLIENT_ID`, `GOOGLE_ADS_CLIENT_SECRET`, `GOOGLE_ADS_REFRESH_TOKEN` | Человек, у которого уже есть доступ к аккаунтам Google Ads. |
| Сервисный аккаунт | `GOOGLE_ADS_SERVICE_ACCOUNT_FILE` или `GOOGLE_ADS_SERVICE_ACCOUNT_JSON` | Серверы без участия человека. Google рекомендует сервисные аккаунты, где это возможно. |

Оба режима используют единственный scope `https://www.googleapis.com/auth/adwords`. Одновременное задание переменных обоих режимов считается ошибкой.

## 1. Проект Google Cloud

Для обоих режимов нужен проект Google Cloud с включённым Google Ads API. После отказа Google от developer token (2026-09-09, по странице Google о developer token) уровень доступа принадлежит проекту Cloud, а не токену, см. [Уровни доступа](#уровни-доступа).

1. В [Google Cloud Console](https://console.cloud.google.com/) создайте или выберите проект.
2. Включите для него **Google Ads API** (APIs & Services > Library).

## 2. Режим refresh token

### Создание OAuth-клиента

1. В том же проекте настройте экран согласия OAuth (APIs & Services > OAuth consent screen). Добавьте scope `https://www.googleapis.com/auth/adwords`, а пока приложение в режиме тестирования, добавьте свой Google-аккаунт в тестовые пользователи.
2. Создайте учётные данные: OAuth client ID, тип приложения **Desktop app**. Для Desktop-клиента регистрировать redirect URI не нужно: `login` использует loopback-редирект.
3. Скопируйте client ID и client secret.

По общим правилам Google OAuth refresh token приложения, чей экран согласия в статусе «Testing», истекает через 7 дней. Чтобы этого избежать, опубликуйте приложение. Это взято из общей документации Google OAuth, а не со страниц Ads.

### Запуск `login`

```bash
export GOOGLE_ADS_CLIENT_ID="your_client_id"
export GOOGLE_ADS_CLIENT_SECRET="your_client_secret"
google-ads-mcp login
```

Что происходит:

1. Команда запускает локальный слушатель на `127.0.0.1` со случайным портом и печатает в stderr URL авторизации. Она также пытается открыть его через `xdg-open`, `open` или `rundll32`, игнорируя сбои. Флаг `--no-browser` отключает это, и URL открываете вы сами.
2. В браузере войдите в Google-аккаунт, у которого есть доступ к аккаунтам Google Ads, и подтвердите доступ. Запрос использует `access_type=offline`, `prompt=consent`, проверку `state` и PKCE.
3. Google перенаправляет на loopback-адрес; команда обменивает код и печатает в stdout три строки:

```text
GOOGLE_ADS_CLIENT_ID=...
GOOGLE_ADS_CLIENT_SECRET=...
GOOGLE_ADS_REFRESH_TOKEN=...
```

4. Добавьте их в окружение MCP-сервера. Храните refresh token в секрете.

`login` ждёт редирект до 5 минут. Ошибки, о которых он сообщает: нет client id или secret, несовпадение `state`, ошибка от Google и отсутствие refresh token в ответе. В последнем случае удалите приложение на https://myaccount.google.com/permissions и запустите `login` снова.

При HTTP 401 сервер подсказывает запустить `login` заново.

## 3. Режим сервисного аккаунта

1. В проекте Cloud создайте сервисный аккаунт (IAM & Admin > Service Accounts) и JSON-ключ для него.
2. В интерфейсе Google Ads откройте Admin > Access and security > Users и пригласите **email сервисного аккаунта** с уровнем доступа (не «Email only»). Для Admin нужно отдельное повышение. Страница Google о сервисных аккаунтах описывает такой прямой доступ; один email можно привязать не более чем к 20 аккаунтам, поэтому для большего числа добавьте его в менеджерский аккаунт.
3. Передайте серверу ключ:

```bash
export GOOGLE_ADS_SERVICE_ACCOUNT_FILE=/path/to/key.json
# или содержимым ключа:
export GOOGLE_ADS_SERVICE_ACCOUNT_JSON="$(cat /path/to/key.json)"
```

Если заданы обе переменные, используется `GOOGLE_ADS_SERVICE_ACCOUNT_JSON`.

`GOOGLE_ADS_IMPERSONATE_EMAIL` необязательна и передаётся как есть: если задана, становится `subject` токена сервисного аккаунта (domain-wide delegation). Документация Google Ads советует не использовать `subject` и работать через прямой доступ, а сервер делегирование не проверяет, поэтому не задавайте её без необходимости.

## Менеджерские аккаунты (MCC)

Если учётные данные доходят до клиентского аккаунта через менеджерский, задайте `GOOGLE_ADS_LOGIN_CUSTOMER_ID` равным id менеджера (10 цифр, дефисы допустимы). Он отправляется заголовком `login-customer-id` в каждом вызове. Он не нужен, если пользователь или сервисный аккаунт напрямую добавлен в целевой аккаунт. Клиентский аккаунт передавайте в `customer_id` или `GOOGLE_ADS_CUSTOMER_ID`.

`list_accessible_customers` показывает только аккаунты с прямым доступом, а не всё дерево менеджера. Чтобы получить аккаунты под менеджером, используйте `search` по `customer_client`.

## Developer token

`GOOGLE_ADS_DEVELOPER_TOKEN` необязателен. Если задан, отправляется заголовком `developer-token`; если нет, заголовок не отправляется. Страница Google о developer token сообщает, что developer token отменены 2026-09-09, а заголовок необязателен и игнорируется, тогда как страница REST-авторизации всё ещё его упоминает. Если вашей конфигурации он всё ещё нужен, задайте его.

## Уровни доступа

По странице Google об уровнях доступа, уровень принадлежит проекту Google Cloud, которому принадлежит OAuth-клиент или сервисный аккаунт:

| Уровень | Примечания |
| --- | --- |
| Test | Только тестовые аккаунты, 15 000 операций в день. Его даёт включение API. |
| Explorer | Боевые аккаунты 2 880 операций в день, тестовые 15 000. Заявка подаётся в Cloud Console (Google Ads API Overview). |
| Basic | 15 000 операций в день для боевых и тестовых; нужна верификация бренда. |
| Standard | Без ограничений. |

Проект только с уровнем Test получает `AuthorizationError.CLOUD_PROJECT_NOT_APPROVED_FOR_PRODUCTION` на боевых аккаунтах. Для тестовых аккаунтов нужен тестовый менеджерский аккаунт. Каждый запрос `search` и каждая операция mutate считаются одной операцией; неудачные запросы тоже. При HTTP 403 сервер подсказывает проверить доступ к аккаунту, `GOOGLE_ADS_LOGIN_CUSTOMER_ID` и уровень доступа API.

## Проверка

Вызовите инструмент `list_accessible_customers`, затем `get_customer`. Без учётных данных инструменты возвращают ошибку с названиями переменных, которые нужно задать.
