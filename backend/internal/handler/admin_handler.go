package handler

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"

	"gp-sku-price-go/internal/fdfe"
	"gp-sku-price-go/internal/model"
	"gp-sku-price-go/internal/security"
	"gp-sku-price-go/internal/store"
)

type AdminHandler struct {
	db    *store.DBStore
	cache *store.CacheQuotaStore
	pool  *fdfe.AccountPool
}

func NewAdminHandler(db *store.DBStore, cache *store.CacheQuotaStore, pool *fdfe.AccountPool) *AdminHandler {
	return &AdminHandler{db: db, cache: cache, pool: pool}
}

func (h *AdminHandler) Dashboard(c *gin.Context) {
	stats, err := h.db.DashboardStats(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if h.pool != nil {
		stats["enabledGpAccounts"] = h.pool.ReadyCount()
	}
	c.JSON(http.StatusOK, stats)
}

func (h *AdminHandler) syncPoolToDB(c *gin.Context) {
	if h.pool == nil || h.db == nil {
		return
	}
	snaps := h.pool.ExportStorageSnapshot()
	rows := make([]model.GpAccountPool, 0, len(snaps))
	for _, s := range snaps {
		enabled := 0
		if s.Enabled {
			enabled = 1
		}
		rows = append(rows, model.GpAccountPool{
			CountryCode:    s.CountryCode,
			Label:          s.Label,
			Email:          s.Email,
			GsfID:          s.GsfID,
			AuthTokenEnc:   s.AuthToken,
			AasTokenEnc:    s.AasToken,
			AcceptLanguage: s.AcceptLanguage,
			Enabled:        enabled,
			FailCount:      s.FailCount,
			LastError:      s.LastError,
		})
	}
	_ = h.db.ReplaceGpAccountsDB(c.Request.Context(), rows)
}

func (h *AdminHandler) ListUsers(c *gin.Context) {
	users, err := h.db.ListUsers(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, users)
}

func (h *AdminHandler) CreateUser(c *gin.Context) {
	p := security.CurrentPrincipal(c)
	var body map[string]any
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	username := strings.TrimSpace(fmt.Sprint(body["username"]))
	if username == "" || username == "<nil>" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "用户名无效"})
		return
	}
	ctx := c.Request.Context()
	if exists, _ := h.db.ExistsUsername(ctx, username); exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "用户名无效或已存在"})
		return
	}
	password := "123456"
	if v, ok := body["password"]; ok && strings.TrimSpace(fmt.Sprint(v)) != "" {
		password = fmt.Sprint(v)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "密码加密失败"})
		return
	}
	email := ""
	if v, ok := body["email"]; ok && v != nil {
		email = strings.TrimSpace(fmt.Sprint(v))
	}
	nickname := username
	if v, ok := body["nickname"]; ok && v != nil && strings.TrimSpace(fmt.Sprint(v)) != "" {
		nickname = strings.TrimSpace(fmt.Sprint(v))
	}
	dailyQuota := 100
	if v, ok := body["dailyQuota"]; ok && v != nil {
		if q, err := strconv.Atoi(fmt.Sprint(v)); err == nil && q > 0 {
			dailyQuota = q
		}
	}
	allowedCountries := "*"
	if v, ok := body["allowedCountries"]; ok && v != nil && strings.TrimSpace(fmt.Sprint(v)) != "" {
		allowedCountries = strings.TrimSpace(fmt.Sprint(v))
	}
	roleCode := "user"
	if v, ok := body["roleCode"]; ok && v != nil && strings.TrimSpace(fmt.Sprint(v)) != "" {
		roleCode = strings.TrimSpace(fmt.Sprint(v))
	}

	uid, err := h.db.CreateUser(ctx, username, email, nickname, string(hash), dailyQuota, allowedCountries, roleCode)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	actorID := p.User.ID
	h.db.RecordAudit(ctx, &actorID, p.User.Username, "CREATE_USER", username, "新增使用者", c.ClientIP())
	c.JSON(http.StatusOK, gin.H{"id": uid})
}

func (h *AdminHandler) UpdateUser(c *gin.Context) {
	p := security.CurrentPrincipal(c)
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	var body map[string]any
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	ctx := c.Request.Context()
	targetUsername, err := h.db.UpdateUserFields(ctx, id, body)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	h.cache.InvalidateAllPrincipals()
	actorID := p.User.ID
	h.db.RecordAudit(ctx, &actorID, p.User.Username, "UPDATE_USER", targetUsername, "更新用户信息", c.ClientIP())
	c.JSON(http.StatusOK, gin.H{"message": "已更新"})
}

