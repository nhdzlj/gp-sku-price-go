package handler

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"gp-sku-price-go/internal/fdfe"
	"gp-sku-price-go/internal/model"
	"gp-sku-price-go/internal/security"
	"gp-sku-price-go/internal/service"
	"gp-sku-price-go/internal/store"
)

type QueryHandler struct {
	db      *store.DBStore
	cache   *store.CacheQuotaStore
	pool    *fdfe.AccountPool
	query   *service.QueryService
	batch   *service.BatchService
}

func NewQueryHandler(
	db *store.DBStore,
	cache *store.CacheQuotaStore,
	pool *fdfe.AccountPool,
	query *service.QueryService,
	batch *service.BatchService,
) *QueryHandler {
	return &QueryHandler{db: db, cache: cache, pool: pool, query: query, batch: batch}
}

func parseStrList(raw any) []string {
	var out []string
	switch v := raw.(type) {
	case []any:
		for _, item := range v {
			s := strings.TrimSpace(fmt.Sprint(item))
			if s != "" {
				out = append(out, s)
			}
		}
	case []string:
		for _, item := range v {
			s := strings.TrimSpace(item)
			if s != "" {
				out = append(out, s)
			}
		}
	case string:
		for _, part := range strings.Split(v, ",") {
			s := strings.TrimSpace(part)
			if s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

func firstNonEmpty(body map[string]any, keys ...string) any {
	for _, k := range keys {
		if v, ok := body[k]; ok && v != nil {
			if s, isStr := v.(string); isStr && strings.TrimSpace(s) == "" {
				continue
			}
			return v
		}
	}
	return nil
}

func toBoolVal(raw any) bool {
	if raw == nil {
		return false
	}
	switch v := raw.(type) {
	case bool:
		return v
	case string:
		return strings.EqualFold(strings.TrimSpace(v), "true") || strings.TrimSpace(v) == "1"
	case float64:
		return v != 0
	default:
		return false
	}
}

func (h *QueryHandler) QuerySku(c *gin.Context) {
	p := security.CurrentPrincipal(c)
	var body map[string]any
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数错误"})
		return
	}

	pkg := strings.TrimSpace(fmt.Sprint(firstNonEmpty(body, "package_name", "packageName")))
	if pkg == "<nil>" {
		pkg = ""
	}
	skuIDs := parseStrList(firstNonEmpty(body, "sku_ids", "skuIds", "sku_id", "skuId"))
	ptypeRaw := firstNonEmpty(body, "product_type", "productType")
	ptype := "INAPP"
	if ptypeRaw != nil {
		if s := strings.ToUpper(strings.TrimSpace(fmt.Sprint(ptypeRaw))); s != "" {
			ptype = s
		}
	}
	countriesRaw := parseStrList(firstNonEmpty(body, "countries", "country_code", "countryCode"))
	countries := make([]string, 0, len(countriesRaw))
	for _, cc := range countriesRaw {
		countries = append(countries, strings.ToUpper(cc))
	}
	if len(countries) == 0 {
		countries = []string{"US"}
	}

	forceRefresh := toBoolVal(firstNonEmpty(body, "force_refresh", "forceRefresh"))
	if forceRefresh && !p.PermSet["sku:query:force"] {
		forceRefresh = false
	}

	if len(skuIDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请至少填写一个 SKU ID"})
		return
	}

	allowed := strings.TrimSpace(p.User.AllowedCountries)
	if allowed != "" && allowed != "*" {
		allowedSet := make(map[string]bool)
		for _, part := range strings.Split(strings.ToUpper(allowed), ",") {
			if s := strings.TrimSpace(part); s != "" {
				allowedSet[s] = true
			}
		}
		for _, cc := range countries {
			if !allowedSet[strings.ToUpper(cc)] {
				c.JSON(http.StatusForbidden, gin.H{"error": "当前账号无权查询国家: " + cc})
				return
			}
		}
	}

	ctx := c.Request.Context()
	needCount := len(skuIDs) * len(countries)
	used := h.cache.GetUsedQuotaToday(ctx, p.User.ID)
	if used+needCount > p.User.DailyQuota {
		c.JSON(http.StatusTooManyRequests, gin.H{
			"error": fmt.Sprintf("今日查价配额已用尽 (%d/%d)", used, p.User.DailyQuota),
		})
		return
	}

	var targetPkgs []string
	if pkg == "" {
		seen := make(map[string]bool)
		for _, sku := range skuIDs {
			pkgs, _ := h.db.FindPackagesBySkuID(ctx, sku)
			for _, fp := range pkgs {
				if !seen[fp] {
					seen[fp] = true
					targetPkgs = append(targetPkgs, fp)
				}
			}
		}
		if len(targetPkgs) == 0 {
			c.JSON(http.StatusBadRequest, gin.H{
				"error": "未填写 Package Name，且常用库中未记录该 SKU 映射，首次查询请填写包名",
			})
			return
		}
	} else {
		targetPkgs = []string{pkg}
	}

	resp := h.query.ExecuteForUser(ctx, p.User.ID, targetPkgs, skuIDs, ptype, countries, forceRefresh, true)
	h.cache.IncrementQuotaToday(ctx, p.User.ID, needCount)
	c.JSON(http.StatusOK, resp)
}

func (h *QueryHandler) CreateBatchTask(c *gin.Context) {
	p := security.CurrentPrincipal(c)
	var body struct {
		TaskName string                   `json:"taskName"`
		Items    []service.BatchItemInput `json:"items"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || len(body.Items) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "任务列表不能为空"})
		return
	}
	taskName := strings.TrimSpace(body.TaskName)
	if taskName == "" {
		taskName = "批量查价任务"
	}
	task, err := h.db.CreateBatchTask(c.Request.Context(), p.User.ID, taskName, len(body.Items))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建批量任务失败"})
		return
	}
	h.batch.RunBatchAsync(task.ID, p.User.ID, body.Items)
	c.JSON(http.StatusOK, task)
}

func (h *QueryHandler) ListBatchTasks(c *gin.Context) {
	p := security.CurrentPrincipal(c)
	var uid *int64
	if !p.GlobalDataScope {
		id := p.User.ID
		uid = &id
	}
	list, err := h.db.ListBatchTasks(c.Request.Context(), uid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取批量任务失败"})
		return
	}
	c.JSON(http.StatusOK, list)
}

func (h *QueryHandler) History(c *gin.Context) {
	p := security.CurrentPrincipal(c)
	page, _ := strconv.Atoi(c.DefaultQuery("page", "0"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "20"))
	var uid *int64
	if !p.GlobalDataScope {
		id := p.User.ID
		uid = &id
	}
	res, err := h.db.ListSnapshots(c.Request.Context(), uid, page, size)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取历史快照失败"})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *QueryHandler) CompareHistory(c *gin.Context) {
	pkg := strings.TrimSpace(c.Query("packageName"))
	sku := strings.TrimSpace(c.Query("skuId"))
	list, err := h.db.CompareSnapshots(c.Request.Context(), pkg, sku)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取对比数据失败"})
		return
	}
	c.JSON(http.StatusOK, list)
}

func (h *QueryHandler) ListCatalog(c *gin.Context) {
	list, err := h.db.ListCatalog(c.Request.Context(), c.Query("q"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取常用库失败"})
		return
	}
	c.JSON(http.StatusOK, list)
}

func parseOptionalInt64(raw any) *int64 {
	if raw == nil {
		return nil
	}
	s := strings.TrimSpace(fmt.Sprint(raw))
	if s == "" || strings.EqualFold(s, "null") || s == "<nil>" {
		return nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n <= 0 {
		return nil
	}
	return &n
}

func (h *QueryHandler) SaveOrUpdateCatalog(c *gin.Context) {
	var body map[string]any
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	pkg := strings.TrimSpace(fmt.Sprint(firstNonEmpty(body, "packageName", "package_name")))
	if pkg == "<nil>" {
		pkg = ""
	}
	sku := strings.TrimSpace(fmt.Sprint(firstNonEmpty(body, "skuId", "sku_id")))
	if sku == "" || sku == "<nil>" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "SKU ID 不能为空"})
		return
	}
	ptype := "INAPP"
	if v := firstNonEmpty(body, "productType", "product_type"); v != nil {
		if s := strings.ToUpper(strings.TrimSpace(fmt.Sprint(v))); s != "" {
			ptype = s
		}
	}
	var skuName, appTitle string
	if v := firstNonEmpty(body, "skuName", "sku_name"); v != nil {
		skuName = strings.TrimSpace(fmt.Sprint(v))
	}
	if v := firstNonEmpty(body, "appTitle", "app_title"); v != nil {
		appTitle = strings.TrimSpace(fmt.Sprint(v))
	}

	_, hasGameID := body["gameId"]
	if !hasGameID {
		_, hasGameID = body["game_id"]
	}
	gameID := parseOptionalInt64(firstNonEmpty(body, "gameId", "game_id"))
	ctx := c.Request.Context()
	if pkg == "" && gameID != nil {
		if g, err := h.db.GetGame(ctx, *gameID); err == nil {
			pkg = strings.TrimSpace(g.PackageName)
		}
	}

	var id int64
	if idPtr := parseOptionalInt64(body["id"]); idPtr != nil {
		id = *idPtr
	}
	saved, err := h.db.UpsertCatalog(ctx, model.SkuCatalog{
		ID:          id,
		PackageName: pkg,
		SkuID:       sku,
		ProductType: ptype,
		SkuName:     skuName,
		AppTitle:    appTitle,
		GameID:      gameID,
	}, hasGameID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存失败: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, saved)
}

func (h *QueryHandler) UpdateCatalog(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效 ID"})
		return
	}
	ctx := c.Request.Context()
	existing, err := h.db.GetCatalogByID(ctx, id)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	var body map[string]any
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	if v, ok := body["packageName"]; ok {
		if v == nil {
			existing.PackageName = ""
		} else {
			existing.PackageName = strings.TrimSpace(fmt.Sprint(v))
		}
	}
	if v, ok := body["skuId"]; ok {
		s := strings.TrimSpace(fmt.Sprint(v))
		if s == "" || v == nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "SKU ID 不能为空"})
			return
		}
		existing.SkuID = s
	}
	if v, ok := body["productType"]; ok && v != nil {
		if s := strings.ToUpper(strings.TrimSpace(fmt.Sprint(v))); s != "" {
			existing.ProductType = s
		}
	}
	if v, ok := body["skuName"]; ok {
		if v == nil {
			existing.SkuName = ""
		} else {
			existing.SkuName = strings.TrimSpace(fmt.Sprint(v))
		}
	}
	if v, ok := body["appTitle"]; ok {
		if v == nil {
			existing.AppTitle = ""
		} else {
			existing.AppTitle = strings.TrimSpace(fmt.Sprint(v))
		}
	}
	_, hasGameID := body["gameId"]
	if !hasGameID {
		_, hasGameID = body["game_id"]
	}
	if hasGameID {
		existing.GameID = parseOptionalInt64(firstNonEmpty(body, "gameId", "game_id"))
	}
	if strings.TrimSpace(existing.PackageName) == "" && existing.GameID != nil {
		if g, err := h.db.GetGame(ctx, *existing.GameID); err == nil && strings.TrimSpace(g.PackageName) != "" {
			existing.PackageName = strings.TrimSpace(g.PackageName)
		}
	}
	saved, err := h.db.UpsertCatalog(ctx, *existing, true)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新失败: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, saved)
}

func (h *QueryHandler) DeleteCatalog(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	ok, err := h.db.DeleteCatalog(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if !ok {
		c.Status(http.StatusNotFound)
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": id})
}

func (h *QueryHandler) ListGames(c *gin.Context) {
	list, err := h.db.ListGames(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取游戏列表失败"})
		return
	}
	c.JSON(http.StatusOK, list)
}

func (h *QueryHandler) CreateGame(c *gin.Context) {
	var body map[string]any
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	name := strings.TrimSpace(fmt.Sprint(firstNonEmpty(body, "gameName", "game_name")))
	if name == "" || name == "<nil>" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "游戏名称不能为空"})
		return
	}
	ctx := c.Request.Context()
	if dup, _ := h.db.ExistsGameName(ctx, name, 0); dup {
		c.JSON(http.StatusBadRequest, gin.H{"error": "游戏名称已存在"})
		return
	}
	pkg := ""
	if v := firstNonEmpty(body, "packageName", "package_name"); v != nil {
		pkg = strings.TrimSpace(fmt.Sprint(v))
	}
	sortOrder := 0
	if n, ok := body["sortOrder"].(float64); ok {
		sortOrder = int(n)
	}
	g, err := h.db.CreateGame(ctx, name, pkg, sortOrder)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, g)
}

func (h *QueryHandler) UpdateGame(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	ctx := c.Request.Context()
	if _, err := h.db.GetGame(ctx, id); err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	var body map[string]any
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	var namePtr, pkgPtr *string
	var sortPtr *int
	if _, ok := body["gameName"]; ok || body["game_name"] != nil {
		name := strings.TrimSpace(fmt.Sprint(firstNonEmpty(body, "gameName", "game_name")))
		if name == "" || name == "<nil>" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "游戏名称不能为空"})
			return
		}
		if dup, _ := h.db.ExistsGameName(ctx, name, id); dup {
			c.JSON(http.StatusBadRequest, gin.H{"error": "游戏名称已存在"})
			return
		}
		namePtr = &name
	}
	if v, ok := body["packageName"]; ok {
		s := ""
		if v != nil {
			s = strings.TrimSpace(fmt.Sprint(v))
		}
		pkgPtr = &s
	} else if v, ok := body["package_name"]; ok {
		s := ""
		if v != nil {
			s = strings.TrimSpace(fmt.Sprint(v))
		}
		pkgPtr = &s
	}
	if n, ok := body["sortOrder"].(float64); ok {
		v := int(n)
		sortPtr = &v
	}
	g, err := h.db.UpdateGame(ctx, id, namePtr, pkgPtr, sortPtr)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, g)
}

func (h *QueryHandler) DeleteGame(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	ok, err := h.db.DeleteGame(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if !ok {
		c.Status(http.StatusNotFound)
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": id})
}

func (h *QueryHandler) AvailableCountries(c *gin.Context) {
	p := security.CurrentPrincipal(c)
	counts := h.pool.CountryCounts()

	// Fallback/union with MySQL gp_account_pool if pool has no entry for a country
	if dbAccs, err := h.db.ListGpAccountsDB(c.Request.Context()); err == nil {
		for _, a := range dbAccs {
			cc := strings.ToUpper(strings.TrimSpace(a.CountryCode))
			if cc == "" {
				continue
			}
			arr := counts[cc]
			if arr[1] == 0 {
				arr[1]++
				if a.Enabled == 1 {
					arr[0]++
				}
				counts[cc] = arr
			}
		}
	}

	var allowedSet map[string]bool
	allowed := strings.TrimSpace(p.User.AllowedCountries)
	if allowed != "" && allowed != "*" {
		allowedSet = make(map[string]bool)
		for _, part := range strings.Split(strings.ToUpper(allowed), ",") {
			if s := strings.TrimSpace(part); s != "" {
				allowedSet[s] = true
			}
		}
	}

	keys := make([]string, 0, len(counts))
	for cc := range counts {
		keys = append(keys, cc)
	}
	sort.Strings(keys)

	out := make([]fdfe.CountryCount, 0, len(keys))
	for _, cc := range keys {
		arr := counts[cc]
		if arr[0] <= 0 {
			continue
		}
		if allowedSet != nil && !allowedSet[cc] {
			continue
		}
		out = append(out, fdfe.CountryCount{
			CountryCode:  cc,
			EnabledCount: arr[0],
			TotalCount:   arr[1],
		})
	}
	c.JSON(http.StatusOK, out)
}
