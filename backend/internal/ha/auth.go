package ha

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	HeaderTimestamp = "X-HA-Timestamp"
	HeaderNonce     = "X-HA-Nonce"
	HeaderSignature = "X-HA-Signature"

	maxClockSkew  = 60 * time.Second
	maxNonceCount = 10000
	maxAuthBody   = 2 * 1024 * 1024 // 2 MiB max body on control endpoints
)

var (
	ErrHADisabled      = errors.New("HA is disabled or secret not configured")
	ErrPeerIPForbidden = errors.New("peer IP is not allowed")
	ErrMissingHeaders  = errors.New("missing HA authentication headers")
	ErrTimestampSkew   = errors.New("HA request timestamp outside allowed window")
	ErrReplayDetected  = errors.New("HA request nonce replay detected")
	ErrInvalidSig      = errors.New("invalid HA HMAC signature")
)

// Authenticator validates signed peer-to-peer HTTP requests and blocks replay attacks.
type Authenticator struct {
	mu     sync.Mutex
	nonces map[string]time.Time
	nowFn  func() time.Time
}

// NewAuthenticator creates a new replay-resistant HMAC authenticator.
func NewAuthenticator() *Authenticator {
	return &Authenticator{
		nonces: make(map[string]time.Time),
		nowFn:  time.Now,
	}
}

func computeSignature(secret, method, pathWithQuery, ts, nonce, bodyHash string) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strings.ToUpper(method)))
	mac.Write([]byte("\n"))
	mac.Write([]byte(pathWithQuery))
	mac.Write([]byte("\n"))
	mac.Write([]byte(ts))
	mac.Write([]byte("\n"))
	mac.Write([]byte(nonce))
	mac.Write([]byte("\n"))
	mac.Write([]byte(bodyHash))
	return mac.Sum(nil)
}

func canonicalRequestURI(u *url.URL) string {
	if u == nil {
		return "/"
	}
	p := u.EscapedPath()
	if p == "" {
		p = "/"
	}
	if u.RawQuery != "" {
		return p + "?" + u.RawQuery
	}
	return p
}

// SignRequest attaches X-HA-Timestamp, X-HA-Nonce, and X-HA-Signature headers to an outgoing peer request.
func SignRequest(req *http.Request, body []byte, secret string) error {
	if req == nil {
		return fmt.Errorf("nil request")
	}
	if strings.TrimSpace(secret) == "" {
		return ErrHADisabled
	}
	nonceBytes := make([]byte, 16)
	if _, err := rand.Read(nonceBytes); err != nil {
		return fmt.Errorf("generate nonce: %w", err)
	}
	nonce := hex.EncodeToString(nonceBytes)
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	sum := sha256.Sum256(body)
	bodyHash := hex.EncodeToString(sum[:])

	sig := computeSignature(secret, req.Method, canonicalRequestURI(req.URL), ts, nonce, bodyHash)

	req.Header.Set(HeaderTimestamp, ts)
	req.Header.Set(HeaderNonce, nonce)
	req.Header.Set(HeaderSignature, hex.EncodeToString(sig))
	if len(body) > 0 {
		req.Body = io.NopCloser(bytes.NewReader(body))
		req.ContentLength = int64(len(body))
	}
	return nil
}

