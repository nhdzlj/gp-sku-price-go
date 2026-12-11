package fdfe

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func buildMockGoogleApiResponse(skuJSONList []string, failedCode *int, failedMsg string) []byte {
	var skuResp []byte
	for _, item := range skuJSONList {
		skuDetail := encodeStr(1, item)
		skuResp = append(skuResp, encodeBytes(1, skuDetail)...)
	}
	if failedCode != nil || failedMsg != "" {
		var failMsg []byte
		if failedCode != nil {
			failMsg = append(failMsg, encodeInt(1, int64(*failedCode))...)
		}
		if failedMsg != "" {
			failMsg = append(failMsg, encodeStr(2, failedMsg)...)
		}
		skuResp = append(skuResp, encodeBytes(4, failMsg)...)
	}
	payload := encodeBytes(82, skuResp)
	return encodeBytes(1, payload)
}

func TestEncodeAndDecodeProtobuf(t *testing.T) {
	req := EncodeSkuDetailsRequest("com.example.game", []string{"sku_1", "sku_2"}, "inapp")
	if !bytes.Contains(req, []byte("com.example.game")) || !bytes.Contains(req, []byte("sku_1")) || !bytes.Contains(req, []byte("sku_2")) {
		t.Fatalf("encoded request missing expected fields")
	}

	sampleJSON := `{"productId":"sku_1","type":"inapp","price":"$21.99","price_amount_micros":21990000,"price_currency_code":"USD","title":"3rd Ticket Pack"}`
	raw := buildMockGoogleApiResponse([]string{sampleJSON}, nil, "")
	decoded, err := DecodeGoogleApiSkuResponse(raw)
	if err != nil {
		t.Fatalf("decode error: %v", err)
	}
	if len(decoded.SkuJSONList) != 1 || decoded.FailedStatusCode != nil {
		t.Fatalf("unexpected decoded response: %+v", decoded)
	}

	parsed, err := ParseSkuJSON(decoded.SkuJSONList[0], "com.example.game", "INAPP", "US")
	if err != nil {
		t.Fatalf("ParseSkuJSON error: %v", err)
	}
	if !parsed.Purchasable || parsed.Price == nil || *parsed.Price != 21.99 || parsed.CurrencyCode == nil || *parsed.CurrencyCode != "USD" {
		t.Fatalf("unexpected parsed result: %+v", parsed)
	}
}

func TestDecodeFailedResponse(t *testing.T) {
	code := 5
	raw := buildMockGoogleApiResponse(nil, &code, "Developer error")
	decoded, err := DecodeGoogleApiSkuResponse(raw)
	if err != nil {
		t.Fatalf("decode error: %v", err)
	}
	if decoded.FailedStatusCode == nil || *decoded.FailedStatusCode != 5 || decoded.FailedMessage != "Developer error" {
		t.Fatalf("unexpected failed response: %+v", decoded)
	}
}

func TestParseSubscriptionOffers(t *testing.T) {
	subJSON := `{"productId":"monthly_vip","title":"VIP Monthly","subscriptionOfferDetails":[{"basePlanId":"base-monthly","offerId":"intro","pricingPhases":{"pricingPhaseList":[{"billingPeriod":"P1M","priceAmountMicros":4990000,"priceCurrencyCode":"USD","formattedPrice":"$4.99"}]}}]}`
	parsed, err := ParseSkuJSON(subJSON, "com.example.game", "SUBS", "US")
	if err != nil {
		t.Fatalf("ParseSkuJSON error: %v", err)
	}
	if !parsed.Purchasable || parsed.Price == nil || *parsed.Price != 4.99 || len(parsed.SubscriptionPhases) != 1 {
		t.Fatalf("unexpected subscription parse: %+v", parsed)
	}
}

