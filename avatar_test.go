package main

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	cloud "github.com/andygrunwald/go-jira/v2/cloud"
)

// testPNG は 1x1 の PNG 画像を返す
func testPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("PNG の生成に失敗: %v", err)
	}
	return buf.Bytes()
}

// avatarTestEnv はテスト用の Gravatar・JIRA サーバーと AvatarResolver をまとめる
type avatarTestEnv struct {
	gravatarHashes map[string]bool // Gravatar に画像があるハッシュ
	gravatarHits   int32
	gravatarStatus int // 0 以外なら Gravatar はこのステータスを返す
	gravatarQuery  url.Values
	jiraHits       int32
	jiraAuth       string // JIRA サーバーが受け取った Authorization
	jiraStatus     int
	jiraBody       []byte
	gravatar       *httptest.Server
	jira           *httptest.Server
	staticDir      string
	mu             sync.Mutex
}

func newAvatarTestEnv(t *testing.T) *avatarTestEnv {
	t.Helper()
	env := &avatarTestEnv{
		gravatarHashes: map[string]bool{},
		jiraStatus:     http.StatusOK,
		jiraBody:       testPNG(t),
		staticDir:      t.TempDir(),
	}
	env.gravatar = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&env.gravatarHits, 1)
		env.mu.Lock()
		env.gravatarQuery = r.URL.Query()
		env.mu.Unlock()
		if env.gravatarStatus != 0 {
			w.WriteHeader(env.gravatarStatus)
			return
		}
		hash := strings.TrimPrefix(r.URL.Path, "/avatar/")
		if env.gravatarHashes[hash] && r.URL.Query().Get("d") == "404" {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(env.gravatar.Close)
	env.jira = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&env.jiraHits, 1)
		env.mu.Lock()
		env.jiraAuth = r.Header.Get("Authorization")
		env.mu.Unlock()
		w.WriteHeader(env.jiraStatus)
		_, _ = w.Write(env.jiraBody)
	}))
	t.Cleanup(env.jira.Close)
	return env
}

func (env *avatarTestEnv) config() *Config {
	return &Config{
		JIRA: JIRAConfig{
			URL:      env.jira.URL,
			Email:    "api-user@example.com",
			APIToken: "secret-token",
		},
		Output: OutputConfig{StaticDir: env.staticDir},
	}
}

func (env *avatarTestEnv) resolver(cache AvatarCache, refresh bool) *AvatarResolver {
	return env.resolverWithConfig(env.config(), cache, refresh)
}

func (env *avatarTestEnv) resolverWithConfig(cfg *Config, cache AvatarCache, refresh bool) *AvatarResolver {
	r := NewAvatarResolver(cfg, cache, refresh)
	r.gravatarBaseURL = env.gravatar.URL + "/avatar/"
	// テスト用 TLS サーバーの証明書を信頼する（CheckRedirect と Timeout はそのまま）
	r.client.Transport = env.jira.Client().Transport
	return r
}

// gravatarURL はテスト用 Gravatar サーバーの表示用 URL を返す
func (env *avatarTestEnv) gravatarURL(hash string) string {
	return env.gravatar.URL + "/avatar/" + hash + "?s=48&d=404"
}

func testUser(accountID, email, avatarURL string) *cloud.User {
	return &cloud.User{
		AccountID:    accountID,
		DisplayName:  "Test User",
		EmailAddress: email,
		AvatarUrls:   cloud.AvatarUrls{Four8X48: avatarURL, Two4X24: avatarURL},
	}
}

func TestGravatarHash(t *testing.T) {
	// Gravatar の仕様: 前後の空白を除き小文字にしたメールアドレスの SHA-256（16 進）
	got := gravatarHash(normalizeEmail("  MyEmailAddress@Example.com "))
	want := "84059b07d4be67b806386c0aad8070a23f18836bbaae342275dc0a83414c32ee"
	if got != want {
		t.Errorf("gravatarHash() = %q, want %q", got, want)
	}
}

