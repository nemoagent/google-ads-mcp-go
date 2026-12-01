package gads

import (
	"context"
	"regexp"
	"strings"
)

var queryTools = []Tool{
	{Name: "search", Handler: search},
	{Name: "get_fields", Handler: getFields},
}

// search runs a read-only GAQL query. Rows are returned as the API sends
// them: camelCase, with money still in micros.
func search(ctx context.Context, s *Server, a Args) (string, error) {
	cid, err := s.customerID(a)
	if err != nil {
		return "", err
	}
	query := strings.TrimSpace(a.Str("query"))
	if !selectRE.MatchString(query + " ") {
		return "", UserError("query must be a GAQL SELECT statement.")
	}
	maxRows, err := maxRowsArg(a)
	if err != nil {
		return "", err
	}
	c, err := s.client()
	if err != nil {
		return "", err
	}
	resp, err := runQuery(ctx, c, cid, query, a.Str("page_token"), a.True("include_summary_row"))
	if err != nil {
		return "", err
	}
	out := rowsResult(resp, maxRows)
	out["customer_id"] = cid
	return okTrimmed(out), nil
}

func maxRowsArg(a Args) (int, error) {
	n := a.Num("max_rows", defaultMaxRows)
	if err := validateIntRange("max_rows", n, 1, maxRowsLimit); err != nil {
		return 0, err
	}
	return int(n), nil
}

var (
	resourcePrefixRE = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$`)
	fieldsQuery      = "SELECT name, category, selectable, filterable, sortable, selectable_with, data_type, is_repeated WHERE name LIKE '"
)

// getFields queries GAQL metadata (googleAdsFields:search); it needs no customer.
func getFields(ctx context.Context, s *Server, a Args) (string, error) {
	var query string
	switch {
	case a.Has("query") == a.Has("resource"):
		return "", UserError("Pass exactly one of resource or query.")
	case a.Has("resource"):
		resource := strings.TrimSpace(a.Str("resource"))
		if !resourcePrefixRE.MatchString(resource) {
			return "", UserError("resource must look like campaign, ad_group_ad, metrics or segments.")
		}
		query = fieldsQuery + resource + ".%'"
	default:
		query = strings.TrimSpace(a.Str("query"))
		if !selectRE.MatchString(query + " ") {
			return "", UserError("query must be a GAQL metadata SELECT statement (no FROM).")
		}
	}
	pageSize := a.Num("page_size", 100)
	if err := validateIntRange("page_size", pageSize, 1, 1000); err != nil {
		return "", err
	}
	body := map[string]any{"query": query, "pageSize": int(pageSize)}
	if a.Has("page_token") {
		body["pageToken"] = a.Str("page_token")
	}
	c, err := s.client()
	if err != nil {
		return "", err
	}
	resp, err := c.Do(ctx, "POST", "googleAdsFields:search", body)
	if err != nil {
		return "", err
	}
	out := map[string]any{"fields": resp["results"], "next_page_token": resp["nextPageToken"], "total_results_count": resp["totalResultsCount"]}
	if out["fields"] == nil {
		out["fields"] = []any{}
	}
	return okTrimmed(out), nil
}
