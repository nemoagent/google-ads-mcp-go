package gads

import (
	"context"
	"strconv"
	"strings"
)

var reportTools = []Tool{
	{Name: "get_performance", Handler: getPerformance},
	{Name: "get_search_terms", Handler: getSearchTerms},
}

const standardMetrics = "metrics.impressions, metrics.clicks, metrics.ctr, metrics.average_cpc, metrics.cost_micros, metrics.conversions, metrics.conversions_value"

// levelSpec is the GAQL resource and identifying fields for one report level.
type levelSpec struct {
	from       string
	fields     string
	campaignID bool // campaign_id filter is available
	adGroupID  bool // ad_group_id filter is available
}

var levels = map[string]levelSpec{
	"customer": {from: "customer", fields: "customer.id, customer.descriptive_name"},
	"campaign": {from: "campaign", fields: "campaign.id, campaign.name, campaign.status", campaignID: true},
	"ad_group": {from: "ad_group", fields: "ad_group.id, ad_group.name, ad_group.status, campaign.id, campaign.name", campaignID: true, adGroupID: true},
	"ad": {from: "ad_group_ad", fields: "ad_group_ad.ad.id, ad_group_ad.ad.name, ad_group_ad.status, ad_group.id, campaign.id",
		campaignID: true, adGroupID: true},
	"keyword": {from: "keyword_view", fields: "ad_group_criterion.criterion_id, ad_group_criterion.keyword.text, ad_group_criterion.keyword.match_type, " +
		"ad_group_criterion.status, ad_group.id, campaign.id", campaignID: true, adGroupID: true},
}

func getPerformance(ctx context.Context, s *Server, a Args) (string, error) {
	level := a.StrOr("level", "campaign")
	spec, found := levels[level]
	if !found {
		return "", validateOption("level", level, "customer", "campaign", "ad_group", "ad", "keyword")
	}
	if a.Has("campaign_id") && !spec.campaignID || a.Has("ad_group_id") && !spec.adGroupID {
		return "", errorf("campaign_id/ad_group_id filters are not available at level %s.", level)
	}
	fields := spec.fields
	order := "metrics.cost_micros DESC"
	if a.True("segment_by_date") {
		fields += ", segments.date"
		order = "segments.date, " + order
	}
	return report(ctx, s, a, reportQuery{from: spec.from, fields: fields, order: order, campaignID: "campaign.id", adGroupID: "ad_group.id"}, 200)
}

func getSearchTerms(ctx context.Context, s *Server, a Args) (string, error) {
	return report(ctx, s, a, reportQuery{
		from: "search_term_view",
		fields: "search_term_view.search_term, search_term_view.status, segments.search_term_match_type, " +
			"campaign.id, campaign.name, ad_group.id, ad_group.name",
		order: "metrics.impressions DESC", campaignID: "campaign.id", adGroupID: "ad_group.id",
	}, 100)
}

type reportQuery struct {
	from, fields, order   string
	campaignID, adGroupID string // GAQL fields for the id filters
}

// report builds and runs a metrics query shared by the performance tools.
func report(ctx context.Context, s *Server, a Args, q reportQuery, defaultLimit int) (string, error) {
	cid, err := s.customerID(a)
	if err != nil {
		return "", err
	}
	limit, err := limitArg(a, defaultLimit)
	if err != nil {
		return "", err
	}
	date, err := dateCondition(a)
	if err != nil {
		return "", err
	}
	conds := []string{date}
	for _, f := range [][2]string{{"campaign_id", q.campaignID}, {"ad_group_id", q.adGroupID}} {
		id, err := idArg(a, f[0])
		if err != nil {
			return "", err
		}
		if id != "" {
			conds = append(conds, f[1]+" = "+id)
		}
	}
	query := "SELECT " + q.fields + ", " + standardMetrics + " FROM " + q.from + whereClause(conds) +
		" ORDER BY " + q.order + " LIMIT " + strconv.Itoa(limit)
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
	out["query"] = strings.TrimSpace(query)
	if out["row_count"] == limit {
		out["limit_reached"] = true
	}
	return okTrimmed(out), nil
}
