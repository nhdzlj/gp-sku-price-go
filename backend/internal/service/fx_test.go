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
}
