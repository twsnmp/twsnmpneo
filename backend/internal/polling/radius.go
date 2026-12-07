package polling

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/md5"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/robertkrimen/otto"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
)

const (
	radiusCodeAccessRequest = 1
	radiusCodeAccessAccept  = 2
	radiusCodeAccessReject  = 3
	radiusCodeStatusServer  = 12

	radiusAttrUserName             = 1
	radiusAttrUserPassword         = 2
	radiusAttrNASIPAddress         = 4
	radiusAttrMessageAuthenticator = 80
)

// RADIUSPoller actively checks RADIUS servers via RFC 5997 Status-Server or PAP Access-Request.
type RADIUSPoller struct{}

func NewRADIUSPoller() *RADIUSPoller {
	return &RADIUSPoller{}
}

func parseRADIUSParams(pe *datastore.PollingEnt) (port int, secret, user, password string) {
	port = 1812
	secret = pe.Filter
	for _, part := range strings.Split(pe.Params, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		kv := strings.SplitN(part, "=", 2)
		if len(kv) != 2 {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(kv[0]))
		v := strings.TrimSpace(kv[1])
		switch k {
		case "port":
			if p, err := strconv.Atoi(v); err == nil && p > 0 && p <= 65535 {
				port = p
			}
		case "secret":
			secret = v
		case "user", "username":
			user = v
		case "pass", "password":
			password = v
		}
	}
	if secret == "" {
		secret = "testing123"
	}
	return
}

func encodeRADIUSAttr(attrType byte, val []byte) []byte {
	b := make([]byte, 2+len(val))
	b[0] = attrType
	b[1] = byte(len(b))
	copy(b[2:], val)
	return b
}

func encryptPAPPassword(password, secret string, reqAuth []byte) []byte {
	pw := []byte(password)
	padLen := ((len(pw) + 15) / 16) * 16
	if padLen == 0 {
		padLen = 16
	}
	padded := make([]byte, padLen)
	copy(padded, pw)

	out := make([]byte, padLen)
	prev := reqAuth
	for i := 0; i < padLen; i += 16 {
		h := md5.New()
		h.Write([]byte(secret))
		h.Write(prev)
		b := h.Sum(nil)
		for j := 0; j < 16; j++ {
			out[i+j] = padded[i+j] ^ b[j]
		}
		prev = out[i : i+16]
	}
	return out
}

func buildRADIUSPacket(code byte, id byte, secret string, attrs [][]byte) ([]byte, []byte, error) {
	reqAuth := make([]byte, 16)
	if _, err := rand.Read(reqAuth); err != nil {
		return nil, nil, err
	}

	var body bytes.Buffer
	for _, a := range attrs {
		body.Write(a)
	}
	// Reserve 18-byte Message-Authenticator (Type 80, Len 18, 16 zero bytes)
	msgAuthOffset := 20 + body.Len()
	body.Write(encodeRADIUSAttr(radiusAttrMessageAuthenticator, make([]byte, 16)))

	pkt := make([]byte, 20+body.Len())
	pkt[0] = code
	pkt[1] = id
	binary.BigEndian.PutUint16(pkt[2:4], uint16(len(pkt)))
	copy(pkt[4:20], reqAuth)
	copy(pkt[20:], body.Bytes())

	mac := hmac.New(md5.New, []byte(secret))
	mac.Write(pkt)
	copy(pkt[msgAuthOffset+2:msgAuthOffset+18], mac.Sum(nil))
	return pkt, reqAuth, nil
}

func verifyRADIUSResponse(resp []byte, reqAuth []byte, secret string) bool {
	if len(resp) < 20 {
		return false
	}
	pktLen := int(binary.BigEndian.Uint16(resp[2:4]))
	if pktLen < 20 || pktLen > len(resp) {
		return false
	}
	h := md5.New()
	h.Write(resp[0:4])
	h.Write(reqAuth)
	h.Write(resp[20:pktLen])
	h.Write([]byte(secret))
	expected := h.Sum(nil)
	return hmac.Equal(resp[4:20], expected)
}

