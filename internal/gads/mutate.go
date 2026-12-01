package gads

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// maxMutateOperations is the API limit per mutate request.
const maxMutateOperations = 10000

// mutateOpts are the flags shared by every mutate call.
type mutateOpts struct {
	validateOnly   bool
	partialFailure bool
}

func (o mutateOpts) apply(body map[string]any) map[string]any {
	if o.partialFailure {
		body["partialFailure"] = true
	}
	if o.validateOnly {
		body["validateOnly"] = true
	}
	return body
}

// mutateOptsFrom reads validate_only from the tool arguments.
func mutateOptsFrom(a Args, partialFailure bool) mutateOpts {
	return mutateOpts{validateOnly: a.True("validate_only"), partialFailure: partialFailure}
}

// resourceName builds customers/{cid}/{collection}/{id}, e.g. campaigns/42 or
// adGroupAds/1~2.
func resourceName(cid, collection, id string) string {
	return "customers/" + cid + "/" + collection + "/" + id
}

// tempName builds a temporary resource name with the negative id n, used to
// reference a resource created earlier in the same googleAds:mutate.
func tempName(cid, collection string, n int) string {
	return resourceName(cid, collection, "-"+strconv.Itoa(n))
}

// createOp, updateOp and removeOp build one operation of a resource mutate.
func createOp(resource map[string]any) map[string]any { return map[string]any{"create": resource} }

// updateOp changes the masked fields. Mask paths are snake_case as in the
// proto (e.g. "name", "manual_cpc.enhanced_cpc_enabled"); fields holds their
// new values in camelCase JSON.
func updateOp(name string, fields map[string]any, mask ...string) map[string]any {
	resource := map[string]any{"resourceName": name}
	for k, v := range fields {
		resource[k] = v
	}
	return map[string]any{"updateMask": strings.Join(mask, ","), "update": resource}
}

func removeOp(name string) map[string]any { return map[string]any{"remove": name} }

// wrapOp wraps an operation for googleAds:mutate: wrapOp("campaign", op) is
// {"campaignOperation": op}.
func wrapOp(kind string, op map[string]any) map[string]any {
	return map[string]any{kind + "Operation": op}
}

func checkOperations(n int) error {
	switch {
	case n == 0:
		return UserError("No operations to send.")
	case n > maxMutateOperations:
		return errorf("At most %d operations fit in one mutate request, got %d.", maxMutateOperations, n)
	}
	return nil
}

// resourceMutate calls customers/{cid}/{collection}:mutate, e.g. campaigns.
func resourceMutate(ctx context.Context, c API, cid, collection string, ops []map[string]any, o mutateOpts) (map[string]any, error) {
	if err := checkOperations(len(ops)); err != nil {
		return nil, err
	}
	out, err := c.Do(ctx, "POST", fmt.Sprintf("customers/%s/%s:mutate", cid, collection), o.apply(map[string]any{"operations": ops}))
	return mutateResult(out, o), err
}

// bulkMutate calls customers/{cid}/googleAds:mutate with operations built by
// wrapOp. The whole request is atomic unless partialFailure is set; do not
// set it when operations refer to temporary resource names.
func bulkMutate(ctx context.Context, c API, cid string, ops []map[string]any, o mutateOpts) (map[string]any, error) {
	if err := checkOperations(len(ops)); err != nil {
		return nil, err
	}
	out, err := c.Do(ctx, "POST", "customers/"+cid+"/googleAds:mutate", o.apply(map[string]any{"mutateOperations": ops}))
	return mutateResult(out, o), err
}

// mutateResult decorates a mutate response: validate_only marker, the
// resource names it touched and a summary of partial failures.
func mutateResult(out map[string]any, o mutateOpts) map[string]any {
	if out == nil {
		return nil
	}
	if o.validateOnly {
		out["validate_only"] = true
	}
	if names := resourceNames(out); len(names) > 0 {
		out["resource_names"] = names
	}
	return withPartialFailure(out)
}

// resourceNames collects resourceName values from the results of a resource
// mutate and the per-type results of googleAds:mutate (campaignResult, ...).
func resourceNames(out map[string]any) []any {
	var names []any
	add := func(m map[string]any) {
		if n, ok := m["resourceName"].(string); ok && n != "" {
			names = append(names, n)
		}
	}
	results, _ := out["results"].([]any)
	for _, r := range results {
		m, _ := r.(map[string]any)
		add(m)
	}
	responses, _ := out["mutateOperationResponses"].([]any)
	for _, r := range responses {
		m, _ := r.(map[string]any)
		for _, v := range m {
			inner, _ := v.(map[string]any)
			add(inner)
		}
	}
	return names
}

// budgetMicros reads the money argument "amount" (account currency units),
// applies the budget guard (ceiling unless confirm_budget=true) and returns
// whole micros as the decimal string the API expects for int64.
func (s *Server) budgetMicros(a Args) (string, error) {
	amount := a.Num("amount", 0)
	if err := budgetGuard(amount, s.Config.BudgetCeiling, a.True("confirm_budget")); err != nil {
		return "", err
	}
	return strconv.FormatInt(toMicros(amount), 10), nil
}
