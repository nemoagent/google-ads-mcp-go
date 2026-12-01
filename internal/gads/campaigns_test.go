package gads

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const cust = "customers/1234567890/"

func lastOps(t *testing.T, f *fakeAPI, path, key string) []any {
	t.Helper()
	c := f.last(t)
	if c.Method != "POST" || c.Path != path {
		t.Fatalf("call = %s %s, want POST %s", c.Method, c.Path, path)
	}
	ops, _ := mustJSON(t, c.Body)[key].([]any)
	return ops
}

func TestManageBudgets(t *testing.T) {
	s, f := newTestServer(Config{}, map[string]any{"results": []any{map[string]any{"resourceName": cust + "campaignBudgets/9"}}})
	out, isErr := run(t, s, "manage_budgets", map[string]any{"action": "create", "name": "B", "amount": 12.5, "validate_only": true})
	if isErr {
		t.Fatal(out)
	}
	c := f.last(t)
	if c.Path != cust+"campaignBudgets:mutate" {
		t.Errorf("path = %s", c.Path)
	}
	sameJSON(t, c.Body, `{"validateOnly":true,"operations":[{"create":{"name":"B","amountMicros":"12500000","deliveryMethod":"STANDARD","explicitlyShared":true}}]}`)
	if out["validate_only"] != true {
		t.Errorf("out = %v", out)
	}

	s, f = newTestServer(Config{})
	run(t, s, "manage_budgets", map[string]any{"action": "update", "budget_id": "9", "amount": 3, "name": "N", "delivery_method": "ACCELERATED"})
	sameJSON(t, f.last(t).Body, `{"operations":[{"updateMask":"amount_micros,name,delivery_method","update":{"resourceName":"`+cust+`campaignBudgets/9","amountMicros":"3000000","name":"N","deliveryMethod":"ACCELERATED"}}]}`)

	run(t, s, "manage_budgets", map[string]any{"action": "remove", "budget_id": "9"})
	sameJSON(t, f.last(t).Body, `{"operations":[{"remove":"`+cust+`campaignBudgets/9"}]}`)

	n := len(f.calls)
	wantError(t, s, "manage_budgets", map[string]any{"action": "create", "name": "B", "amount": 500},
		"amount is 500, above the configured ceiling of 100 (account currency units). Pass confirm_budget=true to confirm this budget.")
	run(t, s, "manage_budgets", map[string]any{"action": "create", "name": "B", "amount": 500, "confirm_budget": true})
	wantError(t, s, "manage_budgets", map[string]any{"action": "create", "amount": 5}, "name is required.")
	wantError(t, s, "manage_budgets", map[string]any{"action": "update", "amount": 5}, "budget_id is required.")
	wantError(t, s, "manage_budgets", map[string]any{"action": "update", "budget_id": "9"}, "Nothing to update: pass amount, name or delivery_method.")
	wantError(t, s, "manage_budgets", map[string]any{"action": "zap"}, "Invalid action: zap. Allowed values: create, remove, update.")
	if len(f.calls) != n+1 {
		t.Errorf("rejected requests reached the API: %d calls", len(f.calls)-n)
	}
}

