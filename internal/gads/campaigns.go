package gads

import (
	"context"
	"encoding/base64"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var campaignTools = []Tool{
	{Name: "create_search_campaign", Writes: true, Handler: createSearchCampaign},
	{Name: "create_performance_max_campaign", Writes: true, Handler: createPerformanceMaxCampaign},
	{Name: "upload_image_asset", Writes: true, Handler: uploadImageAsset},
	{Name: "update_campaign", Writes: true, Handler: updateCampaign},
	{Name: "set_status", Writes: true, Destructive: true, Handler: setStatus},
	{Name: "remove_entity", Writes: true, Destructive: true, Handler: removeEntity},
}

// Temporary ids inside one googleAds:mutate; text assets count up from firstAsset.
const (
	tempBudget     = 1
	tempCampaign   = 2
	tempAssetGroup = 3
	firstAsset     = 10
)

var euDeclarations = []string{"CONTAINS_EU_POLITICAL_ADVERTISING", "DOES_NOT_CONTAIN_EU_POLITICAL_ADVERTISING"}

// biddingStrategy maps a tool value to the Campaign field and its allowed
// extra arguments.
var biddingStrategies = map[string]struct {
	field, mask string
	extras      []string
}{
	"manual_cpc":                {"manualCpc", "manual_cpc", nil},
	"maximize_clicks":           {"targetSpend", "target_spend", []string{"cpc_bid_ceiling"}},
	"maximize_conversions":      {"maximizeConversions", "maximize_conversions", []string{"target_cpa"}},
	"target_cpa":                {"targetCpa", "target_cpa", []string{"target_cpa"}},
	"maximize_conversion_value": {"maximizeConversionValue", "maximize_conversion_value", []string{"target_roas"}},
	"target_roas":               {"targetRoas", "target_roas", []string{"target_roas"}},
}

var biddingArgs = []string{"target_cpa", "target_roas", "cpc_bid_ceiling"}

func positiveMicros(a Args, name string) (string, error) {
	if n := a.Num(name, 0); !(n > 0) || toMicros(n) < 1 {
		return "", errorf("%s must be greater than 0.", name)
	}
	return strconv.FormatInt(toMicros(a.Num(name, 0)), 10), nil
}

// biddingField builds the bidding strategy message of a campaign from
// bidding_strategy and its target arguments. It returns the Campaign field,
// its value and the snake_case update mask path.
func biddingField(a Args, allowed ...string) (field string, value map[string]any, mask string, err error) {
	name := a.Str("bidding_strategy")
	if err = validateOption("bidding_strategy", name, allowed...); err != nil {
		return
	}
	spec := biddingStrategies[name]
	for _, arg := range biddingArgs {
		if a.Has(arg) && !slices.Contains(spec.extras, arg) {
			return "", nil, "", errorf("%s does not apply to bidding_strategy %s.", arg, name)
		}
	}
	value = map[string]any{}
	switch name {
	case "maximize_clicks":
		if a.Has("cpc_bid_ceiling") {
			value["cpcBidCeilingMicros"], err = positiveMicros(a, "cpc_bid_ceiling")
		}
	case "maximize_conversions", "target_cpa":
		if a.Has("target_cpa") || name == "target_cpa" {
			value["targetCpaMicros"], err = positiveMicros(a, "target_cpa")
		}
	case "maximize_conversion_value", "target_roas":
		if a.Has("target_roas") || name == "target_roas" {
			roas := a.Num("target_roas", 0)
			if !(roas > 0) {
				return "", nil, "", UserError("target_roas must be greater than 0.")
			}
			value["targetRoas"] = roas
		}
	}
	return spec.field, value, spec.mask, err
}

// euDeclaration reads contains_eu_political_advertising.
func euDeclaration(a Args, required bool) (string, error) {
	v := a.Str("contains_eu_political_advertising")
	if v == "" && !required {
		return "", nil
	}
	if v == "" {
		return "", errorf("contains_eu_political_advertising is required: %s.", strings.Join(euDeclarations, " or "))
	}
	return v, validateOption("contains_eu_political_advertising", v, euDeclarations...)
}

// dateTimeArg reads an account-time-zone "yyyy-MM-dd HH:mm:ss" argument; a
// bare date gets clock appended.
func dateTimeArg(a Args, key, clock string) (string, error) {
	if !a.Has(key) {
		return "", nil
	}
	v := strings.TrimSpace(a.Str(key))
	if _, err := time.Parse("2006-01-02", v); err == nil {
		v += " " + clock
	}
	if _, err := time.Parse("2006-01-02 15:04:05", v); err != nil {
		return "", errorf("%s must be yyyy-MM-dd or yyyy-MM-dd HH:mm:ss in the account time zone.", key)
	}
	return v, nil
}

func boolOr(a Args, key string, def bool) bool {
	if !a.Has(key) {
		return def
	}
	return a.True(key)
}

// textList reads an array of non-empty, unique strings of at most maxLen
// characters. min 0 makes the argument optional.
func textList(a Args, key string, min, max, maxLen int) ([]string, error) {
	var out []string
	if a.Has(key) {
		items, isList := a[key].([]any)
		if !isList {
			return nil, errorf("%s must be an array of strings.", key)
		}
		seen := map[string]bool{}
		for i, item := range items {
			text, isText := item.(string)
			switch {
			case !isText || strings.TrimSpace(text) == "":
				return nil, errorf("%s[%d] must be a non-empty string.", key, i)
			case maxLen > 0 && utf8.RuneCountInString(text) > maxLen:
				return nil, errorf("%s[%d] is %d characters, the limit is %d.", key, i, utf8.RuneCountInString(text), maxLen)
			case seen[text]:
				return nil, errorf("%s[%d] duplicates an earlier item.", key, i)
			}
			seen[text] = true
			out = append(out, text)
		}
	}
	if len(out) < min || len(out) > max {
		return nil, errorf("%s needs %d-%d items, got %d.", key, min, max, len(out))
	}
	return out, nil
}

// idList reads an optional array of numeric ids.
func idList(a Args, key string) ([]string, error) {
	if !a.Has(key) {
		return nil, nil
	}
	items, isList := a[key].([]any)
	if !isList {
		return nil, errorf("%s must be an array of numeric ids.", key)
	}
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = stringify(item)
		if !idRE.MatchString(out[i]) {
			return nil, errorf("%s[%d] must be a numeric id.", key, i)
		}
	}
	return out, nil
}

