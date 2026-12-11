package service

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"gp-sku-price-go/internal/fdfe"
	"gp-sku-price-go/internal/model"
	"gp-sku-price-go/internal/store"
)

type QueryService struct {
	db           *store.DBStore
	cache        *store.CacheQuotaStore
	pool         *fdfe.AccountPool
	client       *fdfe.Client
	fx           *ExchangeRateService
	defaultProxy string
}

func NewQueryService(
	db *store.DBStore,
	cache *store.CacheQuotaStore,
	pool *fdfe.AccountPool,
	client *fdfe.Client,
	fx *ExchangeRateService,
	defaultProxy string,
) *QueryService {
	return &QueryService{
		db:           db,
		cache:        cache,
		pool:         pool,
		client:       client,
		fx:           fx,
		defaultProxy: defaultProxy,
	}
}

type QueryResponse struct {
	PackageName string                 `json:"package_name"`
	ProductType string                 `json:"product_type"`
	Countries   []string               `json:"countries"`
	AppMeta     *fdfe.AppMeta          `json:"app_meta"`
	Results     []model.SkuPriceResult `json:"results"`
}

func (q *QueryService) cacheTTL(ctx context.Context) time.Duration {
	secs := q.db.GetConfigInt(ctx, q.cache, "cache_ttl_seconds", 21600)
	if secs <= 0 {
		secs = 21600
	}
	return time.Duration(secs) * time.Second
}

func (q *QueryService) getCachedAppMeta(ctx context.Context, pkg, cc string) *fdfe.AppMeta {
	if pkg == "" || cc == "" {
		return nil
	}
	key := fmt.Sprintf("gp:appmeta:%s:%s", pkg, strings.ToUpper(cc))
	if raw, ok := q.cache.Get(ctx, key); ok {
		if raw == "null" {
			return nil
		}
		var m fdfe.AppMeta
		if err := json.Unmarshal([]byte(raw), &m); err == nil {
			return &m
		}
	}
	meta := fdfe.FetchAppMeta(pkg, cc, "en", q.defaultProxy)
	if meta != nil {
		if b, err := json.Marshal(meta); err == nil {
			q.cache.Put(ctx, key, string(b), 6*time.Hour)
		}
	} else {
		q.cache.Put(ctx, key, "null", 30*time.Minute)
	}
	return meta
}

func (q *QueryService) ExecuteForUser(
	ctx context.Context,
	userID int64,
	targetPkgs []string,
	skuIDs []string,
	productType string,
	countries []string,
	forceRefresh bool,
	withMeta bool,
) QueryResponse {
	ptype := strings.ToUpper(strings.TrimSpace(productType))
	if ptype == "" {
		ptype = "INAPP"
	}

	type missTask struct {
		pkg      string
		cc       string
		missSkus []string
	}

	var results []model.SkuPriceResult
	var tasks []missTask

	// Pre-warm Play Store country availability concurrently across all (pkg, country) pairs
	type availPair struct{ pkg, cc string }
	var pairs []availPair
	seenPairs := make(map[string]bool)
	for _, pkg := range targetPkgs {
		for _, cc := range countries {
			upperCC := strings.ToUpper(strings.TrimSpace(cc))
			if forceRefresh {
				q.cache.Delete(ctx, q.availCacheKey(pkg, upperCC))
			}
			pk := pkg + "|" + upperCC
			if !seenPairs[pk] {
				seenPairs[pk] = true
				pairs = append(pairs, availPair{pkg: pkg, cc: upperCC})
			}
		}
	}
	if len(pairs) > 1 {
		sem := make(chan struct{}, 6)
		var preWg sync.WaitGroup
		for _, pr := range pairs {
			pair := pr
			preWg.Add(1)
			go func() {
				defer preWg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				_ = q.isCountryAvailable(ctx, pair.pkg, pair.cc)
			}()
		}
		preWg.Wait()
	}

	for _, pkg := range targetPkgs {
		for _, cc := range countries {
			upperCC := strings.ToUpper(strings.TrimSpace(cc))
			if !q.isCountryAvailable(ctx, pkg, upperCC) {
				errMsg := "该应用未在此国家/地区 Google Play 上架"
				for _, sku := range skuIDs {
					e := errMsg
					results = append(results, model.SkuPriceResult{
						PackageName:        pkg,
						SkuID:              sku,
						ProductType:        ptype,
						CountryCode:        upperCC,
						Purchasable:        false,
						SubscriptionPhases: []model.SubscriptionPhase{},
						Source:             "region_unavailable",
						Error:              &e,
					})
				}
				continue
			}
			var miss []string
			for _, sku := range skuIDs {
				if !forceRefresh {
					if cached, ok := q.cache.GetCachedSku(ctx, pkg, sku, ptype, upperCC); ok {
						hit := *cached
						hit.Source = "redis_cache"
						results = append(results, hit)
						continue
					}
				}
				miss = append(miss, sku)
			}
			if len(miss) > 0 {
				tasks = append(tasks, missTask{pkg: pkg, cc: upperCC, missSkus: miss})
			}
		}
	}

	ttl := q.cacheTTL(ctx)

	if len(tasks) > 0 {
		var wg sync.WaitGroup
		var resMu sync.Mutex
		for _, t := range tasks {
			task := t
			wg.Add(1)
			go func() {
				defer wg.Done()
				liveRows := q.fetchCountryLive(task.pkg, task.missSkus, ptype, task.cc)
				resMu.Lock()
				results = append(results, liveRows...)
				resMu.Unlock()

				for _, item := range liveRows {
					q.db.SaveSnapshot(ctx, userID, item)
					if item.Purchasable {
						title := ""
						if item.Title != nil {
							title = *item.Title
						}
						q.db.AutoRecordCatalogIfAbsentName(ctx, item.PackageName, item.SkuID, ptype, title)
						q.cache.CacheSku(ctx, task.pkg, item.SkuID, ptype, task.cc, item, ttl)
					}
				}
			}()
		}
		wg.Wait()
	}

	var appMeta *fdfe.AppMeta
	if withMeta && len(targetPkgs) == 1 && len(countries) > 0 {
		appMeta = q.getCachedAppMeta(ctx, targetPkgs[0], countries[0])
	}

	for i := range results {
		if results[i].Purchasable {
			results[i].CnyPrice = q.fx.ConvertToCny(ctx, results[i].Price, results[i].CurrencyCode)
		} else {
			results[i].CnyPrice = nil
		}
	}

	if len(countries) > 1 && len(results) > 1 {
		sort.SliceStable(results, func(i, j int) bool {
			ca := results[i].CnyPrice
			cb := results[j].CnyPrice
			if ca == nil && cb == nil {
				return false
			}
			if ca == nil {
				return false
			}
			if cb == nil {
				return true
			}
			return *ca < *cb
		})
	}

	if results == nil {
		results = []model.SkuPriceResult{}
	}

	return QueryResponse{
		PackageName: strings.Join(targetPkgs, ", "),
		ProductType: ptype,
		Countries:   countries,
		AppMeta:     appMeta,
		Results:     results,
	}
}

