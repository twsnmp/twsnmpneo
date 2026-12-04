package waf

import (
	"bytes"
	"io"
	"net"
	"net/http"
	"path"
	"strconv"
	"strings"

	"github.com/labstack/echo/v4"
	"github.com/twsnmp/twsnmpneo/backend/internal/auth"
	"github.com/twsnmp/twsnmpneo/backend/internal/i18n"
)

// HAStandbyChecker checks whether the node is in HA standby read-only mode.
type HAStandbyChecker interface {
	IsStandbyReadOnly() bool
}

var staticAssetExts = map[string]struct{}{
	".js":          {},
	".css":         {},
	".png":         {},
	".jpg":         {},
	".jpeg":        {},
	".gif":         {},
	".svg":         {},
	".ico":         {},
	".webp":        {},
	".woff":        {},
	".woff2":       {},
	".ttf":         {},
	".mp3":         {},
	".wav":         {},
	".map":         {},
	".webmanifest": {},
}

// EchoMiddleware returns an Echo middleware that inspects incoming requests with Coraza WAF.
func (m *Manager) EchoMiddleware(authMgr *auth.Manager, haChecker HAStandbyChecker) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			state := m.active.Load()
			if state == nil || state.waf == nil || state.conf.Mode == "off" {
				return next(c)
			}

			req := c.Request()
			reqPath := req.URL.Path

			// 1. Fast-path bypass for internal HA sync, ACME HTTP-01 challenge, WebSockets, and static SPA assets.
			if strings.HasPrefix(reqPath, "/api/ha/peer/") ||
				strings.HasPrefix(reqPath, "/.well-known/acme-challenge/") ||
				strings.EqualFold(req.Header.Get("Upgrade"), "websocket") {
				return next(c)
			}
			if isStaticAssetRequest(req.Method, reqPath) {
				return next(c)
			}

			// 2. Trusted client IP extraction (prevents X-Forwarded-For spoofing).
			clientIP, clientPort := extractClientIP(req, state.trustedNets)
			if ipInNets(clientIP, state.allowedNets) {
				return next(c)
			}

			// 3. Configured excluded paths.
			if isPathExcluded(reqPath, state.conf.ExcludedPaths) {
				return next(c)
			}

			m.stats.checked.Add(1)

			// 4. Determine whether to skip request body inspection for authenticated TWSNMP operational routes.
			skipBody := false
			if state.conf.ApplyTWSNMPPreset && isAuthenticatedRequest(c, authMgr) {
				if isTWSNMPBodySkipRoute(reqPath, req.Header.Get("Content-Type")) {
					skipBody = true
				}
			}

			// 5. Execute Coraza transaction (Phase 1 & Phase 2).
			tx := state.waf.NewTransaction()
			defer func() {
				tx.ProcessLogging()
				_ = tx.Close()
			}()

			tx.ProcessConnection(clientIP, clientPort, "", 0)
			tx.ProcessURI(req.URL.RequestURI(), req.Method, req.Proto)
			for name, values := range req.Header {
				for _, val := range values {
					tx.AddRequestHeader(name, val)
				}
			}
			if req.Host != "" {
				tx.AddRequestHeader("Host", req.Host)
			}
			if req.ContentLength > 0 && req.Header.Get("Content-Length") == "" {
				tx.AddRequestHeader("Content-Length", strconv.FormatInt(req.ContentLength, 10))
			}

			haStandby := haChecker != nil && haChecker.IsStandbyReadOnly()

			if it := tx.ProcessRequestHeaders(); it != nil {
				ruleIDs, msg := summarizeMatchedRules(tx.MatchedRules(), it.RuleID)
				m.recordEvent(req.Context(), clientIP, req.Method, reqPath, req.Host, "blocked", ruleIDs, msg, haStandby)
				return writeBlockedResponse(c, reqPath, it.Status)
			}

			if !skipBody && req.Body != nil && req.Body != http.NoBody {
				maxBytes := int64(state.conf.MaxRequestBodyKB) * 1024
				buf, _ := io.ReadAll(io.LimitReader(req.Body, maxBytes))
				// Restore full body stream so downstream handlers (c.Bind, c.FormFile) never see EOF.
				req.Body = io.NopCloser(io.MultiReader(bytes.NewReader(buf), req.Body))
				// Avoid feeding truncated JSON to Coraza's JSON parser (rule 200002 would return 400).
				isTruncatedJSON := int64(len(buf)) == maxBytes && strings.Contains(strings.ToLower(req.Header.Get("Content-Type")), "json")
				if len(buf) > 0 && !isTruncatedJSON {
					if it, _, err := tx.WriteRequestBody(buf); err == nil && it != nil {
						ruleIDs, msg := summarizeMatchedRules(tx.MatchedRules(), it.RuleID)
						m.recordEvent(req.Context(), clientIP, req.Method, reqPath, req.Host, "blocked", ruleIDs, msg, haStandby)
						return writeBlockedResponse(c, reqPath, it.Status)
					}
				}
			}

			// Always run Phase 2 so query/header/body rules and CRS anomaly evaluation execute.
			if it, err := tx.ProcessRequestBody(); err == nil && it != nil {
				ruleIDs, msg := summarizeMatchedRules(tx.MatchedRules(), it.RuleID)
				m.recordEvent(req.Context(), clientIP, req.Method, reqPath, req.Host, "blocked", ruleIDs, msg, haStandby)
				return writeBlockedResponse(c, reqPath, it.Status)
			}

			// In DetectionOnly mode (or non-blocking matches), record summarized detection if any rule matched.
			if ruleIDs, msg := summarizeMatchedRules(tx.MatchedRules(), 0); len(ruleIDs) > 0 {
				m.recordEvent(req.Context(), clientIP, req.Method, reqPath, req.Host, "detected", ruleIDs, msg, haStandby)
			}

			return next(c)
		}
	}
}