func TestCreateSearchCampaign(t *testing.T) {
	s, f := newTestServer(Config{}, map[string]any{"mutateOperationResponses": []any{
		map[string]any{"campaignBudgetResult": map[string]any{"resourceName": cust + "campaignBudgets/1"}}}})
	out, isErr := run(t, s, "create_search_campaign", map[string]any{
		"name": "Shoes", "amount": 20, "bidding_strategy": "maximize_clicks", "cpc_bid_ceiling": 1.5,
		"contains_eu_political_advertising": "DOES_NOT_CONTAIN_EU_POLITICAL_ADVERTISING",
		"start_date_time":                   "2026-12-01", "end_date_time": "2026-12-31 10:00:00",
		"geo_target_ids": []any{2840, "2276"}, "target_content_network": true,
	})
	if isErr {
		t.Fatal(out)
	}
	b, c := cust+"campaignBudgets/-1", cust+"campaigns/-2"
	sameJSON(t, f.last(t).Body, `{"mutateOperations":[
	 {"campaignBudgetOperation":{"create":{"resourceName":"`+b+`","name":"Shoes budget","amountMicros":"20000000","deliveryMethod":"STANDARD","explicitlyShared":false}}},
	 {"campaignOperation":{"create":{"resourceName":"`+c+`","name":"Shoes","status":"PAUSED","advertisingChannelType":"SEARCH","campaignBudget":"`+b+`",
	   "containsEuPoliticalAdvertising":"DOES_NOT_CONTAIN_EU_POLITICAL_ADVERTISING","startDateTime":"2026-12-01 00:00:00","endDateTime":"2026-12-31 10:00:00",
	   "targetSpend":{"cpcBidCeilingMicros":"1500000"},
	   "networkSettings":{"targetGoogleSearch":true,"targetSearchNetwork":true,"targetContentNetwork":true}}}},
	 {"campaignCriterionOperation":{"create":{"campaign":"`+c+`","location":{"geoTargetConstant":"geoTargetConstants/2840"}}}},
	 {"campaignCriterionOperation":{"create":{"campaign":"`+c+`","location":{"geoTargetConstant":"geoTargetConstants/2276"}}}}]}`)
	if f.last(t).Path != cust+"googleAds:mutate" {
		t.Errorf("path = %s", f.last(t).Path)
	}

	// Existing budget: no budget operation and no guard.
	s, f = newTestServer(Config{})
	run(t, s, "create_search_campaign", map[string]any{"name": "X", "budget_id": "77", "bidding_strategy": "target_cpa", "target_cpa": 4,
		"contains_eu_political_advertising": "CONTAINS_EU_POLITICAL_ADVERTISING", "validate_only": true, "target_search_network": false})
	ops := lastOps(t, f, cust+"googleAds:mutate", "mutateOperations")
	if len(ops) != 1 {
		t.Fatalf("ops = %v", ops)
	}
	sameJSON(t, f.last(t).Body, `{"validateOnly":true,"mutateOperations":[{"campaignOperation":{"create":{"resourceName":"`+c+`","name":"X","status":"PAUSED","advertisingChannelType":"SEARCH",
	 "campaignBudget":"`+cust+`campaignBudgets/77","containsEuPoliticalAdvertising":"CONTAINS_EU_POLITICAL_ADVERTISING","targetCpa":{"targetCpaMicros":"4000000"},
	 "networkSettings":{"targetGoogleSearch":true,"targetSearchNetwork":false,"targetContentNetwork":false}}}}]}`)
}

func TestCreateSearchCampaignValidation(t *testing.T) {
	s, f := newTestServer(Config{})
	eu := "DOES_NOT_CONTAIN_EU_POLITICAL_ADVERTISING"
	base := func(extra map[string]any) map[string]any {
		a := map[string]any{"name": "X", "amount": 5, "bidding_strategy": "manual_cpc", "contains_eu_political_advertising": eu}
		for k, v := range extra {
			a[k] = v
		}
		return a
	}
	wantError(t, s, "create_search_campaign", base(map[string]any{"contains_eu_political_advertising": nil}),
		"contains_eu_political_advertising is required: CONTAINS_EU_POLITICAL_ADVERTISING or DOES_NOT_CONTAIN_EU_POLITICAL_ADVERTISING.")
	wantError(t, s, "create_search_campaign", base(map[string]any{"amount": 101}),
		"amount is 101, above the configured ceiling of 100 (account currency units). Pass confirm_budget=true to confirm this budget.")
	wantError(t, s, "create_search_campaign", base(map[string]any{"bidding_strategy": "target_cpa"}), "target_cpa must be greater than 0.")
	wantError(t, s, "create_search_campaign", base(map[string]any{"target_roas": 2}), "target_roas does not apply to bidding_strategy manual_cpc.")
	wantError(t, s, "create_search_campaign", base(map[string]any{"budget_id": "5"}), "Pass either budget_id or amount, not both.")
	wantError(t, s, "create_search_campaign", base(map[string]any{"start_date_time": "tomorrow"}),
		"start_date_time must be yyyy-MM-dd or yyyy-MM-dd HH:mm:ss in the account time zone.")
	wantError(t, s, "create_search_campaign", base(map[string]any{"geo_target_ids": []any{"x"}}), "geo_target_ids[0] must be a numeric id.")
	wantError(t, s, "create_search_campaign", base(map[string]any{"language_ids": []any{"1000"}}),
		"language_ids is not supported for Search campaigns: ads match the language of the ad copy and landing pages.")
	wantError(t, s, "create_search_campaign", base(map[string]any{"name": " "}), "name is required.")
	if len(f.calls) != 0 {
		t.Errorf("rejected requests reached the API: %v", f.calls)
	}
}

