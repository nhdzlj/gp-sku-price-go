package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"gp-sku-price-go/internal/config"
	"gp-sku-price-go/internal/fdfe"
	"gp-sku-price-go/internal/handler"
	"gp-sku-price-go/internal/security"
	"gp-sku-price-go/internal/service"
	"gp-sku-price-go/internal/store"
)

func corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin == "" {
			origin = "*"
		}
		c.Header("Access-Control-Allow-Origin", origin)
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Authorization, X-API-Key")
		c.Header("Access-Control-Allow-Credentials", "true")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func main() {
	cfg := config.Load()

	dbStore, err := store.NewDBStore(cfg)
	if err != nil {
		log.Fatalf("mysql init failed: %v", err)
	}
	defer dbStore.DB.Close()

	initCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	if err := dbStore.EnsureSchema(initCtx, cfg.MySQLDB); err != nil {
		cancel()
		log.Fatalf("schema bootstrap failed: %v", err)
	}
	if err := dbStore.SeedDefaults(initCtx); err != nil {
		cancel()
		log.Fatalf("seed defaults failed: %v", err)
	}
	cancel()

	cacheStore := store.NewCacheQuotaStore(cfg.CacheMode, cfg.RedisHost, cfg.RedisPort)
	if err := cacheStore.Ping(context.Background()); err != nil {
		log.Printf("warning: redis ping failed (%v), continuing", err)
	}

	pool, err := fdfe.NewAccountPool(cfg.AccountsFile, cfg.DefaultProxy)
	if err != nil {
		log.Fatalf("account pool init failed: %v", err)
	}
	log.Printf("loaded %d accounts from %s (ready countries: %v)", len(pool.ListAccounts()), cfg.AccountsFile, pool.ConfiguredCountries())

	fdfeClient := fdfe.NewClient(15 * time.Second)
	fxSvc := service.NewExchangeRateService(cacheStore, cfg.DefaultProxy)
	querySvc := service.NewQueryService(dbStore, cacheStore, pool, fdfeClient, fxSvc, cfg.DefaultProxy)
	batchSvc := service.NewBatchService(dbStore, cacheStore, querySvc)
	jwtMgr := security.NewJWTManager(cfg.JWTSecret, cfg.JWTExpireMs)

	authH := handler.NewAuthHandler(dbStore, cacheStore, jwtMgr)
	queryH := handler.NewQueryHandler(dbStore, cacheStore, pool, querySvc, batchSvc)
	adminH := handler.NewAdminHandler(dbStore, cacheStore, pool)

	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(gin.Recovery(), corsMiddleware())

	api := r.Group("/api")
	{
		api.GET("/health", authH.Health)
		api.GET("/auth/captcha", authH.Captcha)
		api.POST("/auth/login", authH.Login)
		api.POST("/auth/register", authH.Register)
		api.POST("/auth/reset-password", authH.ResetPassword)

		auth := api.Group("")
		auth.Use(security.AuthMiddleware(jwtMgr, dbStore, cacheStore))
		{
			auth.GET("/auth/me", authH.Me)
			auth.GET("/profile", authH.GetProfile)
			auth.PUT("/profile", authH.UpdateProfile)
			auth.PUT("/profile/password", authH.ChangePassword)
			auth.POST("/profile/api-key/reset", authH.ResetAPIKey)

			auth.POST("/query", security.RequireAnyPerm("sku:query"), queryH.QuerySku)
			auth.GET("/available-countries", security.RequireAnyPerm("sku:query"), queryH.AvailableCountries)

			auth.POST("/batch-tasks", security.RequireAnyPerm("sku:batch"), queryH.CreateBatchTask)
			auth.GET("/batch-tasks", security.RequireAnyPerm("sku:batch"), queryH.ListBatchTasks)

			auth.GET("/history", security.RequireAnyPerm("sku:history"), queryH.History)
			auth.GET("/history/compare", security.RequireAnyPerm("sku:history"), queryH.CompareHistory)

			auth.GET("/catalog", security.RequireAnyPerm("sku:catalog:view", "sku:query"), queryH.ListCatalog)
			auth.POST("/catalog", security.RequireAnyPerm("sku:query"), queryH.SaveOrUpdateCatalog)
			auth.PUT("/catalog/:id", security.RequireAnyPerm("sku:query"), queryH.UpdateCatalog)
			auth.DELETE("/catalog/:id", security.RequireAnyPerm("sku:query"), queryH.DeleteCatalog)

			auth.GET("/games", security.RequireAnyPerm("sku:catalog:view", "sku:query"), queryH.ListGames)
			auth.POST("/games", security.RequireAnyPerm("sku:query"), queryH.CreateGame)
			auth.PUT("/games/:id", security.RequireAnyPerm("sku:query"), queryH.UpdateGame)
			auth.DELETE("/games/:id", security.RequireAnyPerm("sku:query"), queryH.DeleteGame)

			admin := auth.Group("/admin")
			{
				admin.GET("/dashboard", security.RequireAnyPerm("admin:dashboard"), adminH.Dashboard)

				admin.GET("/users", security.RequireAnyPerm("admin:user:list"), adminH.ListUsers)
				admin.POST("/users", security.RequireAnyPerm("admin:user:list"), adminH.CreateUser)
				admin.PUT("/users/:id", security.RequireAnyPerm("admin:user:list"), adminH.UpdateUser)

				admin.GET("/roles", security.RequireAnyPerm("admin:role:list"), adminH.ListRoles)
				admin.GET("/menus", security.RequireAnyPerm("admin:role:list"), adminH.ListMenus)
				admin.POST("/roles", security.RequireAnyPerm("admin:role:list"), adminH.CreateRole)
				admin.PUT("/roles/:id/menus", security.RequireAnyPerm("admin:role:list"), adminH.AssignRoleMenus)

				admin.GET("/gp-accounts", security.RequireAnyPerm("admin:gp:list"), adminH.ListGpAccounts)
				admin.POST("/gp-accounts", security.RequireAnyPerm("admin:gp:list"), adminH.AddGpAccount)
				admin.POST("/gp-accounts/batch", security.RequireAnyPerm("admin:gp:list"), adminH.BatchImportGpAccounts)
				admin.POST("/gp-accounts/batch-checkin", security.RequireAnyPerm("admin:gp:list"), adminH.BatchCheckinGpAccounts)
				admin.PATCH("/gp-accounts/:id", security.RequireAnyPerm("admin:gp:list"), adminH.ToggleGpAccount)
				admin.POST("/gp-accounts/:id/checkin", security.RequireAnyPerm("admin:gp:list"), adminH.CheckinGpAccount)
				admin.DELETE("/gp-accounts/:id", security.RequireAnyPerm("admin:gp:list"), adminH.DeleteGpAccount)

				admin.GET("/proxies", security.RequireAnyPerm("admin:proxy:list"), adminH.ListProxies)
				admin.POST("/proxies", security.RequireAnyPerm("admin:proxy:list"), adminH.AddProxy)
				admin.DELETE("/proxies/:id", security.RequireAnyPerm("admin:proxy:list"), adminH.DeleteProxy)

				admin.POST("/catalog", security.RequireAnyPerm("admin:catalog:manage"), adminH.SaveCatalog)
				admin.DELETE("/catalog/:id", security.RequireAnyPerm("admin:catalog:manage"), adminH.DeleteCatalog)

				admin.GET("/settings", security.RequireAnyPerm("admin:settings"), adminH.ListSettings)
				admin.PUT("/settings", security.RequireAnyPerm("admin:settings"), adminH.SaveSettings)

				admin.GET("/logs", security.RequireAnyPerm("admin:log:list"), adminH.ListLogs)
			}
		}
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("gp-sku-price-go server listening on :%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	shutCtx, shutCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutCancel()
	_ = srv.Shutdown(shutCtx)
}
