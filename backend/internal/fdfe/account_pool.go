package fdfe

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	AuthURL    = "https://android.clients.google.com/auth"
	CheckinURL = "https://android.clients.google.com/checkin"
	DefaultUA  = "Android-Finsky/43.2.21-31%20%5B0%5D%20%5BPR%5D%20686521303 " +
		"(api=3,versionCode=84322130,sdk=34,device=husky,hardware=husky," +
		"product=husky,platformVersionRelease=14,model=Pixel%208%20Pro," +
		"buildId=AP2A.240905.003,isWideScreen=0,supportedAbis=arm64-v8a;armeabi-v7a;armeabi)"

	MaxFailCount          = 3
	MinRequestIntervalSec = 1.5
)

var (
	clientCacheMu sync.Mutex
	clientCache   = make(map[string]*http.Client)
)

func httpClientForProxy(proxyURL, defaultProxy string, timeout time.Duration) *http.Client {
	effective := strings.TrimSpace(proxyURL)
	if effective == "" {
		effective = strings.TrimSpace(defaultProxy)
	}
	key := fmt.Sprintf("%s|%d", effective, timeout)

	clientCacheMu.Lock()
	defer clientCacheMu.Unlock()
	if c, ok := clientCache[key]; ok {
		return c
	}

	tr := &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 20,
		IdleConnTimeout:     90 * time.Second,
	}
	if effective != "" {
		if u, err := url.Parse(effective); err == nil {
			tr.Proxy = http.ProxyURL(u)
		}
	} else {
		tr.Proxy = http.ProxyFromEnvironment
	}
	c := &http.Client{
		Transport: tr,
		Timeout:   timeout,
	}
	clientCache[key] = c
	return c
}

func maskSecret(val string) string {
	if val == "" {
		return ""
	}
	if len(val) <= 10 {
		return strings.Repeat("*", len(val))
	}
	return val[:6] + "..." + val[len(val)-4:]
}

func shortUUID() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

type accountStorage struct {
	ID             string `json:"id"`
	CountryCode    string `json:"country_code"`
	Label          string `json:"label"`
	Email          string `json:"email"`
	GsfID          string `json:"gsf_id"`
	AuthToken      string `json:"auth_token"`
	AasToken       string `json:"aas_token"`
	TokenType      string `json:"token_type"`
	AcceptLanguage string `json:"accept_language"`
	Proxy          string `json:"proxy"`
	Enabled        bool   `json:"enabled"`
	FailCount      int    `json:"fail_count"`
	LastError      string `json:"last_error"`
}

type PublicAccount struct {
	ID              string `json:"id"`
	CountryCode     string `json:"country_code"`
	Label           string `json:"label"`
	Email           string `json:"email"`
	GsfID           string `json:"gsf_id"`
	AuthTokenMasked string `json:"auth_token_masked"`
	AasTokenMasked  string `json:"aas_token_masked"`
	HasAuthToken    bool   `json:"has_auth_token"`
	HasAasToken     bool   `json:"has_aas_token"`
	TokenType       string `json:"token_type"`
	AcceptLanguage  string `json:"accept_language"`
	Proxy           string `json:"proxy"`
	Enabled         bool   `json:"enabled"`
	Ready           bool   `json:"ready"`
	FailCount       int    `json:"fail_count"`
	LastError       string `json:"last_error"`
}

type AccountConfig struct {
	mu             sync.Mutex
	ID             string
	CountryCode    string
	Label          string
	Email          string
	GsfID          string
	AuthToken      string
	AasToken       string
	TokenType      string
	AcceptLanguage string
	Proxy          string
	Enabled        bool
	TokenExpiresAt float64
	FailCount      int
	LastError      string
	LastRequestAt  time.Time
	DefaultProxy   string
}

func (a *AccountConfig) normalize() {
	a.CountryCode = strings.ToUpper(strings.TrimSpace(a.CountryCode))
	if a.CountryCode == "" {
		a.CountryCode = "US"
	}
	if a.ID == "" {
		a.ID = shortUUID()
	}
	if a.TokenType == "" {
		a.TokenType = "Bearer"
	}
	if a.AcceptLanguage == "" {
		a.AcceptLanguage = "en-US"
	}
	a.Proxy = strings.TrimSpace(a.Proxy)
}

func (a *AccountConfig) IsReady() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.Enabled && (a.AuthToken != "" || a.AasToken != "")
}