func (h *AdminHandler) ListRoles(c *gin.Context) {
	roles, err := h.db.ListRoles(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, roles)
}

func (h *AdminHandler) ListMenus(c *gin.Context) {
	menus, err := h.db.ListMenus(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, menus)
}

func (h *AdminHandler) CreateRole(c *gin.Context) {
	var r model.SysRole
	if err := c.ShouldBindJSON(&r); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	created, err := h.db.CreateRole(c.Request.Context(), r)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, created)
}

func (h *AdminHandler) AssignRoleMenus(c *gin.Context) {
	p := security.CurrentPrincipal(c)
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	var body struct {
		MenuIDs []int64 `json:"menuIds"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	ctx := c.Request.Context()
	roleCode, err := h.db.AssignRoleMenus(ctx, id, body.MenuIDs)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	h.cache.InvalidateAllPrincipals()
	actorID := p.User.ID
	h.db.RecordAudit(ctx, &actorID, p.User.Username, "ASSIGN_ROLE_MENU", roleCode, "更新角色权限", c.ClientIP())
	c.JSON(http.StatusOK, gin.H{"message": "权限已更新"})
}

func (h *AdminHandler) ListGpAccounts(c *gin.Context) {
	live := h.pool.ListAccounts()
	out := make([]gin.H, 0, len(live))
	for _, a := range live {
		enabledInt := 0
		if a.Enabled {
			enabledInt = 1
		}
		out = append(out, gin.H{
			"id":              a.ID,
			"countryCode":     a.CountryCode,
			"label":           a.Label,
			"email":           a.Email,
			"gsfId":           a.GsfID,
			"hasAuthToken":    a.HasAuthToken,
			"hasAasToken":     a.HasAasToken,
			"authTokenMasked": a.AuthTokenMasked,
			"aasTokenMasked":  a.AasTokenMasked,
			"acceptLanguage":  a.AcceptLanguage,
			"proxy":           a.Proxy,
			"enabled":         enabledInt,
			"ready":           a.Ready,
			"failCount":       a.FailCount,
			"lastError":       a.LastError,
		})
	}
	c.JSON(http.StatusOK, out)
}

func (h *AdminHandler) AddGpAccount(c *gin.Context) {
	var body map[string]any
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	cc := strings.ToUpper(strings.TrimSpace(fmt.Sprint(firstNonEmpty(body, "countryCode", "country_code"))))
	if cc == "" || cc == "<nil>" {
		cc = "US"
	}
	label, _ := firstNonEmpty(body, "label").(string)
	email, _ := firstNonEmpty(body, "email").(string)
	gsfID, _ := firstNonEmpty(body, "gsfId", "gsf_id").(string)
	authTok, _ := firstNonEmpty(body, "authToken", "auth_token").(string)
	aasTok, _ := firstNonEmpty(body, "aasToken", "aas_token").(string)
	lang, _ := firstNonEmpty(body, "acceptLanguage", "accept_language").(string)
	if lang == "" {
		lang = "en-US"
	}
	proxy, _ := firstNonEmpty(body, "proxy").(string)

	if strings.TrimSpace(authTok) == "" && strings.TrimSpace(aasTok) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请至少填写 Auth Token 或 AAS Token"})
		return
	}

	dbID, _ := h.db.InsertGpAccountDB(c.Request.Context(), model.GpAccountPool{
		CountryCode:    cc,
		Label:          label,
		Email:          email,
		GsfID:          gsfID,
		AuthTokenEnc:   authTok,
		AasTokenEnc:    aasTok,
		AcceptLanguage: lang,
	})

	acc, err := h.pool.AddAccount(fdfe.AccountInput{
		CountryCode:    cc,
		Label:          label,
		Email:          email,
		GsfID:          gsfID,
		AuthToken:      authTok,
		AasToken:       aasTok,
		AcceptLanguage: lang,
		Proxy:          proxy,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "写入 accounts.json 失败: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"id": dbID, "workerId": acc.ID, "account": acc.ToPublic()})
}

func (h *AdminHandler) BatchImportGpAccounts(c *gin.Context) {
	var body struct {
		Accounts []fdfe.AccountInput `json:"accounts"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || len(body.Accounts) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "账号列表不能为空"})
		return
	}
	created, err := h.pool.AddAccountsBatch(body.Accounts)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	for _, acc := range created {
		pub := acc.ToStorage()
		_, _ = h.db.InsertGpAccountDB(c.Request.Context(), model.GpAccountPool{
			CountryCode:    pub.CountryCode,
			Label:          pub.Label,
			Email:          pub.Email,
			GsfID:          pub.GsfID,
			AuthTokenEnc:   pub.AuthToken,
			AasTokenEnc:    pub.AasToken,
			AcceptLanguage: pub.AcceptLanguage,
		})
	}
	c.JSON(http.StatusCreated, gin.H{"added": len(created)})
}

