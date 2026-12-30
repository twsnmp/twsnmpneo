package sshops

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"golang.org/x/crypto/ssh"
)

// ExecResult represents the output of an SSH command execution on a single node.
type ExecResult struct {
	NodeID   string `json:"node_id"`
	NodeName string `json:"node_name"`
	IP       string `json:"ip"`
	ExitCode int    `json:"exit_code"`
	Output   string `json:"output"`
	Error    string `json:"error,omitempty"`
	RTTMs    int64  `json:"rtt_ms"`
	OK       bool   `json:"ok"`
}

// ResolveSSHConfig builds an ssh.ClientConfig using the system-managed Ed25519 keypair,
// optional password/credential profile, and host public key verification (TOFU on first connect).
func ResolveSSHConfig(ctx context.Context, store datastore.DataStore, node *datastore.NodeEnt, timeout time.Duration) (*ssh.ClientConfig, error) {
	if node == nil {
		return nil, fmt.Errorf("node is nil")
	}
	authMode := strings.ToLower(strings.TrimSpace(node.SSHAuthMode))
	if authMode == "" {
		if node.CredentialID != "" {
			authMode = "profile"
		} else {
			authMode = "custom"
		}
	}

	var user string
	var password string
	useSystemKey := true

	if authMode == "profile" {
		if node.CredentialID != "" && store != nil {
			if cred, err := store.GetCredential(ctx, node.CredentialID); err == nil && cred != nil {
				user = cred.SSHUser
				password = cred.Password
				useSystemKey = cred.UseSystemKey || password == ""
			}
		}
	} else {
		user = node.SSHUser
		password = node.SSHPassword
		// Legacy fallback only when SSHAuthMode has not been explicitly migrated/saved yet.
		if node.SSHAuthMode == "" && password == "" {
			password = node.Password
		}
		if node.SSHAuthMode == "" && user == "" {
			user = node.User
		}
		useSystemKey = true
	}
	if user == "" {
		user = "root"
	}

	var auth []ssh.AuthMethod
	if useSystemKey && store != nil {
		if privPEM, _, err := store.GetOrCreateSSHKeyPair(ctx); err == nil && privPEM != "" {
			if signer, err := ssh.ParsePrivateKey([]byte(privPEM)); err == nil {
				auth = append(auth, ssh.PublicKeys(signer))
			}
		}
	}
	if password != "" {
		auth = append(auth, ssh.Password(password))
	}
	if timeout <= 0 {
		timeout = 10 * time.Second
	}

	var hostKeyCallback ssh.HostKeyCallback
	if strings.TrimSpace(node.PublicKey) != "" {
		pubkey, _, _, _, err := ssh.ParseAuthorizedKey([]byte(node.PublicKey))
		if err != nil {
			return nil, fmt.Errorf("invalid node SSH host public key: %w", err)
		}
		hostKeyCallback = ssh.FixedHostKey(pubkey)
	} else {
		hostKeyCallback = func(_ string, _ net.Addr, key ssh.PublicKey) error {
			pubStr := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))
			node.PublicKey = pubStr
			if store != nil && node.ID != "" {
				bgCtx := context.Background()
				if strings.HasPrefix(node.ID, "NET:") {
					netID := strings.TrimPrefix(node.ID, "NET:")
					if nw, err := store.GetNetwork(bgCtx, netID); err == nil && nw != nil {
						nw.PublicKey = pubStr
						_ = store.SaveNetwork(bgCtx, nw)
					}
				} else if existing, err := store.GetNode(bgCtx, node.ID); err == nil && existing != nil {
					// Update only PublicKey on the persisted node so temporary/synthetic NodeEnt copies
					// never overwrite unrelated fields or create phantom nodes.
					existing.PublicKey = pubStr
					_ = store.SaveNode(bgCtx, existing)
				}
			}
			return nil
		}
	}

	return &ssh.ClientConfig{
		User:            user,
		Auth:            auth,
		Timeout:         timeout,
		HostKeyCallback: hostKeyCallback,
	}, nil
}

