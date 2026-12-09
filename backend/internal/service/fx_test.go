package service

import (
	"context"
	"testing"

	"gp-sku-price-go/internal/store"
)

func TestExchangeRateFallbackAndConvert(t *testing.T) {
	cache := store.NewCacheQuotaStore("memory", "", "")
	// Pre-populate Redis/memory cache so no external network call occurs in unit tests.
	cache.Put(context.Background(), fxCacheKey, `{"CNY":1,"USD":0.138,"GBP":0.109}`, 60000000000)

	fx := NewExchangeRateService(cache, "")
	price := 21.99
	usd := "USD"
	cny := fx.ConvertToCny(context.Background(), &price, &usd)
	if cny == nil || *cny < 150 || *cny > 170 {
		t.Fatalf("unexpected CNY conversion: %v", cny)
	}

	// Verify currencies not in partial cache (like TZS and BOB) still convert via merged 166-currency fallback
	tzsPrice := 5500.0
	tzs := "TZS"
	tzsCny := fx.ConvertToCny(context.Background(), &tzsPrice, &tzs)
	if tzsCny == nil || *tzsCny <= 0 {
		t.Fatalf("expected valid CNY conversion for 5500 TZS, got %v", tzsCny)
	}

	bobPrice := 100.0
	bob := "BOB"
	bobCny := fx.ConvertToCny(context.Background(), &bobPrice, &bob)
	if bobCny == nil || *bobCny <= 0 {
		t.Fatalf("expected valid CNY conversion for 100 BOB, got %v", bobCny)
	}
}
