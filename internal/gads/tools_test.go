package gads

import (
	"fmt"
	"strings"
	"testing"
)

const searchPath = "customers/1234567890/googleAds:search"

// wantSearch asserts the last call was a googleAds:search with this query.
func wantSearch(t *testing.T, f *fakeAPI, query string) {
	t.Helper()
	c := f.last(t)
	if c.Method != "POST" || c.Path != searchPath {
		t.Fatalf("call = %s %s, want POST %s", c.Method, c.Path, searchPath)
	}
	sameJSON(t, c.Body, fmt.Sprintf(`{"query":%q,"searchSettings":{"returnTotalResultsCount":true,"returnSummaryRow":false}}`, query))
}

func TestListAccessibleCustomers(t *testing.T) {
	s, f := newTestServer(Config{}, map[string]any{"resourceNames": []any{"customers/111", "customers/222"}})
	out, isErr := run(t, s, "list_accessible_customers", nil)
	if isErr {
		t.Fatal(out)
	}
	if c := f.last(t); c.Method != "GET" || c.Path != "customers:listAccessibleCustomers" || c.Body != "" {
		t.Errorf("call = %+v", c)
	}
	sameJSON(t, mustMarshal(out), `{"customer_ids":["111","222"],"resource_names":["customers/111","customers/222"]}`)
}

func TestGetCustomer(t *testing.T) {
	row := map[string]any{"customer": map[string]any{"id": "1234567890", "currencyCode": "EUR"}}
	s, f := newTestServer(Config{}, map[string]any{"results": []any{row}})
	out, isErr := run(t, s, "get_customer", nil)
	if isErr {
		t.Fatal(out)
	}
	wantSearch(t, f, customerQuery)
	sameJSON(t, mustMarshal(out), `{"customer":{"id":"1234567890","currencyCode":"EUR"}}`)

	s, _ = newTestServer(Config{}, map[string]any{})
	wantError(t, s, "get_customer", nil, "No customer data returned for 1234567890.")
}

func TestSearch(t *testing.T) {
	q := "SELECT campaign.id FROM campaign"
	rows := []any{map[string]any{"campaign": map[string]any{"id": "1"}}, map[string]any{"campaign": map[string]any{"id": "2"}}}
	s, f := newTestServer(Config{}, map[string]any{"results": rows, "nextPageToken": "tok", "totalResultsCount": "2", "fieldMask": "campaign.id"})
	out, isErr := run(t, s, "search", map[string]any{"query": "  " + q + " ", "page_token": "prev", "include_summary_row": true, "customer_id": "123-456-7890"})
	if isErr {
		t.Fatal(out)
	}
	sameJSON(t, f.last(t).Body, `{"query":"`+q+`","pageToken":"prev","searchSettings":{"returnTotalResultsCount":true,"returnSummaryRow":true}}`)
	if out["next_page_token"] != "tok" || out["row_count"] != 2.0 || out["total_results_count"] != "2" || out["field_mask"] != "campaign.id" || out["customer_id"] != "1234567890" {
		t.Errorf("out = %v", out)
	}
	if out["truncated"] != nil {
		t.Error("untruncated response marked truncated")
	}
}

func TestSearchKeepsMicros(t *testing.T) {
	row := map[string]any{"metrics": map[string]any{"costMicros": "1500000"}}
	s, _ := newTestServer(Config{}, map[string]any{"results": []any{row}})
	out, _ := run(t, s, "search", map[string]any{"query": "select metrics.cost_micros from campaign"})
	if got := mustMarshal(out["rows"]); got != `[{"metrics":{"costMicros":"1500000"}}]` {
		t.Errorf("rows = %s", got)
	}
}