// ExecuteCommand runs a command over SSH against a single node.
func ExecuteCommand(ctx context.Context, store datastore.DataStore, node *datastore.NodeEnt, cmd string, port int, timeoutSec int) ExecResult {
	res := ExecResult{
		ExitCode: -1,
	}
	if node == nil {
		res.Error = "node is nil"
		return res
	}
	res.NodeID = node.ID
	res.NodeName = node.Name
	res.IP = node.IP
	if node.IP == "" {
		res.Error = "missing node IP"
		return res
	}
	if strings.TrimSpace(cmd) == "" {
		res.Error = "empty command"
		return res
	}
	if store != nil {
		if err := ValidateAllowedCommand(store.GetDataDir(), cmd); err != nil {
			res.Error = err.Error()
			return res
		}
	}
	if port <= 0 || port > 65535 {
		port = 22
	}
	if timeoutSec <= 0 {
		timeoutSec = 15
	}
	timeout := time.Duration(timeoutSec) * time.Second

	cfg, err := ResolveSSHConfig(ctx, store, node, timeout)
	if err != nil {
		res.Error = err.Error()
		return res
	}

	target := net.JoinHostPort(node.IP, strconv.Itoa(port))
	start := time.Now()
	dialer := net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(ctx, "tcp", target)
	if err != nil {
		res.RTTMs = time.Since(start).Milliseconds()
		res.Error = fmt.Sprintf("connect failed: %v", err)
		return res
	}

	c, chans, reqs, err := ssh.NewClientConn(conn, target, cfg)
	if err != nil {
		_ = conn.Close()
		res.RTTMs = time.Since(start).Milliseconds()
		res.Error = fmt.Sprintf("handshake failed: %v", err)
		return res
	}
	client := ssh.NewClient(c, chans, reqs)
	defer client.Close()

	session, err := client.NewSession()
	if err != nil {
		res.RTTMs = time.Since(start).Milliseconds()
		res.Error = fmt.Sprintf("session failed: %v", err)
		return res
	}
	defer session.Close()

	out, err := session.CombinedOutput(cmd)
	res.RTTMs = time.Since(start).Milliseconds()
	res.Output = string(out)
	if err != nil {
		if exitErr, ok := err.(*ssh.ExitError); ok {
			res.ExitCode = exitErr.ExitStatus()
			res.Error = err.Error()
		} else {
			res.Error = err.Error()
		}
		return res
	}
	res.ExitCode = 0
	res.OK = true
	return res
}

const maxBatchConcurrency = 50

// BatchExecute runs an SSH command concurrently across multiple nodes with bounded parallelism.
func BatchExecute(ctx context.Context, store datastore.DataStore, nodes []*datastore.NodeEnt, cmd string, port int, timeoutSec int, concurrency int) []ExecResult {
	if concurrency <= 0 {
		concurrency = 5
	}
	if concurrency > maxBatchConcurrency {
		concurrency = maxBatchConcurrency
	}
	results := make([]ExecResult, len(nodes))
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup

	for i, n := range nodes {
		wg.Add(1)
		go func(idx int, node *datastore.NodeEnt) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				results[idx] = ExecResult{
					NodeID:   node.ID,
					NodeName: node.Name,
					IP:       node.IP,
					ExitCode: -1,
					Error:    ctx.Err().Error(),
				}
				return
			}
			results[idx] = ExecuteCommand(ctx, store, node, cmd, port, timeoutSec)
		}(i, n)
	}
	wg.Wait()
	return results
}

