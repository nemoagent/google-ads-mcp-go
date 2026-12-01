package gads

import (
	"errors"
	"strings"
	"testing"
)

func TestOperationBuilders(t *testing.T) {
	sameJSON(t, mustMarshal(createOp(map[string]any{"name": "n"})), `{"create":{"name":"n"}}`)
	sameJSON(t, mustMarshal(removeOp("customers/1/campaigns/2")), `{"remove":"customers/1/campaigns/2"}`)
	sameJSON(t, mustMarshal(updateOp("customers/1/campaigns/2", map[string]any{"name": "x", "status": "PAUSED"}, "name", "status")),
		`{"updateMask":"name,status","update":{"resourceName":"customers/1/campaigns/2","name":"x","status":"PAUSED"}}`)
	sameJSON(t, mustMarshal(wrapOp("campaignBudget", createOp(map[string]any{"name": "b"}))), `{"campaignBudgetOperation":{"create":{"name":"b"}}}`)
}

func TestResourceNames(t *testing.T) {
	if got := resourceName("123", "adGroupAds", "1~2"); got != "customers/123/adGroupAds/1~2" {
		t.Error(got)
	}
	if got := tempName("123", "campaignBudgets", 1); got != "customers/123/campaignBudgets/-1" {
		t.Error(got)
	}
}

func TestResourceMutate(t *testing.T) {
	f := &fakeAPI{responses: []any{map[string]any{"results": []any{map[string]any{"resourceName": "customers/1/campaigns/2"}}}}}
	ops := []map[string]any{updateOp("customers/1/campaigns/2", map[string]any{"status": "PAUSED"}, "status")}
	out, err := resourceMutate(t.Context(), f, "1", "campaigns", ops, mutateOpts{validateOnly: true, partialFailure: true})
	if err != nil {
		t.Fatal(err)
	}
	c := f.last(t)
	if c.Method != "POST" || c.Path != "customers/1/campaigns:mutate" {
		t.Errorf("call = %+v", c)
	}
	sameJSON(t, c.Body, `{"operations":[{"updateMask":"status","update":{"resourceName":"customers/1/campaigns/2","status":"PAUSED"}}],"partialFailure":true,"validateOnly":true}`)
	sameJSON(t, mustMarshal(out), `{"results":[{"resourceName":"customers/1/campaigns/2"}],"validate_only":true,"resource_names":["customers/1/campaigns/2"]}`)

	// Flags are omitted when false so services without partialFailure keep working.
	if _, err := resourceMutate(t.Context(), f, "1", "adGroups", ops, mutateOpts{}); err != nil {
		t.Fatal(err)
	}
	sameJSON(t, f.last(t).Body, `{"operations":[{"updateMask":"status","update":{"resourceName":"customers/1/campaigns/2","status":"PAUSED"}}]}`)
}

func TestBulkMutateWithTempIDs(t *testing.T) {
	budget, campaign := tempName("1", "campaignBudgets", 1), tempName("1", "campaigns", 2)
	ops := []map[string]any{
		wrapOp("campaignBudget", createOp(map[string]any{"resourceName": budget, "name": "b", "amountMicros": "5000000"})),
		wrapOp("campaign", createOp(map[string]any{"resourceName": campaign, "campaignBudget": budget, "status": "PAUSED"})),
	}
	f := &fakeAPI{responses: []any{map[string]any{"mutateOperationResponses": []any{
		map[string]any{"campaignBudgetResult": map[string]any{"resourceName": "customers/1/campaignBudgets/10"}},
		map[string]any{"campaignResult": map[string]any{"resourceName": "customers/1/campaigns/20"}},
	}}}}
	out, err := bulkMutate(t.Context(), f, "1", ops, mutateOpts{})
	if err != nil {
		t.Fatal(err)
	}
	c := f.last(t)
	if c.Path != "customers/1/googleAds:mutate" {
		t.Errorf("path = %s", c.Path)
	}
	sameJSON(t, c.Body, `{"mutateOperations":[
	 {"campaignBudgetOperation":{"create":{"resourceName":"customers/1/campaignBudgets/-1","name":"b","amountMicros":"5000000"}}},
	 {"campaignOperation":{"create":{"resourceName":"customers/1/campaigns/-2","campaignBudget":"customers/1/campaignBudgets/-1","status":"PAUSED"}}}]}`)
	sameJSON(t, mustMarshal(out["resource_names"]), `["customers/1/campaignBudgets/10","customers/1/campaigns/20"]`)
	if out["validate_only"] != nil {
		t.Error("validate_only set without validateOnly")
	}
}

