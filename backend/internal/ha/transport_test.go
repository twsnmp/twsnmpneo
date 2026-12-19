package ha

import (
	"bytes"
	"net/http"
	"testing"
)

type trackingReadCloser struct {
	r      *bytes.Reader
	closed bool
}

func (t *trackingReadCloser) Read(p []byte) (int, error) {
	return t.r.Read(p)
}

func (t *trackingReadCloser) Close() error {
	t.closed = true
	return nil
}

func TestManagerHTTPClientReusesTransport(t *testing.T) {
	mgr, err := NewManager(Options{DataDir: t.TempDir()})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}

	c1 := mgr.httpClient(false, false)
	c2 := mgr.httpClient(false, true)
	if c1.Transport != c2.Transport {
		t.Fatalf("expected secure httpClient calls to share the same Transport instance")
	}
	trSecure, ok := c1.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("expected *http.Transport, got %T", c1.Transport)
	}
	if trSecure.IdleConnTimeout <= 0 || trSecure.MaxIdleConns <= 0 || trSecure.MaxIdleConnsPerHost <= 0 {
		t.Fatalf("expected bounded idle connection settings, got IdleConnTimeout=%v MaxIdleConns=%d MaxIdleConnsPerHost=%d",
			trSecure.IdleConnTimeout, trSecure.MaxIdleConns, trSecure.MaxIdleConnsPerHost)
	}

	c3 := mgr.httpClient(true, false)
	c4 := mgr.httpClient(true, true)
	if c3.Transport != c4.Transport {
		t.Fatalf("expected insecure httpClient calls to share the same Transport instance")
	}
	if c1.Transport == c3.Transport {
		t.Fatalf("expected secure and insecure transports to remain distinct")
	}

	// Verify drainAndClose consumes residual bytes (e.g. trailing newline after JSON decode) and closes body
	rc := &trackingReadCloser{r: bytes.NewReader([]byte("\n"))}
	drainAndClose(rc)
	if !rc.closed {
		t.Fatalf("expected body to be closed")
	}
	if rc.r.Len() != 0 {
		t.Fatalf("expected trailing bytes to be drained to EOF, %d bytes remaining", rc.r.Len())
	}
	// Ensure nil body is handled safely
	drainAndClose(nil)
}
