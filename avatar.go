package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	cloud "github.com/andygrunwald/go-jira/v2/cloud"
)

// アバターの決め方（AvatarResolver.AvatarURL）:
//  1. メールアドレスがあり、Gravatar に画像があれば（d=404 で確認）、Gravatar の URL を使う。画像はダウンロードしない。
//  2. なければ、JIRA（Atlassian）のアバター画像を static_dir/avatars にダウンロードし、サイト内の相対パスを使う。
//  3. ダウンロードできなければ空文字を返す。テーマが名前の頭文字を丸に入れて表示する。
//
// メールアドレスはハッシュの計算にだけ使い、ログにもファイル（キャッシュ）にも書き出さない。

const (
	avatarKindGravatar = "gravatar"
	avatarKindLocal    = "local"

	defaultGravatarBaseURL = "https://gravatar.com/avatar/"
	gravatarSize           = 48
	avatarsDirName         = "avatars"
	avatarMaxBytes         = 1 << 20 // 1 MiB
	avatarHTTPTimeout      = 15 * time.Second
	avatarCacheFileName    = "avatar_cache.json"
)

// AvatarProvider はユーザーのアバター画像の URL（またはサイト内の相対パス）を返す
type AvatarProvider interface {
	AvatarURL(user *cloud.User) string
}

// AvatarEntry はアカウントごとに決めたアバター（キャッシュに保存する）
type AvatarEntry struct {
	Kind string `json:"kind"` // "gravatar" または "local"
	URL  string `json:"url"`  // Gravatar の URL、またはサイト内の相対パス（avatars/xxx.png）
}

// AvatarCache は accountId → AvatarEntry のキャッシュ
type AvatarCache map[string]AvatarEntry

// LoadAvatarCache はキャッシュファイルを読み込む。ファイルがなければ空のキャッシュを返す
func LoadAvatarCache(path string) (AvatarCache, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return make(AvatarCache), nil
		}
		return nil, err
	}
	cache := make(AvatarCache)
	if err := json.Unmarshal(data, &cache); err != nil {
		return nil, err
	}
	return cache, nil
}

// SaveAvatarCache はキャッシュファイルを書き出す
func SaveAvatarCache(path string, cache AvatarCache) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false) // URL の & を \u0026 にしない
	enc.SetIndent("", "  ")
	if err := enc.Encode(cache); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0644)
}

// AvatarResolver はアバターを決めてキャッシュする。複数の goroutine から呼べる
type AvatarResolver struct {
	mu       sync.Mutex             // cache・resolved・keyLocks を守る（ネットワーク I/O の間は持たない）
	keyLocks map[string]*sync.Mutex // accountId ごとのロック（同じアカウントを二重に決めない）

	client          *http.Client
	gravatarBaseURL string
	jiraHost        string // この host への https の要求にだけ Basic 認証を付ける
	email           string // API 認証用（JIRA の設定値）
	apiToken        string
	avatarsDir      string // ダウンロード先（空ならダウンロードしない）

	// refresh が true なら、キャッシュがあっても実行ごとに 1 回は決め直す（issue / search コマンド）。
	// false なら、キャッシュにないアカウントだけ決める（convert コマンド）。
	refresh bool

	cache    AvatarCache
	resolved map[string]string // この実行で決めた結果（accountId → URL。空は「頭文字」）
}

// NewAvatarResolver は設定から AvatarResolver を作る
func NewAvatarResolver(config *Config, cache AvatarCache, refresh bool) *AvatarResolver {
	if cache == nil {
		cache = make(AvatarCache)
	}
	r := &AvatarResolver{
		keyLocks:        make(map[string]*sync.Mutex),
		gravatarBaseURL: defaultGravatarBaseURL,
		refresh:         refresh,
		cache:           cache,
		resolved:        make(map[string]string),
	}
	r.client = &http.Client{Timeout: avatarHTTPTimeout, CheckRedirect: r.checkRedirect}
	if config != nil {
		r.email = config.JIRA.Email
		r.apiToken = config.JIRA.APIToken
		if u, err := url.Parse(config.JIRA.URL); err == nil {
			r.jiraHost = u.Host
		}
		if config.Output.StaticDir != "" {
			r.avatarsDir = filepath.Join(config.Output.StaticDir, avatarsDirName)
		}
	}
	return r
}

