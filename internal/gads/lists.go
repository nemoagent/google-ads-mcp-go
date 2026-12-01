package gads

import (
	"context"
	"strconv"
	"strings"
)

// listSpec describes one list_* tool as a GAQL query.
type listSpec struct {
	from     string
	fields   []string
	status   string      // status field, hidden REMOVED by default
	filters  [][2]string // tool argument -> GAQL id field
	where    []string    // fixed conditions
	orderBy  string
	negative string // optional boolean filter field (keywords)
}

var listTools = []Tool{
	{Name: "list_campaigns", Handler: listHandler(listSpec{
		from: "campaign",
		fields: []string{"campaign.id", "campaign.name", "campaign.status", "campaign.serving_status", "campaign.advertising_channel_type",
			"campaign.bidding_strategy_type", "campaign.start_date_time", "campaign.end_date_time", "campaign.contains_eu_political_advertising",
			"campaign_budget.id", "campaign_budget.amount_micros", "campaign_budget.delivery_method"},
		status:  "campaign.status",
		filters: [][2]string{{"campaign_id", "campaign.id"}},
		orderBy: "campaign.id",
	})},
	{Name: "list_ad_groups", Handler: listHandler(listSpec{
		from:    "ad_group",
		fields:  []string{"ad_group.id", "ad_group.name", "ad_group.status", "ad_group.type", "ad_group.cpc_bid_micros", "campaign.id", "campaign.name"},
		status:  "ad_group.status",
		filters: [][2]string{{"campaign_id", "campaign.id"}, {"ad_group_id", "ad_group.id"}},
		orderBy: "ad_group.id",
	})},
	{Name: "list_ads", Handler: listHandler(listSpec{
		from: "ad_group_ad",
		fields: []string{"ad_group_ad.ad.id", "ad_group_ad.ad.name", "ad_group_ad.ad.type", "ad_group_ad.ad.final_urls", "ad_group_ad.status",
			"ad_group_ad.policy_summary.approval_status", "ad_group_ad.ad.responsive_search_ad.headlines", "ad_group_ad.ad.responsive_search_ad.descriptions",
			"ad_group_ad.ad.responsive_search_ad.path1", "ad_group_ad.ad.responsive_search_ad.path2", "ad_group.id", "campaign.id"},
		status:  "ad_group_ad.status",
		filters: [][2]string{{"campaign_id", "campaign.id"}, {"ad_group_id", "ad_group.id"}},
		orderBy: "ad_group_ad.ad.id",
	})},
	{Name: "list_keywords", Handler: listHandler(listSpec{
		from: "ad_group_criterion",
		fields: []string{"ad_group_criterion.criterion_id", "ad_group_criterion.keyword.text", "ad_group_criterion.keyword.match_type", "ad_group_criterion.status",
			"ad_group_criterion.negative", "ad_group_criterion.cpc_bid_micros", "ad_group_criterion.quality_info.quality_score", "ad_group.id", "ad_group.name", "campaign.id"},
		status:   "ad_group_criterion.status",
		filters:  [][2]string{{"campaign_id", "campaign.id"}, {"ad_group_id", "ad_group.id"}},
		where:    []string{"ad_group_criterion.type = 'KEYWORD'"},
		orderBy:  "ad_group_criterion.criterion_id",
		negative: "ad_group_criterion.negative",
	})},
}

func listHandler(spec listSpec) Handler {
	return func(ctx context.Context, s *Server, a Args) (string, error) {
		cid, err := s.customerID(a)
		if err != nil {
			return "", err
		}
		limit, err := limitArg(a, 100)
		if err != nil {
			return "", err
		}
		conds := append([]string(nil), spec.where...)
		status, err := statusCondition(a, spec.status)
		if err != nil {
			return "", err
		}
		conds = append(conds, status)
		for _, f := range spec.filters {
			id, err := idArg(a, f[0])
			if err != nil {
				return "", err
			}
			if id != "" {
				conds = append(conds, f[1]+" = "+id)
			}
		}
		if spec.negative != "" && a.Has("negative") {
			conds = append(conds, spec.negative+" = "+strconv.FormatBool(a.True("negative")))
		}
		query := "SELECT " + strings.Join(spec.fields, ", ") + " FROM " + spec.from + whereClause(conds) +
			" ORDER BY " + spec.orderBy + " LIMIT " + strconv.Itoa(limit)
		c, err := s.client()
		if err != nil {
			return "", err
		}
		resp, err := runQuery(ctx, c, cid, query, "", false)
		if err != nil {
			return "", err
		}
		out := rowsResult(resp, limit)
		out["rows"] = unmicros(out["rows"])
		out["customer_id"] = cid
		if out["row_count"] == limit {
			out["limit_reached"] = true
		}
		return okTrimmed(out), nil
	}
}