func TestAvatarURL_Gravatar(t *testing.T) {
	env := newAvatarTestEnv(t)
	email := "someone@example.com"
	hash := gravatarHash(email)
	env.gravatarHashes[hash] = true

	r := env.resolver(nil, true)
	got := r.AvatarURL(testUser("acc-1", "Someone@Example.com", env.jira.URL+"/avatar.png"))

	want := env.gravatar.URL + "/avatar/" + hash + "?s=48&d=404"
	if got != want {
		t.Errorf("AvatarURL() = %q, want %q", got, want)
	}
	if env.gravatarQuery.Get("d") != "404" {
		t.Errorf("Gravatar の確認に d=404 が付いていない: %v", env.gravatarQuery)
	}
	if atomic.LoadInt32(&env.jiraHits) != 0 {
		t.Errorf("Gravatar があるのに JIRA のアバターをダウンロードした")
	}
	if entries, _ := os.ReadDir(filepath.Join(env.staticDir, avatarsDirName)); len(entries) != 0 {
		t.Errorf("Gravatar はダウンロードしないはずが、ファイルがある: %d 件", len(entries))
	}
}

func TestAvatarURL_DownloadWhenNoGravatar(t *testing.T) {
	env := newAvatarTestEnv(t)
	r := env.resolver(nil, true)

	got := r.AvatarURL(testUser("557058:abc-def", "nogravatar@example.com", env.jira.URL+"/secure/useravatar?size=large"))

	want := "avatars/557058_abc-def.png"
	if got != want {
		t.Fatalf("AvatarURL() = %q, want %q", got, want)
	}
	if _, err := os.Stat(filepath.Join(env.staticDir, "avatars", "557058_abc-def.png")); err != nil {
		t.Errorf("ダウンロードした画像がない: %v", err)
	}
	if !strings.HasPrefix(env.jiraAuth, "Basic ") {
		t.Errorf("JIRA サイトへの要求に Basic 認証が付いていない")
	}
}

func TestAvatarURL_NoEmailSkipsGravatar(t *testing.T) {
	env := newAvatarTestEnv(t)
	r := env.resolver(nil, true)

	got := r.AvatarURL(testUser("acc-2", "", env.jira.URL+"/a.png"))
	if got != "avatars/acc-2.png" {
		t.Errorf("AvatarURL() = %q, want avatars/acc-2.png", got)
	}
	if atomic.LoadInt32(&env.gravatarHits) != 0 {
		t.Errorf("メールアドレスがないのに Gravatar に問い合わせた")
	}
}

func TestAvatarURL_NoAuthForOtherHosts(t *testing.T) {
	env := newAvatarTestEnv(t)
	other := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Errorf("JIRA 以外のホストに Authorization を送った")
		}
		_, _ = w.Write(testPNG(t))
	}))
	defer other.Close()
	// httptest のサーバーはどちらも 127.0.0.1 なので、host（ポート込み）で区別できる
	r := env.resolver(nil, true)
	if got := r.AvatarURL(testUser("acc-3", "", other.URL+"/x.png")); got != "avatars/acc-3.png" {
		t.Errorf("AvatarURL() = %q", got)
	}
}