// targetingOps adds the geo_target_ids (and, when languages is set, the
// language_ids) of a new campaign as campaign criteria. Search campaigns do not
// accept language criteria.
func targetingOps(a Args, campaign string, languages bool) ([]map[string]any, error) {
	geo, err := idList(a, "geo_target_ids")
	if err != nil {
		return nil, err
	}
	var langs []string
	if languages {
		if langs, err = idList(a, "language_ids"); err != nil {
			return nil, err
		}
	}
	var ops []map[string]any
	for _, id := range geo {
		ops = append(ops, wrapOp("campaignCriterion", createOp(map[string]any{
			"campaign": campaign, "location": map[string]any{"geoTargetConstant": "geoTargetConstants/" + id}})))
	}
	for _, id := range langs {
		ops = append(ops, wrapOp("campaignCriterion", createOp(map[string]any{
			"campaign": campaign, "language": map[string]any{"languageConstant": "languageConstants/" + id}})))
	}
	return ops, nil
}

// newCampaign builds the Campaign shared by Search and Performance Max.
func newCampaign(cid string, a Args, name, channel string) (map[string]any, error) {
	eu, err := euDeclaration(a, true)
	if err != nil {
		return nil, err
	}
	campaign := map[string]any{
		"resourceName":                   tempName(cid, "campaigns", tempCampaign),
		"name":                           name,
		"status":                         "PAUSED",
		"advertisingChannelType":         channel,
		"campaignBudget":                 tempName(cid, "campaignBudgets", tempBudget),
		"containsEuPoliticalAdvertising": eu,
	}
	for key, spec := range map[string][2]string{"start_date_time": {"startDateTime", "00:00:00"}, "end_date_time": {"endDateTime", "23:59:59"}} {
		v, err := dateTimeArg(a, key, spec[1])
		if err != nil {
			return nil, err
		}
		if v != "" {
			campaign[spec[0]] = v
		}
	}
	return campaign, nil
}