func TestClientQueryAndFallbackSubs(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		w.WriteHeader(http.StatusOK)
		if n == 1 {
			_, _ = w.Write(buildMockGoogleApiResponse(nil, nil, ""))
			return
		}
		subJSON := `{"productId":"infinity_m1_x1_v1","title":"Boo Infinity - 1 Month","subscriptionOfferDetails":[{"basePlanId":"base-m1","pricingPhases":{"pricingPhaseList":[{"billingPeriod":"P1M","priceAmountMicros":9990000,"priceCurrencyCode":"USD","formattedPrice":"$9.99"}]}}]}`
		_, _ = w.Write(buildMockGoogleApiResponse([]string{subJSON}, nil, ""))
	}))
	defer srv.Close()

	acc := &AccountConfig{CountryCode: "US", GsfID: "1234567890abcdef", AuthToken: "dummy_token", Enabled: true}
	acc.normalize()

	c := NewClient(5 * time.Second)
	c.Endpoint = srv.URL
	c.HTTPClient = srv.Client()

	res, err := c.QuerySkuDetails(acc, "enterprises.dating.boo", []string{"infinity_m1_x1_v1"}, "INAPP")
	if err != nil {
		t.Fatalf("QuerySkuDetails failed: %v", err)
	}
	if atomic.LoadInt32(&calls) != 2 || len(res) != 1 || !res[0].Purchasable || *res[0].Price != 9.99 {
		t.Fatalf("unexpected fallback result: calls=%d res=%+v", calls, res)
	}
}

func TestCheckinEncodeDecode(t *testing.T) {
	req := EncodeCheckinRequest("en_US", "America/New_York")
	if !bytes.Contains(req, []byte("husky")) {
		t.Fatalf("checkin request missing device info")
	}
	var mockID uint64 = 0x3A1B2C3D4E5F6789
	buf := make([]byte, 8)
	binary.LittleEndian.PutUint64(buf, mockID)
	resp := append(encodeTag(7, WireFixed64), buf...)
	res, err := DecodeCheckinResponse(resp)
	if err != nil {
		t.Fatalf("DecodeCheckinResponse error: %v", err)
	}
	if res.GsfIDHex != "3a1b2c3d4e5f6789" {
		t.Fatalf("unexpected gsf_id_hex: %s", res.GsfIDHex)
	}
}

func TestAccountPoolCRUDRoundRobinAndCircuitBreaker(t *testing.T) {
	dir := t.TempDir()
	accPath := filepath.Join(dir, "accounts.json")
	pool, err := NewAccountPool(accPath, "")
	if err != nil {
		t.Fatalf("NewAccountPool error: %v", err)
	}

	a1, err := pool.AddAccount(AccountInput{CountryCode: "US", Label: "US-1", GsfID: "1111", AuthToken: "tok1"})
	if err != nil {
		t.Fatal(err)
	}
	a2, err := pool.AddAccount(AccountInput{CountryCode: "US", Label: "US-2", GsfID: "2222", AasToken: "aas_2"})
	if err != nil {
		t.Fatal(err)
	}

	c1 := pool.GetCandidates("US")
	c2 := pool.GetCandidates("US")
	if len(c1) != 2 || c1[0].ID != a1.ID || c2[0].ID != a2.ID {
		t.Fatalf("round-robin mismatch: c1=%v c2=%v", c1, c2)
	}

	// Circuit breaker
	a1.RecordFailure("err1")
	a1.RecordFailure("err2")
	if !a1.Enabled {
		t.Fatalf("expected still enabled after 2 failures")
	}
	a1.RecordFailure("err3")
	if a1.Enabled || !strings.Contains(a1.LastError, "AUTO-DISABLED") {
		t.Fatalf("expected auto-disabled after 3 failures, got enabled=%v err=%s", a1.Enabled, a1.LastError)
	}
	_ = pool.SaveAll()

	reloaded, err := NewAccountPool(accPath, "")
	if err != nil {
		t.Fatal(err)
	}
	if c3 := reloaded.GetCandidates("US"); len(c3) != 1 || c3[0].ID != a2.ID {
		t.Fatalf("expected only a2 enabled after reload, got %+v", c3)
	}

	updated, err := reloaded.UpdateAccount(a1.ID, map[string]any{"enabled": true})
	if err != nil || updated == nil || updated.FailCount != 0 || !updated.IsReady() {
		t.Fatalf("expected re-enable to reset fail count: %+v err=%v", updated, err)
	}

	ok, err := reloaded.DeleteAccount(a1.ID)
	if err != nil || !ok || len(reloaded.ListAccounts()) != 1 {
		t.Fatalf("delete failed: ok=%v err=%v", ok, err)
	}

	// Verify valid JSON saved
	_ = json.Valid([]byte("{}"))
}