func (h *AdminHandler) BatchCheckinGpAccounts(c *gin.Context) {
	res := h.pool.CheckinMissing(15 * time.Second)
	h.syncPoolToDB(c)
	c.JSON(http.StatusOK, res)
}

func (h *AdminHandler) ToggleGpAccount(c *gin.Context) {
	id := c.Param("id")
	var body map[string]any
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	acc, err := h.pool.UpdateAccount(id, body)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if acc == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "未找到该 Google 账号"})
		return
	}
	h.syncPoolToDB(c)
	c.JSON(http.StatusOK, gin.H{"message": "已更新", "account": acc.ToPublic()})
}

func (h *AdminHandler) CheckinGpAccount(c *gin.Context) {
	id := c.Param("id")
	acc, err := h.pool.CheckinAccount(id, 15*time.Second)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	if acc == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "未找到该 Google 账号"})
		return
	}
	h.syncPoolToDB(c)
	c.JSON(http.StatusOK, gin.H{"account": acc.ToPublic()})
}

func (h *AdminHandler) DeleteGpAccount(c *gin.Context) {
	id := c.Param("id")
	ok, err := h.pool.DeleteAccount(id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "未找到该 Google 账号"})
		return
	}
	h.syncPoolToDB(c)
	c.JSON(http.StatusOK, gin.H{"deleted": id})
}

func (h *AdminHandler) ListProxies(c *gin.Context) {
	list, err := h.db.ListProxies(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, list)
}

func (h *AdminHandler) AddProxy(c *gin.Context) {
	var body struct {
		CountryCode string `json:"countryCode"`
		ProxyURL    string `json:"proxyUrl"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	res, err := h.db.AddProxy(c.Request.Context(), body.CountryCode, body.ProxyURL)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *AdminHandler) DeleteProxy(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	_ = h.db.DeleteProxy(c.Request.Context(), id)
	c.JSON(http.StatusOK, gin.H{"deleted": id})
}

func (h *AdminHandler) SaveCatalog(c *gin.Context) {
	var cat model.SkuCatalog
	if err := c.ShouldBindJSON(&cat); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	if strings.TrimSpace(cat.ProductType) == "" {
		cat.ProductType = "INAPP"
	} else {
		cat.ProductType = strings.ToUpper(strings.TrimSpace(cat.ProductType))
	}
	saved, err := h.db.UpsertCatalog(c.Request.Context(), cat, cat.GameID != nil)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, saved)
}

func (h *AdminHandler) DeleteCatalog(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	_, _ = h.db.DeleteCatalog(c.Request.Context(), id)
	c.JSON(http.StatusOK, gin.H{"deleted": id})
}

func (h *AdminHandler) ListSettings(c *gin.Context) {
	list, err := h.db.ListConfigs(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, list)
}

func (h *AdminHandler) SaveSettings(c *gin.Context) {
	p := security.CurrentPrincipal(c)
	var items []model.SysConfig
	if err := c.ShouldBindJSON(&items); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	ctx := c.Request.Context()
	if err := h.db.SaveConfigs(ctx, items); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	h.cache.InvalidateConfigs()
	actorID := p.User.ID
	h.db.RecordAudit(ctx, &actorID, p.User.Username, "UPDATE_SETTINGS", "sys_config", "更新系统配置", c.ClientIP())
	c.JSON(http.StatusOK, gin.H{"message": "配置已保存"})
}

func (h *AdminHandler) ListLogs(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "0"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "30"))
	res, err := h.db.ListAuditLogs(c.Request.Context(), page, size)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}
