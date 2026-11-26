package model

import "time"

type SysMenu struct {
	ID        int64  `json:"id"`
	ParentID  int64  `json:"parentId"`
	MenuType  string `json:"menuType"`
	Title     string `json:"title"`
	Path      string `json:"path"`
	Component string `json:"component"`
	PermCode  string `json:"permCode"`
	SortOrder int    `json:"sortOrder"`
}

type SysRole struct {
	ID        int64     `json:"id"`
	RoleCode  string    `json:"roleCode"`
	RoleName  string    `json:"roleName"`
	DataScope int       `json:"dataScope"`
	Status    int       `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
	Menus     []SysMenu `json:"menus"`
}

type SysUser struct {
	ID               int64      `json:"id"`
	Username         string     `json:"username"`
	Email            *string    `json:"email"`
	PasswordHash     string     `json:"-"`
	Nickname         string     `json:"nickname"`
	Status           int        `json:"status"`
	DailyQuota       int        `json:"dailyQuota"`
	AllowedCountries string     `json:"allowedCountries"`
	ExpireAt         *time.Time `json:"expireAt"`
	ApiKey           *string    `json:"apiKey"`
	CreatedAt        time.Time  `json:"createdAt"`
	Roles            []SysRole  `json:"roles"`
}

type UserPrincipal struct {
	User            SysUser
	RoleCodes       []string
	Permissions     []string
	PermSet         map[string]bool
	Menus           []SysMenu
	GlobalDataScope bool
}

type SysAuditLog struct {
	ID        int64     `json:"id"`
	UserID    *int64    `json:"userId"`
	Username  string    `json:"username"`
	Action    string    `json:"action"`
	Target    string    `json:"target"`
	Detail    string    `json:"detail"`
	IP        string    `json:"ip"`
	CreatedAt time.Time `json:"createdAt"`
}

type ProxyPool struct {
	ID            int64      `json:"id"`
	CountryCode   string     `json:"countryCode"`
	ProxyURL      string     `json:"proxyUrl"`
	Status        int        `json:"status"`
	LatencyMs     int        `json:"latencyMs"`
	LastCheckedAt *time.Time `json:"lastCheckedAt"`
}

type GpAccountPool struct {
	ID             int64      `json:"id"`
	CountryCode    string     `json:"countryCode"`
	Label          string     `json:"label"`
	Email          string     `json:"email"`
	GsfID          string     `json:"gsfId"`
	AasTokenEnc    string     `json:"-"`
	AuthTokenEnc   string     `json:"-"`
	AcceptLanguage string     `json:"acceptLanguage"`
	ProxyID        *int64     `json:"proxyId"`
	Enabled        int        `json:"enabled"`
	FailCount      int        `json:"failCount"`
	LastError      string     `json:"lastError"`
	LastUsedAt     *time.Time `json:"lastUsedAt"`
	CreatedAt      time.Time  `json:"createdAt"`
}

type SkuGame struct {
	ID          int64     `json:"id"`
	GameName    string    `json:"gameName"`
	PackageName string    `json:"packageName"`
	SortOrder   int       `json:"sortOrder"`
	CreatedAt   time.Time `json:"createdAt"`
}

type SkuCatalog struct {
	ID          int64  `json:"id"`
	PackageName string `json:"packageName"`
	SkuID       string `json:"skuId"`
	ProductType string `json:"productType"`
	SkuName     string `json:"skuName"`
	AppTitle    string `json:"appTitle"`
	GameID      *int64 `json:"gameId"`
}

type SkuPriceSnapshot struct {
	ID                    int64     `json:"id"`
	UserID                *int64    `json:"userId"`
	PackageName           string    `json:"packageName"`
	SkuID                 string    `json:"skuId"`
	ProductType           string    `json:"productType"`
	CountryCode           string    `json:"countryCode"`
	Purchasable           int       `json:"purchasable"`
	Price                 *float64  `json:"price"`
	PriceAmountMicros     *int64    `json:"priceAmountMicros"`
	CurrencyCode          *string   `json:"currencyCode"`
	FormattedPrice        *string   `json:"formattedPrice"`
	Title                 *string   `json:"title"`
	SubscriptionPhasesRaw *string   `json:"subscriptionPhasesJson,omitempty"`
	Source                string    `json:"source"`
	Error                 *string   `json:"error"`
	FetchedAt             time.Time `json:"fetchedAt"`
}

type BatchQueryTask struct {
	ID           int64     `json:"id"`
	UserID       int64     `json:"userId"`
	TaskName     string    `json:"taskName"`
	TotalCount   int       `json:"totalCount"`
	SuccessCount int       `json:"successCount"`
	FailCount    int       `json:"failCount"`
	Status       string    `json:"status"`
	ResultJSON   *string   `json:"resultJson"`
	CreatedAt    time.Time `json:"createdAt"`
}

type SysConfig struct {
	ConfigKey   string `json:"configKey"`
	ConfigValue string `json:"configValue"`
	Description string `json:"description"`
}

type SubscriptionPhase struct {
	OfferID           string   `json:"offer_id,omitempty"`
	BasePlanID        string   `json:"base_plan_id,omitempty"`
	BillingPeriod     string   `json:"billing_period,omitempty"`
	Price             *float64 `json:"price"`
	PriceAmountMicros *int64   `json:"price_amount_micros"`
	CurrencyCode      string   `json:"currency_code,omitempty"`
	FormattedPrice    string   `json:"formatted_price,omitempty"`
}

// SkuPriceResult uses snake_case fields matching the frontend QueryView & worker API contract.
type SkuPriceResult struct {
	PackageName        string              `json:"package_name"`
	SkuID              string              `json:"sku_id"`
	ProductType        string              `json:"product_type"`
	CountryCode        string              `json:"country_code"`
	Purchasable        bool                `json:"purchasable"`
	Price              *float64            `json:"price"`
	PriceAmountMicros  *int64              `json:"price_amount_micros"`
	CurrencyCode       *string             `json:"currency_code"`
	FormattedPrice     *string             `json:"formatted_price"`
	Title              *string             `json:"title"`
	Description        *string             `json:"description,omitempty"`
	SubscriptionPhases []SubscriptionPhase `json:"subscription_phases"`
	CnyPrice           *float64            `json:"cny_price"`
	Source             string              `json:"source"`
	Error              *string             `json:"error"`
}

type PageResponse[T any] struct {
	Content       []T   `json:"content"`
	TotalElements int64 `json:"totalElements"`
	TotalPages    int64 `json:"totalPages"`
	Number        int   `json:"number"`
	Size          int   `json:"size"`
}
