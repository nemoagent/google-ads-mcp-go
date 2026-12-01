package gads

import (
	"strings"
	"testing"
)

const testCID = "customers/1234567890"

// wantCall runs a write tool and asserts the single upstream request.
func wantCall(t *testing.T, tool string, args map[string]any, path, body string) map[string]any {
	t.Helper()
	s, f := newTestServer(Config{}, map[string]any{"results": []any{map[string]any{"resourceName": testCID + "/x/1"}}})
	out, isErr := run(t, s, tool, args)
	if isErr {
		t.Fatalf("%s(%v) failed: %v", tool, args, out)
	}
	c := f.last(t)
	if c.Method != "POST" || c.Path != path {
		t.Fatalf("call = %+v, want path %s", c, path)
	}
	sameJSON(t, c.Body, body)
	return out
}

// wantRejected asserts the tool fails validation before any upstream call.
func wantRejected(t *testing.T, tool string, args map[string]any, contains string) {
	t.Helper()
	s, f := newTestServer(Config{})
	out, isErr := run(t, s, tool, args)
	msg, _ := out["message"].(string)
	if !isErr || !strings.Contains(msg, contains) {
		t.Fatalf("%s(%v): isError=%v message=%q, want %q", tool, args, isErr, msg, contains)
	}
	if len(f.calls) != 0 {
		t.Fatalf("%s(%v): upstream called despite validation error", tool, args)
	}
}

func TestAdGroupCreate(t *testing.T) {
	out := wantCall(t, "manage_ad_groups", map[string]any{"action": "create", "campaign_id": "42", "name": "Shoes", "cpc_bid": 1.25, "validate_only": true},
		"customers/1234567890/adGroups:mutate",
		`{"validateOnly":true,"operations":[{"create":{"name":"Shoes","campaign":"`+testCID+`/campaigns/42","type":"SEARCH_STANDARD","status":"PAUSED","cpcBidMicros":"1250000"}}]}`)
	if out["validate_only"] != true {
		t.Errorf("out = %v", out)
	}
	wantCall(t, "manage_ad_groups", map[string]any{"action": "create", "campaign_id": "42", "name": "Shoes"},
		"customers/1234567890/adGroups:mutate",
		`{"operations":[{"create":{"name":"Shoes","campaign":"`+testCID+`/campaigns/42","type":"SEARCH_STANDARD","status":"PAUSED"}}]}`)
}

func TestAdGroupUpdate(t *testing.T) {
	wantCall(t, "manage_ad_groups", map[string]any{"action": "update", "ad_group_id": "7", "name": "New", "cpc_bid": 0.5},
		"customers/1234567890/adGroups:mutate",
		`{"operations":[{"updateMask":"name,cpc_bid_micros","update":{"resourceName":"`+testCID+`/adGroups/7","name":"New","cpcBidMicros":"500000"}}]}`)
	wantCall(t, "manage_ad_groups", map[string]any{"action": "update", "ad_group_id": "7", "cpc_bid": 2},
		"customers/1234567890/adGroups:mutate",
		`{"operations":[{"updateMask":"cpc_bid_micros","update":{"resourceName":"`+testCID+`/adGroups/7","cpcBidMicros":"2000000"}}]}`)
}

func TestAdGroupValidation(t *testing.T) {
	wantRejected(t, "manage_ad_groups", map[string]any{"action": "drop"}, "Invalid action")
	wantRejected(t, "manage_ad_groups", map[string]any{"action": "create", "name": "x"}, "campaign_id is required")
	wantRejected(t, "manage_ad_groups", map[string]any{"action": "create", "campaign_id": "1"}, "name must not be empty")
	wantRejected(t, "manage_ad_groups", map[string]any{"action": "create", "campaign_id": "1", "name": "x", "cpc_bid": 0}, "cpc_bid must be greater than 0")
	wantRejected(t, "manage_ad_groups", map[string]any{"action": "update", "ad_group_id": "1"}, "Nothing to update")
	wantRejected(t, "manage_ad_groups", map[string]any{"action": "update", "name": "x"}, "ad_group_id is required")
}

func headlines(n int) []any {
	out := make([]any, n)
	for i := range out {
		out[i] = "Headline " + string(rune('A'+i))
	}
	return out
}