func (a *AccountConfig) ToStorage() accountStorage {
	a.mu.Lock()
	defer a.mu.Unlock()
	return accountStorage{
		ID:             a.ID,
		CountryCode:    a.CountryCode,
		Label:          a.Label,
		Email:          a.Email,
		GsfID:          a.GsfID,
		AuthToken:      a.AuthToken,
		AasToken:       a.AasToken,
		TokenType:      a.TokenType,
		AcceptLanguage: a.AcceptLanguage,
		Proxy:          a.Proxy,
		Enabled:        a.Enabled,
		FailCount:      a.FailCount,
		LastError:      a.LastError,
	}
}

func (a *AccountConfig) ToPublic() PublicAccount {
	a.mu.Lock()
	defer a.mu.Unlock()
	ready := a.Enabled && (a.AuthToken != "" || a.AasToken != "")
	return PublicAccount{
		ID:              a.ID,
		CountryCode:     a.CountryCode,
		Label:           a.Label,
		Email:           a.Email,
		GsfID:           a.GsfID,
		AuthTokenMasked: maskSecret(a.AuthToken),
		AasTokenMasked:  maskSecret(a.AasToken),
		HasAuthToken:    a.AuthToken != "",
		HasAasToken:     a.AasToken != "",
		TokenType:       a.TokenType,
		AcceptLanguage:  a.AcceptLanguage,
		Proxy:           a.Proxy,
		Enabled:         a.Enabled,
		Ready:           ready,
		FailCount:       a.FailCount,
		LastError:       a.LastError,
	}
}

func (a *AccountConfig) RecordSuccess() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.FailCount = 0
	a.LastError = ""
	a.LastRequestAt = time.Now()
}

func (a *AccountConfig) RecordFailure(errMsg string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.FailCount++
	a.LastRequestAt = time.Now()
	if a.FailCount >= MaxFailCount {
		a.Enabled = false
		a.LastError = fmt.Sprintf("[AUTO-DISABLED after %d failures] %s", a.FailCount, errMsg)
	} else {
		a.LastError = errMsg
	}
}

// ThrottleWait enforces per-account request interval without holding the global pool lock.
func (a *AccountConfig) ThrottleWait() {
	a.mu.Lock()
	last := a.LastRequestAt
	a.mu.Unlock()
	if last.IsZero() {
		return
	}
	minInterval := time.Duration(MinRequestIntervalSec * float64(time.Second))
	if elapsed := time.Since(last); elapsed < minInterval {
		time.Sleep(minInterval - elapsed)
	}
}

func PerformAndroidCheckin(locale, proxyURL, defaultProxy string, timeout time.Duration) (*CheckinResult, error) {
	payload := EncodeCheckinRequest(locale, "America/New_York")
	req, err := http.NewRequest(http.MethodPost, CheckinURL, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-protobuffer")
	req.Header.Set("User-Agent", "Android-Checkin/2.0 (husky AP2A.240905.003); gzip")

	client := httpClientForProxy(proxyURL, defaultProxy, timeout)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		msg := string(body)
		if len(msg) > 200 {
			msg = msg[:200]
		}
		return nil, fmt.Errorf("Google 设备注册 (Checkin) 失败 (HTTP %d): %s", resp.StatusCode, msg)
	}
	return DecodeCheckinResponse(body)
}

func (a *AccountConfig) EnsureGsfID(timeout time.Duration) (string, error) {
	a.mu.Lock()
	if a.GsfID != "" {
		id := a.GsfID
		a.mu.Unlock()
		return id, nil
	}
	locale := strings.ReplaceAll(a.AcceptLanguage, "-", "_")
	proxy := a.Proxy
	defProxy := a.DefaultProxy
	a.mu.Unlock()

	res, err := PerformAndroidCheckin(locale, proxy, defProxy, timeout)
	if err != nil {
		return "", err
	}
	a.mu.Lock()
	a.GsfID = res.GsfIDHex
	a.LastError = ""
	a.mu.Unlock()
	return res.GsfIDHex, nil
}

func parseAuthKV(text string) map[string]string {
	kv := make(map[string]string)
	for _, line := range strings.Split(text, "\n") {
		if idx := strings.IndexByte(line, '='); idx >= 0 {
			k := strings.TrimSpace(line[:idx])
			v := strings.TrimSpace(line[idx+1:])
			kv[k] = v
		}
	}
	return kv
}

