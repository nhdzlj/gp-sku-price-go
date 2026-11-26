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

var fallbackRatesPerCNY = map[string]float64{
	"CNY": 1.0,
	"USD": 0.138, "EUR": 0.130, "GBP": 0.109, "JPY": 21.3, "KRW": 192.0,
	"UAH": 5.70, "IQD": 180.8, "DZD": 18.6, "TRY": 4.76, "BRL": 0.80,
	"PHP": 8.10, "IDR": 2180.0, "VND": 3500.0, "THB": 4.78, "MYR": 0.615,
	"SGD": 0.185, "TWD": 4.48, "HKD": 1.073, "MOP": 1.105, "INR": 11.65,
	"PKR": 38.5, "BDT": 16.5, "LKR": 40.5, "CAD": 0.193, "AUD": 0.212,
	"NZD": 0.233, "MXN": 2.80, "ARS": 138.0, "CLP": 134.0, "COP": 605.0,
	"CRC": 70.5, "PEN": 0.52, "RUB": 13.8, "KZT": 69.0, "GEL": 0.375,
	"SAR": 0.518, "AED": 0.507, "QAR": 0.503, "KWD": 0.0425, "BHD": 0.052,
	"OMR": 0.053, "JOD": 0.098, "ILS": 0.51, "EGP": 6.80, "MAD": 1.38,
	"TND": 0.43, "NGN": 228.0, "KES": 17.8, "GHS": 2.15, "XOF": 85.0,
	"ZAR": 2.49, "PLN": 0.565, "CZK": 3.28, "HUF": 53.0, "RON": 0.645,
	"BGN": 0.254, "CHF": 0.122, "SEK": 1.50, "NOK": 1.52, "DKK": 0.97,
	"MMK": 290.0, "KHR": 560.0,
}

type ExchangeRateService struct {
	cache      *store.CacheQuotaStore
	httpClient *http.Client
	mu         sync.RWMutex
	memRates   map[string]float64
	memExpiry  time.Time
}

func NewExchangeRateService(cache *store.CacheQuotaStore, defaultProxy string) *ExchangeRateService {
	tr := &http.Transport{}
	if defaultProxy != "" {
		if u, err := url.Parse(defaultProxy); err == nil {
			tr.Proxy = http.ProxyURL(u)
		}
	}
	return &ExchangeRateService{
		cache:      cache,
		httpClient: &http.Client{Transport: tr, Timeout: 4 * time.Second},
	}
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
			s.mu.Lock()
			s.memRates = parsed
			s.memExpiry = time.Now().Add(10 * time.Minute)
			s.mu.Unlock()
			return parsed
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

	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, fxApiURL, nil)
	resp, err := s.httpClient.Do(req)
	if err == nil {
		defer resp.Body.Close()
		var body struct {
			Rates map[string]float64 `json:"rates"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err == nil && len(body.Rates) > 0 {
			for k, v := range body.Rates {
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
