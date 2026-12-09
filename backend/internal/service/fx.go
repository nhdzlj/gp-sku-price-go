package service

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"gp-sku-price-go/internal/store"
)

const (
	fxCacheKey = "gp:fx:cny_rates"
	fxApiURL   = "https://open.er-api.com/v6/latest/CNY"
)

// Complete ISO 4217 fallback rates (166 currencies): 1 CNY = X <currency>
var fallbackRatesPerCNY = map[string]float64{
	"AED": 0.549369, "AFN": 9.960644, "ALL": 12.35789, "AMD": 53.809071, "ANG": 0.267766,
	"AOA": 143.85, "ARS": 242.198751, "AUD": 0.227809, "AWG": 0.267766, "AZN": 0.254428,
	"BAM": 0.269577, "BBD": 0.29918, "BDT": 18.655859, "BGN": 0.269577, "BHD": 0.056246,
	"BIF": 450.454429, "BMD": 0.14959, "BND": 0.193439, "BOB": 1.807276, "BRL": 0.85237,
	"BSD": 0.14959, "BTN": 13.905692, "BWP": 2.249414, "BYN": 0.456381, "BZD": 0.29918,
	"CAD": 0.213299, "CDF": 343.701291, "CHF": 0.12801, "CLF": 0.003894, "CLP": 153.902256,
	"CNH": 0.999309, "CNY": 1, "COP": 524.959674, "CRC": 66.240134, "CUP": 3.590161,
	"CVE": 15.19809, "CZK": 3.369272, "DJF": 26.58529, "DKK": 1.029426, "DOP": 9.192329,
	"DZD": 20.735637, "EGP": 8.074342, "ERN": 2.24385, "ETB": 24.176317, "EUR": 0.137833,
	"FJD": 0.345735, "FKP": 0.11514, "FOK": 1.029425, "GBP": 0.11514, "GEL": 0.38735,
	"GGP": 0.11514, "GHS": 1.796393, "GIP": 0.11514, "GMD": 11.190772, "GNF": 1325.63668,
	"GTQ": 1.145242, "GYD": 31.293212, "HKD": 1.171477, "HNL": 4.02328, "HRK": 1.038498,
	"HTG": 19.625458, "HUF": 50.712511, "IDR": 2754.820937, "ILS": 0.49204, "IMP": 0.11514,
	"INR": 13.905692, "IQD": 226.874496, "IRR": 279224.475018, "ISK": 18.893361, "JEP": 0.11514,
	"JMD": 23.677399, "JOD": 0.106059, "JPY": 24.044229, "KES": 19.52, "KGS": 13.083569,
	"KHR": 609.756098, "KID": 0.227809, "KMF": 67.809099, "KRW": 196.734212, "KWD": 0.04729,
	"KYD": 0.124658, "KZT": 68.965517, "LAK": 3356.273759, "LBP": 13388.307749, "LKR": 49.9222,
	"LRD": 24.475883, "LSL": 2.602303, "LYD": 0.973067, "MAD": 1.51982, "MDL": 2.775585,
	"MGA": 690.975356, "MKD": 8.473143, "MMK": 314.470994, "MNT": 542.299349, "MOP": 1.206615,
	"MRU": 6.051868, "MUR": 7.157514, "MVR": 2.310503, "MWK": 261.089611, "MXN": 2.962085,
	"MYR": 0.623092, "MZN": 9.5345, "NAD": 2.602303, "NGN": 204.084904, "NIO": 5.504027,
	"NOK": 1.478804, "NPR": 22.249107, "NZD": 0.277478, "OMR": 0.057517, "PAB": 0.14959,
	"PEN": 0.519308, "PGK": 0.676062, "PHP": 9.606148, "PKR": 41.426737, "PLN": 0.608495,
	"PYG": 944.445293, "QAR": 0.544508, "RON": 0.737844, "RSD": 16.224021, "RUB": 12.484395,
	"RWF": 221.655234, "SAR": 0.560963, "SBD": 1.20841, "SCR": 2.110088, "SDG": 67.244995,
	"SEK": 1.548005, "SGD": 0.193441, "SHP": 0.11514, "SLE": 3.438405, "SLL": 3438.391519,
	"SOS": 85.549353, "SRD": 5.587397, "SSP": 905.193316, "STN": 3.376894, "SYP": 18.211307,
	"SZL": 2.602303, "THB": 5.06147, "TJS": 1.392124, "TMT": 0.523569, "TND": 0.460075,
	"TOP": 0.362098, "TRY": 7.633588, "TTD": 1.010442, "TVD": 0.227809, "TWD": 4.948046,
	"TZS": 401.783363, "UAH": 6.73533, "UGX": 612.16666, "USD": 0.149591, "UYU": 6.163969,
	"UZS": 1802.307616, "VES": 140.450696, "VND": 3906.25, "VUV": 18.333556, "WST": 0.421132,
	"XAF": 90.412132, "XCD": 0.403893, "XCG": 0.267766, "XDR": 0.11188, "XOF": 90.412132,
	"XPF": 16.447817, "YER": 35.398281, "ZAR": 2.602306, "ZMW": 3.181674, "ZWG": 3.973021,
	"ZWL": 3.973037,
}

