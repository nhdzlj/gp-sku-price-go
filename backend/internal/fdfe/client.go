package fdfe

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"gp-sku-price-go/internal/model"
)

const (
	URLSkuDetails = "https://play-fe.googleapis.com/fdfe/skuDetails"

	DefaultPhenotype = "H4sIAAAAAAAAAOOKcXb0DQ4oNzCoKNV1c0zMsywL9PVwqvBPcsr2TykJ8HUv9gx1La6I9Dcw" +
		"9k7xTYtIMnasSopIq0g0SI8IdwxwDbfIygxw8U-PdPR1THML1DXNS_L0yffOinRxtLWVYgAAjtXkomAAAAA"
	DefaultEncodedTargets = "CAEaSuMFBdCPgQYJxAIED+cBfS+6AVYBIQojDSI3hAEODGxYvQGMAhRMWQEVWxniBQSSAjycAuESkgrgBeAfgCv4KI8VgxHqGNxrRbkI"
)

// Client queries Google Play FDFE skuDetails endpoint directly.
type Client struct {
	Timeout      time.Duration
	Endpoint     string // allows test override; defaults to URLSkuDetails
	HTTPClient   *http.Client
	MaxRetries   int
	RetryBackoff time.Duration
}

func NewClient(timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	return &Client{
		Timeout:      timeout,
		Endpoint:     URLSkuDetails,
		MaxRetries:   2,
		RetryBackoff: 400 * time.Millisecond,
	}
}

func (c *Client) endpoint() string {
	if c.Endpoint != "" {
		return c.Endpoint
	}
	return URLSkuDetails
}

func (c *Client) buildHeaders(acc *AccountConfig, token string) http.Header {
	acc.mu.Lock()
	tokenType := acc.TokenType
	gsfID := acc.GsfID
	lang := acc.AcceptLanguage
	acc.mu.Unlock()

	authHeader := "GoogleLogin auth=" + token
	if strings.EqualFold(tokenType, "bearer") || tokenType == "" {
		authHeader = "Bearer " + token
	}
	h := make(http.Header)
	h.Set("Authorization", authHeader)
	h.Set("User-Agent", DefaultUA)
	h.Set("X-DFE-Device-Id", gsfID)
	h.Set("Accept-Language", lang)
	h.Set("X-Limit-Ad-Tracking-Enabled", "true")
	h.Set("X-DFE-Network-Type", "4")
	h.Set("X-DFE-Client-Id", "am-google")
	h.Set("X-DFE-Phenotype", DefaultPhenotype)
	h.Set("X-DFE-Encoded-Targets", DefaultEncodedTargets)
	h.Set("X-DFE-Request-Params", "timeoutMs=4000")
	h.Set("X-Ad-Id", "00000000-0000-0000-0000-000000000000")
	h.Set("Content-Type", "application/x-protobuf")
	h.Set("Connection", "Keep-Alive")
	return h
}

func (c *Client) doPost(acc *AccountConfig, payload []byte, token string) (int, []byte, error) {
	acc.mu.Lock()
	proxy := acc.Proxy
	defProxy := acc.DefaultProxy
	acc.mu.Unlock()

	hc := c.HTTPClient
	if hc == nil {
		hc = httpClientForProxy(proxy, defProxy, c.Timeout)
	}
	headers := c.buildHeaders(acc, token)
	return doRequestWithRetry(
		hc,
		func() (*http.Request, error) {
			req, err := http.NewRequest(http.MethodPost, c.endpoint(), bytes.NewReader(payload))
			if err != nil {
				return nil, err
			}
			req.Header = headers.Clone()
			return req, nil
		},
		c.MaxRetries,
		c.RetryBackoff,
		"Google Play",
	)
}

func (c *Client) postSkuDetails(
	acc *AccountConfig,
	token string,
	packageName string,
	skuIDs []string,
	ptype string,
) (int, []byte, string, error) {
	payload := EncodeSkuDetailsRequest(packageName, skuIDs, ptype)
	code, body, err := c.doPost(acc, payload, token)
	if err != nil {
		return 0, nil, token, err
	}
	acc.mu.Lock()
	hasAAS := acc.AasToken != ""
	acc.mu.Unlock()
	if code == http.StatusUnauthorized && hasAAS {
		newTok, err := acc.RefreshFromAAS(c.Timeout)
		if err != nil {
			return code, body, token, err
		}
		token = newTok
		code, body, err = c.doPost(acc, payload, token)
		if err != nil {
			return 0, nil, token, err
		}
	}
	if code == http.StatusUnauthorized || code == http.StatusForbidden {
		preview := string(body)
		if len(preview) > 200 {
			preview = preview[:200]
		}
		return code, body, token, fmt.Errorf("账号认证或权限错误 (HTTP %d): %s", code, preview)
	}
	return code, body, token, nil
}

