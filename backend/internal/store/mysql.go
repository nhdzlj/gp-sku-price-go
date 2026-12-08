package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"log"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/bcrypt"

	"gp-sku-price-go/internal/config"
	"gp-sku-price-go/internal/model"
)

type DBStore struct {
	DB *sql.DB
}

func NewDBStore(cfg *config.Config) (*DBStore, error) {
	dsn := fmt.Sprintf(
		"%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=true&loc=Asia%%2FShanghai&multiStatements=true",
		cfg.MySQLUser, cfg.MySQLPass, cfg.MySQLHost, cfg.MySQLPort, cfg.MySQLDB,
	)
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(60)
	db.SetMaxIdleConns(25)
	db.SetConnMaxLifetime(5 * time.Minute)

	var pingErr error
	for i := 0; i < 15; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		pingErr = db.PingContext(ctx)
		cancel()
		if pingErr == nil {
			break
		}
		log.Printf("waiting for mysql (%d/15): %v", i+1, pingErr)
		time.Sleep(2 * time.Second)
	}
	if pingErr != nil {
		return nil, pingErr
	}
	return &DBStore{DB: db}, nil
}

func (s *DBStore) EnsureSchema(ctx context.Context, dbName string) error {
	ddl := []string{
		`CREATE TABLE IF NOT EXISTS sys_user (
			id BIGINT PRIMARY KEY AUTO_INCREMENT,
			username VARCHAR(64) NOT NULL UNIQUE,
			email VARCHAR(128) UNIQUE,
			password_hash VARCHAR(255) NOT NULL,
			nickname VARCHAR(64),
			status TINYINT NOT NULL DEFAULT 1,
			daily_quota INT NOT NULL DEFAULT 100,
			allowed_countries VARCHAR(512) DEFAULT '*',
			expire_at DATETIME NULL,
			api_key VARCHAR(64) UNIQUE NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS sys_role (
			id BIGINT PRIMARY KEY AUTO_INCREMENT,
			role_code VARCHAR(64) NOT NULL UNIQUE,
			role_name VARCHAR(64) NOT NULL,
			data_scope TINYINT NOT NULL DEFAULT 2,
			status TINYINT NOT NULL DEFAULT 1,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS sys_menu (
			id BIGINT PRIMARY KEY AUTO_INCREMENT,
			parent_id BIGINT NOT NULL DEFAULT 0,
			menu_type CHAR(1) NOT NULL,
			title VARCHAR(64) NOT NULL,
			path VARCHAR(128),
			component VARCHAR(128),
			perm_code VARCHAR(128),
			sort_order INT NOT NULL DEFAULT 0
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS sys_user_role (
			user_id BIGINT NOT NULL,
			role_id BIGINT NOT NULL,
			PRIMARY KEY (user_id, role_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS sys_role_menu (
			role_id BIGINT NOT NULL,
			menu_id BIGINT NOT NULL,
			PRIMARY KEY (role_id, menu_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS sys_audit_log (
			id BIGINT PRIMARY KEY AUTO_INCREMENT,
			user_id BIGINT,
			username VARCHAR(64),
			action VARCHAR(64) NOT NULL,
			target VARCHAR(128),
			detail TEXT,
			ip VARCHAR(64),
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			INDEX idx_audit_time (created_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS proxy_pool (
			id BIGINT PRIMARY KEY AUTO_INCREMENT,
			country_code VARCHAR(8) NOT NULL,
			proxy_url VARCHAR(255) NOT NULL,
			status TINYINT NOT NULL DEFAULT 1,
			latency_ms INT DEFAULT 0,
			last_checked_at DATETIME NULL
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS gp_account_pool (
			id BIGINT PRIMARY KEY AUTO_INCREMENT,
			country_code VARCHAR(8) NOT NULL,
			label VARCHAR(64),
			email VARCHAR(128),
			gsf_id VARCHAR(64) DEFAULT '',
			aas_token_enc TEXT,
			auth_token_enc TEXT,
			token_expires_at DATETIME NULL,
			accept_language VARCHAR(16) NOT NULL DEFAULT 'en-US',
			proxy_id BIGINT NULL,
			enabled TINYINT NOT NULL DEFAULT 1,
			fail_count INT NOT NULL DEFAULT 0,
			last_error VARCHAR(512),
			last_used_at DATETIME NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			INDEX idx_gp_country_enabled (country_code, enabled)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS sku_games (
			id BIGINT PRIMARY KEY AUTO_INCREMENT,
			game_name VARCHAR(128) NOT NULL UNIQUE,
			package_name VARCHAR(128) NULL,
			sort_order INT NOT NULL DEFAULT 0,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS sku_catalog (
			id BIGINT PRIMARY KEY AUTO_INCREMENT,
			package_name VARCHAR(128) NOT NULL,
			sku_id VARCHAR(128) NOT NULL,
			product_type VARCHAR(16) NOT NULL DEFAULT 'INAPP',
			sku_name VARCHAR(255),
			app_title VARCHAR(128),
			game_id BIGINT NULL,
			UNIQUE KEY uk_pkg_sku_type (package_name, sku_id, product_type),
			INDEX idx_sku_id (sku_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS sku_price_snapshots (
			id BIGINT PRIMARY KEY AUTO_INCREMENT,
			user_id BIGINT NULL,
			package_name VARCHAR(128) NOT NULL,
			sku_id VARCHAR(128) NOT NULL,
			product_type VARCHAR(16) NOT NULL,
			country_code VARCHAR(8) NOT NULL,
			purchasable TINYINT NOT NULL,
			price DECIMAL(18, 6) NULL,
			price_amount_micros BIGINT NULL,
			currency_code VARCHAR(16) NULL,
			formatted_price VARCHAR(64) NULL,
			title VARCHAR(255) NULL,
			subscription_phases_json TEXT NULL,
			source VARCHAR(32) NOT NULL,
			error VARCHAR(512) NULL,
			fetched_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			INDEX idx_snap_lookup (package_name, sku_id, product_type, country_code, fetched_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS batch_query_task (
			id BIGINT PRIMARY KEY AUTO_INCREMENT,
			user_id BIGINT NOT NULL,
			task_name VARCHAR(128),
			total_count INT NOT NULL DEFAULT 0,
			success_count INT NOT NULL DEFAULT 0,
			fail_count INT NOT NULL DEFAULT 0,
			status VARCHAR(16) NOT NULL DEFAULT 'PENDING',
			result_json LONGTEXT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS sys_config (
			config_key VARCHAR(64) PRIMARY KEY,
			config_value VARCHAR(512) NOT NULL,
			description VARCHAR(255)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
	}

	for _, stmt := range ddl {
		if _, err := s.DB.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}

	// Ensure incremental columns exist on older schemas (V2/V3/V4 equivalent).
	if !s.hasColumn(ctx, dbName, "sku_catalog", "game_id") {
		if _, err := s.DB.ExecContext(ctx, `ALTER TABLE sku_catalog ADD COLUMN game_id BIGINT NULL`); err != nil {
			return err
		}
	}
	if !s.hasColumn(ctx, dbName, "sku_games", "package_name") {
		if _, err := s.DB.ExecContext(ctx, `ALTER TABLE sku_games ADD COLUMN package_name VARCHAR(128) NULL`); err != nil {
			return err
		}
	}
	return nil
}

func (s *DBStore) hasColumn(ctx context.Context, dbName, table, col string) bool {
	var cnt int
	err := s.DB.QueryRowContext(
		ctx,
		`SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ? AND COLUMN_NAME = ?`,
		dbName, table, col,
	).Scan(&cnt)
	return err == nil && cnt > 0
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (s *DBStore) SeedDefaults(ctx context.Context) error {
	configs := []model.SysConfig{
		{ConfigKey: "cache_ttl_seconds", ConfigValue: "21600", Description: "Redis SKU price cache TTL (seconds)"},
		{ConfigKey: "allow_register", ConfigValue: "true", Description: "Whether public user registration is enabled"},
		{ConfigKey: "max_login_failures", ConfigValue: "5", Description: "Lock login after N consecutive failures"},
		{ConfigKey: "default_daily_quota", ConfigValue: "100", Description: "Default daily SKU query quota for new users"},
	}
	for _, c := range configs {
		_, err := s.DB.ExecContext(ctx,
			`INSERT IGNORE INTO sys_config (config_key, config_value, description) VALUES (?, ?, ?)`,
			c.ConfigKey, c.ConfigValue, c.Description,
		)
		if err != nil {
			return err
		}
	}

	var menuCount int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM sys_menu`).Scan(&menuCount); err != nil {
		return err
	}
	if menuCount == 0 {
		seedMenus := []model.SysMenu{
			{MenuType: "C", Title: "全球 SKU 查价台", Path: "/query", Component: "QueryView", PermCode: "sku:query", SortOrder: 10},
			{MenuType: "C", Title: "批量查价任务", Path: "/batch-tasks", Component: "BatchTasksView", PermCode: "sku:batch", SortOrder: 20},
			{MenuType: "C", Title: "查询历史与对比", Path: "/history", Component: "HistoryView", PermCode: "sku:history", SortOrder: 30},
			{MenuType: "C", Title: "游戏与 SKU 常用库", Path: "/catalog", Component: "CatalogView", PermCode: "sku:catalog:view", SortOrder: 40},
			{MenuType: "C", Title: "个人中心", Path: "/profile", Component: "ProfileView", PermCode: "user:profile", SortOrder: 50},
			{MenuType: "C", Title: "运营数据看板", Path: "/admin/dashboard", Component: "DashboardView", PermCode: "admin:dashboard", SortOrder: 110},
			{MenuType: "C", Title: "使用者账号管理", Path: "/admin/users", Component: "AdminUsersView", PermCode: "admin:user:list", SortOrder: 120},
			{MenuType: "C", Title: "角色与权限管理", Path: "/admin/roles", Component: "AdminRolesView", PermCode: "admin:role:list", SortOrder: 130},
			{MenuType: "C", Title: "Google 号码池管理", Path: "/admin/gp-accounts", Component: "AdminGpAccountsView", PermCode: "admin:gp:list", SortOrder: 140},
			{MenuType: "C", Title: "代理 IP 池管理", Path: "/admin/proxies", Component: "AdminProxiesView", PermCode: "admin:proxy:list", SortOrder: 150},
			{MenuType: "C", Title: "SKU 映射库管理", Path: "/admin/sku-catalog", Component: "AdminCatalogView", PermCode: "admin:catalog:manage", SortOrder: 160},
			{MenuType: "C", Title: "缓存与系统配置", Path: "/admin/settings", Component: "AdminSettingsView", PermCode: "admin:settings", SortOrder: 170},
			{MenuType: "C", Title: "操作与安全审计日志", Path: "/admin/logs", Component: "AdminLogsView", PermCode: "admin:log:list", SortOrder: 180},
			{MenuType: "F", Title: "强制跳过缓存刷新", PermCode: "sku:query:force", SortOrder: 210},
			{MenuType: "F", Title: "导出查价结果", PermCode: "sku:export", SortOrder: 220},
			{MenuType: "F", Title: "批量导入 Google 账号", PermCode: "admin:gp:import", SortOrder: 230},
		}
		for _, m := range seedMenus {
			_, err := s.DB.ExecContext(ctx,
				`INSERT INTO sys_menu (parent_id, menu_type, title, path, component, perm_code, sort_order) VALUES (0, ?, ?, ?, ?, ?, ?)`,
				m.MenuType, m.Title, nullableStr(m.Path), nullableStr(m.Component), nullableStr(m.PermCode), m.SortOrder,
			)
			if err != nil {
				return err
			}
		}
	}

	allMenus, err := s.ListMenus(ctx)
	if err != nil {
		return err
	}

	superAdminID, err := s.ensureRole(ctx, "super_admin", "超级管理员", 1, allMenus, func(m model.SysMenu) bool { return true })
	if err != nil {
		return err
	}
	if _, err := s.ensureRole(ctx, "ops", "运营/运维人员", 1, allMenus, func(m model.SysMenu) bool {
		return m.PermCode != "" && m.PermCode != "admin:role:list" && m.PermCode != "admin:settings"
	}); err != nil {
		return err
	}
	vipID, err := s.ensureRole(ctx, "vip", "VIP 使用者", 2, allMenus, func(m model.SysMenu) bool {
		return m.PermCode != "" && !strings.HasPrefix(m.PermCode, "admin:") && m.PermCode != "sku:query:force"
	})
	if err != nil {
		return err
	}
	if _, err := s.ensureRole(ctx, "user", "普通使用者", 2, allMenus, func(m model.SysMenu) bool {
		switch m.PermCode {
		case "sku:query", "sku:history", "sku:catalog:view", "user:profile", "sku:export":
			return true
		default:
			return false
		}
	}); err != nil {
		return err
	}

	if err := s.ensureSeedUser(ctx, "admin", "admin@gpprice.local", "系统管理员", "admin123", 10000, "*", "gp_admin_"+randomHex(8), superAdminID); err != nil {
		return err
	}
	if err := s.ensureSeedUser(ctx, "demo", "demo@gpprice.local", "演示用户", "demo123", 200, "US,JP,KR,GB", "gp_demo_"+randomHex(8), vipID); err != nil {
		return err
	}
	return nil
}