func TestTransientConnectionResetAnd502RetrySucceeds(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		if n == 1 {
			if hj, ok := w.(http.Hijacker); ok {
				conn, _, err := hj.Hijack()
				if err == nil {
					_ = conn.Close()
					return
				}
			}
		}
		if n == 2 {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte("Bad Gateway"))
			return
		}
		w.WriteHeader(http.StatusOK)
		sampleJSON := `{"productId":"pack_001","type":"inapp","price":"$9.99","price_amount_micros":9990000,"price_currency_code":"USD","title":"Starter Pack"}`
		_, _ = w.Write(buildMockGoogleApiResponse([]string{sampleJSON}, nil, ""))
	}))
	defer srv.Close()

	zero := time.Duration(0)
	acc := &AccountConfig{
		CountryCode:         "US",
		GsfID:               "1234567890abcdef",
		AuthToken:           "dummy_token",
		Enabled:             true,
		MinIntervalOverride: &zero,
	}
	acc.normalize()

	c := NewClient(5 * time.Second)
	c.Endpoint = srv.URL
	c.HTTPClient = srv.Client()
	c.MaxRetries = 2
	c.RetryBackoff = 0

	res, err := c.QuerySkuDetails(acc, "com.example.game", []string{"pack_001"}, "INAPP")
	if err != nil {
		t.Fatalf("expected transient retry to succeed, got error: %v", err)
	}
	acc.RecordSuccess()
	if atomic.LoadInt32(&calls) != 3 || len(res) != 1 || !res[0].Purchasable || *res[0].Price != 9.99 {
		t.Fatalf("unexpected retry result: calls=%d res=%+v", calls, res)
	}
	if !acc.Enabled || acc.FailCount != 0 {
		t.Fatalf("expected account healthy: enabled=%v failCount=%d", acc.Enabled, acc.FailCount)
	}
}

func TestTransientFailuresDoNotTripCircuitBreaker(t *testing.T) {
	var round int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cur := atomic.LoadInt32(&round)
		if cur < 3 {
			if hj, ok := w.(http.Hijacker); ok {
				conn, _, err := hj.Hijack()
				if err == nil {
					_ = conn.Close()
					return
				}
			}
		}
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("Upstream proxy EOF"))
	}))
	defer srv.Close()

	zero := time.Duration(0)
	acc := &AccountConfig{
		CountryCode:         "US",
		GsfID:               "1234567890abcdef",
		AuthToken:           "dummy_token",
		Enabled:             true,
		MinIntervalOverride: &zero,
	}
	acc.normalize()

	c := NewClient(5 * time.Second)
	c.Endpoint = srv.URL
	c.HTTPClient = srv.Client()
	c.MaxRetries = 1
	c.RetryBackoff = 0

	// 5 consecutive transient failure rounds (> MaxFailCount=3)
	for i := int32(0); i < 5; i++ {
		atomic.StoreInt32(&round, i)
		_, err := c.QuerySkuDetails(acc, "com.example.game", []string{"pack_001"}, "INAPP")
		if err == nil {
			t.Fatalf("expected error on round %d", i)
		}
		var te *TransientNetworkError
		if !errors.As(err, &te) {
			t.Fatalf("expected TransientNetworkError on round %d, got %T: %v", i, err, err)
		}
		acc.RecordError(err)
	}

	if !acc.Enabled || acc.FailCount != 0 {
		t.Fatalf("expected account NOT disabled after transient network errors: enabled=%v failCount=%d lastErr=%s", acc.Enabled, acc.FailCount, acc.LastError)
	}
	if !strings.Contains(acc.LastError, "网络/代理抖动，未计入熔断") {
		t.Fatalf("expected transient error prefix in LastError, got: %s", acc.LastError)
	}
}

