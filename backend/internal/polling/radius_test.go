package polling

import (
	"context"
	"crypto/md5"
	"encoding/binary"
	"net"
	"strconv"
	"testing"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
)

func startMockRADIUSServer(t *testing.T, secret string, respCode byte) (string, int, func()) {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen udp: %v", err)
	}
	host, portStr, _ := net.SplitHostPort(pc.LocalAddr().String())
	port, _ := strconv.Atoi(portStr)

	go func() {
		buf := make([]byte, 4096)
		for {
			n, addr, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			if n < 20 {
				continue
			}
			reqID := buf[1]
			reqAuth := buf[4:20]

			resp := make([]byte, 20)
			resp[0] = respCode
			resp[1] = reqID
			binary.BigEndian.PutUint16(resp[2:4], 20)
			h := md5.New()
			h.Write(resp[0:4])
			h.Write(reqAuth)
			h.Write([]byte(secret))
			copy(resp[4:20], h.Sum(nil))
			_, _ = pc.WriteTo(resp, addr)
		}
	}()

	return host, port, func() { _ = pc.Close() }
}

func TestRADIUSPoller_StatusServerAndAuth(t *testing.T) {
	secret := "radsec123"
	host, port, stop := startMockRADIUSServer(t, secret, radiusCodeAccessAccept)
	defer stop()

	poller := NewRADIUSPoller()
	node := &datastore.NodeEnt{ID: "n1", Name: "FreeRADIUS", IP: host}

	// 1. Status-Server mode
	pe := &datastore.PollingEnt{
		Type:   "radius",
		Mode:   "status-server",
		Params: "port=" + strconv.Itoa(port) + ",secret=" + secret,
		Level:  StateHigh,
	}
	res, err := poller.Poll(context.Background(), pe, node)
	if err != nil || res.State != StateNormal {
		t.Fatalf("expected StateNormal for status-server, got %+v err=%v", res, err)
	}

	// 2. PAP Auth mode
	peAuth := &datastore.PollingEnt{
		Type:   "radius",
		Mode:   "auth",
		Params: "port=" + strconv.Itoa(port) + ",secret=" + secret + ",user=testuser,password=testpass",
		Level:  StateHigh,
	}
	res, err = poller.Poll(context.Background(), peAuth, node)
	if err != nil || res.State != StateNormal {
		t.Fatalf("expected StateNormal for auth, got %+v err=%v", res, err)
	}

	// 3. Wrong secret should fail authenticator check
	peBad := &datastore.PollingEnt{
		Type:   "radius",
		Mode:   "status-server",
		Params: "port=" + strconv.Itoa(port) + ",secret=wrongsecret",
		Level:  StateHigh,
	}
	res, err = poller.Poll(context.Background(), peBad, node)
	if err != nil || res.State != StateHigh {
		t.Fatalf("expected StateHigh on secret mismatch, got %+v err=%v", res, err)
	}
}