func (a *AccountConfig) exchangeOAuthToAAS(oauthToken string, timeout time.Duration) (string, error) {
	a.mu.Lock()
	gsfID := a.GsfID
	cc := strings.ToLower(a.CountryCode)
	lang := strings.ReplaceAll(a.AcceptLanguage, "-", "_")
	email := a.Email
	proxy := a.Proxy
	defProxy := a.DefaultProxy
	a.mu.Unlock()

	form := url.Values{}
	form.Set("accountType", "HOSTED_OR_GOOGLE")
	form.Set("has_permission", "1")
	form.Set("add_account", "1")
	form.Set("ACCESS_TOKEN", "1")
	form.Set("Token", oauthToken)
	form.Set("service", "ac2dm")
	form.Set("source", "android")
	form.Set("androidId", gsfID)
	form.Set("device_country", cc)
	form.Set("operatorCountry", cc)
	form.Set("lang", lang)
	form.Set("sdk_version", "34")
	if email != "" {
		form.Set("Email", email)
	}

	req, err := http.NewRequest(http.MethodPost, AuthURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "GoogleAuth/1.4 (husky AP2A.240905.003); gzip")
	req.Header.Set("device", gsfID)
	req.Header.Set("app", "com.google.android.gms")

	resp, err := httpClientForProxy(proxy, defProxy, timeout).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	kv := parseAuthKV(string(raw))
	tok, ok := kv["Token"]
	if !ok || tok == "" {
		errMsg := kv["Error"]
		if errMsg == "" {
			errMsg = strings.TrimSpace(string(raw))
			if len(errMsg) > 300 {
				errMsg = errMsg[:300]
			}
		}
		return "", fmt.Errorf("oauth2_4 换取 AAS 令牌失败 (HTTP %d): %s", resp.StatusCode, errMsg)
	}
	return tok, nil
}

func (a *AccountConfig) RefreshFromAAS(timeout time.Duration) (string, error) {
	a.mu.Lock()
	email := a.Email
	aas := a.AasToken
	gsfID := a.GsfID
	cc := strings.ToLower(a.CountryCode)
	lang := strings.ReplaceAll(a.AcceptLanguage, "-", "_")
	proxy := a.Proxy
	defProxy := a.DefaultProxy
	a.mu.Unlock()

	form := url.Values{}
	form.Set("accountType", "HOSTED_OR_GOOGLE")
	form.Set("Email", email)
	form.Set("has_permission", "1")
	form.Set("Token", aas)
	form.Set("service", "oauth2:https://www.googleapis.com/auth/googleplay")
	form.Set("source", "android")
	form.Set("androidId", gsfID)
	form.Set("app", "com.android.vending")
	form.Set("client_sig", "38918a453d07199354f8b19af05ec6562ced5788")
	form.Set("device_country", cc)
	form.Set("operatorCountry", cc)
	form.Set("lang", lang)
	form.Set("sdk_version", "34")

	req, err := http.NewRequest(http.MethodPost, AuthURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "GoogleAuth/1.4 (husky AP2A.240905.003); gzip")
	req.Header.Set("device", gsfID)
	req.Header.Set("app", "com.android.vending")

	resp, err := httpClientForProxy(proxy, defProxy, timeout).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	kv := parseAuthKV(string(raw))
	authTok, ok := kv["Auth"]
	if !ok || authTok == "" {
		errMsg := kv["Error"]
		if errMsg == "" {
			errMsg = strings.TrimSpace(string(raw))
			if len(errMsg) > 300 {
				errMsg = errMsg[:300]
			}
		}
		a.mu.Lock()
		a.LastError = "AAS 换取令牌失败: " + errMsg
		a.mu.Unlock()
		return "", fmt.Errorf("AAS 换取访问令牌失败 (HTTP %d): %s", resp.StatusCode, errMsg)
	}

	exp := float64(time.Now().Unix() + 3000)
	if expStr := kv["Expiry"]; expStr != "" {
		if v, err := strconv.ParseInt(expStr, 10, 64); err == nil && v > 0 {
			exp = float64(v)
		}
	}
	a.mu.Lock()
	a.AuthToken = authTok
	a.TokenType = "Bearer"
	a.TokenExpiresAt = exp
	a.LastError = ""
	a.mu.Unlock()
	return authTok, nil
}