// isJiraHTTPS は認証情報を付けてよい宛先（JIRA サイト自身への https）かを返す
func (r *AvatarResolver) isJiraHTTPS(u *url.URL) bool {
	return r.jiraHost != "" && u.Scheme == "https" && strings.EqualFold(u.Host, r.jiraHost)
}

// checkRedirect はリダイレクト先が JIRA サイト自身への https でなければ Authorization を外す
// （Go の既定ではサブドメインへのリダイレクトで Authorization が残るため）
func (r *AvatarResolver) checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return fmt.Errorf("リダイレクトが多すぎます")
	}
	if !r.isJiraHTTPS(req.URL) {
		req.Header.Del("Authorization")
	}
	return nil
}

// Cache はキャッシュを返す（保存用）
func (r *AvatarResolver) Cache() AvatarCache {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make(AvatarCache, len(r.cache))
	for k, v := range r.cache {
		out[k] = v
	}
	return out
}

// keyLock は accountId ごとのロックを返す
func (r *AvatarResolver) keyLock(id string) *sync.Mutex {
	r.mu.Lock()
	defer r.mu.Unlock()
	l, ok := r.keyLocks[id]
	if !ok {
		l = &sync.Mutex{}
		r.keyLocks[id] = l
	}
	return l
}

// AvatarURL はユーザーのアバターの URL を返す。決められなければ空文字を返す
func (r *AvatarResolver) AvatarURL(user *cloud.User) string {
	if user == nil || user.AccountID == "" {
		return ""
	}
	id := user.AccountID

	// 同じアカウントは 1 回だけ決める。別のアカウントは並行に決められる
	kl := r.keyLock(id)
	kl.Lock()
	defer kl.Unlock()

	r.mu.Lock()
	if u, ok := r.resolved[id]; ok {
		r.mu.Unlock()
		return u
	}
	prev, hasPrev := r.cache[id]
	r.mu.Unlock()

	prevURL, prevUsable := "", false
	if hasPrev {
		prevURL, prevUsable = r.usableURL(prev)
	}
	if !r.refresh && prevUsable {
		r.setResolved(id, prevURL)
		return prevURL
	}

	result := r.resolve(user, prevUsable)

	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case result.uncertain && prevUsable:
		// Gravatar を確かめられなかった（一時的な障害など）ので、前回の結果を使う
		r.resolved[id] = prevURL
		return prevURL
	case result.ok:
		// Gravatar を確かめられなかったときのダウンロード結果は、この実行でだけ使う
		// （キャッシュに残すと、次の convert でも Gravatar に戻らないため）
		if !result.uncertain {
			r.cache[id] = result.entry
		}
		r.resolved[id] = result.entry.URL
		return result.entry.URL
	case prevUsable:
		// 決め直しに失敗したときは、前回の結果を使う（ネットワーク障害などに備える）
		r.resolved[id] = prevURL
		return prevURL
	}
	delete(r.cache, id)
	r.resolved[id] = ""
	return ""
}

func (r *AvatarResolver) setResolved(id, u string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.resolved[id] = u
}

// usableURL はキャッシュの値から、そのまま使える URL を返す。
// キャッシュは手で書き換えられうるので、形を確かめて正規化する
func (r *AvatarResolver) usableURL(entry AvatarEntry) (string, bool) {
	switch entry.Kind {
	case avatarKindGravatar:
		if strings.HasPrefix(entry.URL, r.gravatarBaseURL) && !strings.ContainsAny(entry.URL, "\"<> ") {
			return entry.URL, true
		}
	case avatarKindLocal:
		if r.avatarsDir == "" || entry.URL == "" {
			return "", false
		}
		name := path.Base(entry.URL)
		if !avatarFileNamePattern.MatchString(name) {
			return "", false
		}
		if _, err := os.Stat(filepath.Join(r.avatarsDir, name)); err == nil {
			return avatarsDirName + "/" + name, true
		}
	}
	return "", false
}

