package tgbot

// Plan 417 「TG 面板」: the Mini App switch, Telegram initData verification
// (https://core.telegram.org/bots/webapps#validating-data-received-via-the-mini-app)
// and the user bind codes.

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// KeyWebApp is the vite_config row of the Mini App switch (hidden like every
// tg_bot_* key).
const KeyWebApp = "tg_bot_webapp"

// MenuText is the menu button / inline button label.
const MenuText = "打开面板"

// WebApp is the 「TG 面板（Mini App）」 setting.
type WebApp struct {
	Enabled bool   `json:"enabled"`
	URL     string `json:"url"`
	// Synced: what Telegram was last told ("on:<url>" or "off"); "" = never
	// switched on = "off" (no Bot API call while the switch stays off).
	Synced string `json:"synced"`
}

// ParseWebApp reads the stored row (broken = off).
func ParseWebApp(raw string) WebApp {
	var w WebApp
	if strings.TrimSpace(raw) == "" || json.Unmarshal([]byte(raw), &w) != nil {
		return WebApp{}
	}
	if u, err := NormalizeWebAppURL(w.URL); err == nil {
		w.URL = u
	} else {
		w.URL, w.Enabled = "", false
	}
	return w
}

// JSON is the stored form.
func (w WebApp) JSON() string {
	b, _ := json.Marshal(w)
	return string(b)
}

// Want: the menu state Telegram should have.
func (w WebApp) Want() string {
	if w.Enabled && w.URL != "" {
		return "on:" + w.URL
	}
	return "off"
}

// InSync reports whether Telegram already has Want().
func (w WebApp) InSync() bool {
	synced := w.Synced
	if synced == "" {
		synced = "off"
	}
	return synced == w.Want()
}