func pmaxArgs(extra map[string]any) map[string]any {
	a := map[string]any{
		"name": "PM", "amount": 30, "contains_eu_political_advertising": "DOES_NOT_CONTAIN_EU_POLITICAL_ADVERTISING",
		"final_urls": []any{"https://example.com"}, "business_name": "Acme",
		"headlines":              []any{"h1", "h2", "h3"},
		"long_headlines":         []any{"long one"},
		"descriptions":           []any{"d1", "Acme"},
		"marketing_image_assets": []any{"11"}, "square_marketing_image_assets": []any{cust + "assets/12"},
		"logo_assets": []any{13},
	}
	for k, v := range extra {
		a[k] = v
	}
	return a
}

func TestCreatePerformanceMaxCampaign(t *testing.T) {
	s, f := newTestServer(Config{})
	out, isErr := run(t, s, "create_performance_max_campaign", pmaxArgs(map[string]any{"bidding_strategy": "maximize_conversion_value", "target_roas": 3.5, "language_ids": []any{"1000"}}))
	if isErr {
		t.Fatal(out)
	}
	ops := lastOps(t, f, cust+"googleAds:mutate", "mutateOperations")
	var kinds []string
	for _, op := range ops {
		for k := range op.(map[string]any) {
			kinds = append(kinds, k)
		}
	}
	want := "campaignBudgetOperation " + strings.Repeat("assetOperation ", 6) + "campaignOperation " +
		"campaignAssetOperation campaignAssetOperation assetGroupOperation " + strings.Repeat("assetGroupAssetOperation ", 8) + "campaignCriterionOperation"
	if got := strings.Join(kinds, " "); got != want {
		t.Fatalf("operation order\n got: %s\nwant: %s", got, want)
	}
	// "Acme" is used as business name and description: one text asset.
	camp := ops[7].(map[string]any)["campaignOperation"].(map[string]any)["create"]
	c := cust + "campaigns/-2"
	sameJSON(t, mustMarshal(camp), `{"resourceName":"`+c+`","name":"PM","status":"PAUSED","advertisingChannelType":"PERFORMANCE_MAX","campaignBudget":"`+cust+`campaignBudgets/-1",
	 "containsEuPoliticalAdvertising":"DOES_NOT_CONTAIN_EU_POLITICAL_ADVERTISING","maximizeConversionValue":{"targetRoas":3.5}}`)
	sameJSON(t, mustMarshal(ops[0]), `{"campaignBudgetOperation":{"create":{"resourceName":"`+cust+`campaignBudgets/-1","name":"PM budget","amountMicros":"30000000","deliveryMethod":"STANDARD","explicitlyShared":false}}}`)
	sameJSON(t, mustMarshal(ops[1]), `{"assetOperation":{"create":{"resourceName":"`+cust+`assets/-10","textAsset":{"text":"Acme"}}}}`)
	sameJSON(t, mustMarshal(ops[8]), `{"campaignAssetOperation":{"create":{"campaign":"`+c+`","asset":"`+cust+`assets/-10","fieldType":"BUSINESS_NAME"}}}`)
	sameJSON(t, mustMarshal(ops[9]), `{"campaignAssetOperation":{"create":{"campaign":"`+c+`","asset":"`+cust+`assets/13","fieldType":"LOGO"}}}`)
	sameJSON(t, mustMarshal(ops[10]), `{"assetGroupOperation":{"create":{"resourceName":"`+cust+`assetGroups/-3","campaign":"`+c+`","name":"PM asset group","status":"PAUSED","finalUrls":["https://example.com"]}}}`)
	sameJSON(t, mustMarshal(ops[11]), `{"assetGroupAssetOperation":{"create":{"assetGroup":"`+cust+`assetGroups/-3","asset":"`+cust+`assets/-11","fieldType":"HEADLINE"}}}`)
	sameJSON(t, mustMarshal(ops[16]), `{"assetGroupAssetOperation":{"create":{"assetGroup":"`+cust+`assetGroups/-3","asset":"`+cust+`assets/-10","fieldType":"DESCRIPTION"}}}`)
	sameJSON(t, mustMarshal(ops[17]), `{"assetGroupAssetOperation":{"create":{"assetGroup":"`+cust+`assetGroups/-3","asset":"`+cust+`assets/11","fieldType":"MARKETING_IMAGE"}}}`)
	sameJSON(t, mustMarshal(ops[18]), `{"assetGroupAssetOperation":{"create":{"assetGroup":"`+cust+`assetGroups/-3","asset":"`+cust+`assets/12","fieldType":"SQUARE_MARKETING_IMAGE"}}}`)
	if body := mustJSON(t, f.last(t).Body); body["partialFailure"] != nil {
		t.Error("partialFailure must stay off for temp ids")
	}

	// Default bidding strategy.
	s, f = newTestServer(Config{})
	run(t, s, "create_performance_max_campaign", pmaxArgs(map[string]any{"target_cpa": 9}))
	ops = lastOps(t, f, cust+"googleAds:mutate", "mutateOperations")
	if !strings.Contains(mustMarshal(ops[7]), `"maximizeConversions":{"targetCpaMicros":"9000000"}`) {
		t.Errorf("campaign = %s", mustMarshal(ops[7]))
	}
}