// resolveResult は resolve の結果
type resolveResult struct {
	entry     AvatarEntry
	ok        bool // アバターを決められた
	uncertain bool // Gravatar の有無を確かめられなかった（404 以外の失敗）
}

// resolve は Gravatar → ダウンロードの順でアバターを決める（ネットワーク I/O を含む）。
// hasPrevious が true で Gravatar を確かめられなかったときは、前回の結果を使うのでダウンロードしない
func (r *AvatarResolver) resolve(user *cloud.User, hasPrevious bool) resolveResult {
	var res resolveResult
	if email := normalizeEmail(user.EmailAddress); email != "" {
		hash := gravatarHash(email)
		exists, err := r.gravatarExists(hash)
		if err != nil {
			slog.Warn("Gravatar を確認できませんでした（再実行すると確認し直します）", "accountId", user.AccountID, "error", err)
			res.uncertain = true
		}
		if exists {
			slog.Debug("アバター: Gravatar を使う", "accountId", user.AccountID)
			res.entry = AvatarEntry{Kind: avatarKindGravatar, URL: r.gravatarDisplayURL(hash)}
			res.ok = true
			return res
		}
		if res.uncertain && hasPrevious {
			return res
		}
	} else {
		slog.Debug("アバター: メールアドレスを取得できない（Gravatar は確認しない）", "accountId", user.AccountID)
	}

	if r.avatarsDir == "" {
		slog.Debug("アバター: static_dir が未設定のためダウンロードしない", "accountId", user.AccountID)
		return res
	}
	rel, err := r.downloadAvatar(user)
	if err != nil {
		slog.Warn("アバター画像のダウンロードに失敗（頭文字で表示）", "accountId", user.AccountID, "error", err)
		return res
	}
	slog.Debug("アバター: ダウンロードした画像を使う", "accountId", user.AccountID, "path", rel)
	res.entry = AvatarEntry{Kind: avatarKindLocal, URL: rel}
	res.ok = true
	return res
}

// withoutURL は HTTP クライアントのエラーから URL を取り除く。
// アバターの URL にはメールアドレスのハッシュが含まれることがあり、ログに残さないため
func withoutURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return fmt.Errorf("%s: %w", ue.Op, ue.Err)
	}
	return err
}

// normalizeEmail は Gravatar のハッシュ用にメールアドレスを整える
func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// gravatarHash は Gravatar のハッシュ（SHA-256 の 16 進）を返す
func gravatarHash(normalizedEmail string) string {
	sum := sha256.Sum256([]byte(normalizedEmail))
	return hex.EncodeToString(sum[:])
}

// gravatarDisplayURL はサイトに書く Gravatar の URL を返す。
// d=404 を付けておき、あとで画像が消えたらテーマが頭文字に切り替える
func (r *AvatarResolver) gravatarDisplayURL(hash string) string {
	return fmt.Sprintf("%s%s?s=%d&d=404", r.gravatarBaseURL, hash, gravatarSize)
}

// gravatarExists は Gravatar に画像があるかを d=404 で確かめる
func (r *AvatarResolver) gravatarExists(hash string) (bool, error) {
	resp, err := r.client.Get(r.gravatarDisplayURL(hash))
	if err != nil {
		return false, withoutURL(err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, avatarMaxBytes))

	switch resp.StatusCode {
	case http.StatusOK:
		return true, nil
	case http.StatusNotFound:
		return false, nil
	default:
		return false, fmt.Errorf("想定外の応答です（Gravatar）: ステータスコード %d", resp.StatusCode)
	}
}

// avatarSourceURL はダウンロードに使う JIRA のアバター URL を返す（大きいものを優先）
func avatarSourceURL(user *cloud.User) string {
	for _, u := range []string{
		user.AvatarUrls.Four8X48,
		user.AvatarUrls.Three2X32,
		user.AvatarUrls.Two4X24,
		user.AvatarUrls.One6X16,
	} {
		if u != "" {
			return u
		}
	}
	return ""
}

