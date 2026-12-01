package gads

import (
	"encoding/json"
	"slices"
	"testing"
)

const (
	wantActionFields = "conversion_action.id, conversion_action.name, conversion_action.status, conversion_action.type, " +
		"conversion_action.category, conversion_action.origin, conversion_action.primary_for_goal, " +
		"conversion_action.counting_type, conversion_action.resource_name"
	wantStatsMetrics = "metrics.conversions, metrics.conversions_value, metrics.all_conversions, metrics.all_conversions_value"
)

func TestManageConversionsListActions(t *testing.T) {
	row := map[string]any{"conversionAction": map[string]any{"id": "55", "name": "Lead"}}
	s, f := newTestServer(Config{}, map[string]any{"results": []any{row}})
	out, isErr := run(t, s, "manage_conversions", map[string]any{"action": "list_actions"})
	if isErr {
		t.Fatal(out)
	}
	wantSearch(t, f, "SELECT "+wantActionFields+" FROM conversion_action WHERE conversion_action.status != 'REMOVED' ORDER BY conversion_action.id LIMIT 200")
	sameJSON(t, mustMarshal(out["rows"]), `[{"conversionAction":{"id":"55","name":"Lead"}}]`)
	if out["action"] != "list_actions" || out["customer_id"] != "1234567890" {
		t.Errorf("out = %v", out)
	}

	if out, isErr := run(t, s, "manage_conversions", map[string]any{"action": "list_actions", "status": "HIDDEN", "limit": 5}); isErr {
		t.Fatal(out)
	}
	wantSearch(t, f, "SELECT "+wantActionFields+" FROM conversion_action WHERE conversion_action.status = 'HIDDEN' ORDER BY conversion_action.id LIMIT 5")
}

func TestManageConversionsGetStats(t *testing.T) {
	s, f := newTestServer(Config{})
	seg := ", segments.conversion_action, segments.conversion_action_name"
	tests := []struct {
		args map[string]any
		want string
	}{
		{map[string]any{"action": "get_stats"},
			"SELECT campaign.id, campaign.name, campaign.status" + seg + ", " + wantStatsMetrics +
				" FROM campaign WHERE segments.date DURING LAST_30_DAYS ORDER BY metrics.conversions DESC LIMIT 200"},
		{map[string]any{"action": "get_stats", "level": "customer", "date_range": "YESTERDAY"},
			"SELECT customer.id, customer.descriptive_name" + seg + ", " + wantStatsMetrics +
				" FROM customer WHERE segments.date DURING YESTERDAY ORDER BY metrics.conversions DESC LIMIT 200"},
		{map[string]any{"action": "get_stats", "level": "ad_group", "campaign_id": "7", "ad_group_id": "8", "conversion_action_id": "99",
			"start_date": "2026-01-01", "end_date": "2026-01-31", "segment_by_date": true, "limit": 10},
			"SELECT ad_group.id, ad_group.name, ad_group.status, campaign.id, campaign.name" + seg + ", segments.date, " + wantStatsMetrics +
				" FROM ad_group WHERE segments.date BETWEEN '2026-01-01' AND '2026-01-31' AND campaign.id = 7 AND ad_group.id = 8" +
				" AND segments.conversion_action = 'customers/1234567890/conversionActions/99'" +
				" ORDER BY segments.date, metrics.conversions DESC LIMIT 10"},
	}
	for _, tc := range tests {
		if out, isErr := run(t, s, "manage_conversions", tc.args); isErr {
			t.Fatalf("%v: %v", tc.args, out)
		}
		wantSearch(t, f, tc.want)
	}
}

func TestManageConversionsUploadSummary(t *testing.T) {
	s, f := newTestServer(Config{})
	if out, isErr := run(t, s, "manage_conversions", map[string]any{"action": "upload_summary"}); isErr {
		t.Fatal(out)
	}
	wantSearch(t, f, "SELECT "+uploadClientFields+" FROM offline_conversion_upload_client_summary LIMIT 200")

	if out, isErr := run(t, s, "manage_conversions", map[string]any{"action": "upload_summary", "conversion_action_id": "99", "limit": 3}); isErr {
		t.Fatal(out)
	}
	wantSearch(t, f, "SELECT "+uploadActionFields+" FROM offline_conversion_upload_conversion_action_summary"+
		" WHERE offline_conversion_upload_conversion_action_summary.conversion_action_id = 99 LIMIT 3")
}