func TestCreatePerformanceMaxCampaignValidation(t *testing.T) {
	s, f := newTestServer(Config{})
	cases := []struct {
		extra map[string]any
		want  string
	}{
		{map[string]any{"headlines": []any{"a", "b"}}, "headlines needs 3-15 items, got 2."},
		{map[string]any{"headlines": []any{"a", "b", strings.Repeat("x", 31)}}, "headlines[2] is 31 characters, the limit is 30."},
		{map[string]any{"headlines": []any{"a", "b", "a"}}, "headlines[2] duplicates an earlier item."},
		{map[string]any{"descriptions": []any{"d"}}, "descriptions needs 2-5 items, got 1."},
		{map[string]any{"long_headlines": nil}, "long_headlines needs 1-5 items, got 0."},
		{map[string]any{"business_name": strings.Repeat("b", 26)}, "business_name is required, at most 25 characters."},
		{map[string]any{"final_urls": []any{"example.com"}}, "final_urls must start with http:// or https://: example.com"},
		{map[string]any{"final_urls": nil}, "final_urls needs 1-10 items, got 0."},
		{map[string]any{"marketing_image_assets": nil}, "marketing_image_assets needs 1-20 image assets, got 0. Upload images first with upload_image_asset."},
		{map[string]any{"logo_assets": []any{"a.png"}}, `logo_assets[0]: "a.png" is not an asset id or customers/1234567890/assets/<id>.`},
		{map[string]any{"bidding_strategy": "manual_cpc"}, "Invalid bidding_strategy: manual_cpc. Allowed values: maximize_conversion_value, maximize_conversions."},
		{map[string]any{"amount": 1000}, "amount is 1000, above the configured ceiling of 100 (account currency units). Pass confirm_budget=true to confirm this budget."},
	}
	for _, c := range cases {
		wantError(t, s, "create_performance_max_campaign", pmaxArgs(c.extra), c.want)
	}
	if len(f.calls) != 0 {
		t.Errorf("rejected requests reached the API: %v", f.calls)
	}
}