func ParseSkuJSON(rawJSON, packageName, requestedType, countryCode string) (model.SkuPriceResult, error) {
	var data map[string]any
	if err := json.Unmarshal([]byte(rawJSON), &data); err != nil {
		return model.SkuPriceResult{}, err
	}

	skuID, _ := data["productId"].(string)
	var titlePtr, descPtr *string
	if t, ok := data["title"].(string); ok && t != "" {
		titlePtr = &t
	}
	if d, ok := data["description"].(string); ok && d != "" {
		descPtr = &d
	}

	var microsPtr *int64
	var currencyPtr, formattedPtr *string

	if v, ok := anyToInt64(data["price_amount_micros"]); ok {
		microsPtr = &v
	}
	if cur, ok := data["price_currency_code"].(string); ok && cur != "" {
		currencyPtr = &cur
	}
	if f, ok := data["price"].(string); ok && f != "" {
		formattedPtr = &f
	}

	if oneTime, ok := data["oneTimePurchaseOfferDetails"].(map[string]any); ok {
		if v, ok := anyToInt64(oneTime["priceAmountMicros"]); ok {
			microsPtr = &v
		}
		if cur, ok := oneTime["priceCurrencyCode"].(string); ok && cur != "" {
			currencyPtr = &cur
		}
		if f, ok := oneTime["formattedPrice"].(string); ok && f != "" {
			formattedPtr = &f
		}
	}

	phases := make([]model.SubscriptionPhase, 0)
	if subOffers, ok := data["subscriptionOfferDetails"].([]any); ok {
		for _, rawOffer := range subOffers {
			offer, ok := rawOffer.(map[string]any)
			if !ok {
				continue
			}
			offerID, _ := offer["offerId"].(string)
			basePlanID, _ := offer["basePlanId"].(string)
			ppObj, _ := offer["pricingPhases"].(map[string]any)
			phaseList, _ := ppObj["pricingPhaseList"].([]any)
			for _, rawP := range phaseList {
				p, ok := rawP.(map[string]any)
				if !ok {
					continue
				}
				var pMicrosPtr *int64
				var pPricePtr *float64
				if mv, ok := anyToInt64(p["priceAmountMicros"]); ok {
					pMicrosPtr = &mv
					pv := float64(mv) / 1_000_000.0
					pPricePtr = &pv
				}
				bp, _ := p["billingPeriod"].(string)
				cur, _ := p["priceCurrencyCode"].(string)
				fp, _ := p["formattedPrice"].(string)
				phases = append(phases, model.SubscriptionPhase{
					OfferID:           offerID,
					BasePlanID:        basePlanID,
					BillingPeriod:     bp,
					Price:             pPricePtr,
					PriceAmountMicros: pMicrosPtr,
					CurrencyCode:      cur,
					FormattedPrice:    fp,
				})
			}
		}
		if len(phases) > 0 && microsPtr == nil {
			microsPtr = phases[0].PriceAmountMicros
			if phases[0].CurrencyCode != "" {
				c := phases[0].CurrencyCode
				currencyPtr = &c
			}
			if phases[0].FormattedPrice != "" {
				f := phases[0].FormattedPrice
				formattedPtr = &f
			}
		}
	}

	var pricePtr *float64
	if microsPtr != nil {
		pv := float64(*microsPtr) / 1_000_000.0
		pricePtr = &pv
	}

	return model.SkuPriceResult{
		PackageName:        packageName,
		SkuID:              skuID,
		ProductType:        strings.ToUpper(requestedType),
		CountryCode:        strings.ToUpper(countryCode),
		Purchasable:        pricePtr != nil || len(phases) > 0,
		Price:              pricePtr,
		PriceAmountMicros:  microsPtr,
		CurrencyCode:       currencyPtr,
		FormattedPrice:     formattedPtr,
		Title:              titlePtr,
		Description:        descPtr,
		SubscriptionPhases: phases,
		Source:             "fdfe_live",
	}, nil
}

