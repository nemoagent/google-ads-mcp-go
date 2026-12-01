# Changelog

## 0.1.0

Initial release: a Go MCP server for the Google Ads REST API v26 with 23 tools, 11 of them in readonly mode.

- Read tools: accessible customers, customer info, raw GAQL `search`, GAQL field metadata, campaign, ad group, ad and keyword lists, performance report, search terms report and `manage_conversions` (conversion actions, per-action stats, offline upload diagnostics). `upload_click_conversions` needs a conversion action id, which `manage_conversions` with `action=list_actions` returns.
- Write tools (paused creates, `validate_only`): budgets, Search and Performance Max campaigns, image asset upload, campaign updates, status changes and removal, ad groups, responsive search ads, keywords and negative keywords, offline click conversion upload.
- Authentication with a user refresh token (including the `login` command) or a service account; optional developer token and manager `login-customer-id`.
- Safety: readonly mode, budget ceiling with `confirm_budget`, destructive annotations, no local file upload over HTTP.
- stdio and stateless streamable HTTP transports; HTTP is read-only unless writes are enabled with a token.
- Not implemented: Display, Video and Shopping campaigns, recommendations, audiences and Customer Match, enhanced conversions user identifiers.