func TestUploadImageAsset(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\n" + strings.Repeat("\x00", 20))
	dir := t.TempDir()
	path := filepath.Join(dir, "logo.png")
	if err := os.WriteFile(path, png, 0o600); err != nil {
		t.Fatal(err)
	}
	s, f := newTestServer(Config{}, map[string]any{"results": []any{map[string]any{"resourceName": cust + "assets/5"}}})
	out, isErr := run(t, s, "upload_image_asset", map[string]any{"file_path": path})
	if isErr {
		t.Fatal(out)
	}
	c := f.last(t)
	if c.Path != cust+"assets:mutate" {
		t.Errorf("path = %s", c.Path)
	}
	sameJSON(t, c.Body, `{"operations":[{"create":{"name":"logo.png","imageAsset":{"data":"`+base64.StdEncoding.EncodeToString(png)+`"}}}]}`)
	sameJSON(t, mustMarshal(out["resource_names"]), `["`+cust+`assets/5"]`)

	text := filepath.Join(dir, "a.txt")
	os.WriteFile(text, []byte("hello"), 0o600)
	big := filepath.Join(dir, "big.png")
	os.WriteFile(big, append(png, make([]byte, maxImageBytes)...), 0o600)
	n := len(f.calls)
	wantError(t, s, "upload_image_asset", map[string]any{}, "file_path is required.")
	wantError(t, s, "upload_image_asset", map[string]any{"file_path": filepath.Join(dir, "none.png")}, "file_path must point to an existing file.")
	wantError(t, s, "upload_image_asset", map[string]any{"file_path": dir}, "file_path must point to an existing file.")
	wantError(t, s, "upload_image_asset", map[string]any{"file_path": text}, "file_path must be a JPEG, PNG or GIF image.")
	if out, isErr := run(t, s, "upload_image_asset", map[string]any{"file_path": big}); !isErr || !strings.Contains(out["message"].(string), "the limit is 5242880") {
		t.Errorf("big = %v", out)
	}
	if len(f.calls) != n {
		t.Error("rejected uploads reached the API")
	}
}

func TestUploadImageAssetRefusedOverHTTP(t *testing.T) {
	s, f := newTestServer(Config{})
	ctx := WithHTTP(context.Background())
	_, err := uploadImageAsset(ctx, s, Args{"file_path": "/etc/hostname"})
	if err == nil || !strings.Contains(err.Error(), "disabled over HTTP") || len(f.calls) != 0 {
		t.Fatalf("err = %v, calls = %v", err, f.calls)
	}
}

func TestUpdateCampaign(t *testing.T) {
	s, f := newTestServer(Config{})
	out, isErr := run(t, s, "update_campaign", map[string]any{"campaign_id": "42", "name": "New", "end_date_time": "2027-01-31",
		"target_content_network": false, "bidding_strategy": "target_cpa", "target_cpa": 2.25,
		"contains_eu_political_advertising": "CONTAINS_EU_POLITICAL_ADVERTISING"})
	if isErr {
		t.Fatal(out)
	}
	c := f.last(t)
	if c.Path != cust+"campaigns:mutate" {
		t.Errorf("path = %s", c.Path)
	}
	body := mustJSON(t, c.Body)
	op := body["operations"].([]any)[0].(map[string]any)
	mask := strings.Split(op["updateMask"].(string), ",")
	if len(mask) != 5 {
		t.Fatalf("mask = %v", mask)
	}
	for _, p := range []string{"name", "end_date_time", "network_settings.target_content_network", "target_cpa", "contains_eu_political_advertising"} {
		if !strings.Contains(","+op["updateMask"].(string)+",", ","+p+",") {
			t.Errorf("mask %v lacks %s", mask, p)
		}
	}
	sameJSON(t, mustMarshal(op["update"]), `{"resourceName":"`+cust+`campaigns/42","name":"New","endDateTime":"2027-01-31 23:59:59",
	 "networkSettings":{"targetContentNetwork":false},"targetCpa":{"targetCpaMicros":"2250000"},"containsEuPoliticalAdvertising":"CONTAINS_EU_POLITICAL_ADVERTISING"}`)

	n := len(f.calls)
	wantError(t, s, "update_campaign", map[string]any{"campaign_id": "42"},
		"Nothing to update: pass name, dates, network settings, bidding_strategy or contains_eu_political_advertising.")
	wantError(t, s, "update_campaign", map[string]any{"campaign_id": "42", "target_cpa": 3}, "target_cpa needs bidding_strategy; it replaces the campaign's bidding strategy.")
	wantError(t, s, "update_campaign", map[string]any{"name": "x"}, "campaign_id is required.")
	if len(f.calls) != n {
		t.Error("rejected requests reached the API")
	}
}