func TestAvatarURL_FallbackToEmpty(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   []byte
		url    string
	}{
		{name: "ダウンロード失敗", status: http.StatusNotFound, body: []byte("not found")},
		{name: "画像ではない", status: http.StatusOK, body: []byte("<html>login</html>")},
		{name: "SVG は受け付けない", status: http.StatusOK, body: []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`)},
		{name: "大きすぎる", status: http.StatusOK, body: append(testPNGHeader(), make([]byte, avatarMaxBytes)...)},
		{name: "URL がない", status: http.StatusOK, url: "-"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newAvatarTestEnv(t)
			env.jiraStatus = tt.status
			env.jiraBody = tt.body
			src := env.jira.URL + "/a.png"
			if tt.url == "-" {
				src = ""
			}
			r := env.resolver(nil, true)
			if got := r.AvatarURL(testUser("acc-x", "", src)); got != "" {
				t.Errorf("AvatarURL() = %q, want empty", got)
			}
			if _, ok := r.Cache()["acc-x"]; ok {
				t.Errorf("失敗した結果をキャッシュに保存した")
			}
		})
	}
}

func testPNGHeader() []byte {
	return []byte("\x89PNG\r\n\x1a\n")
}

func TestAvatarURL_NoStaticDir(t *testing.T) {
	env := newAvatarTestEnv(t)
	cfg := env.config()
	cfg.Output.StaticDir = ""
	r := NewAvatarResolver(cfg, nil, true)
	r.gravatarBaseURL = env.gravatar.URL + "/avatar/"
	if got := r.AvatarURL(testUser("acc-4", "", env.jira.URL+"/a.png")); got != "" {
		t.Errorf("AvatarURL() = %q, want empty", got)
	}
	if atomic.LoadInt32(&env.jiraHits) != 0 {
		t.Errorf("static_dir がないのにダウンロードした")
	}
}

func TestAvatarURL_NilAndEmptyUser(t *testing.T) {
	r := NewAvatarResolver(nil, nil, true)
	if got := r.AvatarURL(nil); got != "" {
		t.Errorf("nil ユーザー: %q", got)
	}
	if got := r.AvatarURL(&cloud.User{DisplayName: "x"}); got != "" {
		t.Errorf("accountId なし: %q", got)
	}
}

func TestAvatarURL_ResolvesOncePerRun(t *testing.T) {
	env := newAvatarTestEnv(t)
	r := env.resolver(nil, true)
	u := testUser("acc-5", "", env.jira.URL+"/a.png")

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r.AvatarURL(u)
		}()
	}
	wg.Wait()
	if hits := atomic.LoadInt32(&env.jiraHits); hits != 1 {
		t.Errorf("同じアカウントで %d 回ダウンロードした（1 回のはず）", hits)
	}
}

func TestAvatarURL_CacheUsedWithoutRefresh(t *testing.T) {
	env := newAvatarTestEnv(t)
	cache := AvatarCache{"acc-6": {Kind: avatarKindGravatar, URL: env.gravatarURL("h")}}
	r := env.resolver(cache, false)

	// convert では JSON にメールアドレスがないが、キャッシュの Gravatar URL を使う
	got := r.AvatarURL(testUser("acc-6", "", env.jira.URL+"/a.png"))
	if got != env.gravatarURL("h") {
		t.Errorf("AvatarURL() = %q", got)
	}
	if atomic.LoadInt32(&env.gravatarHits)+atomic.LoadInt32(&env.jiraHits) != 0 {
		t.Errorf("キャッシュがあるのに問い合わせた")
	}
}

func TestAvatarURL_LocalCacheMissingFileIsRedownloaded(t *testing.T) {
	env := newAvatarTestEnv(t)
	cache := AvatarCache{"acc-7": {Kind: avatarKindLocal, URL: "avatars/acc-7.png"}}
	r := env.resolver(cache, false)

	got := r.AvatarURL(testUser("acc-7", "", env.jira.URL+"/a.png"))
	if got != "avatars/acc-7.png" {
		t.Errorf("AvatarURL() = %q", got)
	}
	if atomic.LoadInt32(&env.jiraHits) != 1 {
		t.Errorf("画像ファイルがないのに再ダウンロードしなかった")
	}
}

func TestAvatarURL_RefreshKeepsPreviousOnFailure(t *testing.T) {
	env := newAvatarTestEnv(t)
	env.jiraStatus = http.StatusInternalServerError
	prev := AvatarEntry{Kind: avatarKindGravatar, URL: env.gravatarURL("h")}
	r := env.resolver(AvatarCache{"acc-8": prev}, true)

	if got := r.AvatarURL(testUser("acc-8", "", env.jira.URL+"/a.png")); got != prev.URL {
		t.Errorf("決め直しに失敗したとき前回の値を使わなかった: %q", got)
	}
}

func TestAvatarCache_SaveLoadHasNoEmail(t *testing.T) {
	env := newAvatarTestEnv(t)
	email := "secret.person@example.com"
	env.gravatarHashes[gravatarHash(email)] = true
	r := env.resolver(nil, true)
	r.AvatarURL(testUser("acc-9", email, ""))

	path := filepath.Join(t.TempDir(), avatarCacheFileName)
	if err := SaveAvatarCache(path, r.Cache()); err != nil {
		t.Fatalf("SaveAvatarCache: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(string(data)), "secret.person") || strings.Contains(string(data), "@") {
		t.Errorf("キャッシュにメールアドレスが含まれている")
	}
	loaded, err := LoadAvatarCache(path)
	if err != nil {
		t.Fatalf("LoadAvatarCache: %v", err)
	}
	if loaded["acc-9"].Kind != avatarKindGravatar {
		t.Errorf("読み込んだキャッシュ = %+v", loaded)
	}

	// ファイルがないときは空のキャッシュ
	empty, err := LoadAvatarCache(filepath.Join(t.TempDir(), "none.json"))
	if err != nil || len(empty) != 0 {
		t.Errorf("存在しないファイル: %v, %v", empty, err)
	}
}

func TestAvatarFileBase(t *testing.T) {
	tests := map[string]string{
		"5b10ac8d82e05b22cc7d4ef5": "5b10ac8d82e05b22cc7d4ef5",
		"557058:f581-31cb":         "557058_f581-31cb",
		"../../etc/passwd":         "______etc_passwd",
	}
	for in, want := range tests {
		if got := avatarFileBase(in); got != want {
			t.Errorf("avatarFileBase(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAvatarURL_NoAuthOverPlainHTTP(t *testing.T) {
	env := newAvatarTestEnv(t)
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Errorf("http（平文）の JIRA に Authorization を送った")
		}
		_, _ = w.Write(testPNG(t))
	}))
	defer plain.Close()
	cfg := env.config()
	cfg.JIRA.URL = plain.URL // 同じ host でも http なら認証情報を付けない
	r := env.resolverWithConfig(cfg, nil, true)
	if got := r.AvatarURL(testUser("acc-10", "", plain.URL+"/a.png")); got != "avatars/acc-10.png" {
		t.Errorf("AvatarURL() = %q", got)
	}
}

func TestAvatarResolver_CheckRedirectDropsAuth(t *testing.T) {
	r := NewAvatarResolver(&Config{JIRA: JIRAConfig{URL: "https://example.atlassian.net"}}, nil, true)
	tests := []struct {
		target   string
		wantAuth bool
	}{
		{"https://example.atlassian.net/secure/useravatar", true},
		{"https://sub.example.atlassian.net/x.png", false},
		{"http://example.atlassian.net/x.png", false},
		{"https://secure.gravatar.com/avatar/x", false},
	}
	for _, tt := range tests {
		req, _ := http.NewRequest(http.MethodGet, tt.target, nil)
		req.Header.Set("Authorization", "Basic c2VjcmV0")
		if err := r.checkRedirect(req, []*http.Request{{}}); err != nil {
			t.Fatalf("checkRedirect: %v", err)
		}
		if got := req.Header.Get("Authorization") != ""; got != tt.wantAuth {
			t.Errorf("%s: Authorization あり = %v, want %v", tt.target, got, tt.wantAuth)
		}
	}
}

func TestAvatarURL_GravatarErrorIsNotCached(t *testing.T) {
	env := newAvatarTestEnv(t)
	env.gravatarStatus = http.StatusTooManyRequests
	r := env.resolver(nil, true)

	// Gravatar を確かめられないときはダウンロードした画像を使うが、キャッシュには残さない
	got := r.AvatarURL(testUser("acc-11", "someone@example.com", env.jira.URL+"/a.png"))
	if got != "avatars/acc-11.png" {
		t.Errorf("AvatarURL() = %q", got)
	}
	if _, ok := r.Cache()["acc-11"]; ok {
		t.Errorf("Gravatar を確かめられなかった結果をキャッシュに保存した")
	}
}

func TestAvatarURL_GravatarErrorKeepsPrevious(t *testing.T) {
	env := newAvatarTestEnv(t)
	env.gravatarStatus = http.StatusServiceUnavailable
	prev := AvatarEntry{Kind: avatarKindGravatar, URL: env.gravatarURL("h")}
	r := env.resolver(AvatarCache{"acc-12": prev}, true)

	if got := r.AvatarURL(testUser("acc-12", "someone@example.com", env.jira.URL+"/a.png")); got != prev.URL {
		t.Errorf("Gravatar を確かめられないとき前回の値を使わなかった: %q", got)
	}
	if atomic.LoadInt32(&env.jiraHits) != 0 {
		t.Errorf("前回の Gravatar があるのにダウンロードした")
	}
}

func TestAvatarURL_RefreshRechecksGravatar(t *testing.T) {
	env := newAvatarTestEnv(t)
	email := "changed@example.com"
	// 前回はダウンロードした画像だったが、その後 Gravatar を登録した
	if err := os.MkdirAll(filepath.Join(env.staticDir, avatarsDirName), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(env.staticDir, avatarsDirName, "acc-13.png"), testPNG(t), 0644); err != nil {
		t.Fatal(err)
	}
	env.gravatarHashes[gravatarHash(email)] = true
	r := env.resolver(AvatarCache{"acc-13": {Kind: avatarKindLocal, URL: "avatars/acc-13.png"}}, true)

	if got := r.AvatarURL(testUser("acc-13", email, env.jira.URL+"/a.png")); got != env.gravatarURL(gravatarHash(email)) {
		t.Errorf("refresh で Gravatar に切り替わらなかった: %q", got)
	}
	if r.Cache()["acc-13"].Kind != avatarKindGravatar {
		t.Errorf("キャッシュが更新されていない: %+v", r.Cache()["acc-13"])
	}
}

func TestAvatarURL_RejectsTamperedCache(t *testing.T) {
	env := newAvatarTestEnv(t)
	env.jiraStatus = http.StatusNotFound
	cache := AvatarCache{
		"acc-14": {Kind: avatarKindGravatar, URL: `https://evil.example/x" onerror="alert(1)`},
		"acc-15": {Kind: avatarKindLocal, URL: "../../etc/passwd"},
	}
	r := env.resolver(cache, false)
	for _, id := range []string{"acc-14", "acc-15"} {
		if got := r.AvatarURL(testUser(id, "", env.jira.URL+"/a.png")); got != "" {
			t.Errorf("%s: 書き換えられたキャッシュの値を使った: %q", id, got)
		}
	}
}

func TestLoadAvatarCache_Broken(t *testing.T) {
	path := filepath.Join(t.TempDir(), avatarCacheFileName)
	if err := os.WriteFile(path, []byte("{broken"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadAvatarCache(path); err == nil {
		t.Errorf("壊れたキャッシュでエラーにならない")
	}
}

func TestWithoutURL(t *testing.T) {
	err := &url.Error{Op: "Get", URL: "https://secure.gravatar.com/avatar/0123456789abcdef", Err: errors.New("timeout")}
	got := withoutURL(err).Error()
	if strings.Contains(got, "0123456789abcdef") || !strings.Contains(got, "timeout") {
		t.Errorf("withoutURL() = %q", got)
	}
}