var (
	unsafeFileChars       = regexp.MustCompile(`[^A-Za-z0-9_-]`)
	avatarFileNamePattern = regexp.MustCompile(`^[A-Za-z0-9_-]+\.(png|jpg|gif|webp)$`)
)

// avatarFileBase は accountId からファイル名（拡張子なし）を作る
func avatarFileBase(accountID string) string {
	return unsafeFileChars.ReplaceAllString(accountID, "_")
}

// imageExtByContentType は画像の種類から拡張子を返す。SVG などは受け付けない
func imageExtByContentType(contentType string) string {
	switch contentType {
	case "image/png":
		return ".png"
	case "image/jpeg":
		return ".jpg"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	}
	return ""
}

// downloadAvatar は JIRA のアバター画像をダウンロードし、サイト内の相対パスを返す
func (r *AvatarResolver) downloadAvatar(user *cloud.User) (string, error) {
	src := avatarSourceURL(user)
	if src == "" {
		return "", fmt.Errorf("アバターの URL がありません")
	}
	u, err := url.Parse(src)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return "", fmt.Errorf("アバターの URL が不正です")
	}

	req, err := http.NewRequest(http.MethodGet, src, nil)
	if err != nil {
		return "", fmt.Errorf("HTTPリクエストの作成に失敗しました: %w", withoutURL(err))
	}
	// 認証情報は JIRA サイト自身への https の要求にだけ付ける（Gravatar などの外部には送らない）
	if r.isJiraHTTPS(u) && r.email != "" {
		req.SetBasicAuth(r.email, r.apiToken)
	}

	resp, err := r.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("HTTPリクエストに失敗しました: %w", withoutURL(err))
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("ステータスコード %d", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, avatarMaxBytes+1))
	if err != nil {
		return "", fmt.Errorf("読み込みに失敗しました: %w", err)
	}
	if len(data) > avatarMaxBytes {
		return "", fmt.Errorf("画像が大きすぎます（%d バイトを超える）", avatarMaxBytes)
	}
	ext := imageExtByContentType(http.DetectContentType(data))
	if ext == "" {
		return "", fmt.Errorf("画像ではありません（%s）", http.DetectContentType(data))
	}

	if err := os.MkdirAll(r.avatarsDir, 0755); err != nil {
		return "", fmt.Errorf("ディレクトリの作成に失敗しました: %w", err)
	}
	filename := avatarFileBase(user.AccountID) + ext
	tmp, err := os.CreateTemp(r.avatarsDir, ".avatar-*")
	if err != nil {
		return "", fmt.Errorf("一時ファイルの作成に失敗しました: %w", err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return "", fmt.Errorf("書き込みに失敗しました: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return "", fmt.Errorf("書き込みに失敗しました: %w", err)
	}
	if err := os.Chmod(tmpName, 0644); err != nil {
		_ = os.Remove(tmpName)
		return "", fmt.Errorf("権限の設定に失敗しました: %w", err)
	}
	if err := os.Rename(tmpName, filepath.Join(r.avatarsDir, filename)); err != nil {
		_ = os.Remove(tmpName)
		return "", fmt.Errorf("保存に失敗しました: %w", err)
	}
	return avatarsDirName + "/" + filename, nil
}

// loadAvatarResolver はキャッシュを読み込んで AvatarResolver を作る
func loadAvatarResolver(config *Config, refresh bool) *AvatarResolver {
	cache, err := LoadAvatarCache(config.AvatarCachePath())
	if err != nil {
		fmt.Printf("警告: アバターキャッシュの読み込みに失敗しました: %v\n", err)
		cache = nil
	}
	return NewAvatarResolver(config, cache, refresh)
}

// saveAvatarResolverCache はアバターキャッシュを保存する
func saveAvatarResolverCache(config *Config, r *AvatarResolver) {
	if err := SaveAvatarCache(config.AvatarCachePath(), r.Cache()); err != nil {
		fmt.Printf("警告: アバターキャッシュの保存に失敗しました: %v\n", err)
	}
}