// campaignName reads the required name argument.
func campaignName(a Args) (string, error) {
	name := strings.TrimSpace(a.Str("name"))
	if name == "" {
		return "", UserError("name is required.")
	}
	return name, nil
}

// newBudgetOp creates the campaign's own budget from amount (units, guarded).
func (s *Server) newBudgetOp(cid string, a Args, campaign string) (map[string]any, error) {
	micros, err := s.budgetMicros(a)
	if err != nil {
		return nil, err
	}
	delivery := a.StrOr("delivery_method", "STANDARD")
	if err := validateOption("delivery_method", delivery, deliveryMethods...); err != nil {
		return nil, err
	}
	res := budgetResource(a.StrOr("budget_name", campaign+" budget"), micros, delivery, false)
	res["resourceName"] = tempName(cid, "campaignBudgets", tempBudget)
	return wrapOp("campaignBudget", createOp(res)), nil
}

// runBulk sends operations as one atomic googleAds:mutate.
func (s *Server) runBulk(ctx context.Context, cid string, a Args, ops []map[string]any) (string, error) {
	c, err := s.client()
	if err != nil {
		return "", err
	}
	out, err := bulkMutate(ctx, c, cid, ops, mutateOptsFrom(a, false))
	if err != nil {
		return "", err
	}
	return ok(out), nil
}

func createSearchCampaign(ctx context.Context, s *Server, a Args) (string, error) {
	cid, err := s.customerID(a)
	if err != nil {
		return "", err
	}
	name, err := campaignName(a)
	if err != nil {
		return "", err
	}
	campaign, err := newCampaign(cid, a, name, "SEARCH")
	if err != nil {
		return "", err
	}
	field, value, _, err := biddingField(a, "manual_cpc", "maximize_clicks", "maximize_conversions", "target_cpa", "maximize_conversion_value", "target_roas")
	if err != nil {
		return "", err
	}
	campaign[field] = value
	campaign["networkSettings"] = map[string]any{
		"targetGoogleSearch":   true,
		"targetSearchNetwork":  boolOr(a, "target_search_network", true),
		"targetContentNetwork": boolOr(a, "target_content_network", false),
	}
	var ops []map[string]any
	switch budgetID, err := idArg(a, "budget_id"); {
	case err != nil:
		return "", err
	case budgetID != "" && a.Has("amount"):
		return "", UserError("Pass either budget_id or amount, not both.")
	case budgetID != "":
		campaign["campaignBudget"] = resourceName(cid, "campaignBudgets", budgetID)
	default:
		budgetOp, err := s.newBudgetOp(cid, a, name)
		if err != nil {
			return "", err
		}
		ops = append(ops, budgetOp)
	}
	if a.Has("language_ids") {
		return "", UserError("language_ids is not supported for Search campaigns: ads match the language of the ad copy and landing pages.")
	}
	targeting, err := targetingOps(a, campaign["resourceName"].(string), false)
	if err != nil {
		return "", err
	}
	ops = append(ops, wrapOp("campaign", createOp(campaign)))
	ops = append(ops, targeting...)
	return s.runBulk(ctx, cid, a, ops)
}

// assetRef turns an asset id or resource name into a resource name of this account.
func assetRef(cid string, v any) (string, error) {
	ref := stringify(v)
	if idRE.MatchString(ref) {
		return resourceName(cid, "assets", ref), nil
	}
	if id, found := strings.CutPrefix(ref, "customers/"+cid+"/assets/"); found && idRE.MatchString(id) {
		return ref, nil
	}
	return "", errorf("%q is not an asset id or customers/%s/assets/<id>.", ref, cid)
}