func (s *DBStore) ensureRole(ctx context.Context, code, name string, dataScope int, allMenus []model.SysMenu, filter func(model.SysMenu) bool) (int64, error) {
	var id int64
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM sys_role WHERE role_code = ?`, code).Scan(&id)
	if err == nil {
		return id, nil
	}
	if err != sql.ErrNoRows {
		return 0, err
	}
	res, err := s.DB.ExecContext(ctx,
		`INSERT INTO sys_role (role_code, role_name, data_scope, status) VALUES (?, ?, ?, 1)`,
		code, name, dataScope,
	)
	if err != nil {
		return 0, err
	}
	id, _ = res.LastInsertId()
	for _, m := range allMenus {
		if filter(m) {
			_, _ = s.DB.ExecContext(ctx, `INSERT IGNORE INTO sys_role_menu (role_id, menu_id) VALUES (?, ?)`, id, m.ID)
		}
	}
	return id, nil
}

func (s *DBStore) ensureSeedUser(ctx context.Context, username, email, nickname, rawPass string, quota int, allowed, apiKey string, roleID int64) error {
	var cnt int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM sys_user WHERE username = ?`, username).Scan(&cnt); err != nil {
		return err
	}
	if cnt > 0 {
		return nil
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(rawPass), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	res, err := s.DB.ExecContext(ctx,
		`INSERT INTO sys_user (username, email, password_hash, nickname, status, daily_quota, allowed_countries, api_key) VALUES (?, ?, ?, ?, 1, ?, ?, ?)`,
		username, email, string(hash), nickname, quota, allowed, apiKey,
	)
	if err != nil {
		return err
	}
	uid, _ := res.LastInsertId()
	_, err = s.DB.ExecContext(ctx, `INSERT IGNORE INTO sys_user_role (user_id, role_id) VALUES (?, ?)`, uid, roleID)
	return err
}