func (p *RADIUSPoller) Poll(ctx context.Context, pe *datastore.PollingEnt, node *datastore.NodeEnt) (*Result, error) {
	if node == nil || node.IP == "" {
		return &Result{State: StateUnknown, Message: "missing node IP for RADIUS"}, nil
	}

	mode := strings.ToLower(strings.TrimSpace(pe.Mode))
	if mode == "" {
		mode = "status-server"
	}
	port, secret, user, password := parseRADIUSParams(pe)
	if mode == "auth" && user == "" {
		return &Result{State: StateUnknown, Message: "missing user parameter for RADIUS auth mode"}, nil
	}

	timeoutSec := pe.Timeout
	if timeoutSec <= 0 {
		timeoutSec = 3
	}
	timeout := time.Duration(timeoutSec) * time.Second

	var code byte = radiusCodeStatusServer
	var attrs [][]byte
	switch mode {
	case "status-server":
		code = radiusCodeStatusServer
	case "auth":
		code = radiusCodeAccessRequest
		attrs = append(attrs, encodeRADIUSAttr(radiusAttrUserName, []byte(user)))
	default:
		return &Result{State: StateUnknown, Message: fmt.Sprintf("unsupported radius mode: %s", pe.Mode)}, nil
	}

	var idByte [1]byte
	_, _ = rand.Read(idByte[:])
	reqAuth := make([]byte, 16)
	_, _ = rand.Read(reqAuth)

	if mode == "auth" {
		encPw := encryptPAPPassword(password, secret, reqAuth)
		attrs = append(attrs, encodeRADIUSAttr(radiusAttrUserPassword, encPw))
		attrs = append(attrs, encodeRADIUSAttr(radiusAttrNASIPAddress, net.ParseIP("127.0.0.1").To4()))
	}

	var body bytes.Buffer
	for _, a := range attrs {
		body.Write(a)
	}
	msgAuthOffset := 20 + body.Len()
	body.Write(encodeRADIUSAttr(radiusAttrMessageAuthenticator, make([]byte, 16)))
	pkt := make([]byte, 20+body.Len())
	pkt[0] = code
	pkt[1] = idByte[0]
	binary.BigEndian.PutUint16(pkt[2:4], uint16(len(pkt)))
	copy(pkt[4:20], reqAuth)
	copy(pkt[20:], body.Bytes())
	mac := hmac.New(md5.New, []byte(secret))
	mac.Write(pkt)
	copy(pkt[msgAuthOffset+2:msgAuthOffset+18], mac.Sum(nil))

	target := net.JoinHostPort(node.IP, strconv.Itoa(port))
	start := time.Now()
	dialer := net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(ctx, "udp", target)
	if err != nil {
		return &Result{
			State:   failureState(pe.Level),
			RTT:     time.Since(start),
			Message: fmt.Sprintf("radius dial failed: %v", err),
		}, nil
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))

	if _, err := conn.Write(pkt); err != nil {
		return &Result{
			State:   failureState(pe.Level),
			RTT:     time.Since(start),
			Message: fmt.Sprintf("radius write failed: %v", err),
		}, nil
	}

	buf := make([]byte, 4096)
	n, err := conn.Read(buf)
	rtt := time.Since(start)
	if err != nil {
		return &Result{
			State:   failureState(pe.Level),
			RTT:     rtt,
			Message: fmt.Sprintf("radius timeout/read failed: %v", err),
		}, nil
	}
	resp := buf[:n]
	if !verifyRADIUSResponse(resp, reqAuth, secret) {
		return &Result{
			State:   failureState(pe.Level),
			RTT:     rtt,
			Message: "radius response authenticator mismatch (check shared secret)",
		}, nil
	}

	respCode := int(resp[0])
	accept := respCode == radiusCodeAccessAccept
	fields := map[string]interface{}{
		"rtt":    float64(rtt.Nanoseconds()),
		"code":   float64(respCode),
		"accept": accept,
	}

	if pe.Script != "" {
		vm := otto.New()
		SetupOttoVM(pe, vm, fields)
		_ = vm.Set("rtt", float64(rtt.Nanoseconds()))
		_ = vm.Set("code", float64(respCode))
		_ = vm.Set("accept", accept)
		val, err := vm.Run(pe.Script)
		if err != nil {
			fields["error"] = err.Error()
			return &Result{State: StateUnknown, RTT: rtt, Message: fmt.Sprintf("radius script error: %v", err), Fields: fields}, nil
		}
		pass, _ := val.ToBoolean()
		if pass {
			return &Result{State: StateNormal, RTT: rtt, Message: fmt.Sprintf("radius ok code=%d rtt=%v", respCode, rtt), Fields: fields}, nil
		}
		return &Result{State: failureState(pe.Level), RTT: rtt, Message: fmt.Sprintf("radius script false code=%d", respCode), Fields: fields}, nil
	}

	if mode == "status-server" && (respCode == radiusCodeAccessAccept || respCode == radiusCodeAccessReject) {
		return &Result{
			State:   StateNormal,
			RTT:     rtt,
			Message: fmt.Sprintf("radius status-server ok (code=%d, rtt=%v)", respCode, rtt),
			Fields:  fields,
		}, nil
	}
	if mode == "auth" && respCode == radiusCodeAccessAccept {
		return &Result{
			State:   StateNormal,
			RTT:     rtt,
			Message: fmt.Sprintf("radius auth Access-Accept (rtt=%v)", rtt),
			Fields:  fields,
		}, nil
	}

	return &Result{
		State:   failureState(pe.Level),
		RTT:     rtt,
		Message: fmt.Sprintf("radius unexpected response code=%d", respCode),
		Fields:  fields,
	}, nil
}