// UploadContent writes content to remotePath on the target node via SSH stdin and sets file permissions.
func UploadContent(ctx context.Context, store datastore.DataStore, node *datastore.NodeEnt, remotePath string, content []byte, fileMode string, port int, timeoutSec int) error {
	if node == nil || node.IP == "" {
		return fmt.Errorf("missing node IP")
	}
	if strings.TrimSpace(remotePath) == "" {
		return fmt.Errorf("remote path is required")
	}
	if strings.ContainsAny(remotePath, "\x00\r\n") {
		return fmt.Errorf("invalid remote path")
	}
	if fileMode == "" {
		fileMode = "0644"
	}
	if !isValidOctalMode(fileMode) {
		return fmt.Errorf("invalid file mode %q", fileMode)
	}
	if port <= 0 || port > 65535 {
		port = 22
	}
	if timeoutSec <= 0 {
		timeoutSec = 15
	}
	timeout := time.Duration(timeoutSec) * time.Second

	cfg, err := ResolveSSHConfig(ctx, store, node, timeout)
	if err != nil {
		return err
	}
	target := net.JoinHostPort(node.IP, strconv.Itoa(port))
	conn, err := (&net.Dialer{Timeout: timeout}).DialContext(ctx, "tcp", target)
	if err != nil {
		return fmt.Errorf("connect failed: %w", err)
	}
	c, chans, reqs, err := ssh.NewClientConn(conn, target, cfg)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("handshake failed: %w", err)
	}
	client := ssh.NewClient(c, chans, reqs)
	defer client.Close()

	session, err := client.NewSession()
	if err != nil {
		return fmt.Errorf("session failed: %w", err)
	}
	defer session.Close()

	quotedPath := "'" + strings.ReplaceAll(remotePath, "'", `'\''`) + "'"
	quotedMode := "'" + strings.ReplaceAll(fileMode, "'", `'\''`) + "'"
	cmd := fmt.Sprintf("mkdir -p \"$(dirname %s)\" && cat > %s && chmod %s %s", quotedPath, quotedPath, quotedMode, quotedPath)

	session.Stdin = bytes.NewReader(content)
	if out, err := session.CombinedOutput(cmd); err != nil {
		return fmt.Errorf("upload %s failed: %v (%s)", remotePath, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func isValidOctalMode(mode string) bool {
	if len(mode) != 3 && len(mode) != 4 {
		return false
	}
	for i := 0; i < len(mode); i++ {
		if mode[i] < '0' || mode[i] > '7' {
			return false
		}
	}
	return true
}

// HashContent returns the hex-encoded SHA-256 hash of content.
func HashContent(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

// ComputeLineDiff returns a compact line-by-line diff between oldText and newText.
func ComputeLineDiff(oldText, newText string) string {
	oldLines := strings.Split(strings.ReplaceAll(oldText, "\r\n", "\n"), "\n")
	newLines := strings.Split(strings.ReplaceAll(newText, "\r\n", "\n"), "\n")

	m, n := len(oldLines), len(newLines)
	// Fallback to simple summary if configs are huge to keep memory bounded
	if m*n > 2_000_000 {
		return fmt.Sprintf("config changed (old lines: %d, new lines: %d)", m, n)
	}

	dp := make([][]int, m+1)
	for i := range dp {
		dp[i] = make([]int, n+1)
	}
	for i := m - 1; i >= 0; i-- {
		for j := n - 1; j >= 0; j-- {
			if oldLines[i] == newLines[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}

	var out strings.Builder
	i, j := 0, 0
	for i < m && j < n {
		if oldLines[i] == newLines[j] {
			i++
			j++
		} else if dp[i+1][j] >= dp[i][j+1] {
			fmt.Fprintf(&out, "- %s\n", oldLines[i])
			i++
		} else {
			fmt.Fprintf(&out, "+ %s\n", newLines[j])
			j++
		}
	}
	for ; i < m; i++ {
		fmt.Fprintf(&out, "- %s\n", oldLines[i])
	}
	for ; j < n; j++ {
		fmt.Fprintf(&out, "+ %s\n", newLines[j])
	}
	return strings.TrimSpace(out.String())
}