// assetList reads an array of existing image assets, min..max items.
func assetList(cid string, a Args, key string, min, max int) ([]string, error) {
	items, _ := a[key].([]any)
	if a.Has(key) && items == nil {
		return nil, errorf("%s must be an array of asset ids.", key)
	}
	if len(items) < min || len(items) > max {
		return nil, errorf("%s needs %d-%d image assets, got %d. Upload images first with upload_image_asset.", key, min, max, len(items))
	}
	out := make([]string, len(items))
	for i, item := range items {
		ref, err := assetRef(cid, item)
		if err != nil {
			return nil, errorf("%s[%d]: %s", key, i, err)
		}
		out[i] = ref
	}
	return out, nil
}

func createPerformanceMaxCampaign(ctx context.Context, s *Server, a Args) (string, error) {
	cid, err := s.customerID(a)
	if err != nil {
		return "", err
	}
	name, err := campaignName(a)
	if err != nil {
		return "", err
	}
	urls, err := textList(a, "final_urls", 1, 10, 2047)
	if err != nil {
		return "", err
	}
	for _, u := range urls {
		if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
			return "", errorf("final_urls must start with http:// or https://: %s", u)
		}
	}
	headlines, err := textList(a, "headlines", 3, 15, 30)
	if err != nil {
		return "", err
	}
	longHeadlines, err := textList(a, "long_headlines", 1, 5, 90)
	if err != nil {
		return "", err
	}
	descriptions, err := textList(a, "descriptions", 2, 5, 90)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(a.Str("business_name")) == "" || utf8.RuneCountInString(a.Str("business_name")) > 25 {
		return "", UserError("business_name is required, at most 25 characters.")
	}
	business := a.Str("business_name")
	images := []struct {
		arg, field string
		min, max   int
	}{
		{"marketing_image_assets", "MARKETING_IMAGE", 1, 20},
		{"square_marketing_image_assets", "SQUARE_MARKETING_IMAGE", 1, 20},
		{"portrait_marketing_image_assets", "PORTRAIT_MARKETING_IMAGE", 0, 20},
	}
	groupAssets := map[string][]string{}
	for _, img := range images {
		if groupAssets[img.field], err = assetList(cid, a, img.arg, img.min, img.max); err != nil {
			return "", err
		}
	}
	logos, err := assetList(cid, a, "logo_assets", 1, 5)
	if err != nil {
		return "", err
	}
	landscape, err := assetList(cid, a, "landscape_logo_assets", 0, 5)
	if err != nil {
		return "", err
	}
	if !a.Has("bidding_strategy") {
		a["bidding_strategy"] = "maximize_conversions"
	}
	field, value, _, err := biddingField(a, "maximize_conversions", "maximize_conversion_value")
	if err != nil {
		return "", err
	}
	campaign, err := newCampaign(cid, a, name, "PERFORMANCE_MAX")
	if err != nil {
		return "", err
	}
	campaign[field] = value
	campaignRef := campaign["resourceName"].(string)
	budgetOp, err := s.newBudgetOp(cid, a, name)
	if err != nil {
		return "", err
	}

	// Text assets are created inline, one per distinct text.
	var assetOps []map[string]any
	textAssets := map[string]string{}
	textAsset := func(text string) string {
		if ref, found := textAssets[text]; found {
			return ref
		}
		ref := tempName(cid, "assets", firstAsset+len(textAssets))
		textAssets[text] = ref
		assetOps = append(assetOps, wrapOp("asset", createOp(map[string]any{"resourceName": ref, "textAsset": map[string]any{"text": text}})))
		return ref
	}
	var campaignAssetOps, groupAssetOps []map[string]any
	linkCampaign := func(asset, fieldType string) {
		campaignAssetOps = append(campaignAssetOps, wrapOp("campaignAsset", createOp(map[string]any{"campaign": campaignRef, "asset": asset, "fieldType": fieldType})))
	}
	groupRef := tempName(cid, "assetGroups", tempAssetGroup)
	linkGroup := func(asset, fieldType string) {
		groupAssetOps = append(groupAssetOps, wrapOp("assetGroupAsset", createOp(map[string]any{"assetGroup": groupRef, "asset": asset, "fieldType": fieldType})))
	}
	linkCampaign(textAsset(business), "BUSINESS_NAME")
	for _, ref := range logos {
		linkCampaign(ref, "LOGO")
	}
	for _, ref := range landscape {
		linkCampaign(ref, "LANDSCAPE_LOGO")
	}
	for _, t := range headlines {
		linkGroup(textAsset(t), "HEADLINE")
	}
	for _, t := range longHeadlines {
		linkGroup(textAsset(t), "LONG_HEADLINE")
	}
	for _, t := range descriptions {
		linkGroup(textAsset(t), "DESCRIPTION")
	}
	for _, img := range images {
		for _, ref := range groupAssets[img.field] {
			linkGroup(ref, img.field)
		}
	}
	group := map[string]any{
		"resourceName": groupRef, "campaign": campaignRef, "status": "PAUSED", "finalUrls": urls,
		"name": a.StrOr("asset_group_name", name+" asset group"),
	}
	targeting, err := targetingOps(a, campaignRef, true)
	if err != nil {
		return "", err
	}
	ops := []map[string]any{budgetOp}
	for _, part := range [][]map[string]any{assetOps, {wrapOp("campaign", createOp(campaign))}, campaignAssetOps, {wrapOp("assetGroup", createOp(group))}, groupAssetOps, targeting} {
		ops = append(ops, part...)
	}
	return s.runBulk(ctx, cid, a, ops)
}