func TestSearchRowCap(t *testing.T) {
	var rows []any
	for i := range 5 {
		rows = append(rows, map[string]any{"i": i})
	}
	s, _ := newTestServer(Config{}, map[string]any{"results": rows, "nextPageToken": "tok"})
	out, _ := run(t, s, "search", map[string]any{"query": "SELECT x FROM y", "max_rows": 2})
	if out["truncated"] != true || out["row_count"] != 2.0 || out["rows_in_page"] != 5.0 {
		t.Errorf("out = %v", out)
	}
	if out["next_page_token"] != nil {
		t.Error("a cut page must not offer a page token")
	}
}

func TestSearchValidation(t *testing.T) {
	s, f := newTestServer(Config{})
	for _, q := range []any{"", "UPDATE campaign SET x = 1", "FROM campaign", nil} {
		wantError(t, s, "search", map[string]any{"query": q}, "query must be a GAQL SELECT statement.")
	}
	wantError(t, s, "search", map[string]any{"query": "SELECT a FROM b", "max_rows": 20000}, "max_rows must be an integer between 1 and 10000.")
	wantError(t, s, "search", map[string]any{"query": "SELECT a FROM b", "customer_id": "abc"}, "customer_id must be a 10-digit customer id.")
	if len(f.calls) != 0 {
		t.Fatal("invalid requests reached upstream")
	}
}

func TestGetFields(t *testing.T) {
	s, f := newTestServer(Config{}, map[string]any{"results": []any{map[string]any{"name": "campaign.id"}}, "nextPageToken": "n", "totalResultsCount": "9"})
	out, isErr := run(t, s, "get_fields", map[string]any{"resource": "campaign", "page_size": 5})
	if isErr {
		t.Fatal(out)
	}
	c := f.last(t)
	if c.Method != "POST" || c.Path != "googleAdsFields:search" {
		t.Errorf("call = %+v", c)
	}
	sameJSON(t, c.Body, `{"query":"SELECT name, category, selectable, filterable, sortable, selectable_with, data_type, is_repeated WHERE name LIKE 'campaign.%'","pageSize":5}`)
	sameJSON(t, mustMarshal(out), `{"fields":[{"name":"campaign.id"}],"next_page_token":"n","total_results_count":"9"}`)

	run(t, s, "get_fields", map[string]any{"query": "SELECT name WHERE name = 'campaign'", "page_token": "p"})
	sameJSON(t, f.last(t).Body, `{"query":"SELECT name WHERE name = 'campaign'","pageSize":100,"pageToken":"p"}`)
}

func TestGetFieldsValidation(t *testing.T) {
	s, f := newTestServer(Config{})
	wantError(t, s, "get_fields", nil, "Pass exactly one of resource or query.")
	wantError(t, s, "get_fields", map[string]any{"resource": "a", "query": "SELECT x"}, "Pass exactly one of resource or query.")
	wantError(t, s, "get_fields", map[string]any{"resource": "campaign' OR 1=1 --"}, "resource must look like campaign, ad_group_ad, metrics or segments.")
	wantError(t, s, "get_fields", map[string]any{"query": "DELETE"}, "query must be a GAQL metadata SELECT statement (no FROM).")
	wantError(t, s, "get_fields", map[string]any{"resource": "campaign", "page_size": 0}, "page_size must be an integer between 1 and 1000.")
	if len(f.calls) != 0 {
		t.Fatal("invalid requests reached upstream")
	}
}

func TestListCampaigns(t *testing.T) {
	row := map[string]any{"campaign": map[string]any{"id": "7"}, "campaignBudget": map[string]any{"amountMicros": "12500000"}}
	s, f := newTestServer(Config{}, map[string]any{"results": []any{row}})
	out, isErr := run(t, s, "list_campaigns", map[string]any{"status": "PAUSED", "campaign_id": "7", "limit": 10})
	if isErr {
		t.Fatal(out)
	}
	wantSearch(t, f, "SELECT campaign.id, campaign.name, campaign.status, campaign.serving_status, campaign.advertising_channel_type, "+
		"campaign.bidding_strategy_type, campaign.start_date_time, campaign.end_date_time, campaign.contains_eu_political_advertising, "+
		"campaign_budget.id, campaign_budget.amount_micros, campaign_budget.delivery_method FROM campaign "+
		"WHERE campaign.status = 'PAUSED' AND campaign.id = 7 ORDER BY campaign.id LIMIT 10")
	sameJSON(t, mustMarshal(out["rows"]), `[{"campaign":{"id":"7"},"campaignBudget":{"amount":12.5}}]`)
	if out["row_count"] != 1.0 || out["limit_reached"] != nil {
		t.Errorf("out = %v", out)
	}
}

