package gads

import (
	"context"
	"strings"
)

var accountTools = []Tool{
	{Name: "list_accessible_customers", Handler: listAccessibleCustomers},
	{Name: "get_customer", Handler: getCustomer},
}

func listAccessibleCustomers(ctx context.Context, s *Server, a Args) (string, error) {
	c, err := s.client()
	if err != nil {
		return "", err
	}
	out, err := c.Do(ctx, "GET", "customers:listAccessibleCustomers", nil)
	if err != nil {
		return "", err
	}
	names, _ := out["resourceNames"].([]any)
	ids := make([]any, 0, len(names))
	for _, n := range names {
		if name, ok := n.(string); ok {
			ids = append(ids, strings.TrimPrefix(name, "customers/"))
		}
	}
	return ok(map[string]any{"customer_ids": ids, "resource_names": names}), nil
}

const customerQuery = "SELECT customer.id, customer.descriptive_name, customer.currency_code, customer.time_zone, " +
	"customer.status, customer.manager, customer.test_account, customer.auto_tagging_enabled FROM customer LIMIT 1"

func getCustomer(ctx context.Context, s *Server, a Args) (string, error) {
	cid, err := s.customerID(a)
	if err != nil {
		return "", err
	}
	c, err := s.client()
	if err != nil {
		return "", err
	}
	resp, err := runQuery(ctx, c, cid, customerQuery, "", false)
	if err != nil {
		return "", err
	}
	rows, _ := resp["results"].([]any)
	if len(rows) == 0 {
		return "", errorf("No customer data returned for %s.", cid)
	}
	row, _ := rows[0].(map[string]any)
	return ok(map[string]any{"customer": row["customer"]}), nil
}