func TestCreateResponsiveSearchAd(t *testing.T) {
	args := map[string]any{
		"ad_group_id":  "7",
		"final_urls":   []any{"https://example.com"},
		"headlines":    []any{"One", map[string]any{"text": "Two", "pinned_field": "HEADLINE_1"}, "Three"},
		"descriptions": []any{"First description", map[string]any{"text": "Second description", "pinned_field": "DESCRIPTION_2"}},
		"path1":        "shoes", "path2": "sale",
	}
	wantCall(t, "create_responsive_search_ad", args, "customers/1234567890/adGroupAds:mutate",
		`{"operations":[{"create":{"adGroup":"`+testCID+`/adGroups/7","status":"PAUSED","ad":{"finalUrls":["https://example.com"],"responsiveSearchAd":{`+
			`"headlines":[{"text":"One"},{"text":"Two","pinnedField":"HEADLINE_1"},{"text":"Three"}],`+
			`"descriptions":[{"text":"First description"},{"text":"Second description","pinnedField":"DESCRIPTION_2"}],"path1":"shoes","path2":"sale"}}}}]}`)
}

func TestCreateResponsiveSearchAdValidation(t *testing.T) {
	ok := func(mod func(map[string]any)) map[string]any {
		a := map[string]any{"ad_group_id": "7", "final_urls": []any{"https://e.com"}, "headlines": headlines(3), "descriptions": []any{"d one", "d two"}}
		mod(a)
		return a
	}
	cases := []struct {
		name string
		mod  func(map[string]any)
		want string
	}{
		{"few headlines", func(a map[string]any) { a["headlines"] = headlines(2) }, "headlines must be an array of 3 to 15"},
		{"many headlines", func(a map[string]any) { a["headlines"] = headlines(16) }, "headlines must be an array of 3 to 15"},
		{"long headline", func(a map[string]any) { a["headlines"] = []any{"a", "b", strings.Repeat("x", 31)} }, "headlines[2] is 31 characters, the limit is 30"},
		{"duplicate", func(a map[string]any) { a["headlines"] = []any{"a", "b", "a"} }, "duplicates"},
		{"few descriptions", func(a map[string]any) { a["descriptions"] = []any{"one"} }, "descriptions must be an array of 2 to 4"},
		{"long description", func(a map[string]any) { a["descriptions"] = []any{"a", strings.Repeat("x", 91)} }, "limit is 90"},
		{"bad pin", func(a map[string]any) {
			a["headlines"] = []any{"a", "b", map[string]any{"text": "c", "pinned_field": "HEADLINE_4"}}
		}, "Invalid headlines[].pinned_field"},
		{"description pin on headline", func(a map[string]any) {
			a["descriptions"] = []any{"a", map[string]any{"text": "b", "pinned_field": "HEADLINE_1"}}
		}, "Invalid descriptions[].pinned_field"},
		{"no urls", func(a map[string]any) { delete(a, "final_urls") }, "final_urls must be a non-empty"},
		{"bad url", func(a map[string]any) { a["final_urls"] = []any{"example.com"} }, "http:// or https://"},
		{"long path", func(a map[string]any) { a["path1"] = strings.Repeat("x", 16) }, "path1 must be at most 15"},
		{"path2 alone", func(a map[string]any) { a["path2"] = "x" }, "path2 requires path1"},
		{"no ad group", func(a map[string]any) { delete(a, "ad_group_id") }, "ad_group_id is required"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { wantRejected(t, "create_responsive_search_ad", ok(c.mod), c.want) })
	}
}

func TestUpdateResponsiveSearchAd(t *testing.T) {
	wantCall(t, "update_responsive_search_ad", map[string]any{
		"ad_id": "99", "headlines": headlines(3), "path1": "", "final_urls": []any{"https://e.com/new"},
	}, "customers/1234567890/ads:mutate",
		`{"operations":[{"updateMask":"final_urls,responsive_search_ad.headlines,responsive_search_ad.path1","update":{"resourceName":"`+testCID+`/ads/99",`+
			`"finalUrls":["https://e.com/new"],"responsiveSearchAd":{"headlines":[{"text":"Headline A"},{"text":"Headline B"},{"text":"Headline C"}],"path1":""}}}]}`)
	wantRejected(t, "update_responsive_search_ad", map[string]any{"ad_id": "99"}, "Nothing to update")
	wantRejected(t, "update_responsive_search_ad", map[string]any{"ad_id": "99", "headlines": headlines(2)}, "headlines must be")
	wantRejected(t, "update_responsive_search_ad", map[string]any{"ad_id": "99", "path1": "", "path2": "x"}, "path2 requires path1")
}

func TestKeywordsAdd(t *testing.T) {
	wantCall(t, "manage_keywords", map[string]any{
		"action": "add", "ad_group_id": "7",
		"keywords": []any{
			map[string]any{"text": " running shoes ", "match_type": "EXACT", "cpc_bid": 0.75},
			map[string]any{"text": "shoes", "match_type": "BROAD"},
		},
	}, "customers/1234567890/adGroupCriteria:mutate",
		`{"operations":[`+
			`{"create":{"adGroup":"`+testCID+`/adGroups/7","status":"PAUSED","keyword":{"text":"running shoes","matchType":"EXACT"},"cpcBidMicros":"750000"}},`+
			`{"create":{"adGroup":"`+testCID+`/adGroups/7","status":"PAUSED","keyword":{"text":"shoes","matchType":"BROAD"}}}]}`)
}