func TestListDefaultsHideRemovedAndReportLimit(t *testing.T) {
	s, f := newTestServer(Config{}, map[string]any{"results": []any{map[string]any{"a": 1}, map[string]any{"a": 2}}})
	out, _ := run(t, s, "list_ad_groups", map[string]any{"limit": 2})
	q := mustJSON(t, f.last(t).Body)["query"].(string)
	if !strings.Contains(q, "FROM ad_group WHERE ad_group.status != 'REMOVED' ORDER BY ad_group.id LIMIT 2") {
		t.Errorf("query = %s", q)
	}
	if out["limit_reached"] != true {
		t.Errorf("limit_reached missing: %v", out)
	}
}

func TestListAdGroupsAndAdsFilters(t *testing.T) {
	s, f := newTestServer(Config{})
	run(t, s, "list_ad_groups", map[string]any{"campaign_id": "5", "ad_group_id": "6"})
	q := mustJSON(t, f.last(t).Body)["query"].(string)
	if !strings.Contains(q, "WHERE ad_group.status != 'REMOVED' AND campaign.id = 5 AND ad_group.id = 6 ORDER BY ad_group.id LIMIT 100") ||
		!strings.Contains(q, "ad_group.cpc_bid_micros") {
		t.Errorf("query = %s", q)
	}
	run(t, s, "list_ads", map[string]any{"ad_group_id": "6", "status": "ENABLED"})
	q = mustJSON(t, f.last(t).Body)["query"].(string)
	if !strings.Contains(q, "FROM ad_group_ad WHERE ad_group_ad.status = 'ENABLED' AND ad_group.id = 6 ORDER BY ad_group_ad.ad.id LIMIT 100") ||
		!strings.Contains(q, "ad_group_ad.ad.responsive_search_ad.headlines") {
		t.Errorf("query = %s", q)
	}
}

func TestListKeywords(t *testing.T) {
	row := map[string]any{"adGroupCriterion": map[string]any{"cpcBidMicros": "1230000", "keyword": map[string]any{"text": "shoes"}}}
	s, f := newTestServer(Config{}, map[string]any{"results": []any{row}})
	out, _ := run(t, s, "list_keywords", map[string]any{"ad_group_id": "9", "negative": false})
	q := mustJSON(t, f.last(t).Body)["query"].(string)
	want := "FROM ad_group_criterion WHERE ad_group_criterion.type = 'KEYWORD' AND ad_group_criterion.status != 'REMOVED' AND ad_group.id = 9 " +
		"AND ad_group_criterion.negative = false ORDER BY ad_group_criterion.criterion_id LIMIT 100"
	if !strings.Contains(q, want) {
		t.Errorf("query = %s", q)
	}
	sameJSON(t, mustMarshal(out["rows"]), `[{"adGroupCriterion":{"cpcBid":1.23,"keyword":{"text":"shoes"}}}]`)
	run(t, s, "list_keywords", map[string]any{"negative": true})
	if q := mustJSON(t, f.last(t).Body)["query"].(string); !strings.Contains(q, "ad_group_criterion.negative = true") {
		t.Errorf("query = %s", q)
	}
}

func TestListValidation(t *testing.T) {
	s, f := newTestServer(Config{})
	wantError(t, s, "list_campaigns", map[string]any{"status": "DELETED"}, "Invalid status: DELETED. Allowed values: ENABLED, PAUSED, REMOVED.")
	wantError(t, s, "list_campaigns", map[string]any{"campaign_id": "1 OR 1=1"}, "campaign_id must be a numeric id.")
	wantError(t, s, "list_ads", map[string]any{"limit": 0}, "limit must be an integer between 1 and 10000.")
	wantError(t, s, "list_ads", map[string]any{"limit": 1.5}, "limit must be an integer between 1 and 10000.")
	if len(f.calls) != 0 {
		t.Fatal("invalid requests reached upstream")
	}
}