func (q *QueryService) availCacheKey(pkg, cc string) string {
	return fmt.Sprintf("gp:avail:%s:%s", strings.TrimSpace(pkg), fdfe.NormalizeGlCountry(cc))
}

func (q *QueryService) isCountryAvailable(ctx context.Context, pkg, cc string) bool {
	if strings.TrimSpace(pkg) == "" {
		return true
	}
	key := q.availCacheKey(pkg, cc)
	if raw, ok := q.cache.Get(ctx, key); ok {
		return raw != "0"
	}
	avail, definitive := fdfe.CheckAppCountryAvailability(pkg, cc, q.defaultProxy)
	if definitive {
		val := "1"
		if !avail {
			val = "0"
		}
		q.cache.Put(ctx, key, val, 6*time.Hour)
	}
	return avail
}

func (q *QueryService) fetchCountryLive(pkg string, skus []string, ptype, cc string) []model.SkuPriceResult {
	if !q.isCountryAvailable(context.Background(), pkg, cc) {
		errMsg := "该应用未在此国家/地区 Google Play 上架"
		out := make([]model.SkuPriceResult, 0, len(skus))
		for _, sku := range skus {
			e := errMsg
			out = append(out, model.SkuPriceResult{
				PackageName:        pkg,
				SkuID:              sku,
				ProductType:        ptype,
				CountryCode:        cc,
				Purchasable:        false,
				SubscriptionPhases: []model.SubscriptionPhase{},
				Source:             "region_unavailable",
				Error:              &e,
			})
		}
		return out
	}
	candidates := q.pool.GetCandidates(cc)
	if len(candidates) == 0 {
		errMsg := fmt.Sprintf("号码池中暂无 [%s] 国家的可用 Google 账号（未配置或已禁用/熔断）", cc)
		out := make([]model.SkuPriceResult, 0, len(skus))
		for _, sku := range skus {
			e := errMsg
			out = append(out, model.SkuPriceResult{
				PackageName:        pkg,
				SkuID:              sku,
				ProductType:        ptype,
				CountryCode:        cc,
				Purchasable:        false,
				SubscriptionPhases: []model.SubscriptionPhase{},
				Source:             "account_missing",
				Error:              &e,
			})
		}
		return out
	}

	var lastErr error
	for _, acc := range candidates {
		items, err := q.client.QuerySkuDetails(acc, pkg, skus, ptype)
		if err == nil {
			acc.RecordSuccess()
			_ = q.pool.SaveAll()
			return items
		}
		acc.RecordError(err)
		_ = q.pool.SaveAll()
		lastErr = err
	}

	errText := "该国家所有候选 Google 账号均请求失败"
	if lastErr != nil {
		errText = lastErr.Error()
	}
	out := make([]model.SkuPriceResult, 0, len(skus))
	for _, sku := range skus {
		e := errText
		out = append(out, model.SkuPriceResult{
			PackageName:        pkg,
			SkuID:              sku,
			ProductType:        ptype,
			CountryCode:        cc,
			Purchasable:        false,
			SubscriptionPhases: []model.SubscriptionPhase{},
			Source:             "fdfe_error",
			Error:              &e,
		})
	}
	return out
}
