package tgbot

// Plan 417 「TG 面板」: the Mini App switch, Telegram initData verification
// (https://core.telegram.org/bots/webapps#validating-data-received-via-the-mini-app)
// and the user bind codes.

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/url"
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

// PathURL: the Mini App URL with another page path (StatusPath / FullPath),
// same origin and query (?tgapp=1); "" when unset.
func (w WebApp) PathURL(p string) string {
	u, err := url.Parse(w.URL)
	if err != nil || u.Host == "" {
		return ""
	}
	u.Path = strings.TrimSuffix(u.Path, "/") + p
	return u.String()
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

// ─── user bind codes (授权码) ─────────────────────────────────────────

// UserCodePrefix starts a user bind deep link: t.me/<bot>?start=u_<code>.
const UserCodePrefix = "u_"

// UserCodeTTL: a 授权码 / bind link is valid for 7 days.
const UserCodeTTL = 7 * 24 * time.Hour

// UserCodeAlphabet: easy to read and type — no 0/O, 1/I/L.
const UserCodeAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

// UserCodeLen: 8 characters (31^8 ≈ 8.5·10^11), shown as ABCD-2345.
const UserCodeLen = 8

// NewUserCode returns a random 授权码 (8 chars of UserCodeAlphabet, no
// modulo bias) and the hash that is stored.
func NewUserCode() (code, hash string, err error) {
	out := make([]byte, 0, UserCodeLen)
	buf := make([]byte, 16)
	limit := byte(256 - 256%len(UserCodeAlphabet)) // 248: unbiased
	for len(out) < UserCodeLen {
		if _, err := io.ReadFull(rand.Reader, buf); err != nil {
			return "", "", err
		}
		for _, b := range buf {
			if b < limit && len(out) < UserCodeLen {
				out = append(out, UserCodeAlphabet[int(b)%len(UserCodeAlphabet)])
			}
		}
	}
	code = string(out)
	return code, HashUserCode(code), nil
}

// NormalizeUserCode turns what a person typed into the code: full-width
// letters/digits folded, upper case, spaces and dashes dropped (also a
// leading u_ from a copied link). "" when it is not 8 characters of the
// alphabet.
func NormalizeUserCode(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 64 {
		return ""
	}
	if len(s) > 2 && (s[:2] == UserCodePrefix || s[:2] == "U_") {
		s = s[2:]
	}
	var b strings.Builder
	for _, r := range s {
		if r >= 0xFF01 && r <= 0xFF5E { // full-width ASCII (ＡＢＣ１２３－)
			r -= 0xFEE0
		}
		switch r {
		case ' ', '\t', '-', '_', '\u00a0', '\u3000', '\u2010', '\u2011', '\u2012', '\u2013', '\u2014', '\u2015', '\u2212', '\u30fc':
			continue
		}
		if r >= 'a' && r <= 'z' {
			r -= 'a' - 'A'
		}
		if r > 0x7F || !strings.ContainsRune(UserCodeAlphabet, r) {
			return ""
		}
		b.WriteRune(r)
		if b.Len() > UserCodeLen {
			return ""
		}
	}
	if b.Len() != UserCodeLen {
		return ""
	}
	return b.String()
}

// HashUserCode: hex SHA-256 of the normalized code ("" for a malformed one).
func HashUserCode(code string) string {
	code = NormalizeUserCode(code)
	if code == "" {
		return ""
	}
	s := sha256.Sum256([]byte("tg-user-bind:" + code))
	return hex.EncodeToString(s[:])
}

// FormatUserCode: ABCD2345 → ABCD-2345 (how people see it).
func FormatUserCode(code string) string {
	if c := NormalizeUserCode(code); c != "" {
		return c[:4] + "-" + c[4:]
	}
	return code
}

// UserBindLink: the deep link for a code ("" without a bot username).
func UserBindLink(botUsername, code string) string {
	code = NormalizeUserCode(code)
	if botUsername == "" || code == "" {
		return ""
	}
	return "https://t.me/" + botUsername + "?start=" + UserCodePrefix + code
}