func writeBlockedResponse(c echo.Context, reqPath string, status int) error {
	if status < 400 || status > 599 {
		status = http.StatusForbidden
	}
	msg := i18n.Trans("request blocked by WAF")
	if strings.Contains(strings.ToLower(c.Request().Header.Get("Accept-Language")), "ja") {
		msg = "WAF によりリクエストがブロックされました"
	}
	if strings.HasPrefix(reqPath, "/api/") || strings.HasPrefix(reqPath, "/public/") {
		return c.JSON(status, map[string]string{"error": msg})
	}
	return c.String(status, msg)
}

func isStaticAssetRequest(method, reqPath string) bool {
	if method != http.MethodGet && method != http.MethodHead {
		return false
	}
	if strings.HasPrefix(reqPath, "/api/") || strings.HasPrefix(reqPath, "/public/") || strings.HasPrefix(reqPath, "/dashboard/") {
		return false
	}
	ext := strings.ToLower(path.Ext(reqPath))
	_, ok := staticAssetExts[ext]
	return ok
}

func isPathExcluded(reqPath string, excluded []string) bool {
	for _, p := range excluded {
		if p == reqPath {
			return true
		}
		if strings.HasSuffix(p, "/") && strings.HasPrefix(reqPath, p) {
			return true
		}
	}
	return false
}

func isAuthenticatedRequest(c echo.Context, authMgr *auth.Manager) bool {
	if authMgr == nil {
		return false
	}
	var tokenStr string
	authHeader := c.Request().Header.Get("Authorization")
	if strings.HasPrefix(authHeader, "Bearer ") {
		tokenStr = strings.TrimPrefix(authHeader, "Bearer ")
	}
	if tokenStr == "" {
		if cookie, err := c.Cookie(auth.SessionCookieName); err == nil && cookie.Value != "" {
			tokenStr = cookie.Value
		}
	}
	if tokenStr == "" {
		return false
	}
	_, err := authMgr.ValidateToken(tokenStr)
	return err == nil
}

func isTWSNMPBodySkipRoute(reqPath, contentType string) bool {
	if strings.HasPrefix(strings.ToLower(contentType), "multipart/form-data") {
		return true
	}
	prefixes := []string{
		"/api/system/",
		"/api/import/",
		"/api/mcp",
		"/api/ai/",
		"/api/pollings",
		"/api/logs/",
		"/api/otel/",
		"/api/tools/",
		"/api/mib/",
		"/api/conf/",
		"/api/ha/",
		"/api/waf/",
		"/api/pki/",
		"/api/notify",
		"/api/nodes",
		"/api/networks",
		"/api/lines",
		"/api/items",
		"/api/discover",
		"/api/users",
	}
	for _, p := range prefixes {
		if reqPath == p || strings.HasPrefix(reqPath, p) {
			return true
		}
	}
	return false
}

func extractClientIP(req *http.Request, trustedNets []*net.IPNet) (string, int) {
	remoteHost, remotePortStr, err := net.SplitHostPort(req.RemoteAddr)
	if err != nil {
		remoteHost = req.RemoteAddr
	}
	remotePort, _ := strconv.Atoi(remotePortStr)
	remoteIP := net.ParseIP(strings.TrimSpace(remoteHost))
	if remoteIP == nil {
		return remoteHost, remotePort
	}

	if len(trustedNets) == 0 || !ipMatchesNets(remoteIP, trustedNets) {
		return remoteIP.String(), remotePort
	}

	// Walk X-Forwarded-For from right to left and return the first untrusted IP.
	if xff := req.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		for i := len(parts) - 1; i >= 0; i-- {
			candidate := net.ParseIP(strings.TrimSpace(parts[i]))
			if candidate == nil {
				continue
			}
			if !ipMatchesNets(candidate, trustedNets) {
				return candidate.String(), remotePort
			}
		}
	}
	if xri := strings.TrimSpace(req.Header.Get("X-Real-IP")); xri != "" {
		if candidate := net.ParseIP(xri); candidate != nil {
			return candidate.String(), remotePort
		}
	}
	return remoteIP.String(), remotePort
}

func ipInNets(ipStr string, nets []*net.IPNet) bool {
	if len(nets) == 0 {
		return false
	}
	ip := net.ParseIP(strings.TrimSpace(ipStr))
	if ip == nil {
		return false
	}
	return ipMatchesNets(ip, nets)
}

func ipMatchesNets(ip net.IP, nets []*net.IPNet) bool {
	for _, n := range nets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}