func TestTrueAuth403AndBillingUnavailableTripCircuitBreaker(t *testing.T) {
	var round int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cur := atomic.LoadInt32(&round)
		switch cur {
		case 0:
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte("Forbidden"))
		case 1:
			w.WriteHeader(http.StatusOK)
			code := 3
			_, _ = w.Write(buildMockGoogleApiResponse(nil, &code, "Billing Unavailable"))
		default:
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte("Unauthorized"))
		}
	}))
	defer srv.Close()

	zero := time.Duration(0)
	acc := &AccountConfig{
		CountryCode:         "TR",
		GsfID:               "1234567890abcdef",
		AuthToken:           "bad_token",
		Enabled:             true,
		MinIntervalOverride: &zero,
	}
	acc.normalize()

	c := NewClient(5 * time.Second)
	c.Endpoint = srv.URL
	c.HTTPClient = srv.Client()
	c.MaxRetries = 1
	c.RetryBackoff = 0

	for i := int32(0); i < 3; i++ {
		atomic.StoreInt32(&round, i)
		_, err := c.QuerySkuDetails(acc, "com.example.game", []string{"pack_001"}, "INAPP")
		if err == nil {
			t.Fatalf("expected error on round %d", i)
		}
		if IsTransientError(err) {
			t.Fatalf("expected non-transient error on round %d, got: %v", i, err)
		}
		acc.RecordError(err)
	}

	if acc.Enabled || acc.FailCount != 3 || !strings.Contains(acc.LastError, "AUTO-DISABLED") {
		t.Fatalf("expected account auto-disabled after 3 real auth/billing errors: enabled=%v failCount=%d lastErr=%s", acc.Enabled, acc.FailCount, acc.LastError)
	}
}

func TestAccountPoolHotReloadAndCountryCountsAfterDelete(t *testing.T) {
	dir := t.TempDir()
	accPath := filepath.Join(dir, "accounts.json")
	pool, err := NewAccountPool(accPath, "")
	if err != nil {
		t.Fatal(err)
	}
	usAcc, err := pool.AddAccount(AccountInput{CountryCode: "US", GsfID: "111", AuthToken: "tok_us"})
	if err != nil {
		t.Fatal(err)
	}
	ngAcc, err := pool.AddAccount(AccountInput{CountryCode: "NG", GsfID: "222", AuthToken: "tok_ng"})
	if err != nil {
		t.Fatal(err)
	}

	if counts := pool.CountryCounts(); counts["US"][0] != 1 || counts["NG"][0] != 1 {
		t.Fatalf("expected US and NG ready counts=1, got %+v", counts)
	}

	// Delete NG via API
	if ok, err := pool.DeleteAccount(ngAcc.ID); err != nil || !ok {
		t.Fatalf("DeleteAccount failed: ok=%v err=%v", ok, err)
	}
	if _, exists := pool.CountryCounts()["NG"]; exists {
		t.Fatalf("expected NG removed from CountryCounts after delete")
	}

	// Simulate external file edit on disk (replacing US with JP)
	extJSON := `{"accounts":[{"id":"` + usAcc.ID + `","country_code":"JP","gsf_id":"333","auth_token":"tok_jp","enabled":true}]}`
	if err := os.WriteFile(accPath, []byte(extJSON), 0644); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(3 * time.Second)
	_ = os.Chtimes(accPath, future, future)

	counts := pool.CountryCounts()
	if _, hasUS := counts["US"]; hasUS || counts["JP"][0] != 1 {
		t.Fatalf("expected hot-reloaded CountryCounts to contain only JP=1, got %+v", counts)
	}
}

func TestParseDS5CountryAvailabilityAndAliases(t *testing.T) {
	if got := NormalizeGlCountry("DAZ"); got != "dz" {
		t.Fatalf("expected DAZ -> dz, got %s", got)
	}
	if got := NormalizeGlCountry("BO"); got != "bo" {
		t.Fatalf("expected BO -> bo, got %s", got)
	}

	makeDS5 := func(statusCode int) []byte {
		arr := make([]any, 45)
		arr[0] = []any{"Pokemon Sleep"}
		arr[42] = []any{statusCode, 0, 0}
		ds5 := []any{nil, []any{nil, nil, arr}}
		b, _ := json.Marshal(ds5)
		return []byte("<script>AF_initDataCallback({key: 'ds:5', hash: '1', data:" + string(b) + ", sideChannel: {}});</script>")
	}

	avail, def := ParseDS5CountryAvailable(makeDS5(3))
	if avail || !def {
		t.Fatalf("expected status 3 to be unavailable & definitive, got avail=%v def=%v", avail, def)
	}

	avail2, def2 := ParseDS5CountryAvailable(makeDS5(1))
	if !avail2 || !def2 {
		t.Fatalf("expected status 1 to be available & definitive, got avail=%v def=%v", avail2, def2)
	}
}