func nullableStr(s string) sql.NullString {
	if strings.TrimSpace(s) == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: s, Valid: true}
}

func (s *DBStore) GetConfigValue(ctx context.Context, cache *CacheQuotaStore, key, def string) string {
	if cache != nil {
		if v, ok := cache.GetCachedConfig(key); ok {
			return v
		}
	}
	var val string
	err := s.DB.QueryRowContext(ctx, `SELECT config_value FROM sys_config WHERE config_key = ?`, key).Scan(&val)
	if err != nil {
		return def
	}
	if cache != nil {
		cache.SetCachedConfig(key, val)
	}
	return val
}

func (s *DBStore) GetConfigInt(ctx context.Context, cache *CacheQuotaStore, key string, def int) int {
	v := s.GetConfigValue(ctx, cache, key, "")
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return def
	}
	return n
}

func (s *DBStore) GetConfigBool(ctx context.Context, cache *CacheQuotaStore, key string, def bool) bool {
	v := s.GetConfigValue(ctx, cache, key, "")
	if v == "" {
		return def
	}
	return strings.EqualFold(strings.TrimSpace(v), "true")
}

func (s *DBStore) ListConfigs(ctx context.Context) ([]model.SysConfig, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT config_key, config_value, COALESCE(description, '') FROM sys_config ORDER BY config_key`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.SysConfig, 0)
	for rows.Next() {
		var c model.SysConfig
		if err := rows.Scan(&c.ConfigKey, &c.ConfigValue, &c.Description); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

func (s *DBStore) SaveConfigs(ctx context.Context, items []model.SysConfig) error {
	for _, c := range items {
		if strings.TrimSpace(c.ConfigKey) == "" {
			continue
		}
		_, err := s.DB.ExecContext(ctx,
			`INSERT INTO sys_config (config_key, config_value, description) VALUES (?, ?, ?)
			 ON DUPLICATE KEY UPDATE config_value = VALUES(config_value), description = VALUES(description)`,
			c.ConfigKey, c.ConfigValue, c.Description,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *DBStore) ListMenus(ctx context.Context) ([]model.SysMenu, error) {
	rows, err := s.DB.QueryContext(ctx,
		`SELECT id, parent_id, menu_type, title, COALESCE(path,''), COALESCE(component,''), COALESCE(perm_code,''), sort_order
		 FROM sys_menu ORDER BY sort_order ASC, id ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.SysMenu, 0)
	for rows.Next() {
		var m model.SysMenu
		if err := rows.Scan(&m.ID, &m.ParentID, &m.MenuType, &m.Title, &m.Path, &m.Component, &m.PermCode, &m.SortOrder); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

func (s *DBStore) loadUserRolesAndMenus(ctx context.Context, userID int64) ([]model.SysRole, error) {
	rows, err := s.DB.QueryContext(ctx,
		`SELECT r.id, r.role_code, r.role_name, r.data_scope, r.status, r.created_at
		 FROM sys_role r
		 INNER JOIN sys_user_role ur ON ur.role_id = r.id
		 WHERE ur.user_id = ?`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	roles := make([]model.SysRole, 0)
	for rows.Next() {
		var r model.SysRole
		if err := rows.Scan(&r.ID, &r.RoleCode, &r.RoleName, &r.DataScope, &r.Status, &r.CreatedAt); err != nil {
			return nil, err
		}
		roles = append(roles, r)
	}
	for i := range roles {
		menus, err := s.getRoleMenus(ctx, roles[i].ID)
		if err != nil {
			return nil, err
		}
		roles[i].Menus = menus
	}
	return roles, nil
}

func (s *DBStore) getRoleMenus(ctx context.Context, roleID int64) ([]model.SysMenu, error) {
	rows, err := s.DB.QueryContext(ctx,
		`SELECT m.id, m.parent_id, m.menu_type, m.title, COALESCE(m.path,''), COALESCE(m.component,''), COALESCE(m.perm_code,''), m.sort_order
		 FROM sys_menu m
		 INNER JOIN sys_role_menu rm ON rm.menu_id = m.id
		 WHERE rm.role_id = ?
		 ORDER BY m.sort_order ASC, m.id ASC`,
		roleID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.SysMenu, 0)
	for rows.Next() {
		var m model.SysMenu
		if err := rows.Scan(&m.ID, &m.ParentID, &m.MenuType, &m.Title, &m.Path, &m.Component, &m.PermCode, &m.SortOrder); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

func buildPrincipal(u model.SysUser) *model.UserPrincipal {
	p := &model.UserPrincipal{
		User:    u,
		PermSet: make(map[string]bool),
	}
	menuMap := make(map[int64]model.SysMenu)
	for _, r := range u.Roles {
		p.RoleCodes = append(p.RoleCodes, r.RoleCode)
		if r.DataScope == 1 {
			p.GlobalDataScope = true
		}
		for _, m := range r.Menus {
			if m.PermCode != "" && !p.PermSet[m.PermCode] {
				p.PermSet[m.PermCode] = true
				p.Permissions = append(p.Permissions, m.PermCode)
			}
			if m.MenuType == "C" {
				menuMap[m.ID] = m
			}
		}
	}
	menus := make([]model.SysMenu, 0, len(menuMap))
	for _, m := range menuMap {
		menus = append(menus, m)
	}
	sort.Slice(menus, func(i, j int) bool {
		if menus[i].SortOrder != menus[j].SortOrder {
			return menus[i].SortOrder < menus[j].SortOrder
		}
		return menus[i].ID < menus[j].ID
	})
	p.Menus = menus
	return p
}

func (s *DBStore) scanUserRow(row interface {
	Scan(dest ...any) error
}) (*model.SysUser, error) {
	var u model.SysUser
	var email sql.NullString
	var nickname sql.NullString
	var allowed sql.NullString
	var expireAt sql.NullTime
	var apiKey sql.NullString
	err := row.Scan(
		&u.ID, &u.Username, &email, &u.PasswordHash, &nickname,
		&u.Status, &u.DailyQuota, &allowed, &expireAt, &apiKey, &u.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	if email.Valid {
		u.Email = &email.String
	}
	if nickname.Valid {
		u.Nickname = nickname.String
	}
	if allowed.Valid {
		u.AllowedCountries = allowed.String
	} else {
		u.AllowedCountries = "*"
	}
	if expireAt.Valid {
		t := expireAt.Time
		u.ExpireAt = &t
	}
	if apiKey.Valid {
		u.ApiKey = &apiKey.String
	}
	return &u, nil
}

func (s *DBStore) FindPrincipalByUsername(ctx context.Context, username string) (*model.UserPrincipal, error) {
	row := s.DB.QueryRowContext(ctx,
		`SELECT id, username, email, password_hash, nickname, status, daily_quota, allowed_countries, expire_at, api_key, created_at
		 FROM sys_user WHERE username = ?`, username)
	u, err := s.scanUserRow(row)
	if err != nil {
		return nil, err
	}
	roles, err := s.loadUserRolesAndMenus(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	u.Roles = roles
	return buildPrincipal(*u), nil
}

func (s *DBStore) FindPrincipalByUsernameOrEmail(ctx context.Context, identifier string) (*model.UserPrincipal, error) {
	row := s.DB.QueryRowContext(ctx,
		`SELECT id, username, email, password_hash, nickname, status, daily_quota, allowed_countries, expire_at, api_key, created_at
		 FROM sys_user WHERE username = ? OR email = ? LIMIT 1`, identifier, identifier)
	u, err := s.scanUserRow(row)
	if err != nil {
		return nil, err
	}
	roles, err := s.loadUserRolesAndMenus(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	u.Roles = roles
	return buildPrincipal(*u), nil
}

func (s *DBStore) FindPrincipalByAPIKey(ctx context.Context, apiKey string) (*model.UserPrincipal, error) {
	row := s.DB.QueryRowContext(ctx,
		`SELECT id, username, email, password_hash, nickname, status, daily_quota, allowed_countries, expire_at, api_key, created_at
		 FROM sys_user WHERE api_key = ? LIMIT 1`, apiKey)
	u, err := s.scanUserRow(row)
	if err != nil {
		return nil, err
	}
	roles, err := s.loadUserRolesAndMenus(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	u.Roles = roles
	return buildPrincipal(*u), nil
}

func (s *DBStore) FindUserByEmail(ctx context.Context, email string) (*model.SysUser, error) {
	row := s.DB.QueryRowContext(ctx,
		`SELECT id, username, email, password_hash, nickname, status, daily_quota, allowed_countries, expire_at, api_key, created_at
		 FROM sys_user WHERE email = ? LIMIT 1`, email)
	return s.scanUserRow(row)
}

func (s *DBStore) ExistsUsername(ctx context.Context, username string) (bool, error) {
	var cnt int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM sys_user WHERE username = ?`, username).Scan(&cnt)
	return cnt > 0, err
}

func (s *DBStore) ExistsEmail(ctx context.Context, email string) (bool, error) {
	var cnt int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM sys_user WHERE email = ?`, email).Scan(&cnt)
	return cnt > 0, err
}

func (s *DBStore) CreateUser(ctx context.Context, username, email, nickname, passHash string, dailyQuota int, allowedCountries, roleCode string) (int64, error) {
	var roleID int64
	if err := s.DB.QueryRowContext(ctx, `SELECT id FROM sys_role WHERE role_code = ?`, roleCode).Scan(&roleID); err != nil {
		return 0, fmt.Errorf("role '%s' not found: %w", roleCode, err)
	}
	apiKey := "gp_" + randomHex(10)
	res, err := s.DB.ExecContext(ctx,
		`INSERT INTO sys_user (username, email, password_hash, nickname, status, daily_quota, allowed_countries, api_key)
		 VALUES (?, ?, ?, ?, 1, ?, ?, ?)`,
		username, nullableStr(email), passHash, nickname, dailyQuota, allowedCountries, apiKey,
	)
	if err != nil {
		return 0, err
	}
	uid, _ := res.LastInsertId()
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO sys_user_role (user_id, role_id) VALUES (?, ?)`, uid, roleID); err != nil {
		return 0, err
	}
	return uid, nil
}

func (s *DBStore) ListUsers(ctx context.Context) ([]model.SysUser, error) {
	rows, err := s.DB.QueryContext(ctx,
		`SELECT id, username, email, password_hash, nickname, status, daily_quota, allowed_countries, expire_at, api_key, created_at
		 FROM sys_user ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	users := make([]model.SysUser, 0)
	for rows.Next() {
		u, err := s.scanUserRow(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, *u)
	}
	for i := range users {
		roles, err := s.loadUserRolesAndMenus(ctx, users[i].ID)
		if err == nil {
			users[i].Roles = roles
		}
	}
	return users, nil
}

func (s *DBStore) UpdateUserFields(ctx context.Context, id int64, patch map[string]any) (string, error) {
	var username string
	err := s.DB.QueryRowContext(ctx, `SELECT username FROM sys_user WHERE id = ?`, id).Scan(&username)
	if err != nil {
		return "", err
	}
	if v, ok := patch["nickname"]; ok {
		_, _ = s.DB.ExecContext(ctx, `UPDATE sys_user SET nickname = ? WHERE id = ?`, fmt.Sprint(v), id)
	}
	if v, ok := patch["email"]; ok {
		_, _ = s.DB.ExecContext(ctx, `UPDATE sys_user SET email = ? WHERE id = ?`, nullableStr(fmt.Sprint(v)), id)
	}
	if v, ok := patch["status"]; ok {
		if st, err := strconv.Atoi(fmt.Sprint(v)); err == nil {
			_, _ = s.DB.ExecContext(ctx, `UPDATE sys_user SET status = ? WHERE id = ?`, st, id)
		}
	}
	if v, ok := patch["dailyQuota"]; ok {
		if dq, err := strconv.Atoi(fmt.Sprint(v)); err == nil {
			_, _ = s.DB.ExecContext(ctx, `UPDATE sys_user SET daily_quota = ? WHERE id = ?`, dq, id)
		}
	}
	if v, ok := patch["allowedCountries"]; ok {
		_, _ = s.DB.ExecContext(ctx, `UPDATE sys_user SET allowed_countries = ? WHERE id = ?`, fmt.Sprint(v), id)
	}
	if v, ok := patch["newPassword"]; ok {
		np := fmt.Sprint(v)
		if np != "" {
			if hash, err := bcrypt.GenerateFromPassword([]byte(np), bcrypt.DefaultCost); err == nil {
				_, _ = s.DB.ExecContext(ctx, `UPDATE sys_user SET password_hash = ? WHERE id = ?`, string(hash), id)
			}
		}
	}
	if v, ok := patch["roleCode"]; ok {
		var rid int64
		if err := s.DB.QueryRowContext(ctx, `SELECT id FROM sys_role WHERE role_code = ?`, fmt.Sprint(v)).Scan(&rid); err == nil {
			_, _ = s.DB.ExecContext(ctx, `DELETE FROM sys_user_role WHERE user_id = ?`, id)
			_, _ = s.DB.ExecContext(ctx, `INSERT INTO sys_user_role (user_id, role_id) VALUES (?, ?)`, id, rid)
		}
	}
	return username, nil
}

func (s *DBStore) UpdatePasswordHash(ctx context.Context, userID int64, hash string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE sys_user SET password_hash = ? WHERE id = ?`, hash, userID)
	return err
}

func (s *DBStore) UpdateProfile(ctx context.Context, userID int64, nickname, email *string) error {
	if nickname != nil {
		if _, err := s.DB.ExecContext(ctx, `UPDATE sys_user SET nickname = ? WHERE id = ?`, *nickname, userID); err != nil {
			return err
		}
	}
	if email != nil {
		if _, err := s.DB.ExecContext(ctx, `UPDATE sys_user SET email = ? WHERE id = ?`, nullableStr(*email), userID); err != nil {
			return err
		}
	}
	return nil
}

func (s *DBStore) ResetAPIKey(ctx context.Context, userID int64) (string, error) {
	newKey := "gp_" + randomHex(10)
	_, err := s.DB.ExecContext(ctx, `UPDATE sys_user SET api_key = ? WHERE id = ?`, newKey, userID)
	return newKey, err
}

func (s *DBStore) ListRoles(ctx context.Context) ([]model.SysRole, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, role_code, role_name, data_scope, status, created_at FROM sys_role ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	roles := make([]model.SysRole, 0)
	for rows.Next() {
		var r model.SysRole
		if err := rows.Scan(&r.ID, &r.RoleCode, &r.RoleName, &r.DataScope, &r.Status, &r.CreatedAt); err != nil {
			return nil, err
		}
		roles = append(roles, r)
	}
	for i := range roles {
		menus, err := s.getRoleMenus(ctx, roles[i].ID)
		if err == nil {
			roles[i].Menus = menus
		}
	}
	return roles, nil
}

func (s *DBStore) CreateRole(ctx context.Context, r model.SysRole) (*model.SysRole, error) {
	if r.DataScope == 0 {
		r.DataScope = 2
	}
	if r.Status == 0 {
		r.Status = 1
	}
	res, err := s.DB.ExecContext(ctx,
		`INSERT INTO sys_role (role_code, role_name, data_scope, status) VALUES (?, ?, ?, ?)`,
		r.RoleCode, r.RoleName, r.DataScope, r.Status,
	)
	if err != nil {
		return nil, err
	}
	r.ID, _ = res.LastInsertId()
	r.CreatedAt = time.Now()
	r.Menus = []model.SysMenu{}
	return &r, nil
}

func (s *DBStore) AssignRoleMenus(ctx context.Context, roleID int64, menuIDs []int64) (string, error) {
	var code string
	if err := s.DB.QueryRowContext(ctx, `SELECT role_code FROM sys_role WHERE id = ?`, roleID).Scan(&code); err != nil {
		return "", err
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM sys_role_menu WHERE role_id = ?`, roleID); err != nil {
		return "", err
	}
	for _, mid := range menuIDs {
		_, _ = s.DB.ExecContext(ctx, `INSERT IGNORE INTO sys_role_menu (role_id, menu_id) VALUES (?, ?)`, roleID, mid)
	}
	return code, nil
}

func (s *DBStore) RecordAudit(ctx context.Context, userID *int64, username, action, target, detail, ip string) {
	_, _ = s.DB.ExecContext(ctx,
		`INSERT INTO sys_audit_log (user_id, username, action, target, detail, ip) VALUES (?, ?, ?, ?, ?, ?)`,
		userID, username, action, target, detail, ip,
	)
}

func (s *DBStore) ListAuditLogs(ctx context.Context, page, size int) (model.PageResponse[model.SysAuditLog], error) {
	if page < 0 {
		page = 0
	}
	if size <= 0 {
		size = 30
	}
	var total int64
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM sys_audit_log`).Scan(&total)
	rows, err := s.DB.QueryContext(ctx,
		`SELECT id, user_id, COALESCE(username,''), action, COALESCE(target,''), COALESCE(detail,''), COALESCE(ip,''), created_at
		 FROM sys_audit_log ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`,
		size, page*size,
	)
	if err != nil {
		return model.PageResponse[model.SysAuditLog]{}, err
	}
	defer rows.Close()
	items := make([]model.SysAuditLog, 0)
	for rows.Next() {
		var l model.SysAuditLog
		var uid sql.NullInt64
		if err := rows.Scan(&l.ID, &uid, &l.Username, &l.Action, &l.Target, &l.Detail, &l.IP, &l.CreatedAt); err != nil {
			return model.PageResponse[model.SysAuditLog]{}, err
		}
		if uid.Valid {
			v := uid.Int64
			l.UserID = &v
		}
		items = append(items, l)
	}
	pages := (total + int64(size) - 1) / int64(size)
	return model.PageResponse[model.SysAuditLog]{
		Content:       items,
		TotalElements: total,
		TotalPages:    pages,
		Number:        page,
		Size:          size,
	}, nil
}

func (s *DBStore) DashboardStats(ctx context.Context) (map[string]int64, error) {
	out := map[string]int64{
		"totalUsers":        0,
		"totalSnapshots":    0,
		"totalCatalogSkus":  0,
		"enabledGpAccounts": 0,
		"totalProxies":      0,
	}
	queries := map[string]string{
		"totalUsers":        `SELECT COUNT(*) FROM sys_user`,
		"totalSnapshots":    `SELECT COUNT(*) FROM sku_price_snapshots`,
		"totalCatalogSkus":  `SELECT COUNT(*) FROM sku_catalog`,
		"enabledGpAccounts": `SELECT COUNT(*) FROM gp_account_pool WHERE enabled = 1`,
		"totalProxies":      `SELECT COUNT(*) FROM proxy_pool`,
	}
	for k, q := range queries {
		var c int64
		if err := s.DB.QueryRowContext(ctx, q).Scan(&c); err == nil {
			out[k] = c
		}
	}
	return out, nil
}

func (s *DBStore) ListProxies(ctx context.Context) ([]model.ProxyPool, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, country_code, proxy_url, status, COALESCE(latency_ms,0), last_checked_at FROM proxy_pool ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.ProxyPool, 0)
	for rows.Next() {
		var p model.ProxyPool
		var checked sql.NullTime
		if err := rows.Scan(&p.ID, &p.CountryCode, &p.ProxyURL, &p.Status, &p.LatencyMs, &checked); err != nil {
			return nil, err
		}
		if checked.Valid {
			t := checked.Time
			p.LastCheckedAt = &t
		}
		out = append(out, p)
	}
	return out, nil
}

func (s *DBStore) AddProxy(ctx context.Context, cc, proxyURL string) (*model.ProxyPool, error) {
	now := time.Now()
	cc = strings.ToUpper(strings.TrimSpace(cc))
	res, err := s.DB.ExecContext(ctx,
		`INSERT INTO proxy_pool (country_code, proxy_url, status, latency_ms, last_checked_at) VALUES (?, ?, 1, 0, ?)`,
		cc, strings.TrimSpace(proxyURL), now,
	)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &model.ProxyPool{ID: id, CountryCode: cc, ProxyURL: proxyURL, Status: 1, LastCheckedAt: &now}, nil
}

func (s *DBStore) DeleteProxy(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM proxy_pool WHERE id = ?`, id)
	return err
}

func (s *DBStore) ListGpAccountsDB(ctx context.Context) ([]model.GpAccountPool, error) {
	rows, err := s.DB.QueryContext(ctx,
		`SELECT id, country_code, COALESCE(label,''), COALESCE(email,''), COALESCE(gsf_id,''),
		 COALESCE(aas_token_enc,''), COALESCE(auth_token_enc,''), accept_language, proxy_id, enabled, fail_count, COALESCE(last_error,''), created_at
		 FROM gp_account_pool ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.GpAccountPool, 0)
	for rows.Next() {
		var a model.GpAccountPool
		var pid sql.NullInt64
		if err := rows.Scan(&a.ID, &a.CountryCode, &a.Label, &a.Email, &a.GsfID,
			&a.AasTokenEnc, &a.AuthTokenEnc, &a.AcceptLanguage, &pid, &a.Enabled, &a.FailCount, &a.LastError, &a.CreatedAt); err != nil {
			return nil, err
		}
		if pid.Valid {
			v := pid.Int64
			a.ProxyID = &v
		}
		out = append(out, a)
	}
	return out, nil
}

func (s *DBStore) InsertGpAccountDB(ctx context.Context, a model.GpAccountPool) (int64, error) {
	res, err := s.DB.ExecContext(ctx,
		`INSERT INTO gp_account_pool (country_code, label, email, gsf_id, aas_token_enc, auth_token_enc, accept_language, enabled)
		 VALUES (?, ?, ?, ?, ?, ?, ?, 1)`,
		strings.ToUpper(a.CountryCode), a.Label, a.Email, a.GsfID, a.AasTokenEnc, a.AuthTokenEnc, a.AcceptLanguage,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *DBStore) ReplaceGpAccountsDB(ctx context.Context, items []model.GpAccountPool) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `DELETE FROM gp_account_pool`); err != nil {
		return err
	}
	for _, a := range items {
		lang := strings.TrimSpace(a.AcceptLanguage)
		if lang == "" {
			lang = "en-US"
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO gp_account_pool (country_code, label, email, gsf_id, aas_token_enc, auth_token_enc, accept_language, enabled, fail_count, last_error)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			strings.ToUpper(strings.TrimSpace(a.CountryCode)),
			a.Label,
			a.Email,
			a.GsfID,
			a.AasTokenEnc,
			a.AuthTokenEnc,
			lang,
			a.Enabled,
			a.FailCount,
			truncateStr(a.LastError, 500),
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *DBStore) ListGames(ctx context.Context) ([]model.SkuGame, error) {
	rows, err := s.DB.QueryContext(ctx,
		`SELECT id, game_name, COALESCE(package_name,''), sort_order, COALESCE(created_at, NOW())
		 FROM sku_games ORDER BY sort_order ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.SkuGame, 0)
	for rows.Next() {
		var g model.SkuGame
		if err := rows.Scan(&g.ID, &g.GameName, &g.PackageName, &g.SortOrder, &g.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, nil
}

func (s *DBStore) GetGame(ctx context.Context, id int64) (*model.SkuGame, error) {
	var g model.SkuGame
	err := s.DB.QueryRowContext(ctx,
		`SELECT id, game_name, COALESCE(package_name,''), sort_order, COALESCE(created_at, NOW())
		 FROM sku_games WHERE id = ?`, id,
	).Scan(&g.ID, &g.GameName, &g.PackageName, &g.SortOrder, &g.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &g, nil
}

func (s *DBStore) CreateGame(ctx context.Context, name, pkg string, sortOrder int) (*model.SkuGame, error) {
	res, err := s.DB.ExecContext(ctx,
		`INSERT INTO sku_games (game_name, package_name, sort_order) VALUES (?, ?, ?)`,
		name, nullableStr(pkg), sortOrder,
	)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetGame(ctx, id)
}

func (s *DBStore) UpdateGame(ctx context.Context, id int64, name *string, pkg *string, sortOrder *int) (*model.SkuGame, error) {
	if name != nil {
		if _, err := s.DB.ExecContext(ctx, `UPDATE sku_games SET game_name = ? WHERE id = ?`, *name, id); err != nil {
			return nil, err
		}
	}
	if pkg != nil {
		if _, err := s.DB.ExecContext(ctx, `UPDATE sku_games SET package_name = ? WHERE id = ?`, *pkg, id); err != nil {
			return nil, err
		}
	}
	if sortOrder != nil {
		if _, err := s.DB.ExecContext(ctx, `UPDATE sku_games SET sort_order = ? WHERE id = ?`, *sortOrder, id); err != nil {
			return nil, err
		}
	}
	return s.GetGame(ctx, id)
}

func (s *DBStore) DeleteGame(ctx context.Context, id int64) (bool, error) {
	var cnt int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM sku_games WHERE id = ?`, id).Scan(&cnt); err != nil || cnt == 0 {
		return false, err
	}
	_, _ = s.DB.ExecContext(ctx, `UPDATE sku_catalog SET game_id = NULL WHERE game_id = ?`, id)
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sku_games WHERE id = ?`, id)
	return true, err
}

func (s *DBStore) ExistsGameName(ctx context.Context, name string, excludeID int64) (bool, error) {
	var cnt int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM sku_games WHERE game_name = ? AND id <> ?`, name, excludeID).Scan(&cnt)
	return cnt > 0, err
}

func (s *DBStore) ListCatalog(ctx context.Context, q string) ([]model.SkuCatalog, error) {
	var rows *sql.Rows
	var err error
	if strings.TrimSpace(q) == "" {
		rows, err = s.DB.QueryContext(ctx,
			`SELECT id, package_name, sku_id, product_type, COALESCE(sku_name,''), COALESCE(app_title,''), game_id
			 FROM sku_catalog ORDER BY id ASC`)
	} else {
		like := "%" + strings.TrimSpace(q) + "%"
		rows, err = s.DB.QueryContext(ctx,
			`SELECT id, package_name, sku_id, product_type, COALESCE(sku_name,''), COALESCE(app_title,''), game_id
			 FROM sku_catalog WHERE package_name LIKE ? OR sku_id LIKE ? ORDER BY id ASC`, like, like)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.SkuCatalog, 0)
	for rows.Next() {
		var c model.SkuCatalog
		var gid sql.NullInt64
		if err := rows.Scan(&c.ID, &c.PackageName, &c.SkuID, &c.ProductType, &c.SkuName, &c.AppTitle, &gid); err != nil {
			return nil, err
		}
		if gid.Valid {
			v := gid.Int64
			c.GameID = &v
		}
		out = append(out, c)
	}
	return out, nil
}

func (s *DBStore) FindPackagesBySkuID(ctx context.Context, skuID string) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT DISTINCT package_name FROM sku_catalog WHERE sku_id = ? AND package_name <> ''`, skuID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var pkgs []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err == nil && p != "" {
			pkgs = append(pkgs, p)
		}
	}
	return pkgs, nil
}

func (s *DBStore) GetCatalogByID(ctx context.Context, id int64) (*model.SkuCatalog, error) {
	var c model.SkuCatalog
	var gid sql.NullInt64
	err := s.DB.QueryRowContext(ctx,
		`SELECT id, package_name, sku_id, product_type, COALESCE(sku_name,''), COALESCE(app_title,''), game_id
		 FROM sku_catalog WHERE id = ?`, id,
	).Scan(&c.ID, &c.PackageName, &c.SkuID, &c.ProductType, &c.SkuName, &c.AppTitle, &gid)
	if err != nil {
		return nil, err
	}
	if gid.Valid {
		v := gid.Int64
		c.GameID = &v
	}
	return &c, nil
}

func (s *DBStore) UpsertCatalog(ctx context.Context, c model.SkuCatalog, updateGameID bool) (*model.SkuCatalog, error) {
	if c.ID > 0 {
		if updateGameID {
			_, err := s.DB.ExecContext(ctx,
				`UPDATE sku_catalog SET package_name=?, sku_id=?, product_type=?, sku_name=?, app_title=?, game_id=? WHERE id=?`,
				c.PackageName, c.SkuID, c.ProductType, nullableStr(c.SkuName), nullableStr(c.AppTitle), nullableInt64(c.GameID), c.ID,
			)
			if err != nil {
				return nil, err
			}
		} else {
			_, err := s.DB.ExecContext(ctx,
				`UPDATE sku_catalog SET package_name=?, sku_id=?, product_type=?, sku_name=?, app_title=? WHERE id=?`,
				c.PackageName, c.SkuID, c.ProductType, nullableStr(c.SkuName), nullableStr(c.AppTitle), c.ID,
			)
			if err != nil {
				return nil, err
			}
		}
		return s.GetCatalogByID(ctx, c.ID)
	}

	var existingID int64
	err := s.DB.QueryRowContext(ctx,
		`SELECT id FROM sku_catalog WHERE package_name=? AND sku_id=? AND product_type=?`,
		c.PackageName, c.SkuID, c.ProductType,
	).Scan(&existingID)
	if err == nil {
		c.ID = existingID
		existing, _ := s.GetCatalogByID(ctx, existingID)
		if existing != nil {
			if c.SkuName == "" {
				c.SkuName = existing.SkuName
			}
			if c.AppTitle == "" {
				c.AppTitle = existing.AppTitle
			}
			if !updateGameID {
				c.GameID = existing.GameID
			}
		}
		return s.UpsertCatalog(ctx, c, updateGameID)
	}

	res, err := s.DB.ExecContext(ctx,
		`INSERT INTO sku_catalog (package_name, sku_id, product_type, sku_name, app_title, game_id) VALUES (?, ?, ?, ?, ?, ?)`,
		c.PackageName, c.SkuID, c.ProductType, nullableStr(c.SkuName), nullableStr(c.AppTitle), nullableInt64(c.GameID),
	)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetCatalogByID(ctx, id)
}

func (s *DBStore) AutoRecordCatalogIfAbsentName(ctx context.Context, pkg, sku, ptype, title string) {
	if pkg == "" || sku == "" {
		return
	}
	var existingID int64
	var existingName sql.NullString
	err := s.DB.QueryRowContext(ctx,
		`SELECT id, sku_name FROM sku_catalog WHERE package_name=? AND sku_id=? AND product_type=?`,
		pkg, sku, ptype,
	).Scan(&existingID, &existingName)
	if err == nil {
		if (!existingName.Valid || strings.TrimSpace(existingName.String) == "") && strings.TrimSpace(title) != "" {
			_, _ = s.DB.ExecContext(ctx, `UPDATE sku_catalog SET sku_name = ? WHERE id = ?`, truncateStr(title, 255), existingID)
		}
		return
	}
	_, _ = s.DB.ExecContext(ctx,
		`INSERT IGNORE INTO sku_catalog (package_name, sku_id, product_type, sku_name) VALUES (?, ?, ?, ?)`,
		pkg, sku, ptype, nullableStr(truncateStr(title, 255)),
	)
}

func (s *DBStore) DeleteCatalog(ctx context.Context, id int64) (bool, error) {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM sku_catalog WHERE id = ?`, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *DBStore) SaveSnapshot(ctx context.Context, userID int64, item model.SkuPriceResult) {
	purch := 0
	if item.Purchasable {
		purch = 1
	}
	var titleStr, curStr, fmtStr, errStr sql.NullString
	if item.Title != nil {
		titleStr = sql.NullString{String: truncateStr(*item.Title, 255), Valid: true}
	}
	if item.CurrencyCode != nil {
		curStr = sql.NullString{String: truncateStr(*item.CurrencyCode, 16), Valid: true}
	}
	if item.FormattedPrice != nil {
		fmtStr = sql.NullString{String: truncateStr(*item.FormattedPrice, 64), Valid: true}
	}
	if item.Error != nil {
		errStr = sql.NullString{String: truncateStr(*item.Error, 512), Valid: true}
	}
	_, _ = s.DB.ExecContext(ctx,
		`INSERT INTO sku_price_snapshots
		 (user_id, package_name, sku_id, product_type, country_code, purchasable, price, price_amount_micros, currency_code, formatted_price, title, source, error)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		userID, item.PackageName, item.SkuID, item.ProductType, item.CountryCode, purch,
		item.Price, item.PriceAmountMicros, curStr, fmtStr, titleStr, truncateStr(item.Source, 32), errStr,
	)
}

func (s *DBStore) CountSnapshotsByUser(ctx context.Context, userID int64) int64 {
	var c int64
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM sku_price_snapshots WHERE user_id = ?`, userID).Scan(&c)
	return c
}

func (s *DBStore) ListSnapshots(ctx context.Context, userID *int64, page, size int) (model.PageResponse[model.SkuPriceSnapshot], error) {
	if page < 0 {
		page = 0
	}
	if size <= 0 {
		size = 20
	}
	var total int64
	var rows *sql.Rows
	var err error
	if userID == nil {
		_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM sku_price_snapshots`).Scan(&total)
		rows, err = s.DB.QueryContext(ctx,
			`SELECT id, user_id, package_name, sku_id, product_type, country_code, purchasable, price, price_amount_micros,
			 currency_code, formatted_price, title, source, error, fetched_at
			 FROM sku_price_snapshots ORDER BY fetched_at DESC, id DESC LIMIT ? OFFSET ?`, size, page*size)
	} else {
		_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM sku_price_snapshots WHERE user_id = ?`, *userID).Scan(&total)
		rows, err = s.DB.QueryContext(ctx,
			`SELECT id, user_id, package_name, sku_id, product_type, country_code, purchasable, price, price_amount_micros,
			 currency_code, formatted_price, title, source, error, fetched_at
			 FROM sku_price_snapshots WHERE user_id = ? ORDER BY fetched_at DESC, id DESC LIMIT ? OFFSET ?`, *userID, size, page*size)
	}
	if err != nil {
		return model.PageResponse[model.SkuPriceSnapshot]{}, err
	}
	defer rows.Close()
	items := scanSnapshots(rows)
	pages := (total + int64(size) - 1) / int64(size)
	return model.PageResponse[model.SkuPriceSnapshot]{
		Content:       items,
		TotalElements: total,
		TotalPages:    pages,
		Number:        page,
		Size:          size,
	}, nil
}

func (s *DBStore) CompareSnapshots(ctx context.Context, pkg, skuID string) ([]model.SkuPriceSnapshot, error) {
	rows, err := s.DB.QueryContext(ctx,
		`SELECT id, user_id, package_name, sku_id, product_type, country_code, purchasable, price, price_amount_micros,
		 currency_code, formatted_price, title, source, error, fetched_at
		 FROM sku_price_snapshots WHERE package_name = ? AND sku_id = ? ORDER BY fetched_at DESC LIMIT 50`, pkg, skuID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSnapshots(rows), nil
}

func scanSnapshots(rows *sql.Rows) []model.SkuPriceSnapshot {
	out := make([]model.SkuPriceSnapshot, 0)
	for rows.Next() {
		var snap model.SkuPriceSnapshot
		var uid sql.NullInt64
		var price sql.NullFloat64
		var micros sql.NullInt64
		var cur, fp, title, errStr sql.NullString
		if err := rows.Scan(
			&snap.ID, &uid, &snap.PackageName, &snap.SkuID, &snap.ProductType, &snap.CountryCode, &snap.Purchasable,
			&price, &micros, &cur, &fp, &title, &snap.Source, &errStr, &snap.FetchedAt,
		); err != nil {
			continue
		}
		if uid.Valid {
			v := uid.Int64
			snap.UserID = &v
		}
		if price.Valid {
			v := price.Float64
			snap.Price = &v
		}
		if micros.Valid {
			v := micros.Int64
			snap.PriceAmountMicros = &v
		}
		if cur.Valid {
			v := cur.String
			snap.CurrencyCode = &v
		}
		if fp.Valid {
			v := fp.String
			snap.FormattedPrice = &v
		}
		if title.Valid {
			v := title.String
			snap.Title = &v
		}
		if errStr.Valid {
			v := errStr.String
			snap.Error = &v
		}
		out = append(out, snap)
	}
	return out
}

func (s *DBStore) CreateBatchTask(ctx context.Context, userID int64, taskName string, total int) (*model.BatchQueryTask, error) {
	res, err := s.DB.ExecContext(ctx,
		`INSERT INTO batch_query_task (user_id, task_name, total_count, success_count, fail_count, status) VALUES (?, ?, ?, 0, 0, 'PENDING')`,
		userID, taskName, total,
	)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetBatchTask(ctx, id)
}

func (s *DBStore) GetBatchTask(ctx context.Context, id int64) (*model.BatchQueryTask, error) {
	var t model.BatchQueryTask
	var rj sql.NullString
	err := s.DB.QueryRowContext(ctx,
		`SELECT id, user_id, COALESCE(task_name,''), total_count, success_count, fail_count, status, result_json, created_at
		 FROM batch_query_task WHERE id = ?`, id,
	).Scan(&t.ID, &t.UserID, &t.TaskName, &t.TotalCount, &t.SuccessCount, &t.FailCount, &t.Status, &rj, &t.CreatedAt)
	if err != nil {
		return nil, err
	}
	if rj.Valid {
		t.ResultJSON = &rj.String
	}
	return &t, nil
}

func (s *DBStore) UpdateBatchTask(ctx context.Context, id int64, status string, okCount, failCount int, resultJSON string) {
	_, _ = s.DB.ExecContext(ctx,
		`UPDATE batch_query_task SET status = ?, success_count = ?, fail_count = ?, result_json = ? WHERE id = ?`,
		status, okCount, failCount, nullableStr(resultJSON), id,
	)
}

func (s *DBStore) ListBatchTasks(ctx context.Context, userID *int64) ([]model.BatchQueryTask, error) {
	var rows *sql.Rows
	var err error
	if userID == nil {
		rows, err = s.DB.QueryContext(ctx,
			`SELECT id, user_id, COALESCE(task_name,''), total_count, success_count, fail_count, status, result_json, created_at
			 FROM batch_query_task ORDER BY created_at DESC, id DESC`)
	} else {
		rows, err = s.DB.QueryContext(ctx,
			`SELECT id, user_id, COALESCE(task_name,''), total_count, success_count, fail_count, status, result_json, created_at
			 FROM batch_query_task WHERE user_id = ? ORDER BY created_at DESC, id DESC`, *userID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.BatchQueryTask, 0)
	for rows.Next() {
		var t model.BatchQueryTask
		var rj sql.NullString
		if err := rows.Scan(&t.ID, &t.UserID, &t.TaskName, &t.TotalCount, &t.SuccessCount, &t.FailCount, &t.Status, &rj, &t.CreatedAt); err != nil {
			return nil, err
		}
		if rj.Valid {
			t.ResultJSON = &rj.String
		}
		out = append(out, t)
	}
	return out, nil
}

func nullableInt64(v *int64) sql.NullInt64 {
	if v == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: *v, Valid: true}
}

func truncateStr(s string, maxLen int) string {
	r := []rune(s)
	if len(r) <= maxLen {
		return s
	}
	return string(r[:maxLen])
}
