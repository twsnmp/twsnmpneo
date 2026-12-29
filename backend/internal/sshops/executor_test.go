package sshops

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/binary"
	"net"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore/bbolt"
	"golang.org/x/crypto/ssh"
)

func startMockSSHServer(t *testing.T) (string, int, *[]string, func()) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("gen key: %v", err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatalf("signer: %v", err)
	}

	var mu sync.Mutex
	var cmds []string

	cfg := &ssh.ServerConfig{
		PasswordCallback: func(c ssh.ConnMetadata, pass []byte) (*ssh.Permissions, error) {
			if c.User() == "netops" && string(pass) == "secret" {
				return nil, nil
			}
			return nil, ssh.ErrNoAuth
		},
	}
	cfg.AddHostKey(signer)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	host, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_, chans, reqs, err := ssh.NewServerConn(c, cfg)
				if err != nil {
					return
				}
				go ssh.DiscardRequests(reqs)
				for newChan := range chans {
					if newChan.ChannelType() != "session" {
						_ = newChan.Reject(ssh.UnknownChannelType, "unknown")
						continue
					}
					ch, requests, err := newChan.Accept()
					if err != nil {
						continue
					}
					go func() {
						defer ch.Close()
						for req := range requests {
							if req.Type == "exec" && len(req.Payload) >= 4 {
								l := binary.BigEndian.Uint32(req.Payload[:4])
								cmd := string(req.Payload[4 : 4+l])
								mu.Lock()
								cmds = append(cmds, cmd)
								mu.Unlock()
								_ = req.Reply(true, nil)
								_, _ = ch.Write([]byte("hostname cisco-r1\n"))
								var status [4]byte
								_, _ = ch.SendRequest("exit-status", false, status[:])
								return
							}
							_ = req.Reply(false, nil)
						}
					}()
				}
			}(conn)
		}
	}()

	return host, port, &cmds, func() { _ = ln.Close() }
}

func TestSSHBatchExecuteWithCredentialProfile(t *testing.T) {
	host, port, cmds, stop := startMockSSHServer(t)
	defer stop()

	store, err := bbolt.New(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("bbolt: %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	cred := &datastore.CredentialEnt{
		ID:       "cred-1",
		Name:     "Cisco-SSH",
		Type:     "ssh",
		SSHUser:  "netops",
		Password: "secret",
	}
	if err := store.SaveCredential(ctx, cred); err != nil {
		t.Fatalf("save cred: %v", err)
	}

	nodes := []*datastore.NodeEnt{
		{ID: "n1", Name: "R1", IP: host, CredentialID: "cred-1"},
	}
	_ = store.SaveNode(ctx, nodes[0])

	results := BatchExecute(ctx, store, nodes, "show running-config", port, 5, 2)
	if len(results) != 1 || !results[0].OK || !strings.Contains(results[0].Output, "cisco-r1") {
		t.Fatalf("unexpected batch results: %+v", results)
	}
	if len(*cmds) != 1 || (*cmds)[0] != "show running-config" {
		t.Fatalf("unexpected executed cmds: %v", *cmds)
	}
	// Verify TOFU saved the server host public key onto NodeEnt.PublicKey
	savedNode, _ := store.GetNode(ctx, "n1")
	if savedNode == nil || !strings.HasPrefix(savedNode.PublicKey, "ssh-rsa ") {
		t.Fatalf("expected TOFU host public key saved on node, got %+v", savedNode)
	}
	// Verify system Ed25519 keypair was auto-generated
	_, pubAuth, err := store.GetOrCreateSSHKeyPair(ctx)
	if err != nil || !strings.HasPrefix(pubAuth, "ssh-ed25519 ") {
		t.Fatalf("expected auto-generated Ed25519 keypair, got err=%v pub=%q", err, pubAuth)
	}
}

func TestComputeLineDiff(t *testing.T) {
	oldCfg := "hostname R1\ninterface Gi0/1\n no shutdown\n"
	newCfg := "hostname R1\ninterface Gi0/1\n description Uplink\n no shutdown\n"
	diff := ComputeLineDiff(oldCfg, newCfg)
	if !strings.Contains(diff, "+  description Uplink") {
		t.Fatalf("expected added description line in diff, got:\n%s", diff)
	}
}

func TestUploadContentValidation(t *testing.T) {
	ctx := context.Background()
	node := &datastore.NodeEnt{ID: "n1", Name: "r1", IP: "127.0.0.1"}
	if err := UploadContent(ctx, nil, node, "/etc/ssl/cert.pem\nrm -rf /", []byte("x"), "0644", 22, 5); err == nil {
		t.Fatalf("expected error for remotePath with newline")
	}
	if err := UploadContent(ctx, nil, node, "/etc/ssl/cert.pem", []byte("x"), "0644;id", 22, 5); err == nil {
		t.Fatalf("expected error for invalid fileMode")
	}
}

func TestBatchExecuteCapsConcurrency(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	nodes := []*datastore.NodeEnt{{ID: "n1", Name: "r1", IP: "127.0.0.1"}}
	results := BatchExecute(ctx, nil, nodes, "show version", 22, 1, 1000000)
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
}

func TestResolveSSHConfig_AuthModes(t *testing.T) {
	store, err := bbolt.New(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("bbolt: %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	cred := &datastore.CredentialEnt{
		ID:           "cred-1",
		Name:         "Profile-A",
		Type:         "ssh",
		SSHUser:      "prof-user",
		Password:     "prof-pass",
		UseSystemKey: false,
	}
	if err := store.SaveCredential(ctx, cred); err != nil {
		t.Fatalf("save cred: %v", err)
	}

	// 1. Profile mode uses profile user & ignores node SSHUser / User
	nProfile := &datastore.NodeEnt{
		ID:           "n-prof",
		SSHAuthMode:  "profile",
		CredentialID: "cred-1",
		SSHUser:      "ignored-user",
		User:         "general-user",
	}
	cfg, err := ResolveSSHConfig(ctx, store, nProfile, 0)
	if err != nil {
		t.Fatalf("ResolveSSHConfig profile: %v", err)
	}
	if cfg.User != "prof-user" {
		t.Fatalf("expected profile user prof-user, got %q", cfg.User)
	}

	// 2. Custom mode uses node SSHUser/SSHPassword & ignores CredentialID / general User
	nCustom := &datastore.NodeEnt{
		ID:           "n-custom",
		SSHAuthMode:  "custom",
		SSHUser:      "custom-user",
		SSHPassword:  "custom-pass",
		CredentialID: "cred-1",
		User:         "general-user",
		Password:     "general-pass",
	}
	cfgCustom, err := ResolveSSHConfig(ctx, store, nCustom, 0)
	if err != nil {
		t.Fatalf("ResolveSSHConfig custom: %v", err)
	}
	if cfgCustom.User != "custom-user" {
		t.Fatalf("expected custom user custom-user, got %q", cfgCustom.User)
	}
	if len(cfgCustom.Auth) < 2 {
		t.Fatalf("expected system key + password auth methods in custom mode, got %d", len(cfgCustom.Auth))
	}
}
