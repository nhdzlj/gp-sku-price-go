package fdfe

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var scriptDS5Re = regexp.MustCompile(`(?s)AF_initDataCallback\(\s*\{key:\s*'ds:5'[^}]*?data:(.*?),\s*sideChannel:`)

var glCountryAliases = map[string]string{
	"DAZ": "dz",
	"DZA": "dz",
	"ALG": "dz",
	"TZA": "tz",
	"TAN": "tz",
	"BOL": "bo",
	"ETH": "et",
	"UK":  "gb",
	"GBR": "gb",
	"USA": "us",
	"UAE": "ae",
	"ARE": "ae",
	"KSA": "sa",
	"SAU": "sa",
	"JPN": "jp",
	"KOR": "kr",
	"TUR": "tr",
	"PHL": "ph",
	"UKR": "ua",
	"IRQ": "iq",
	"NGA": "ng",
	"HKG": "hk",
	"TWN": "tw",
	"MAC": "mo",
	"BRA": "br",
}

func NormalizeGlCountry(countryCode string) string {
	upper := strings.ToUpper(strings.TrimSpace(countryCode))
	if upper == "" {
		return "us"
	}
	if alias, ok := glCountryAliases[upper]; ok {
		return alias
	}
	return strings.ToLower(upper)
}

type AppMeta struct {
	AppTitle  any `json:"app_title"`
	Developer any `json:"developer"`
	IconURL   any `json:"icon_url"`
	IapRange  any `json:"iap_range"`
}

func nestedGet(obj any, path []int) any {
	cur := obj
	for _, idx := range path {
		arr, ok := cur.([]any)
		if !ok {
			return nil
		}
		if idx < 0 {
			idx = len(arr) + idx
		}
		if idx < 0 || idx >= len(arr) {
			return nil
		}
		cur = arr[idx]
	}
	return cur
}

// ParseDS5CountryAvailable returns (false, true) when Google Play Store explicitly marks an app
// unavailable in the queried gl country (ds:5 field [1][2][42][0] == 3), (true, true) when available,
// or (true, false) if ds:5 could not be parsed.
func ParseDS5CountryAvailable(body []byte) (available bool, definitive bool) {
	m := scriptDS5Re.FindSubmatch(body)
	if len(m) < 2 {
		return true, false
	}
	var ds5 any
	if err := json.Unmarshal(m[1], &ds5); err != nil {
		return true, false
	}
	availTuple, ok := nestedGet(ds5, []int{1, 2, 42}).([]any)
	if ok && len(availTuple) > 0 {
		if code, okNum := anyToInt64(availTuple[0]); okNum && code == 3 {
			return false, true
		}
		return true, true
	}
	return true, true
}

// CheckAppCountryAvailability checks whether packageName is actually published in countryCode's Play Store.
// Fails open (true, false) on network errors or unlisted internal/beta packages (HTTP 404).
func CheckAppCountryAvailability(packageName, countryCode, defaultProxy string) (available bool, definitive bool) {
	pkg := strings.TrimSpace(packageName)
	if pkg == "" {
		return true, false
	}
	gl := NormalizeGlCountry(countryCode)
	u := "https://play.google.com/store/apps/details?id=" + url.QueryEscape(pkg) +
		"&hl=en&gl=" + url.QueryEscape(gl)
	hc := httpClientForProxy("", defaultProxy, 14*time.Second)

	for attempt := 0; attempt < 2; attempt++ {
		req, err := http.NewRequest(http.MethodGet, u, nil)
		if err != nil {
			return true, false
		}
		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36")

		resp, err := hc.Do(req)
		if err != nil {
			hc.CloseIdleConnections()
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
		_ = resp.Body.Close()
		if readErr != nil {
			hc.CloseIdleConnections()
			continue
		}
		if resp.StatusCode != http.StatusOK {
			return true, false
		}
		return ParseDS5CountryAvailable(body)
	}
	return true, false
}

func FetchAppMeta(packageName, countryCode, lang, defaultProxy string) *AppMeta {
	if packageName == "" {
		return nil
	}
	if lang == "" {
		lang = "en"
	}
	gl := NormalizeGlCountry(countryCode)
	u := "https://play.google.com/store/apps/details?id=" + url.QueryEscape(packageName) +
		"&hl=" + url.QueryEscape(lang) + "&gl=" + url.QueryEscape(gl)
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36")

	resp, err := httpClientForProxy("", defaultProxy, 8*time.Second).Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		if resp != nil {
			resp.Body.Close()
		}
		return nil
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if err != nil {
		return nil
	}
	m := scriptDS5Re.FindSubmatch(body)
	if len(m) < 2 {
		return nil
	}
	var ds5 any
	if err := json.Unmarshal(m[1], &ds5); err != nil {
		return nil
	}
	return &AppMeta{
		AppTitle:  nestedGet(ds5, []int{1, 2, 0, 0}),
		Developer: nestedGet(ds5, []int{1, 2, 68, 0}),
		IconURL:   nestedGet(ds5, []int{1, 2, 95, 0, 3, 2}),
		IapRange:  nestedGet(ds5, []int{1, 2, 19, 0}),
	}
}