type httpKey struct{}

// WithHTTP marks ctx as belonging to an HTTP transport request, where local
// file uploads are refused.
func WithHTTP(ctx context.Context) context.Context { return context.WithValue(ctx, httpKey{}, true) }

func checkLocalUpload(ctx context.Context) error {
	if ctx.Value(httpKey{}) != nil {
		return UserError("file_path uploads are disabled over HTTP. Run the MCP server over stdio for local file uploads.")
	}
	return nil
}

// maxImageBytes is the Google Ads limit for image assets (5120 KB).
const maxImageBytes = 5120 * 1024

func uploadImageAsset(ctx context.Context, s *Server, a Args) (string, error) {
	path := a.Str("file_path")
	if path == "" {
		return "", UserError("file_path is required.")
	}
	if err := checkLocalUpload(ctx); err != nil {
		return "", err
	}
	cid, err := s.customerID(a)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", UserError("file_path must point to an existing file.")
	}
	if info.Size() > maxImageBytes {
		return "", errorf("The image is %d bytes, the limit is %d (5120 KB).", info.Size(), maxImageBytes)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", UserError("file_path could not be read.")
	}
	switch http.DetectContentType(data) {
	case "image/jpeg", "image/png", "image/gif":
	default:
		return "", UserError("file_path must be a JPEG, PNG or GIF image.")
	}
	asset := map[string]any{
		"name":       a.StrOr("name", filepath.Base(path)),
		"imageAsset": map[string]any{"data": base64.StdEncoding.EncodeToString(data)},
	}
	return s.mutateOne(ctx, cid, a, "assets", createOp(asset))
}

