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

func FetchAppMeta(packageName, countryCode, lang, defaultProxy string) *AppMeta {
	if packageName == "" {
		return nil
	}
	if countryCode == "" {
		countryCode = "us"
	}
	if lang == "" {
		lang = "en"
	}
	u := "https://play.google.com/store/apps/details?id=" + url.QueryEscape(packageName) +
		"&hl=" + url.QueryEscape(lang) + "&gl=" + url.QueryEscape(strings.ToLower(countryCode))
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