func TestMutatePartialFailureSummary(t *testing.T) {
	status := map[string]any{"code": 3.0, "message": "Multiple errors", "details": []any{map[string]any{
		"@type": "type.googleapis.com/google.ads.googleads.v26.errors.GoogleAdsFailure",
		"errors": []any{map[string]any{"errorCode": map[string]any{"adGroupError": "DUPLICATE_ADGROUP_NAME"}, "message": "dup",
			"location": map[string]any{"fieldPathElements": []any{map[string]any{"fieldName": "operations", "index": 1.0}, map[string]any{"fieldName": "create"}}}}},
	}}}
	f := &fakeAPI{responses: []any{map[string]any{"results": []any{map[string]any{}, map[string]any{}}, "partialFailureError": status}}}
	out, err := resourceMutate(t.Context(), f, "1", "adGroups", []map[string]any{createOp(nil), createOp(nil)}, mutateOpts{partialFailure: true})
	if err != nil {
		t.Fatal(err)
	}
	lines, _ := out["partial_failure_summary"].([]string)
	if len(lines) != 1 || lines[0] != "adGroupError.DUPLICATE_ADGROUP_NAME: dup (operations[1].create)" {
		t.Errorf("summary = %v", lines)
	}
	if _, ok := out["resource_names"]; ok {
		t.Error("empty results must not produce resource_names")
	}

	// A status without GoogleAdsFailure details falls back to its message.
	f.responses = []any{map[string]any{"partialFailureError": map[string]any{"message": "plain"}}}
	out, _ = resourceMutate(t.Context(), f, "1", "adGroups", []map[string]any{createOp(nil)}, mutateOpts{partialFailure: true})
	if lines, _ := out["partial_failure_summary"].([]string); len(lines) != 1 || lines[0] != "plain" {
		t.Errorf("fallback summary = %v", lines)
	}
}

func TestMutateErrorsPassThrough(t *testing.T) {
	f := &fakeAPI{responses: []any{&APIError{StatusCode: 400, Detail: "nope"}}}
	out, err := bulkMutate(t.Context(), f, "1", []map[string]any{createOp(nil)}, mutateOpts{})
	var apiErr *APIError
	if out != nil || !errors.As(err, &apiErr) || apiErr.Detail != "nope" {
		t.Fatalf("out=%v err=%v", out, err)
	}
}

func TestMutateOperationLimits(t *testing.T) {
	f := &fakeAPI{}
	if _, err := resourceMutate(t.Context(), f, "1", "campaigns", nil, mutateOpts{}); err == nil || err.Error() != "No operations to send." {
		t.Errorf("empty: %v", err)
	}
	ops := make([]map[string]any, maxMutateOperations+1)
	if _, err := bulkMutate(t.Context(), f, "1", ops, mutateOpts{}); err == nil || !strings.Contains(err.Error(), "At most 10000 operations") {
		t.Errorf("too many: %v", err)
	}
	if len(f.calls) != 0 {
		t.Error("invalid batches must not be sent")
	}
}

func TestMutateOptsFromArgs(t *testing.T) {
	if o := mutateOptsFrom(Args{"validate_only": true}, true); !o.validateOnly || !o.partialFailure {
		t.Errorf("o = %+v", o)
	}
	if o := mutateOptsFrom(Args{"validate_only": "true"}, false); o.validateOnly || o.partialFailure {
		t.Errorf("only a boolean true counts: %+v", o)
	}
}

func TestBudgetMicros(t *testing.T) {
	s, _ := newTestServer(Config{BudgetCeiling: 100})
	tests := []struct {
		a    Args
		want string
		err  string
	}{
		{Args{"amount": 12.34}, "12340000", ""},
		{Args{"amount": "5"}, "5000000", ""},
		{Args{"amount": 100.0}, "100000000", ""},
		{Args{"amount": 150.0}, "", "amount is 150, above the configured ceiling of 100 (account currency units). Pass confirm_budget=true to confirm this budget."},
		{Args{"amount": 150.0, "confirm_budget": true}, "150000000", ""},
		{Args{}, "", "amount must be greater than 0."},
		{Args{"amount": "abc"}, "", "amount must be greater than 0."},
		{Args{"amount": 0.0}, "", "amount must be greater than 0."},
	}
	for _, tc := range tests {
		got, err := s.budgetMicros(tc.a)
		if got != tc.want || (err == nil) != (tc.err == "") || (err != nil && err.Error() != tc.err) {
			t.Errorf("budgetMicros(%v) = %q, %v; want %q, %q", tc.a, got, err, tc.want, tc.err)
		}
	}
}