type ExchangeRateService struct {
	cache        *store.CacheQuotaStore
	directClient *http.Client
	proxyClient  *http.Client
	mu           sync.RWMutex
	memRates     map[string]float64
	memExpiry    time.Time
}

func NewExchangeRateService(cache *store.CacheQuotaStore, defaultProxy string) *ExchangeRateService {
	direct := &http.Client{
		Transport: &http.Transport{Proxy: nil},
		Timeout:   4 * time.Second,
	}
	var proxied *http.Client
	if strings.TrimSpace(defaultProxy) != "" {
		if u, err := url.Parse(strings.TrimSpace(defaultProxy)); err == nil {
			proxied = &http.Client{
				Transport: &http.Transport{Proxy: http.ProxyURL(u)},
				Timeout:   4 * time.Second,
			}
		}
	}
	return &ExchangeRateService{
		cache:        cache,
		directClient: direct,
		proxyClient:  proxied,
	}
}

func fetchRatesFromClient(ctx context.Context, client *http.Client) (map[string]float64, bool) {
	if client == nil {
		return nil, false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fxApiURL, nil)
	if err != nil {
		return nil, false
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; GpSkuPriceChecker/1.0)")
	resp, err := client.Do(req)
	if err != nil {
		return nil, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, false
	}
	var body struct {
		Rates map[string]float64 `json:"rates"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil || len(body.Rates) == 0 {
		return nil, false
	}
	return body.Rates, true
}

func (s *ExchangeRateService) GetRatesPerCNY(ctx context.Context) map[string]float64 {
	s.mu.RLock()
	if s.memRates != nil && time.Now().Before(s.memExpiry) {
		r := s.memRates
		s.mu.RUnlock()
		return r
	}
	s.mu.RUnlock()

	if raw, ok := s.cache.Get(ctx, fxCacheKey); ok {
		var parsed map[string]float64
		if err := json.Unmarshal([]byte(raw), &parsed); err == nil && len(parsed) > 0 {
			merged := make(map[string]float64, len(fallbackRatesPerCNY))
			for k, v := range fallbackRatesPerCNY {
				merged[k] = v
			}
			for k, v := range parsed {
				if v > 0 {
					merged[strings.ToUpper(k)] = v
				}
			}
			s.mu.Lock()
			s.memRates = merged
			s.memExpiry = time.Now().Add(10 * time.Minute)
			s.mu.Unlock()
			return merged
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.memRates != nil && time.Now().Before(s.memExpiry) {
		return s.memRates
	}

	merged := make(map[string]float64, len(fallbackRatesPerCNY))
	for k, v := range fallbackRatesPerCNY {
		merged[k] = v
	}

	rates, ok := fetchRatesFromClient(ctx, s.directClient)
	if !ok {
		rates, ok = fetchRatesFromClient(ctx, s.proxyClient)
	}
	if ok {
		for k, v := range rates {
			if v > 0 {
				merged[strings.ToUpper(k)] = v
			}
		}
		if b, err := json.Marshal(merged); err == nil {
			s.cache.Put(ctx, fxCacheKey, string(b), 6*time.Hour)
		}
		s.memRates = merged
		s.memExpiry = time.Now().Add(10 * time.Minute)
		return merged
	}

	s.memRates = merged
	s.memExpiry = time.Now().Add(5 * time.Minute)
	return merged
}

func (s *ExchangeRateService) ConvertToCny(ctx context.Context, rawPrice *float64, currencyCode *string) *float64 {
	if rawPrice == nil || currencyCode == nil || strings.TrimSpace(*currencyCode) == "" {
		return nil
	}
	cur := strings.ToUpper(strings.TrimSpace(*currencyCode))
	if cur == "CNY" {
		v := math.Round(*rawPrice*100) / 100
		return &v
	}
	rate, ok := s.GetRatesPerCNY(ctx)[cur]
	if !ok || rate <= 0 {
		return nil
	}
	v := math.Round((*rawPrice/rate)*100) / 100
	return &v
}
