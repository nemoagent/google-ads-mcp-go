# Authentication

[Русский](../ru/auth.md) | [README](../../README.md)

The server needs OAuth credentials that can use the Google Ads API. Choose exactly one mode:

| Mode | Variables | Good for |
| --- | --- | --- |
| Refresh token (user) | `GOOGLE_ADS_CLIENT_ID`, `GOOGLE_ADS_CLIENT_SECRET`, `GOOGLE_ADS_REFRESH_TOKEN` | A person who already has access to the Google Ads accounts. |
| Service account | `GOOGLE_ADS_SERVICE_ACCOUNT_FILE` or `GOOGLE_ADS_SERVICE_ACCOUNT_JSON` | Unattended servers. Google recommends service accounts where possible. |

Both modes use the single scope `https://www.googleapis.com/auth/adwords`. Setting variables of both modes is an error.

## 1. Google Cloud project

Both modes need a Google Cloud project with the Google Ads API enabled. Since Google's developer token sunset (2026-09-09, according to Google's developer token page) the access level belongs to the Cloud project, not to a token, see [Access levels](#access-levels).

1. In the [Google Cloud Console](https://console.cloud.google.com/) create or pick a project.
2. Enable the **Google Ads API** for it (APIs & Services > Library).

## 2. Refresh token mode

### Create an OAuth client

1. In the same project configure the OAuth consent screen (APIs & Services > OAuth consent screen). Add the scope `https://www.googleapis.com/auth/adwords` and, while the app is in testing, add your Google account as a test user.
2. Create credentials: OAuth client ID, application type **Desktop app**. A Desktop client needs no redirect URI to be registered; `login` uses a loopback redirect.
3. Copy the client ID and client secret.

Under general Google OAuth rules, refresh tokens of an app whose consent screen is in "Testing" status expire after 7 days. Publish the app to avoid it. This comes from Google's general OAuth documentation, not from the Ads pages.

### Run `login`

```bash
export GOOGLE_ADS_CLIENT_ID="your_client_id"
export GOOGLE_ADS_CLIENT_SECRET="your_client_secret"
google-ads-mcp login
```

What happens:

1. The command starts a local listener on `127.0.0.1` with a random port and prints an authorization URL to stderr. It also tries to open it with `xdg-open`, `open` or `rundll32`, ignoring failures. Pass `--no-browser` to skip that and open the URL yourself.
2. In the browser, sign in with the Google account that has access to the Google Ads accounts and approve access. The request uses `access_type=offline`, `prompt=consent`, a `state` check and PKCE.
3. Google redirects to the loopback address; the command exchanges the code and prints three lines to stdout:

```text
GOOGLE_ADS_CLIENT_ID=...
GOOGLE_ADS_CLIENT_SECRET=...
GOOGLE_ADS_REFRESH_TOKEN=...
```

4. Put these in the MCP server environment. Keep the refresh token secret.

`login` waits up to 5 minutes for the redirect. Errors it reports: missing client id or secret, `state` mismatch, an error returned by Google, and no refresh token in the response. In the last case remove the app at https://myaccount.google.com/permissions and run `login` again.

On HTTP 401 the server hints to run `login` again.

## 3. Service account mode

1. In the Cloud project create a service account (IAM & Admin > Service Accounts) and a JSON key for it.
2. In the Google Ads UI open Admin > Access and security > Users and invite the **service account email** with an access level (not "Email only"). Admin needs an explicit upgrade. Google's service account page describes this direct access; a single email can be linked to at most 20 accounts, so for more add it to a manager account.
3. Configure the server with the key:

```bash
export GOOGLE_ADS_SERVICE_ACCOUNT_FILE=/path/to/key.json
# or, with the key content:
export GOOGLE_ADS_SERVICE_ACCOUNT_JSON="$(cat /path/to/key.json)"
```

If both are set, `GOOGLE_ADS_SERVICE_ACCOUNT_JSON` is used.

`GOOGLE_ADS_IMPERSONATE_EMAIL` is an optional passthrough: when set, it becomes the `subject` of the service account token (domain-wide delegation). Google's Ads documentation says to skip `subject` and use direct access, and this server does not test delegation, so leave it unset unless you know you need it.

## Manager (MCC) accounts

When the credentials reach a client account through a manager account, set `GOOGLE_ADS_LOGIN_CUSTOMER_ID` to the manager id (10 digits, dashes allowed). It is sent as the `login-customer-id` header on every call. It is not needed when the user or service account is a direct user of the target account. Pass the client account in `customer_id` or `GOOGLE_ADS_CUSTOMER_ID`.

`list_accessible_customers` lists only accounts the credentials can access directly, not the whole manager tree. To list the accounts under a manager use `search` on `customer_client`.

## Developer token

`GOOGLE_ADS_DEVELOPER_TOKEN` is optional. When set it is sent as the `developer-token` header; when not set, no header is sent. Google's developer token page says developer tokens were sunset on 2026-09-09 and the header is optional and ignored, while the REST authentication page still lists it. If your setup still requires one, set it.

## Access levels

According to Google's access levels page, the level belongs to the Google Cloud project that owns the OAuth client or service account:

| Level | Notes |
| --- | --- |
| Test | Test accounts only, 15,000 operations per day. This is what enabling the API gives. |
| Explorer | Production accounts 2,880 operations per day, test accounts 15,000. Apply for it in the Cloud Console (Google Ads API Overview). |
| Basic | 15,000 operations per day for production and test; needs brand verification. |
| Standard | Unlimited. |

A project with only Test access gets `AuthorizationError.CLOUD_PROJECT_NOT_APPROVED_FOR_PRODUCTION` on production accounts. Test accounts need a test manager account. Each `search` request and each mutate operation counts as one operation; failed requests count too. On HTTP 403 the server hints to check account access, `GOOGLE_ADS_LOGIN_CUSTOMER_ID` and the API access level.

## Check

Run the tool `list_accessible_customers`, then `get_customer`. Without credentials the tools return an error that names the variables to set.