func TestManageConversionsValidation(t *testing.T) {
	s, f := newTestServer(Config{})
	cases := []struct {
		args map[string]any
		msg  string
	}{
		{map[string]any{}, "Invalid action: . Allowed values: get_stats, list_actions, upload_summary."},
		{map[string]any{"action": "delete"}, "Invalid action: delete. Allowed values: get_stats, list_actions, upload_summary."},
		{map[string]any{"action": "list_actions", "status": "PAUSED"}, "Invalid status: PAUSED. Allowed values: ENABLED, HIDDEN, REMOVED."},
		{map[string]any{"action": "list_actions", "limit": 0}, "limit must be an integer between 1 and 10000."},
		{map[string]any{"action": "get_stats", "level": "ad"}, "Invalid level: ad. Allowed values: ad_group, campaign, customer."},
		{map[string]any{"action": "get_stats", "level": "customer", "campaign_id": "1"}, "campaign_id/ad_group_id filters are not available at level customer."},
		{map[string]any{"action": "get_stats", "level": "campaign", "ad_group_id": "1"}, "campaign_id/ad_group_id filters are not available at level campaign."},
		{map[string]any{"action": "get_stats", "date_range": "FOREVER"}, "Invalid date_range: FOREVER. Allowed values: LAST_14_DAYS, LAST_30_DAYS, LAST_7_DAYS, LAST_BUSINESS_WEEK, LAST_MONTH, LAST_WEEK_MON_SUN, LAST_WEEK_SUN_SAT, THIS_MONTH, THIS_WEEK_MON_TODAY, THIS_WEEK_SUN_TODAY, TODAY, YESTERDAY."},
		{map[string]any{"action": "get_stats", "start_date": "2026-01-01"}, "start_date and end_date must be given together."},
		{map[string]any{"action": "get_stats", "conversion_action_id": "1' OR '1"}, "conversion_action_id must be a numeric id."},
		{map[string]any{"action": "get_stats", "campaign_id": "x"}, "campaign_id must be a numeric id."},
		{map[string]any{"action": "upload_summary", "conversion_action_id": "abc"}, "conversion_action_id must be a numeric id."},
		{map[string]any{"action": "list_actions", "customer_id": "12"}, "customer_id must be a 10-digit customer id."},
	}
	for _, tc := range cases {
		wantError(t, s, "manage_conversions", tc.args, tc.msg)
	}
	if len(f.calls) != 0 {
		t.Fatal("invalid requests reached upstream")
	}
}

func TestManageConversionsIsReadOnly(t *testing.T) {
	if toolByName(t, "manage_conversions").Writes {
		t.Fatal("manage_conversions must not be a write tool")
	}
	if !slices.Contains(toolNames(t, Config{Readonly: true}), "manage_conversions") {
		t.Fatal("manage_conversions must be visible in readonly mode")
	}
	if slices.Contains(toolNames(t, Config{Readonly: true}), "upload_click_conversions") {
		t.Fatal("upload_click_conversions must stay hidden in readonly mode")
	}
}

func TestManageConversionsSchemaProperties(t *testing.T) {
	var sch struct {
		Properties map[string]any `json:"properties"`
		Required   []string       `json:"required"`
	}
	if err := json.Unmarshal(loadSchemas()["manage_conversions"].InputSchema, &sch); err != nil {
		t.Fatal(err)
	}
	want := []string{"action", "customer_id", "status", "level", "date_range", "start_date", "end_date", "segment_by_date",
		"campaign_id", "ad_group_id", "conversion_action_id", "limit"}
	if len(sch.Properties) != len(want) {
		t.Errorf("schema declares %d properties, want %d", len(sch.Properties), len(want))
	}
	for _, p := range want {
		if _, ok := sch.Properties[p]; !ok {
			t.Errorf("property %s missing from schema", p)
		}
	}
	if !slices.Equal(sch.Required, []string{"action"}) {
		t.Errorf("required = %v", sch.Required)
	}
}