func TestGetPerformance(t *testing.T) {
	row := map[string]any{"campaign": map[string]any{"id": "7"}, "metrics": map[string]any{"clicks": "10", "costMicros": "2500000", "averageCpc": 250000.0, "ctr": 0.1}}
	s, f := newTestServer(Config{}, map[string]any{"results": []any{row}})
	out, isErr := run(t, s, "get_performance", map[string]any{"campaign_id": "7"})
	if isErr {
		t.Fatal(out)
	}
	wantSearch(t, f, "SELECT campaign.id, campaign.name, campaign.status, "+standardMetrics+
		" FROM campaign WHERE segments.date DURING LAST_30_DAYS AND campaign.id = 7 ORDER BY metrics.cost_micros DESC LIMIT 200")
	sameJSON(t, mustMarshal(out["rows"]), `[{"campaign":{"id":"7"},"metrics":{"clicks":"10","cost":2.5,"averageCpc":0.25,"ctr":0.1}}]`)
}

func TestGetPerformanceLevelsAndDates(t *testing.T) {
	s, f := newTestServer(Config{})
	tests := []struct {
		args map[string]any
		want string
	}{
		{map[string]any{"level": "customer", "date_range": "YESTERDAY"},
			"SELECT customer.id, customer.descriptive_name, " + standardMetrics + " FROM customer WHERE segments.date DURING YESTERDAY ORDER BY metrics.cost_micros DESC LIMIT 200"},
		{map[string]any{"level": "ad_group", "start_date": "2026-01-01", "end_date": "2026-01-31", "segment_by_date": true, "limit": 5},
			"SELECT ad_group.id, ad_group.name, ad_group.status, campaign.id, campaign.name, segments.date, " + standardMetrics +
				" FROM ad_group WHERE segments.date BETWEEN '2026-01-01' AND '2026-01-31' ORDER BY segments.date, metrics.cost_micros DESC LIMIT 5"},
		{map[string]any{"level": "ad", "ad_group_id": "3"},
			"SELECT ad_group_ad.ad.id, ad_group_ad.ad.name, ad_group_ad.status, ad_group.id, campaign.id, " + standardMetrics +
				" FROM ad_group_ad WHERE segments.date DURING LAST_30_DAYS AND ad_group.id = 3 ORDER BY metrics.cost_micros DESC LIMIT 200"},
		{map[string]any{"level": "keyword", "date_range": "THIS_MONTH"},
			"SELECT ad_group_criterion.criterion_id, ad_group_criterion.keyword.text, ad_group_criterion.keyword.match_type, ad_group_criterion.status, ad_group.id, campaign.id, " +
				standardMetrics + " FROM keyword_view WHERE segments.date DURING THIS_MONTH ORDER BY metrics.cost_micros DESC LIMIT 200"},
	}
	for _, tc := range tests {
		if out, isErr := run(t, s, "get_performance", tc.args); isErr {
			t.Fatalf("%v: %v", tc.args, out)
		}
		wantSearch(t, f, tc.want)
	}
}

