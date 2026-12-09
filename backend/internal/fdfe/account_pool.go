package fdfe

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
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
	AuthMaxRetries   = 2
	AuthRetryBackoff = 400 * time.Millisecond
)

// TransientNetworkError represents a proxy/SSL/TCP jitter or upstream 5xx/429 error
// that is NOT caused by invalid Google account credentials and should NOT trip the circuit breaker.
type TransientNetworkError struct {
	Msg   string
	Cause error
}

func (e *TransientNetworkError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %v", e.Msg, e.Cause)
	}
	return e.Msg
}

func (e *TransientNetworkError) Unwrap() error {
	return e.Cause
}

func IsTransientHTTPStatus(code int) bool {
	switch code {
	case http.StatusTooManyRequests,
		http.StatusInternalServerError,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

func IsTransientError(err error) bool {
	if err == nil {
		return false
	}
	var te *TransientNetworkError
	if errors.As(err, &te) {
		return true
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return true
	}
	msg := strings.ToLower(err.Error())
	transientKeywords := []string{
		"tls:",
		"ssl",
		"unexpected eof",
		"eof",
		"timeout",
		"timed out",
		"connection reset",
		"connection refused",
		"connection aborted",
		"broken pipe",
		"proxyconnect",
		"server closed idle connection",
		"temporary failure in name resolution",
		"no such host",
	}
	for _, kw := range transientKeywords {
		if strings.Contains(msg, kw) {
			return true
		}
	}
	return false
}

func doRequestWithRetry(
	hc *http.Client,
	buildReq func() (*http.Request, error),
	retries int,
	backoff time.Duration,
	label string,
) (int, []byte, error) {
	if retries < 0 {
		retries = 0
	}
	var lastErr error
	for attempt := 0; attempt <= retries; attempt++ {
		req, err := buildReq()
		if err != nil {
			return 0, nil, err
		}
		resp, err := hc.Do(req)
		if err != nil {
			lastErr = err
			hc.CloseIdleConnections()
			if attempt < retries {
				if backoff > 0 {
					time.Sleep(backoff * time.Duration(attempt+1))
				}
				continue
			}
			return 0, nil, &TransientNetworkError{Msg: "代理或网络抖动", Cause: err}
		}
		body, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			hc.CloseIdleConnections()
			if attempt < retries {
				if backoff > 0 {
					time.Sleep(backoff * time.Duration(attempt+1))
				}
				continue
			}
			return 0, nil, &TransientNetworkError{Msg: "读取响应时网络中断", Cause: readErr}
		}
		if IsTransientHTTPStatus(resp.StatusCode) {
			if attempt < retries {
				if backoff > 0 {
					time.Sleep(backoff * time.Duration(attempt+1))
				}
				continue
			}
			return resp.StatusCode, body, &TransientNetworkError{
				Msg: fmt.Sprintf("%s 网关暂时不可用 (HTTP %d)", label, resp.StatusCode),
			}
		}
		return resp.StatusCode, body, nil
	}
	return 0, nil, &TransientNetworkError{Msg: "代理或网络抖动", Cause: lastErr}
}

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
	mu                  sync.Mutex
	ID                  string
	CountryCode         string
	Label               string
	Email               string
	GsfID               string
	AuthToken           string
	AasToken            string
	TokenType           string
	AcceptLanguage      string
	Proxy               string
	Enabled             bool
	TokenExpiresAt      float64
	FailCount           int
	LastError           string
	LastRequestAt       time.Time
	DefaultProxy        string
	MinIntervalOverride *time.Duration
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

func (a *AccountConfig) RecordTransientError(errMsg string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.LastRequestAt = time.Now()
	a.LastError = "[网络/代理抖动，未计入熔断] " + errMsg
}

func (a *AccountConfig) RecordError(err error) {
	if err == nil {
		return
	}
	if IsTransientError(err) {
		a.RecordTransientError(err.Error())
	} else {
		a.RecordFailure(err.Error())
	}
}

// ThrottleWait enforces per-account request interval without holding the global pool lock.
func (a *AccountConfig) ThrottleWait() {
	a.mu.Lock()
	last := a.LastRequestAt
	override := a.MinIntervalOverride
	a.mu.Unlock()
	if last.IsZero() {
		return
	}
	minInterval := time.Duration(MinRequestIntervalSec * float64(time.Second))
	if override != nil {
		minInterval = *override
	}
	if elapsed := time.Since(last); elapsed < minInterval {
		time.Sleep(minInterval - elapsed)
	}
}

func PerformAndroidCheckin(locale, proxyURL, defaultProxy string, timeout time.Duration) (*CheckinResult, error) {
	payload := EncodeCheckinRequest(locale, "America/New_York")
	client := httpClientForProxy(proxyURL, defaultProxy, timeout)
	statusCode, body, err := doRequestWithRetry(
		client,
		func() (*http.Request, error) {
			req, reqErr := http.NewRequest(http.MethodPost, CheckinURL, bytes.NewReader(payload))
			if reqErr != nil {
				return nil, reqErr
			}
			req.Header.Set("Content-Type", "application/x-protobuffer")
			req.Header.Set("User-Agent", "Android-Checkin/2.0 (husky AP2A.240905.003); gzip")
			return req, nil
		},
		AuthMaxRetries,
		AuthRetryBackoff,
		"Google Checkin",
	)
	if err != nil {
		return nil, err
	}
	if statusCode != http.StatusOK {
		msg := string(body)
		if len(msg) > 200 {
			msg = msg[:200]
		}
		return nil, fmt.Errorf("Google 设备注册 (Checkin) 失败 (HTTP %d): %s", statusCode, msg)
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

	encodedForm := form.Encode()
	hc := httpClientForProxy(proxy, defProxy, timeout)
	statusCode, raw, err := doRequestWithRetry(
		hc,
		func() (*http.Request, error) {
			req, reqErr := http.NewRequest(http.MethodPost, AuthURL, strings.NewReader(encodedForm))
			if reqErr != nil {
				return nil, reqErr
			}
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("User-Agent", "GoogleAuth/1.4 (husky AP2A.240905.003); gzip")
			req.Header.Set("device", gsfID)
			req.Header.Set("app", "com.google.android.gms")
			return req, nil
		},
		AuthMaxRetries,
		AuthRetryBackoff,
		"Google Auth",
	)
	if err != nil {
		return "", err
	}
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
		return "", fmt.Errorf("oauth2_4 换取 AAS 令牌失败 (HTTP %d): %s", statusCode, errMsg)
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

	encodedForm := form.Encode()
	hc := httpClientForProxy(proxy, defProxy, timeout)
	statusCode, raw, err := doRequestWithRetry(
		hc,
		func() (*http.Request, error) {
			req, reqErr := http.NewRequest(http.MethodPost, AuthURL, strings.NewReader(encodedForm))
			if reqErr != nil {
				return nil, reqErr
			}
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("User-Agent", "GoogleAuth/1.4 (husky AP2A.240905.003); gzip")
			req.Header.Set("device", gsfID)
			req.Header.Set("app", "com.android.vending")
			return req, nil
		},
		AuthMaxRetries,
		AuthRetryBackoff,
		"Google Auth",
	)
	if err != nil {
		return "", err
	}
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
		return "", fmt.Errorf("AAS 换取访问令牌失败 (HTTP %d): %s", statusCode, errMsg)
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
	lastModTime  time.Time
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

func (p *AccountPool) fileModTime() time.Time {
	if p.accountsPath == "" {
		return time.Time{}
	}
	st, err := os.Stat(p.accountsPath)
	if err != nil {
		return time.Time{}
	}
	return st.ModTime()
}

func (p *AccountPool) Reload() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.reloadLocked()
}

func (p *AccountPool) reloadLocked() error {
	p.accounts = nil
	if p.accountsPath == "" {
		p.lastModTime = time.Time{}
		return nil
	}
	raw, err := os.ReadFile(p.accountsPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			p.lastModTime = time.Time{}
			return nil
		}
		return err
	}
	p.lastModTime = p.fileModTime()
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

func (p *AccountPool) reloadIfChangedLocked() {
	if p.accountsPath == "" {
		return
	}
	mt := p.fileModTime()
	if !mt.Equal(p.lastModTime) {
		_ = p.reloadLocked()
	}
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
	if err := os.WriteFile(p.accountsPath, data, 0644); err != nil {
		return err
	}
	p.lastModTime = p.fileModTime()
	return nil
}

func (p *AccountPool) SaveAll() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.saveLocked()
}

func (p *AccountPool) ListAccounts() []PublicAccount {
	p.mu.Lock()
	p.reloadIfChangedLocked()
	accs := append([]*AccountConfig(nil), p.accounts...)
	p.mu.Unlock()
	out := make([]PublicAccount, 0, len(accs))
	for _, a := range accs {
		out = append(out, a.ToPublic())
	}
	return out
}

func (p *AccountPool) ReadyCount() int64 {
	p.mu.Lock()
	p.reloadIfChangedLocked()
	accs := append([]*AccountConfig(nil), p.accounts...)
	p.mu.Unlock()
	var n int64
	for _, a := range accs {
		if a.IsReady() {
			n++
		}
	}
	return n
}

func (p *AccountPool) ExportStorageSnapshot() []AccountStorageSnapshot {
	p.mu.Lock()
	p.reloadIfChangedLocked()
	accs := append([]*AccountConfig(nil), p.accounts...)
	p.mu.Unlock()
	out := make([]AccountStorageSnapshot, 0, len(accs))
	for _, a := range accs {
		st := a.ToStorage()
		out = append(out, AccountStorageSnapshot(st))
	}
	return out
}

type AccountStorageSnapshot accountStorage

func (p *AccountPool) ConfiguredCountries() []string {
	p.mu.Lock()
	p.reloadIfChangedLocked()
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
	p.reloadIfChangedLocked()
	accs := append([]*AccountConfig(nil), p.accounts...)
	p.mu.Unlock()
	counts := make(map[string][2]int)
	for _, a := range accs {
		a.mu.Lock()
		cc := a.CountryCode
		ready := a.Enabled && (a.AuthToken != "" || a.AasToken != "")
		a.mu.Unlock()
		if cc == "" {
			continue
		}
		arr := counts[cc]
		arr[1]++
		if ready {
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
		} else if v, ok := patch["countryCode"]; ok {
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
		} else if v, ok := patch["gsfId"]; ok {
			acc.GsfID = strings.TrimSpace(fmt.Sprint(v))
		}
		if v, ok := patch["auth_token"]; ok && strings.TrimSpace(fmt.Sprint(v)) != "" {
			acc.AuthToken = strings.TrimSpace(fmt.Sprint(v))
			acc.TokenExpiresAt = 0
		} else if v, ok := patch["authToken"]; ok && strings.TrimSpace(fmt.Sprint(v)) != "" {
			acc.AuthToken = strings.TrimSpace(fmt.Sprint(v))
			acc.TokenExpiresAt = 0
		}
		if v, ok := patch["aas_token"]; ok && strings.TrimSpace(fmt.Sprint(v)) != "" {
			acc.AasToken = strings.TrimSpace(fmt.Sprint(v))
		} else if v, ok := patch["aasToken"]; ok && strings.TrimSpace(fmt.Sprint(v)) != "" {
			acc.AasToken = strings.TrimSpace(fmt.Sprint(v))
		}
		if v, ok := patch["accept_language"]; ok {
			lang := strings.TrimSpace(fmt.Sprint(v))
			if lang != "" {
				acc.AcceptLanguage = lang
			}
		} else if v, ok := patch["acceptLanguage"]; ok {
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
	p.reloadIfChangedLocked()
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
			acc.RecordError(err)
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
