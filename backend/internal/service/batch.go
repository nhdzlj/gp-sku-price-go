package service

import (
	"context"
	"encoding/json"
	"strings"

	"gp-sku-price-go/internal/model"
	"gp-sku-price-go/internal/store"
)

type BatchItemInput struct {
	PackageName string `json:"package_name"`
	SkuID       string `json:"sku_id"`
	ProductType string `json:"product_type"`
	CountryCode string `json:"country_code"`
}

type BatchService struct {
	db    *store.DBStore
	cache *store.CacheQuotaStore
	query *QueryService
}

func NewBatchService(db *store.DBStore, cache *store.CacheQuotaStore, query *QueryService) *BatchService {
	return &BatchService{db: db, cache: cache, query: query}
}

func (b *BatchService) RunBatchAsync(taskID, userID int64, items []BatchItemInput) {
	go func() {
		ctx := context.Background()
		b.db.UpdateBatchTask(ctx, taskID, "RUNNING", 0, 0, "")

		allRows := make([]model.SkuPriceResult, 0, len(items))
		okCount := 0
		failCount := 0

		for _, row := range items {
			pkg := strings.TrimSpace(row.PackageName)
			sku := strings.TrimSpace(row.SkuID)
			ptype := strings.ToUpper(strings.TrimSpace(row.ProductType))
			if ptype == "" {
				ptype = "INAPP"
			}
			cc := strings.ToUpper(strings.TrimSpace(row.CountryCode))
			if cc == "" {
				cc = "US"
			}
			if pkg == "" || sku == "" {
				failCount++
				continue
			}

			var resultRow model.SkuPriceResult
			if cached, ok := b.cache.GetCachedSku(ctx, pkg, sku, ptype, cc); ok {
				resultRow = *cached
				resultRow.Source = "redis_cache"
			} else {
				liveRows := b.query.fetchCountryLive(pkg, []string{sku}, ptype, cc)
				if len(liveRows) > 0 {
					resultRow = liveRows[0]
					if resultRow.Purchasable {
						b.cache.CacheSku(ctx, pkg, sku, ptype, cc, resultRow, b.query.cacheTTL(ctx))
					}
				} else {
					errMsg := "采集结果为空"
					resultRow = model.SkuPriceResult{
						PackageName: pkg, SkuID: sku, ProductType: ptype, CountryCode: cc,
						Purchasable: false, Source: "worker_error", Error: &errMsg,
					}
				}
			}

			allRows = append(allRows, resultRow)
			if resultRow.Purchasable {
				okCount++
			} else {
				failCount++
			}
			b.db.SaveSnapshot(ctx, userID, resultRow)
		}

		resBytes, _ := json.Marshal(allRows)
		b.db.UpdateBatchTask(ctx, taskID, "DONE", okCount, failCount, string(resBytes))
	}()
}