func (a *AccountConfig) EnsureAuthToken(timeout time.Duration) (string, error) {
	a.mu.Lock()
	if strings.HasPrefix(a.AuthToken, "Bearer ") {
		a.AuthToken = strings.TrimSpace(a.AuthToken[7:])
	}
	if strings.HasPrefix(a.AasToken, "Bearer ") {
		a.AasToken = strings.TrimSpace(a.AasToken[7:])
	}
	if strings.HasPrefix(a.AasToken, "ya29.") && a.AuthToken == "" {
		a.AuthToken = a.AasToken
		a.AasToken = ""
		a.TokenExpiresAt = 0
	}
	authTok := a.AuthToken
	aasTok := a.AasToken
	exp := a.TokenExpiresAt
	cc := a.CountryCode
	id := a.ID
	a.mu.Unlock()

	if strings.HasPrefix(authTok, "oauth2_4/") {
		newAas, err := a.exchangeOAuthToAAS(authTok, timeout)
		if err != nil {
			return "", err
		}
		a.mu.Lock()
		a.AasToken = newAas
		a.AuthToken = ""
		a.TokenExpiresAt = 0
		a.mu.Unlock()
		aasTok = newAas
		authTok = ""
		exp = 0
	} else if strings.HasPrefix(aasTok, "oauth2_4/") {
		newAas, err := a.exchangeOAuthToAAS(aasTok, timeout)
		if err != nil {
			return "", err
		}
		a.mu.Lock()
		a.AasToken = newAas
		a.TokenExpiresAt = 0
		a.mu.Unlock()
		aasTok = newAas
		exp = 0
	}

	now := float64(time.Now().Unix())
	if authTok != "" && (exp == 0 || now < exp-60) {
		return authTok, nil
	}
	if aasTok == "" {
		return "", fmt.Errorf("账号 [%s/%s] 缺少有效的 Auth Token 或 AAS Token", cc, id)
	}
	return a.RefreshFromAAS(timeout)
}

// AccountPool is a thread-safe, country-indexed Google account pool backed by accounts.json.
type AccountPool struct {
	accountsPath string
	defaultProxy string
	mu           sync.Mutex
	accounts     []*AccountConfig
	rrIndex      map[string]int
}

func NewAccountPool(accountsPath, defaultProxy string) (*AccountPool, error) {
	p := &AccountPool{
		accountsPath: accountsPath,
		defaultProxy: defaultProxy,
		rrIndex:      make(map[string]int),
	}
	if err := p.Reload(); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *AccountPool) Reload() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.accounts = nil
	if p.accountsPath == "" {
		return nil
	}
	raw, err := os.ReadFile(p.accountsPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return nil
	}
	var items []accountStorage
	if raw[0] == '[' {
		if err := json.Unmarshal(raw, &items); err != nil {
			return err
		}
	} else {
		var wrapper struct {
			Accounts []accountStorage `json:"accounts"`
		}
		if err := json.Unmarshal(raw, &wrapper); err != nil {
			return err
		}
		items = wrapper.Accounts
	}
	for _, it := range items {
		acc := &AccountConfig{
			ID:             strings.TrimSpace(it.ID),
			CountryCode:    it.CountryCode,
			Label:          strings.TrimSpace(it.Label),
			Email:          strings.TrimSpace(it.Email),
			GsfID:          strings.TrimSpace(it.GsfID),
			AuthToken:      strings.TrimSpace(it.AuthToken),
			AasToken:       strings.TrimSpace(it.AasToken),
			TokenType:      strings.TrimSpace(it.TokenType),
			AcceptLanguage: strings.TrimSpace(it.AcceptLanguage),
			Proxy:          strings.TrimSpace(it.Proxy),
			Enabled:        it.Enabled,
			FailCount:      it.FailCount,
			LastError:      strings.TrimSpace(it.LastError),
			DefaultProxy:   p.defaultProxy,
		}
		acc.normalize()
		p.accounts = append(p.accounts, acc)
	}
	return nil
}

func (p *AccountPool) saveLocked() error {
	if p.accountsPath == "" {
		return nil
	}
	if dir := filepath.Dir(p.accountsPath); dir != "" && dir != "." {
		_ = os.MkdirAll(dir, 0755)
	}
	list := make([]accountStorage, 0, len(p.accounts))
	for _, acc := range p.accounts {
		list = append(list, acc.ToStorage())
	}
	payload := struct {
		Accounts []accountStorage `json:"accounts"`
	}{Accounts: list}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	// Write directly instead of atomic rename so single-file Docker bind mounts remain writable without EBUSY.
	return os.WriteFile(p.accountsPath, data, 0644)
}

