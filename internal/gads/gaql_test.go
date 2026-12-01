package gads

import (
	"encoding/json"
	"testing"
)

func TestUnmicros(t *testing.T) {
	in := mustJSON(t, `{"metrics":{"costMicros":"2500000","averageCpc":1500000.0,"clicks":"7","ctr":0.5},
	 "campaignBudget":{"amountMicros":"10000000"},"adGroup":{"cpcBidMicros":1230000,"targetCpaMicros":"abc"},
	 "list":[{"costMicros":"1"}],"costMicros":null}`)
	got := serialise(unmicros(in))
	want := `{"adGroup":{"cpcBid":1.23,"targetCpaMicros":"abc"},"campaignBudget":{"amount":10},"list":[{"cost":0.000001}],"metrics":{"averageCpc":1.5,"clicks":"7","cost":2.5,"ctr":0.5}}`
	sameJSON(t, got, want)
}

func TestUnmicrosJSONNumber(t *testing.T) {
	got := unmicros(map[string]any{"costMicros": json.Number("3000000")}).(map[string]any)
	if got["cost"] != 3.0 {
		t.Errorf("got %v", got)
	}
}

func TestRowsResult(t *testing.T) {
	rows := []any{1, 2, 3}
	out := rowsResult(map[string]any{"results": rows, "nextPageToken": "t", "totalResultsCount": "3", "summaryRow": map[string]any{"x": 1}}, 3)
	if out["row_count"] != 3 || out["next_page_token"] != "t" || out["total_results_count"] != "3" || out["summary_row"] == nil || out["truncated"] != nil {
		t.Errorf("full page: %v", out)
	}
	out = rowsResult(map[string]any{"results": rows, "nextPageToken": "t"}, 2)
	if out["row_count"] != 2 || out["truncated"] != true || out["rows_in_page"] != 3 || out["next_page_token"] != nil {
		t.Errorf("cut page: %v", out)
	}
	out = rowsResult(map[string]any{}, 10)
	if r, ok := out["rows"].([]any); !ok || len(r) != 0 || out["row_count"] != 0 {
		t.Errorf("empty: %v", out)
	}
}

func TestSelectRE(t *testing.T) {
	for q, want := range map[string]bool{"SELECT a FROM b ": true, "select\na from b ": true, "  Select a ": true, "SELECTa ": false, "UPDATE x ": false, "": false, "-- SELECT a ": false} {
		if selectRE.MatchString(q) != want {
			t.Errorf("selectRE(%q) != %v", q, want)
		}
	}
}