func TestKeywordsUpdateBid(t *testing.T) {
	wantCall(t, "manage_keywords", map[string]any{"action": "update_bid", "ad_group_id": "7", "criterion_id": "55", "cpc_bid": 3},
		"customers/1234567890/adGroupCriteria:mutate",
		`{"operations":[{"updateMask":"cpc_bid_micros","update":{"resourceName":"`+testCID+`/adGroupCriteria/7~55","cpcBidMicros":"3000000"}}]}`)
	wantRejected(t, "manage_keywords", map[string]any{"action": "update_bid", "ad_group_id": "7", "criterion_id": "55"}, "cpc_bid is required")
}

func TestKeywordsAddNegative(t *testing.T) {
	kws := []any{map[string]any{"text": "free *", "match_type": "PHRASE"}}
	wantCall(t, "manage_keywords", map[string]any{"action": "add_negative", "campaign_id": "42", "keywords": kws},
		"customers/1234567890/campaignCriteria:mutate",
		`{"operations":[{"create":{"campaign":"`+testCID+`/campaigns/42","negative":true,"keyword":{"text":"free *","matchType":"PHRASE"}}}]}`)
	wantCall(t, "manage_keywords", map[string]any{"action": "add_negative", "ad_group_id": "7", "keywords": kws},
		"customers/1234567890/adGroupCriteria:mutate",
		`{"operations":[{"create":{"adGroup":"`+testCID+`/adGroups/7","negative":true,"keyword":{"text":"free *","matchType":"PHRASE"}}}]}`)
	wantRejected(t, "manage_keywords", map[string]any{"action": "add_negative", "keywords": kws}, "exactly one of ad_group_id and campaign_id")
	wantRejected(t, "manage_keywords", map[string]any{"action": "add_negative", "campaign_id": "1", "ad_group_id": "2", "keywords": kws}, "exactly one")
	wantRejected(t, "manage_keywords", map[string]any{"action": "add_negative", "campaign_id": "1",
		"keywords": []any{map[string]any{"text": "x", "match_type": "BROAD", "cpc_bid": 1}}}, "Negative keywords have no bid")
}

func TestKeywordsRemove(t *testing.T) {
	wantCall(t, "manage_keywords", map[string]any{"action": "remove", "ad_group_id": "7", "criterion_id": "55"},
		"customers/1234567890/adGroupCriteria:mutate", `{"operations":[{"remove":"`+testCID+`/adGroupCriteria/7~55"}]}`)
	wantCall(t, "manage_keywords", map[string]any{"action": "remove", "campaign_id": "42", "criterion_id": "9"},
		"customers/1234567890/campaignCriteria:mutate", `{"operations":[{"remove":"`+testCID+`/campaignCriteria/42~9"}]}`)
	wantRejected(t, "manage_keywords", map[string]any{"action": "remove", "ad_group_id": "7"}, "criterion_id is required")
	if !toolByName(t, "manage_keywords").Destructive {
		t.Error("manage_keywords removes keywords and must be Destructive")
	}
}

func TestKeywordTextLimits(t *testing.T) {
	for text, want := range map[string]string{
		strings.Repeat("a", 81):          "longer than 80 characters",
		strings.Repeat("\U00020000", 70): "longer than 255 bytes",
		"a b c d e f g h i j k":          "more than 10 words",
		"shoes!":                         "does not allow",
		"free*":                          "does not allow",
		"   ":                            "must not be empty",
	} {
		wantRejected(t, "manage_keywords", map[string]any{"action": "add", "ad_group_id": "7",
			"keywords": []any{map[string]any{"text": text, "match_type": "BROAD"}}}, want)
	}
	wantRejected(t, "manage_keywords", map[string]any{"action": "add", "ad_group_id": "7",
		"keywords": []any{map[string]any{"text": "ok", "match_type": "LOOSE"}}}, "Invalid keywords[].match_type")
	wantRejected(t, "manage_keywords", map[string]any{"action": "add", "ad_group_id": "7", "keywords": []any{}}, "non-empty array")
	wantRejected(t, "manage_keywords", map[string]any{"action": "add", "ad_group_id": "7", "campaign_id": "1",
		"keywords": []any{map[string]any{"text": "ok", "match_type": "BROAD"}}}, "pass ad_group_id only")
	wantRejected(t, "manage_keywords", map[string]any{"action": "add", "ad_group_id": "7",
		"keywords": []any{map[string]any{"text": "ok", "match_type": "BROAD", "cpc_bid": -1}}}, "cpc_bid must be greater than 0")
}