func TestSetStatusAndRemoveEntity(t *testing.T) {
	cases := []struct {
		tool       string
		args       map[string]any
		path, body string
	}{
		{"set_status", map[string]any{"entity": "campaign", "campaign_id": "1", "status": "PAUSED"}, "campaigns",
			`{"updateMask":"status","update":{"resourceName":"` + cust + `campaigns/1","status":"PAUSED"}}`},
		{"set_status", map[string]any{"entity": "ad_group", "ad_group_id": "2", "status": "ENABLED"}, "adGroups",
			`{"updateMask":"status","update":{"resourceName":"` + cust + `adGroups/2","status":"ENABLED"}}`},
		{"set_status", map[string]any{"entity": "ad", "ad_group_id": "2", "ad_id": "3", "status": "PAUSED"}, "adGroupAds",
			`{"updateMask":"status","update":{"resourceName":"` + cust + `adGroupAds/2~3","status":"PAUSED"}}`},
		{"set_status", map[string]any{"entity": "keyword", "ad_group_id": "2", "criterion_id": "4", "status": "PAUSED"}, "adGroupCriteria",
			`{"updateMask":"status","update":{"resourceName":"` + cust + `adGroupCriteria/2~4","status":"PAUSED"}}`},
		{"remove_entity", map[string]any{"entity": "campaign", "campaign_id": "1"}, "campaigns", `{"remove":"` + cust + `campaigns/1"}`},
		{"remove_entity", map[string]any{"entity": "ad", "ad_group_id": "2", "ad_id": "3"}, "adGroupAds", `{"remove":"` + cust + `adGroupAds/2~3"}`},
		{"remove_entity", map[string]any{"entity": "keyword", "ad_group_id": "2", "criterion_id": "4"}, "adGroupCriteria", `{"remove":"` + cust + `adGroupCriteria/2~4"}`},
		{"remove_entity", map[string]any{"entity": "budget", "budget_id": "5", "validate_only": true}, "campaignBudgets", `{"remove":"` + cust + `campaignBudgets/5"}`},
	}
	for _, c := range cases {
		s, f := newTestServer(Config{})
		if out, isErr := run(t, s, c.tool, c.args); isErr {
			t.Fatalf("%s %v: %v", c.tool, c.args, out)
		}
		call := f.last(t)
		if call.Path != cust+c.path+":mutate" {
			t.Errorf("%v: path = %s", c.args, call.Path)
		}
		want := `{"operations":[` + c.body + `]`
		if c.args["validate_only"] == true {
			want += `,"validateOnly":true`
		}
		sameJSON(t, call.Body, want+`}`)
	}

	s, f := newTestServer(Config{})
	wantError(t, s, "set_status", map[string]any{"entity": "budget", "status": "PAUSED"}, "Invalid entity: budget. Allowed values: ad, ad_group, campaign, keyword.")
	wantError(t, s, "set_status", map[string]any{"entity": "campaign", "status": "REMOVED", "campaign_id": "1"}, "Invalid status: REMOVED. Allowed values: ENABLED, PAUSED.")
	wantError(t, s, "set_status", map[string]any{"entity": "ad", "status": "PAUSED", "ad_group_id": "2"}, "ad_id is required (needed for entity=ad).")
	wantError(t, s, "remove_entity", map[string]any{"entity": "keyword", "ad_group_id": "x", "criterion_id": "1"}, "ad_group_id must be a numeric id (needed for entity=keyword).")
	if len(f.calls) != 0 {
		t.Errorf("rejected requests reached the API: %v", f.calls)
	}
}

func TestCampaignToolFlags(t *testing.T) {
	for _, tc := range []struct {
		name        string
		destructive bool
	}{
		{"manage_budgets", true}, {"create_search_campaign", false}, {"create_performance_max_campaign", false},
		{"upload_image_asset", false}, {"update_campaign", false}, {"set_status", true}, {"remove_entity", true},
	} {
		tool := toolByName(t, tc.name)
		if !tool.Writes || tool.Destructive != tc.destructive {
			t.Errorf("%s: writes=%v destructive=%v", tc.name, tool.Writes, tool.Destructive)
		}
	}
	s, _ := newTestServer(Config{Readonly: true})
	for _, name := range []string{"manage_budgets", "create_search_campaign", "set_status", "remove_entity"} {
		if s.registered(toolByName(t, name)) {
			t.Errorf("%s visible in readonly mode", name)
		}
	}
}
