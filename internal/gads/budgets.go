package gads

import (
	"context"
	"strings"
)

var budgetTools = []Tool{
	{Name: "manage_budgets", Writes: true, Destructive: true, Handler: manageBudgets},
}

var deliveryMethods = []string{"STANDARD", "ACCELERATED"}

// budgetResource is the CampaignBudget of a create operation.
func budgetResource(name, micros, delivery string, shared bool) map[string]any {
	return map[string]any{"name": name, "amountMicros": micros, "deliveryMethod": delivery, "explicitlyShared": shared}
}

// requiredID reads a mandatory numeric id argument.
func requiredID(a Args, name string) (string, error) {
	id, err := idArg(a, name)
	if err == nil && id == "" {
		err = errorf("%s is required.", name)
	}
	return id, err
}

func manageBudgets(ctx context.Context, s *Server, a Args) (string, error) {
	action := a.Str("action")
	if err := validateOption("action", action, "create", "update", "remove"); err != nil {
		return "", err
	}
	cid, err := s.customerID(a)
	if err != nil {
		return "", err
	}
	var op map[string]any
	switch action {
	case "create":
		name := strings.TrimSpace(a.Str("name"))
		if name == "" {
			return "", UserError("name is required.")
		}
		micros, err := s.budgetMicros(a)
		if err != nil {
			return "", err
		}
		delivery := a.StrOr("delivery_method", "STANDARD")
		if err := validateOption("delivery_method", delivery, deliveryMethods...); err != nil {
			return "", err
		}
		shared := !a.Has("explicitly_shared") || a.True("explicitly_shared")
		op = createOp(budgetResource(name, micros, delivery, shared))
	case "update":
		id, err := requiredID(a, "budget_id")
		if err != nil {
			return "", err
		}
		fields, mask := map[string]any{}, []string{}
		if a.Has("amount") {
			micros, err := s.budgetMicros(a)
			if err != nil {
				return "", err
			}
			fields["amountMicros"], mask = micros, append(mask, "amount_micros")
		}
		if a.Has("name") {
			name := strings.TrimSpace(a.Str("name"))
			if name == "" {
				return "", UserError("name must not be empty.")
			}
			fields["name"], mask = name, append(mask, "name")
		}
		if a.Has("delivery_method") {
			delivery := a.Str("delivery_method")
			if err := validateOption("delivery_method", delivery, deliveryMethods...); err != nil {
				return "", err
			}
			fields["deliveryMethod"], mask = delivery, append(mask, "delivery_method")
		}
		if len(mask) == 0 {
			return "", UserError("Nothing to update: pass amount, name or delivery_method.")
		}
		op = updateOp(resourceName(cid, "campaignBudgets", id), fields, mask...)
	case "remove":
		id, err := requiredID(a, "budget_id")
		if err != nil {
			return "", err
		}
		op = removeOp(resourceName(cid, "campaignBudgets", id))
	}
	return s.mutateOne(ctx, cid, a, "campaignBudgets", op)
}