func TestUploadClickConversions(t *testing.T) {
	s, f := newTestServer(Config{}, map[string]any{
		"jobId":               "1001",
		"results":             []any{map[string]any{"gclid": "G1"}, map[string]any{}},
		"partialFailureError": map[string]any{"code": 3, "message": "bad, at conversions[1].gclid"},
	})
	out, isErr := run(t, s, "upload_click_conversions", map[string]any{
		"conversion_action": "555",
		"validate_only":     true,
		"conversions": []any{
			map[string]any{"gclid": "G1", "conversion_date_time": "2026-06-01 14:30:00-04:00", "conversion_value": 12.5, "currency_code": "USD", "order_id": "o-1",
				"consent": map[string]any{"ad_user_data": "GRANTED", "ad_personalization": "DENIED"}},
			map[string]any{"wbraid": "W2", "gbraid": "B2", "conversion_date_time": "2026-06-01 14:30:00+00:00"},
		},
	})
	if isErr {
		t.Fatal(out)
	}
	c := f.last(t)
	if c.Path != "customers/1234567890:uploadClickConversions" {
		t.Errorf("path = %s", c.Path)
	}
	act := testCID + "/conversionActions/555"
	sameJSON(t, c.Body, `{"partialFailure":true,"validateOnly":true,"conversions":[`+
		`{"gclid":"G1","conversionAction":"`+act+`","conversionDateTime":"2026-06-01 14:30:00-04:00","conversionValue":12.5,"currencyCode":"USD","orderId":"o-1","consent":{"adUserData":"GRANTED","adPersonalization":"DENIED"}},`+
		`{"wbraid":"W2","gbraid":"B2","conversionAction":"`+act+`","conversionDateTime":"2026-06-01 14:30:00+00:00"}]}`)
	if out["validate_only"] != true || out["submitted"] != float64(2) || out["partial_failure_summary"] == nil {
		t.Errorf("out = %v", out)
	}
}

func TestUploadClickConversionsValidation(t *testing.T) {
	good := map[string]any{"gclid": "G", "conversion_date_time": "2026-06-01 14:30:00-04:00"}
	with := func(k string, v any) map[string]any {
		m := map[string]any{}
		for key, val := range good {
			m[key] = val
		}
		m[k] = v
		return m
	}
	upload := func(action any, convs ...any) map[string]any {
		return map[string]any{"conversion_action": action, "conversions": convs}
	}
	wantRejected(t, "upload_click_conversions", upload("abc", good), "conversion_action must be")
	wantRejected(t, "upload_click_conversions", upload("1"), "1 to 2000")
	wantRejected(t, "upload_click_conversions", upload("1", map[string]any{"conversion_date_time": "2026-06-01 14:30:00-04:00"}), "at least one of gclid, gbraid, wbraid")
	wantRejected(t, "upload_click_conversions", upload("1", with("conversion_date_time", "2026-06-01 14:30:00")), "time zone required")
	wantRejected(t, "upload_click_conversions", upload("1", with("conversion_date_time", "2026-06-01T14:30:00-04:00")), "time zone required")
	wantRejected(t, "upload_click_conversions", upload("1", with("conversion_value", -1)), "conversion_value")
	wantRejected(t, "upload_click_conversions", upload("1", with("currency_code", "usd")), "ISO 4217")
	wantRejected(t, "upload_click_conversions", upload("1", with("consent", map[string]any{"ad_user_data": "MAYBE"})), "Invalid consent.ad_user_data")
	wantRejected(t, "upload_click_conversions", upload("1", "x"), "must be an object")

	tooMany := make([]any, maxClickConversions+1)
	for i := range tooMany {
		tooMany[i] = good
	}
	wantRejected(t, "upload_click_conversions", upload("1", tooMany...), "1 to 2000")
}

func TestUploadErrorsDoNotLeakClickIDs(t *testing.T) {
	s, _ := newTestServer(Config{})
	out, isErr := run(t, s, "upload_click_conversions", map[string]any{"conversion_action": "1",
		"conversions": []any{map[string]any{"gclid": "SECRET-CLICK", "conversion_date_time": "bad"}}})
	if !isErr || strings.Contains(out["message"].(string), "SECRET-CLICK") {
		t.Errorf("out = %v", out)
	}
}

func TestWriteToolsHiddenInReadonly(t *testing.T) {
	s, _ := newTestServer(Config{Readonly: true})
	for _, name := range []string{"manage_ad_groups", "create_responsive_search_ad", "update_responsive_search_ad", "manage_keywords", "upload_click_conversions"} {
		if !toolByName(t, name).Writes || s.registered(toolByName(t, name)) {
			t.Errorf("%s must be a write tool hidden in readonly mode", name)
		}
	}
}