func TestGetPerformanceValidation(t *testing.T) {
	s, f := newTestServer(Config{})
	wantError(t, s, "get_performance", map[string]any{"level": "account"}, "Invalid level: account. Allowed values: ad, ad_group, campaign, customer, keyword.")
	wantError(t, s, "get_performance", map[string]any{"level": "customer", "campaign_id": "1"}, "campaign_id/ad_group_id filters are not available at level customer.")
	wantError(t, s, "get_performance", map[string]any{"level": "campaign", "ad_group_id": "1"}, "campaign_id/ad_group_id filters are not available at level campaign.")
	wantError(t, s, "get_performance", map[string]any{"date_range": "FOREVER"}, "Invalid date_range: FOREVER. Allowed values: LAST_14_DAYS, LAST_30_DAYS, LAST_7_DAYS, LAST_BUSINESS_WEEK, LAST_MONTH, LAST_WEEK_MON_SUN, LAST_WEEK_SUN_SAT, THIS_MONTH, THIS_WEEK_MON_TODAY, THIS_WEEK_SUN_TODAY, TODAY, YESTERDAY.")
	wantError(t, s, "get_performance", map[string]any{"date_range": "TODAY", "start_date": "2026-01-01", "end_date": "2026-01-02"}, "Use either date_range or start_date/end_date, not both.")
	wantError(t, s, "get_performance", map[string]any{"start_date": "2026-01-01"}, "start_date and end_date must be given together.")
	wantError(t, s, "get_performance", map[string]any{"start_date": "2026-1-1", "end_date": "2026-01-02"}, "start_date and end_date must be YYYY-MM-DD.")
	wantError(t, s, "get_performance", map[string]any{"start_date": "2026-02-01", "end_date": "2026-01-02"}, "end_date must not be before start_date.")
	wantError(t, s, "get_performance", map[string]any{"start_date": "2026-01-01' OR '1", "end_date": "2026-01-02"}, "start_date and end_date must be YYYY-MM-DD.")
	if len(f.calls) != 0 {
		t.Fatal("invalid requests reached upstream")
	}
}

func TestGetSearchTerms(t *testing.T) {
	row := map[string]any{"searchTermView": map[string]any{"searchTerm": "red shoes"}, "metrics": map[string]any{"costMicros": "1000000"}}
	s, f := newTestServer(Config{}, map[string]any{"results": []any{row}})
	out, isErr := run(t, s, "get_search_terms", map[string]any{"campaign_id": "4", "ad_group_id": "5", "date_range": "LAST_7_DAYS", "limit": 20})
	if isErr {
		t.Fatal(out)
	}
	wantSearch(t, f, "SELECT search_term_view.search_term, search_term_view.status, segments.search_term_match_type, campaign.id, campaign.name, ad_group.id, ad_group.name, "+
		standardMetrics+" FROM search_term_view WHERE segments.date DURING LAST_7_DAYS AND campaign.id = 4 AND ad_group.id = 5 ORDER BY metrics.impressions DESC LIMIT 20")
	sameJSON(t, mustMarshal(out["rows"]), `[{"searchTermView":{"searchTerm":"red shoes"},"metrics":{"cost":1}}]`)
}

func TestUpstreamErrorPropagates(t *testing.T) {
	s, _ := newTestServer(Config{}, &APIError{StatusCode: 403, Detail: "denied"})
	wantError(t, s, "list_campaigns", nil, "denied")
}

func TestLargeResponsesAreTrimmed(t *testing.T) {
	var rows []any
	for i := range 3000 {
		rows = append(rows, map[string]any{"campaign": map[string]any{"id": fmt.Sprint(i), "name": strings.Repeat("n", 40)}})
	}
	s, _ := newTestServer(Config{}, map[string]any{"results": rows})
	out, _ := run(t, s, "search", map[string]any{"query": "SELECT campaign.id FROM campaign", "max_rows": 3000})
	note := sub(t, out, "_response", "note")
	if !strings.Contains(fmt.Sprint(note), "Trimmed to fit the context budget") {
		t.Fatalf("note = %v", note)
	}
	if n := len(out["rows"].([]any)); n >= 3000 || n < 1 {
		t.Errorf("rows kept = %d", n)
	}
}

func sub(t *testing.T, m map[string]any, keys ...string) any {
	t.Helper()
	var cur any = m
	for _, k := range keys {
		mm, ok := cur.(map[string]any)
		if !ok {
			t.Fatalf("path %v: %v is not an object", keys, cur)
		}
		cur = mm[k]
	}
	return cur
}

func mustMarshal(v any) string { return serialise(v) }