func (p *AccountPool) SaveAll() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.saveLocked()
}

func (p *AccountPool) ListAccounts() []PublicAccount {
	p.mu.Lock()
	accs := append([]*AccountConfig(nil), p.accounts...)
	p.mu.Unlock()
	out := make([]PublicAccount, 0, len(accs))
	for _, a := range accs {
		out = append(out, a.ToPublic())
	}
	return out
}

func (p *AccountPool) ConfiguredCountries() []string {
	p.mu.Lock()
	accs := append([]*AccountConfig(nil), p.accounts...)
	p.mu.Unlock()
	seen := make(map[string]struct{})
	for _, a := range accs {
		if a.IsReady() {
			seen[a.CountryCode] = struct{}{}
		}
	}
	out := make([]string, 0, len(seen))
	for cc := range seen {
		out = append(out, cc)
	}
	sort.Strings(out)
	return out
}

type CountryCount struct {
	CountryCode  string `json:"countryCode"`
	EnabledCount int    `json:"enabledCount"`
	TotalCount   int    `json:"totalCount"`
}

func (p *AccountPool) CountryCounts() map[string][2]int {
	p.mu.Lock()
	accs := append([]*AccountConfig(nil), p.accounts...)
	p.mu.Unlock()
	counts := make(map[string][2]int)
	for _, a := range accs {
		a.mu.Lock()
		cc := a.CountryCode
		enabled := a.Enabled
		a.mu.Unlock()
		if cc == "" {
			continue
		}
		arr := counts[cc]
		arr[1]++
		if enabled {
			arr[0]++
		}
		counts[cc] = arr
	}
	return counts
}

type AccountInput struct {
	ID             string `json:"id"`
	CountryCode    string `json:"country_code"`
	Label          string `json:"label"`
	Email          string `json:"email"`
	GsfID          string `json:"gsf_id"`
	AuthToken      string `json:"auth_token"`
	AasToken       string `json:"aas_token"`
	TokenType      string `json:"token_type"`
	AcceptLanguage string `json:"accept_language"`
	Proxy          string `json:"proxy"`
	Enabled        *bool  `json:"enabled"`
}

func (p *AccountPool) newFromInput(in AccountInput) *AccountConfig {
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	acc := &AccountConfig{
		ID:             strings.TrimSpace(in.ID),
		CountryCode:    in.CountryCode,
		Label:          strings.TrimSpace(in.Label),
		Email:          strings.TrimSpace(in.Email),
		GsfID:          strings.TrimSpace(in.GsfID),
		AuthToken:      strings.TrimSpace(in.AuthToken),
		AasToken:       strings.TrimSpace(in.AasToken),
		TokenType:      strings.TrimSpace(in.TokenType),
		AcceptLanguage: strings.TrimSpace(in.AcceptLanguage),
		Proxy:          strings.TrimSpace(in.Proxy),
		Enabled:        enabled,
		DefaultProxy:   p.defaultProxy,
	}
	acc.normalize()
	return acc
}

func (p *AccountPool) AddAccount(in AccountInput) (*AccountConfig, error) {
	acc := p.newFromInput(in)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.accounts = append(p.accounts, acc)
	if err := p.saveLocked(); err != nil {
		return nil, err
	}
	return acc, nil
}

func (p *AccountPool) AddAccountsBatch(items []AccountInput) ([]*AccountConfig, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	created := make([]*AccountConfig, 0, len(items))
	for _, in := range items {
		acc := p.newFromInput(in)
		p.accounts = append(p.accounts, acc)
		created = append(created, acc)
	}
	if err := p.saveLocked(); err != nil {
		return nil, err
	}
	return created, nil
}