func updateCampaign(ctx context.Context, s *Server, a Args) (string, error) {
	cid, err := s.customerID(a)
	if err != nil {
		return "", err
	}
	id, err := requiredID(a, "campaign_id")
	if err != nil {
		return "", err
	}
	fields, mask := map[string]any{}, []string{}
	set := func(field, path string, value any) {
		fields[field], mask = value, append(mask, path)
	}
	if a.Has("name") {
		name, err := campaignName(a)
		if err != nil {
			return "", err
		}
		set("name", "name", name)
	}
	if a.Has("contains_eu_political_advertising") {
		eu, err := euDeclaration(a, false)
		if err != nil {
			return "", err
		}
		set("containsEuPoliticalAdvertising", "contains_eu_political_advertising", eu)
	}
	for key, spec := range map[string][3]string{
		"start_date_time": {"startDateTime", "start_date_time", "00:00:00"},
		"end_date_time":   {"endDateTime", "end_date_time", "23:59:59"},
	} {
		v, err := dateTimeArg(a, key, spec[2])
		if err != nil {
			return "", err
		}
		if v != "" {
			set(spec[0], spec[1], v)
		}
	}
	network := map[string]any{}
	for key, camel := range map[string]string{"target_search_network": "targetSearchNetwork", "target_content_network": "targetContentNetwork"} {
		if a.Has(key) {
			network[camel] = a.True(key)
			mask = append(mask, "network_settings."+key)
		}
	}
	if len(network) > 0 {
		fields["networkSettings"] = network
	}
	if a.Has("bidding_strategy") {
		field, value, path, err := biddingField(a, "manual_cpc", "maximize_clicks", "maximize_conversions", "target_cpa", "maximize_conversion_value", "target_roas")
		if err != nil {
			return "", err
		}
		set(field, path, value)
	} else {
		for _, arg := range biddingArgs {
			if a.Has(arg) {
				return "", errorf("%s needs bidding_strategy; it replaces the campaign's bidding strategy.", arg)
			}
		}
	}
	if len(mask) == 0 {
		return "", UserError("Nothing to update: pass name, dates, network settings, bidding_strategy or contains_eu_political_advertising.")
	}
	return s.mutateOne(ctx, cid, a, "campaigns", updateOp(resourceName(cid, "campaigns", id), fields, mask...))
}

// entities maps the entity argument to its mutate collection and the id
// arguments that make up its resource name.
var entities = map[string]struct {
	collection string
	ids        []string
}{
	"campaign": {"campaigns", []string{"campaign_id"}},
	"ad_group": {"adGroups", []string{"ad_group_id"}},
	"ad":       {"adGroupAds", []string{"ad_group_id", "ad_id"}},
	"keyword":  {"adGroupCriteria", []string{"ad_group_id", "criterion_id"}},
	"budget":   {"campaignBudgets", []string{"budget_id"}},
}

// entityTarget resolves entity and its id arguments to a mutate collection
// and resource name, e.g. adGroupAds and customers/1/adGroupAds/2~3.
func entityTarget(cid string, a Args, allowed ...string) (collection, name string, err error) {
	entity := a.Str("entity")
	if err = validateOption("entity", entity, allowed...); err != nil {
		return
	}
	spec := entities[entity]
	ids := make([]string, len(spec.ids))
	for i, arg := range spec.ids {
		if ids[i], err = requiredID(a, arg); err != nil {
			return "", "", errorf("%s (needed for entity=%s).", strings.TrimSuffix(err.Error(), "."), entity)
		}
	}
	return spec.collection, resourceName(cid, spec.collection, strings.Join(ids, "~")), nil
}

func setStatus(ctx context.Context, s *Server, a Args) (string, error) {
	cid, err := s.customerID(a)
	if err != nil {
		return "", err
	}
	status := a.Str("status")
	if err := validateOption("status", status, "ENABLED", "PAUSED"); err != nil {
		return "", err
	}
	collection, name, err := entityTarget(cid, a, "campaign", "ad_group", "ad", "keyword")
	if err != nil {
		return "", err
	}
	return s.mutateOne(ctx, cid, a, collection, updateOp(name, map[string]any{"status": status}, "status"))
}

func removeEntity(ctx context.Context, s *Server, a Args) (string, error) {
	cid, err := s.customerID(a)
	if err != nil {
		return "", err
	}
	collection, name, err := entityTarget(cid, a, "campaign", "ad_group", "ad", "keyword", "budget")
	if err != nil {
		return "", err
	}
	return s.mutateOne(ctx, cid, a, collection, removeOp(name))
}

// mutateOne sends one operation to a resource mutate.
func (s *Server) mutateOne(ctx context.Context, cid string, a Args, collection string, op map[string]any) (string, error) {
	c, err := s.client()
	if err != nil {
		return "", err
	}
	out, err := resourceMutate(ctx, c, cid, collection, []map[string]any{op}, mutateOptsFrom(a, false))
	if err != nil {
		return "", err
	}
	return ok(out), nil
}