// VerifyRequest authenticates an incoming peer HTTP request against source IP allowlist,
// timestamp skew, HMAC-SHA256 signature, and nonce replay cache.
func (a *Authenticator) VerifyRequest(r *http.Request, remoteIP string, cfg Config) ([]byte, error) {
	if !cfg.Enable || strings.TrimSpace(cfg.Secret) == "" {
		return nil, ErrHADisabled
	}

	if !isPeerIPAllowed(remoteIP, cfg) {
		return nil, ErrPeerIPForbidden
	}

	tsStr := strings.TrimSpace(r.Header.Get(HeaderTimestamp))
	nonce := strings.TrimSpace(r.Header.Get(HeaderNonce))
	sigHex := strings.TrimSpace(r.Header.Get(HeaderSignature))
	if tsStr == "" || nonce == "" || sigHex == "" {
		return nil, ErrMissingHeaders
	}

	tsSec, err := strconv.ParseInt(tsStr, 10, 64)
	if err != nil {
		return nil, ErrTimestampSkew
	}
	now := a.nowFn()
	reqTime := time.Unix(tsSec, 0)
	diff := now.Sub(reqTime)
	if diff < -maxClockSkew || diff > maxClockSkew {
		return nil, ErrTimestampSkew
	}

	providedSig, err := hex.DecodeString(sigHex)
	if err != nil {
		return nil, ErrInvalidSig
	}

	var body []byte
	if r.Body != nil {
		body, err = io.ReadAll(io.LimitReader(r.Body, maxAuthBody+1))
		if err != nil {
			return nil, fmt.Errorf("read request body: %w", err)
		}
		if len(body) > maxAuthBody {
			return nil, fmt.Errorf("request body exceeds limit")
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
	}

	sum := sha256.Sum256(body)
	bodyHash := hex.EncodeToString(sum[:])
	expectedSig := computeSignature(cfg.Secret, r.Method, canonicalRequestURI(r.URL), tsStr, nonce, bodyHash)
	if !hmac.Equal(providedSig, expectedSig) {
		return nil, ErrInvalidSig
	}

	// Only record nonce AFTER cryptographic signature verification succeeds
	// so unauthenticated callers cannot exhaust the nonce cache.
	a.mu.Lock()
	defer a.mu.Unlock()

	a.pruneNoncesLocked(now)
	if _, exists := a.nonces[nonce]; exists {
		return nil, ErrReplayDetected
	}
	if len(a.nonces) >= maxNonceCount {
		// Evict arbitrary oldest/first entry if at cap
		for k := range a.nonces {
			delete(a.nonces, k)
			break
		}
	}
	a.nonces[nonce] = now.Add(2 * maxClockSkew)

	return body, nil
}

func (a *Authenticator) pruneNoncesLocked(now time.Time) {
	for k, exp := range a.nonces {
		if now.After(exp) {
			delete(a.nonces, k)
		}
	}
}

func isPeerIPAllowed(remoteAddr string, cfg Config) bool {
	ipStr := strings.TrimSpace(remoteAddr)
	if h, _, err := net.SplitHostPort(ipStr); err == nil {
		ipStr = h
	}
	clientIP := net.ParseIP(ipStr)
	if clientIP == nil {
		return false
	}

	allowSpec := strings.TrimSpace(cfg.AllowedPeerIPs)
	if allowSpec == "*" {
		return true
	}

	// Check explicit AllowedPeerIPs (comma-separated IPs or CIDRs)
	if allowSpec != "" {
		for _, part := range strings.Split(allowSpec, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			if part == "*" {
				return true
			}
			if _, ipNet, err := net.ParseCIDR(part); err == nil {
				if ipNet.Contains(clientIP) {
					return true
				}
				continue
			}
			if allowedIP := net.ParseIP(part); allowedIP != nil && allowedIP.Equal(clientIP) {
				return true
			}
		}
	}

	// Check configured PeerURL host (IP or DNS-resolved IPs, e.g. Docker service names)
	if cfg.PeerURL != "" {
		if u, err := url.Parse(cfg.PeerURL); err == nil && u.Host != "" {
			peerHost := u.Hostname()
			if peerHost != "" {
				if peerIP := net.ParseIP(peerHost); peerIP != nil {
					if peerIP.Equal(clientIP) || (peerIP.IsLoopback() && clientIP.IsLoopback()) {
						return true
					}
				} else {
					if strings.EqualFold(peerHost, "localhost") && clientIP.IsLoopback() {
						return true
					}
					if resolved, err := net.LookupIP(peerHost); err == nil {
						for _, rip := range resolved {
							if rip.Equal(clientIP) {
								return true
							}
						}
					}
				}
			}
		}
	}

	// If neither PeerURL nor AllowedPeerIPs is configured yet, allow loopback only
	if cfg.PeerURL == "" && allowSpec == "" && clientIP.IsLoopback() {
		return true
	}

	return false
}