func (p *AccountPool) UpdateAccount(accID string, patch map[string]any) (*AccountConfig, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, acc := range p.accounts {
		if acc.ID != accID {
			continue
		}
		acc.mu.Lock()
		if v, ok := patch["enabled"]; ok {
			b := toBool(v)
			acc.Enabled = b
			if b {
				acc.FailCount = 0
				acc.LastError = ""
			}
		}
		if v, ok := patch["country_code"]; ok {
			cc := strings.ToUpper(strings.TrimSpace(fmt.Sprint(v)))
			if cc != "" {
				acc.CountryCode = cc
			}
		}
		if v, ok := patch["label"]; ok {
			acc.Label = strings.TrimSpace(fmt.Sprint(v))
		}
		if v, ok := patch["email"]; ok {
			acc.Email = strings.TrimSpace(fmt.Sprint(v))
		}
		if v, ok := patch["gsf_id"]; ok {
			acc.GsfID = strings.TrimSpace(fmt.Sprint(v))
		}
		if v, ok := patch["auth_token"]; ok && strings.TrimSpace(fmt.Sprint(v)) != "" {
			acc.AuthToken = strings.TrimSpace(fmt.Sprint(v))
			acc.TokenExpiresAt = 0
		}
		if v, ok := patch["aas_token"]; ok && strings.TrimSpace(fmt.Sprint(v)) != "" {
			acc.AasToken = strings.TrimSpace(fmt.Sprint(v))
		}
		if v, ok := patch["accept_language"]; ok {
			lang := strings.TrimSpace(fmt.Sprint(v))
			if lang != "" {
				acc.AcceptLanguage = lang
			}
		}
		if v, ok := patch["proxy"]; ok {
			acc.Proxy = strings.TrimSpace(fmt.Sprint(v))
		}
		acc.mu.Unlock()
		if err := p.saveLocked(); err != nil {
			return nil, err
		}
		return acc, nil
	}
	return nil, nil
}

func (p *AccountPool) DeleteAccount(accID string) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	next := make([]*AccountConfig, 0, len(p.accounts))
	removed := false
	for _, a := range p.accounts {
		if a.ID == accID {
			removed = true
			continue
		}
		next = append(next, a)
	}
	if !removed {
		return false, nil
	}
	p.accounts = next
	if err := p.saveLocked(); err != nil {
		return false, err
	}
	return true, nil
}

func (p *AccountPool) GetCandidates(countryCode string) []*AccountConfig {
	cc := strings.ToUpper(strings.TrimSpace(countryCode))
	p.mu.Lock()
	var ready []*AccountConfig
	for _, a := range p.accounts {
		if a.CountryCode == cc && a.IsReady() {
			ready = append(ready, a)
		}
	}
	if len(ready) == 0 {
		p.mu.Unlock()
		return nil
	}
	idx := p.rrIndex[cc] % len(ready)
	p.rrIndex[cc] = (idx + 1) % len(ready)
	p.mu.Unlock()

	ordered := make([]*AccountConfig, 0, len(ready))
	ordered = append(ordered, ready[idx:]...)
	ordered = append(ordered, ready[:idx]...)
	return ordered
}

func (p *AccountPool) CheckinAccount(accID string, timeout time.Duration) (*AccountConfig, error) {
	p.mu.Lock()
	var target *AccountConfig
	for _, a := range p.accounts {
		if a.ID == accID {
			target = a
			break
		}
	}
	p.mu.Unlock()
	if target == nil {
		return nil, nil
	}
	target.mu.Lock()
	target.GsfID = ""
	target.mu.Unlock()
	if _, err := target.EnsureGsfID(timeout); err != nil {
		return nil, err
	}
	if err := p.SaveAll(); err != nil {
		return nil, err
	}
	return target, nil
}

func (p *AccountPool) CheckinMissing(timeout time.Duration) map[string]int {
	p.mu.Lock()
	var targets []*AccountConfig
	for _, a := range p.accounts {
		a.mu.Lock()
		if a.Enabled && a.GsfID == "" {
			targets = append(targets, a)
		}
		a.mu.Unlock()
	}
	p.mu.Unlock()

	success := 0
	failed := 0
	for _, acc := range targets {
		if _, err := acc.EnsureGsfID(timeout); err != nil {
			acc.RecordFailure(err.Error())
			failed++
		} else {
			acc.RecordSuccess()
			success++
		}
	}
	_ = p.SaveAll()
	return map[string]int{
		"processed": len(targets),
		"success":   success,
		"failed":    failed,
	}
}

func toBool(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case float64:
		return x != 0
	case int:
		return x != 0
	case string:
		s := strings.ToLower(strings.TrimSpace(x))
		return s == "true" || s == "1" || s == "yes"
	default:
		return false
	}
}