// Origin: scheme://host of the Mini App URL ("" when unset).
func (w WebApp) Origin() string {
	u, err := url.Parse(w.URL)
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// ErrWebAppURL: the Mini App URL must be a plain https address.
var ErrWebAppURL = errors.New("面板网址要以 https:// 开头，例如 https://panel.example.com")

// NormalizeWebAppURL checks an https URL and adds ?tgapp=1 (the frontend's
// Telegram hint) when missing.
func NormalizeWebAppURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 400 {
		return "", ErrWebAppURL
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" {
		return "", ErrWebAppURL
	}
	if u.Path == "" {
		u.Path = "/"
	}
	q := u.Query()
	if q.Get("tgapp") == "" {
		q.Set("tgapp", "1")
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// WebAppUser is the Telegram user of a verified initData.
type WebAppUser struct {
	ID        int64  `json:"id"`
	IsBot     bool   `json:"is_bot"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Username  string `json:"username"`
}

// DisplayName: "First Last", else @username.
func (u WebAppUser) DisplayName() string {
	return User{FirstName: u.FirstName, LastName: u.LastName, Username: u.Username}.DisplayName()
}

// initData limits.
const (
	MaxInitDataLen = 4096
	InitDataMaxAge = 24 * time.Hour
	initDataSkew   = 5 * time.Minute
)

// ErrInitData: initData is missing, forged, too old or has no user. One
// message for every case (no oracle for forgers).
var ErrInitData = errors.New("Telegram 登录校验失败，请从机器人里重新打开面板")

// webAppSecret = HMAC_SHA256(key = "WebAppData", msg = bot token).
func webAppSecret(token string) []byte {
	m := hmac.New(sha256.New, []byte("WebAppData"))
	m.Write([]byte(token))
	return m.Sum(nil)
}

func dataCheckString(vals url.Values, skip map[string]bool) string {
	keys := make([]string, 0, len(vals))
	for k := range vals {
		if !skip[k] {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var b strings.Builder
	for i, k := range keys {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(vals.Get(k))
	}
	return b.String()
}

// VerifyInitData checks Telegram.WebApp.initData exactly as the Bot API docs
// say: data_check_string = every received field except hash, sorted by key,
// "key=value" joined by "\n"; hash = hex(HMAC_SHA256(secret_key,
// data_check_string)) compared in constant time; auth_date at most 24 h old.
// Only local work, no Telegram call.
func VerifyInitData(token, initData string, now time.Time) (WebAppUser, error) {
	token = strings.TrimSpace(token)
	if token == "" || initData == "" || len(initData) > MaxInitDataLen {
		return WebAppUser{}, ErrInitData
	}
	vals, err := url.ParseQuery(initData)
	if err != nil {
		return WebAppUser{}, ErrInitData
	}
	for _, v := range vals {
		if len(v) != 1 {
			return WebAppUser{}, ErrInitData
		}
	}
	got, err := hex.DecodeString(vals.Get("hash"))
	if err != nil || len(got) != sha256.Size {
		return WebAppUser{}, ErrInitData
	}
	secret := webAppSecret(token)
	sum := func(dcs string) []byte {
		m := hmac.New(sha256.New, secret)
		m.Write([]byte(dcs))
		return m.Sum(nil)
	}
	ok := hmac.Equal(sum(dataCheckString(vals, map[string]bool{"hash": true})), got)
	if !ok && vals.Has("signature") {
		// Bot API 8.0 added "signature" (Ed25519, for third-party checks that
		// exclude it). The docs keep it in the HMAC string; also accept a
		// client that left it out — still the bot token's HMAC either way.
		ok = hmac.Equal(sum(dataCheckString(vals, map[string]bool{"hash": true, "signature": true})), got)
	}
	if !ok {
		return WebAppUser{}, ErrInitData
	}
	authDate, err := strconv.ParseInt(vals.Get("auth_date"), 10, 64)
	if err != nil || authDate <= 0 {
		return WebAppUser{}, ErrInitData
	}
	at := time.Unix(authDate, 0)
	if now.Sub(at) > InitDataMaxAge || at.Sub(now) > initDataSkew {
		return WebAppUser{}, ErrInitData
	}
	var u WebAppUser
	if raw := vals.Get("user"); raw == "" || json.Unmarshal([]byte(raw), &u) != nil || u.ID <= 0 || u.IsBot {
		return WebAppUser{}, ErrInitData
	}
	u.Username = oneLine(u.Username, 64)
	u.FirstName = oneLine(u.FirstName, 64)
	u.LastName = oneLine(u.LastName, 64)
	return u, nil
}

// SignInitData builds a valid initData for a user (tests and the offline lab
// with a lab-only bot token; never used with a real token at runtime).
func SignInitData(token string, user WebAppUser, authDate time.Time, extra map[string]string) string {
	vals := url.Values{}
	uj, _ := json.Marshal(user)
	vals.Set("user", string(uj))
	vals.Set("auth_date", strconv.FormatInt(authDate.Unix(), 10))
	for k, v := range extra {
		vals.Set(k, v)
	}
	m := hmac.New(sha256.New, webAppSecret(token))
	m.Write([]byte(dataCheckString(vals, map[string]bool{"hash": true})))
	vals.Set("hash", hex.EncodeToString(m.Sum(nil)))
	return vals.Encode()
}

// ─── user bind codes ─────────────────────────────────────────────────

// UserCodePrefix starts a user bind deep link: t.me/<bot>?start=u_<code>.
const UserCodePrefix = "u_"

// UserCodeTTL: a bind link is valid for 7 days.
const UserCodeTTL = 7 * 24 * time.Hour

var userCodeRe = regexp.MustCompile(`^[A-Za-z0-9_-]{22}$`)

// NewUserCode returns a random 128-bit code (22 base64url chars) and the
// hash that is stored.
func NewUserCode() (code, hash string, err error) {
	b := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		return "", "", err
	}
	code = base64.RawURLEncoding.EncodeToString(b)
	return code, HashUserCode(code), nil
}

// HashUserCode: hex SHA-256 of the code ("" for a malformed code).
func HashUserCode(code string) string {
	if !userCodeRe.MatchString(code) {
		return ""
	}
	s := sha256.Sum256([]byte("tg-user-bind:" + code))
	return hex.EncodeToString(s[:])
}

// UserBindLink: the deep link for a code ("" without a bot username).
func UserBindLink(botUsername, code string) string {
	if botUsername == "" || code == "" {
		return ""
	}
	return "https://t.me/" + botUsername + "?start=" + UserCodePrefix + code
}
