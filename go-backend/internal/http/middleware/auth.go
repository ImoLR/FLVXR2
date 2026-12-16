package middleware

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"go-backend/internal/auth"
	"go-backend/internal/authstate"
	"go-backend/internal/http/response"
	"go-backend/internal/ratelimit"
)

type contextKey string

const ClaimsContextKey contextKey = "claims"
const SessionCookieName = "flvx_session"

type AuthOptions struct {
	JWTSecret string
	// UserState rejects tokens of disabled / deleted users and of users whose
	// role changed since the token was issued (plan 135).
	UserState *authstate.Cache
}

// Token refusals write no access-log line; they are counted and summarized
// at most once per minute.
var authRefusals = ratelimit.Refusals{Name: "api auth"}

func JWT(opts AuthOptions) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if shouldSkip(r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}

			if !strings.HasPrefix(r.URL.Path, "/api/") {
				next.ServeHTTP(w, r)
				return
			}

			token := bearerToken(strings.TrimSpace(r.Header.Get("Authorization")))
			if token == "" {
				if cookie, err := r.Cookie(SessionCookieName); err == nil {
					token = strings.TrimSpace(cookie.Value)
				}
			}
			if token == "" {
				SuppressRequestLog(w)
				authRefusals.Note("no_token")
				response.WriteJSON(w, response.Err(401, "未登录或token已过期"))
				return
			}

			claims, ok := auth.ValidateToken(token, opts.JWTSecret)
			if !ok {
				SuppressRequestLog(w)
				authRefusals.Note("bad_token")
				response.WriteJSON(w, response.Err(401, "无效的token或token已过期"))
				return
			}
			if opts.UserState != nil {
				uid, err := strconv.ParseInt(claims.Sub, 10, 64)
				if err != nil || uid <= 0 || opts.UserState.Check(uid, claims.RoleID) != nil || opts.UserState.CheckTG(uid, claims.TG) != nil {
					SuppressRequestLog(w)
					authRefusals.Note("revoked_user")
					// Same message as an expired token so the UI logs out.
					response.WriteJSON(w, response.Err(401, "无效的token或token已过期"))
					return
				}
			}

			if requiresAdmin(r.URL.Path) && claims.RoleID != 0 {
				if r.URL.Path == "/api/v1/node/orphan-sweep" {
					w.Header().Set("Content-Type", "application/json; charset=utf-8")
					w.WriteHeader(http.StatusForbidden)
				}
				response.WriteJSON(w, response.Err(403, "权限不足，仅管理员可操作"))
				return
			}

			ctx := context.WithValue(r.Context(), ClaimsContextKey, claims)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func bearerToken(value string) string {
	if strings.HasPrefix(strings.ToLower(value), "bearer ") {
		return strings.TrimSpace(value[7:])
	}
	return value
}

func RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := r.Context().Value(ClaimsContextKey)
		claims, ok := raw.(auth.Claims)
		if !ok {
			response.WriteJSON(w, response.Err(401, "无法获取用户权限信息"))
			return
		}
		if claims.RoleID != 0 {
			response.WriteJSON(w, response.Err(403, "权限不足，仅管理员可操作"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func shouldSkip(path string) bool {
	switch {
	case strings.HasPrefix(path, "/flow/"):
		return true
	case path == "/api/v1/monitor/public/nodes":
		return true
	case path == "/api/v1/probe/snapshot", path == "/api/v1/probe/ws", path == "/api/v1/probe/series", path == "/api/v1/probe/host":
		// Plan 187 public probe: anonymous, read-only; the handlers check the
		// 公开探针页 switch themselves.
		return true
	case path == "/api/v1/monitor/public/nodes/metrics":
		return true
	case strings.HasPrefix(path, "/api/v1/open_api/"):
		return true
	case strings.HasPrefix(path, "/s/"):
		// Plan 185 subscription links: the token in the path is the auth.
		return true
	case strings.HasPrefix(path, "/api/v1/captcha/"):
		return true
	case path == "/api/v1/config/get":
		return true
	case path == "/api/v1/license/info":
		// Stale-frontend kill switch (handler.staleFrontendKick): must answer
		// 401 + Clear-Site-Data for any token, so it bypasses JWT checks.
		return true
	case path == "/api/v1/config/list":
		return true
	case path == "/api/v1/user/login":
		return true
	case path == "/api/v1/user/logout":
		return true
	case path == "/api/v1/tg/webapp/login":
		// Plan 417: the signed Telegram initData is the credential.
		return true
	case path == "/api/v1/user/register":
		return true
	case path == "/api/v1/node/info":
		return true
	case path == "/api/v1/node/report-ip":
		// Plan 147: authenticated by the node secret in the handler (agents
		// have no JWT); was rejected here as bad_token since it was added.
		return true
	case path == "/api/v1/node/whoami":
		// Plan 334: anonymous, returns only the caller's own address (agents
		// check their public IPv4 / IPv6 with it; no secret is sent).
		return true
	case path == "/api/v1/federation/connect":
		return true
	case path == "/api/v1/federation/tunnel/create":
		return true
	case path == "/api/v1/federation/runtime/reserve-port":
		return true
	case path == "/api/v1/federation/runtime/apply-role":
		return true
	case path == "/api/v1/federation/runtime/release-role":
		return true
	case path == "/api/v1/federation/runtime/diagnose":
		return true
	case path == "/api/v1/federation/runtime/command":
		return true
	default:
		return false
	}
}

func requiresAdmin(path string) bool {
	if strings.HasPrefix(path, "/api/v1/monitor/permission/") {
		return true
	}

	if strings.HasPrefix(path, "/api/v1/group/") {
		return true
	}

	if strings.HasPrefix(path, "/api/v1/federation/share/") {
		return true
	}

	// Plan 417: 「发送通知」 and the TG user directory.
	if strings.HasPrefix(path, "/api/v1/tg/admin/") {
		return true
	}

	if strings.HasPrefix(path, "/api/v1/node/") {
		return true
	}

	// Plan 325: the old node-group API (list/create/update/delete/assign) is
	// only used by the admin 节点 page; "/api/v1/node-group/" does not match
	// the "/api/v1/node/" prefix above.
	if strings.HasPrefix(path, "/api/v1/node-group/") {
		return true
	}

	// Plan 327: same gap as plan 325. Node tags (/api/v1/node-tag/) and the
	// tunnel page folders (/api/v1/tunnel-group-new/ and its older alias
	// /api/v1/tunnel-group/, same tunnel_group_new table) are admin data; no
	// user page, H5 view or App path calls them. /api/v1/tunnel-list/ is the
	// display-only tunnel grouping whose list (every tunnel name) had no check;
	// its mutations already call ensureAdminAccess. None of these prefixes
	// matches "/api/v1/tunnel/" or "/api/v1/node/" above.
	if strings.HasPrefix(path, "/api/v1/node-tag/") ||
		strings.HasPrefix(path, "/api/v1/tunnel-group-new/") ||
		strings.HasPrefix(path, "/api/v1/tunnel-group/") ||
		strings.HasPrefix(path, "/api/v1/tunnel-list/") {
		return true
	}

	if strings.HasPrefix(path, "/api/v1/speed-limit/") {
		return true
	}

	// Plan 260: the admin's read-only 「全部用户」 subscriptions view (the
	// handler checks the role again).
	if strings.HasPrefix(path, "/api/v1/sub/admin/") {
		return true
	}

	if path == "/api/v1/config/probe" || strings.HasPrefix(path, "/api/v1/config/probe/") {
		return true
	}

	// Plan 234: 「自动切换门槛」 card.
	if path == "/api/v1/config/switch-margins" || strings.HasPrefix(path, "/api/v1/config/switch-margins/") {
		return true
	}

	// Plan 196: Telegram 通知 bot card.
	if path == "/api/v1/config/tgbot" || strings.HasPrefix(path, "/api/v1/config/tgbot/") {
		return true
	}

	if strings.HasPrefix(path, "/api/v1/backup/") {
		return true
	}

	// Plan 212: 主页 流量排行 (every user's traffic).
	if path == "/api/v1/traffic/ranking" || strings.HasPrefix(path, "/api/v1/traffic/ranking/") {
		return true
	}

	// Plan 339 r3: 我的节点 「全部用户」 — every user's per-server traffic.
	if path == "/api/v1/traffic/landing-users" {
		return true
	}

	if strings.HasPrefix(path, "/api/v1/api/v1/backup/") {
		return true
	}

	if strings.HasPrefix(path, "/api/v1/tunnel/") {
		if path == "/api/v1/tunnel/user/latency" {
			return false
		}
		if strings.HasPrefix(path, "/api/v1/tunnel/user/tunnel") {
			return false
		}
		return true
	}

	switch path {
	case "/api/v1/user/create", "/api/v1/user/list", "/api/v1/user/update", "/api/v1/user/delete", "/api/v1/user/reset", "/api/v1/user/update-order":
		return true
	case "/api/v1/config/update", "/api/v1/config/update-single":
		return true
	case "/api/v1/announcement/update":
		return true
	default:
		return false
	}
}