func (c *Client) QuerySkuDetails(
	acc *AccountConfig,
	packageName string,
	skuIDs []string,
	productType string,
) ([]model.SkuPriceResult, error) {
	if !acc.IsReady() {
		return nil, fmt.Errorf("[%s] 国家的账号已禁用或缺少令牌", acc.CountryCode)
	}
	acc.ThrottleWait()
	if _, err := acc.EnsureGsfID(c.Timeout); err != nil {
		return nil, err
	}
	token, err := acc.EnsureAuthToken(c.Timeout)
	if err != nil {
		return nil, err
	}

	upperType := strings.ToUpper(strings.TrimSpace(productType))
	if upperType == "" {
		upperType = "INAPP"
	}
	ptype := "inapp"
	if upperType == "SUBS" {
		ptype = "subs"
	}

	code, body, token, err := c.postSkuDetails(acc, token, packageName, skuIDs, ptype)
	if err != nil {
		return nil, err
	}
	if code != http.StatusOK {
		preview := string(body)
		if len(preview) > 200 {
			preview = preview[:200]
		}
		errStr := fmt.Sprintf("HTTP %d: %s", code, preview)
		out := make([]model.SkuPriceResult, 0, len(skuIDs))
		for _, sku := range skuIDs {
			e := errStr
			out = append(out, model.SkuPriceResult{
				PackageName:        packageName,
				SkuID:              sku,
				ProductType:        upperType,
				CountryCode:        strings.ToUpper(acc.CountryCode),
				Purchasable:        false,
				SubscriptionPhases: []model.SubscriptionPhase{},
				Source:             "fdfe_live",
				Error:              &e,
			})
		}
		return out, nil
	}

	decoded, err := DecodeGoogleApiSkuResponse(body)
	if err != nil {
		return nil, err
	}
	if decoded.FailedStatusCode != nil || decoded.DisplayErrorMessage != "" {
		errMsg := decoded.FailedMessage
		if errMsg == "" {
			errMsg = decoded.DisplayErrorMessage
		}
		if errMsg == "" && decoded.FailedStatusCode != nil {
			errMsg = fmt.Sprintf("FailedResponse status=%d", *decoded.FailedStatusCode)
		}
		if (decoded.FailedStatusCode != nil && (*decoded.FailedStatusCode == 3 || *decoded.FailedStatusCode == 8)) ||
			strings.Contains(strings.ToLower(errMsg), "billing unavailable") {
			return nil, fmt.Errorf("Google Play 计费不可用 (%s)，请检查该账号地区/风控状态", errMsg)
		}
		out := make([]model.SkuPriceResult, 0, len(skuIDs))
		for _, sku := range skuIDs {
			e := errMsg
			out = append(out, model.SkuPriceResult{
				PackageName:        packageName,
				SkuID:              sku,
				ProductType:        upperType,
				CountryCode:        strings.ToUpper(acc.CountryCode),
				Purchasable:        false,
				SubscriptionPhases: []model.SubscriptionPhase{},
				Source:             "fdfe_live",
				Error:              &e,
			})
		}
		return out, nil
	}

	parsedByID := make(map[string]model.SkuPriceResult, len(skuIDs))
	for _, js := range decoded.SkuJSONList {
		if p, err := ParseSkuJSON(js, packageName, upperType, acc.CountryCode); err == nil && p.SkuID != "" {
			parsedByID[p.SkuID] = p
		}
	}

	var missing []string
	for _, sku := range skuIDs {
		if _, ok := parsedByID[sku]; !ok {
			missing = append(missing, sku)
		}
	}
	if len(missing) > 0 {
		altPtype := "subs"
		if ptype == "subs" {
			altPtype = "inapp"
		}
		altCode, altBody, _, altErr := c.postSkuDetails(acc, token, packageName, missing, altPtype)
		if altErr == nil && altCode == http.StatusOK {
			if altDecoded, err := DecodeGoogleApiSkuResponse(altBody); err == nil {
				if altDecoded.FailedStatusCode == nil && altDecoded.DisplayErrorMessage == "" {
					for _, js := range altDecoded.SkuJSONList {
						if p, err := ParseSkuJSON(js, packageName, upperType, acc.CountryCode); err == nil && p.SkuID != "" {
							parsedByID[p.SkuID] = p
						}
					}
				}
			}
		}
	}

	results := make([]model.SkuPriceResult, 0, len(skuIDs))
	for _, sku := range skuIDs {
		if p, ok := parsedByID[sku]; ok {
			results = append(results, p)
		} else {
			errMsg := "Google Play 未返回该 SKU（请核对 SKU ID 是否正确，或该商品在当前国家未上架）"
			results = append(results, model.SkuPriceResult{
				PackageName:        packageName,
				SkuID:              sku,
				ProductType:        upperType,
				CountryCode:        strings.ToUpper(acc.CountryCode),
				Purchasable:        false,
				SubscriptionPhases: []model.SubscriptionPhase{},
				Source:             "fdfe_live",
				Error:              &errMsg,
			})
		}
	}
	return results, nil
}

func anyToInt64(v any) (int64, bool) {
	switch x := v.(type) {
	case float64:
		return int64(x), true
	case int64:
		return x, true
	case int:
		return int64(x), true
	case string:
		if n, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64); err == nil {
			return n, true
		}
	}
	return 0, false
}
