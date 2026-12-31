package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore/bbolt"
)

func TestSanitizeSVG(t *testing.T) {
	raw := []byte(`<svg viewBox="0 0 800 90" onload="alert(1)"><script>evil()</script><rect width="800" height="90" onclick="x()"/><image href="https://evil.example/x.png"/></svg>`)
	out, err := SanitizeSVG(raw)
	if err != nil {
		t.Fatalf("SanitizeSVG failed: %v", err)
	}
	s := string(out)
	if strings.Contains(strings.ToLower(s), "<script") {
		t.Errorf("script tag was not stripped: %s", s)
	}
	if strings.Contains(strings.ToLower(s), "onload") || strings.Contains(strings.ToLower(s), "onclick") {
		t.Errorf("event handlers were not stripped: %s", s)
	}
	if strings.Contains(s, "https://evil.example") {
		t.Errorf("external href was not stripped: %s", s)
	}
	if !strings.Contains(s, `width="800"`) || !strings.Contains(s, `height="90"`) {
		t.Errorf("width/height attributes were not injected from viewBox: %s", s)
	}
}

func TestResizeImageNearest(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2400, 300))
	src.Set(0, 0, color.NRGBA{R: 255, A: 255})
	dst := resizeImageNearest(src, 1200)
	if dst.Bounds().Dx() != 1200 || dst.Bounds().Dy() != 150 {
		t.Fatalf("expected 1200x150, got %dx%d", dst.Bounds().Dx(), dst.Bounds().Dy())
	}
}

func TestSaveUserDeviceImageBytesValidation(t *testing.T) {
	var buf bytes.Buffer
	img := image.NewNRGBA(image.Rect(0, 0, 100, 20))
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	if err := SaveUserDeviceImageBytes("../bad", buf.Bytes(), ".png"); err == nil {
		t.Fatalf("expected error for path traversal device ID")
	}
}

func TestDeviceMatchModels(t *testing.T) {
	datastore.LoadDeviceCatalog()

	cases := []struct {
		name   string
		net    *datastore.NetworkEnt
		wantID string
	}{
		{
			name: "Cisco IOSv Router",
			net: &datastore.NetworkEnt{
				Name:  "R-CORE",
				Descr: "Cisco IOS Software, IOSv Software (VIOS-ADVENTERPRISEK9-M), Version 15.9(3)M6, RELEASE SOFTWARE (fc1)",
				Ports: []datastore.PortEnt{
					{Name: "GigabitEthernet0/0"},
					{Name: "GigabitEthernet0/1"},
					{Name: "GigabitEthernet0/2"},
					{Name: "GigabitEthernet0/3"},
					{Name: "GigabitEthernet0/2.10"},
					{Name: "GigabitEthernet0/2.20"},
				},
			},
			wantID: "cisco-iosv",
		},
		{
			name: "Cisco IOSvL2 4-port",
			net: &datastore.NetworkEnt{
				Name:  "SW-ACC1",
				Descr: "Cisco IOS Software, vios_l2 Software (vios_l2-ADVENTERPRISEK9-M), Experimental Version 15.2",
				Ports: []datastore.PortEnt{
					{Name: "GigabitEthernet0/0"},
					{Name: "GigabitEthernet0/1"},
					{Name: "GigabitEthernet0/2"},
					{Name: "GigabitEthernet0/3"},
				},
			},
			wantID: "cisco-iosvl2-4p",
		},
		{
			name: "Cisco IOSvL2 8-port with LAG",
			net: &datastore.NetworkEnt{
				Name:  "SW-CORE1",
				Descr: "Cisco IOS Software, vios_l2 Software (vios_l2-ADVENTERPRISEK9-M), Experimental Version 15.2",
				Ports: []datastore.PortEnt{
					{Name: "GigabitEthernet0/0"},
					{Name: "GigabitEthernet0/1"},
					{Name: "GigabitEthernet0/2"},
					{Name: "GigabitEthernet0/3"},
					{Name: "GigabitEthernet1/0"},
					{Name: "GigabitEthernet1/1"},
					{Name: "GigabitEthernet1/2"},
					{Name: "GigabitEthernet1/3"},
					{Name: "Po1", IsLAG: true},
					{Name: "Po2", IsLAG: true},
				},
			},
			wantID: "cisco-iosvl2-8p",
		},
		{
			name: "Arista vEOS-lab",
			net: &datastore.NetworkEnt{
				Name:  "SW-DIST-VEOS",
				Descr: "Arista Networks EOS version 4.29.2F running on an Arista vEOS-lab 20 00 bridge(2)",
				Ports: []datastore.PortEnt{
					{Name: "Ethernet1"},
					{Name: "Ethernet2"},
					{Name: "to-PC4"},
					{Name: "Management1"},
					{Name: "Port-Channel1", IsLAG: true},
				},
			},
			wantID: "arista-veos-lab",
		},
		{"Yamaha RTX1220", &datastore.NetworkEnt{Descr: "RTX1220 Rev.15.04.05"}, "yamaha-rtx1220"},
		{"Yamaha NVR510", &datastore.NetworkEnt{Descr: "NVR510 Rev.15.01.24"}, "yamaha-nvr510"},
		{"Yamaha SWX2210-24G", &datastore.NetworkEnt{Descr: "Yamaha SWX2210-24G Rev.2.04.12"}, "yamaha-swx2210-24g"},
		{"Allied Telesis x230-28GT", &datastore.NetworkEnt{Descr: "AlliedWare Plus (TM) 5.5.2 on x230-28GT"}, "at-x230-28gt"},
		{"NEC IX2106", &datastore.NetworkEnt{Descr: "NEC Portable Internetwork Core Operating System Software IX2106"}, "nec-ix2106"},
		{"FortiGate 60F", &datastore.NetworkEnt{Descr: "FortiGate-60F v7.2.8"}, "fortinet-fg-60f"},
		{"Cisco C9200L-48P", &datastore.NetworkEnt{Descr: "Cisco IOS XE Software C9200L-48P-4G"}, "cisco-c9200l-48p-4g"},
		{"HPE Aruba 2530-24G", &datastore.NetworkEnt{Descr: "Aruba J9776A 2530-24G Switch"}, "aruba-2530-24g"},
		{"Juniper EX2300-24T", &datastore.NetworkEnt{Descr: "Juniper Networks, Inc. ex2300-24t Ethernet Switch"}, "juniper-ex2300-24t"},
		{"Buffalo BS-GS2016", &datastore.NetworkEnt{Descr: "BUFFALO BS-GS2016P Smart Switch"}, "buffalo-bs-gs2016"},
		{"MikroTik RB5009", &datastore.NetworkEnt{Descr: "RouterOS RB5009UG+S+"}, "mikrotik-rb5009ug"},
		{"TP-Link TL-SG2428P", &datastore.NetworkEnt{Descr: "JetStream 24-Port Gigabit Smart Switch TL-SG2428P"}, "tplink-tl-sg2428p"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := MatchDeviceLocal(tc.net)
			if res.ModelID != tc.wantID {
				t.Fatalf("got ModelID=%q (score=%d, by=%s), want %q", res.ModelID, res.Score, res.MatchedBy, tc.wantID)
			}
		})
	}
}

func TestMatchPortToDeviceDef(t *testing.T) {
	datastore.LoadDeviceCatalog()

	iosv := datastore.GetDeviceModel("cisco-iosv")
	if p := MatchPortToDeviceDef("GigabitEthernet0/2", iosv); p == nil || p.ID != "gi0/2" {
		t.Fatalf("expected GigabitEthernet0/2 -> gi0/2, got %+v", p)
	}
	if p := MatchPortToDeviceDef("Gi0/1", iosv); p == nil || p.ID != "gi0/1" {
		t.Fatalf("expected Gi0/1 -> gi0/1, got %+v", p)
	}
	if p := MatchPortToDeviceDef("GigabitEthernet0/2.10", iosv); p != nil {
		t.Fatalf("expected subinterface GigabitEthernet0/2.10 to remain unmatched, got %+v", p)
	}
}

func TestDeviceCatalogAPIEndpoints(t *testing.T) {
	origDir := datastore.GetDeviceCatalogDataDir()
	defer func() {
		datastore.SetDeviceCatalogDataDir(origDir)
		datastore.ReloadDeviceCatalog()
	}()

	tmpDir := t.TempDir()
	store, err := bbolt.New(filepath.Join(tmpDir, "test.db"))
	if err != nil {
		t.Fatalf("open bbolt: %v", err)
	}
	defer store.Close()

	srv, err := NewServer(Config{
		DataDir: tmpDir,
		Store:   store,
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	loginAs := func(user, password string) string {
		t.Helper()
		payload, _ := json.Marshal(map[string]string{"user": user, "password": password})
		req := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(string(payload)))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		srv.echo.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("login as %s failed: %d %s", user, rec.Code, rec.Body.String())
		}
		var resp struct {
			Token string `json:"token"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal login resp: %v", err)
		}
		return resp.Token
	}

	token := loginAs("twsnmp", "twsnmp")

	// 1. GET /api/devices/catalog
	req := httptest.NewRequest(http.MethodGet, "/api/devices/catalog", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	srv.echo.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/devices/catalog status=%d body=%s", rec.Code, rec.Body.String())
	}
	var catalog []datastore.DeviceCatalogEnt
	if err := json.Unmarshal(rec.Body.Bytes(), &catalog); err != nil {
		t.Fatalf("unmarshal catalog: %v", err)
	}
	if len(catalog) < 35 {
		t.Fatalf("expected >= 35 models, got %d", len(catalog))
	}

	// 2. POST /api/devices/catalog with PNG image
	var pngBuf bytes.Buffer
	img := image.NewNRGBA(image.Rect(0, 0, 120, 30))
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	imgDataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBuf.Bytes())

	saveBody, _ := json.Marshal(saveUserDeviceModelReq{
		Def: datastore.DeviceCatalogEnt{
			ID:          "custom-test-sw",
			Vendor:      "TestVendor",
			Model:       "TestSwitch-8",
			AspectRatio: 8.0,
			Ports: []datastore.DevicePortDefEnt{
				{ID: "p1", Label: "1", X: 0.2, Y: 0.5, Type: "1000base-t"},
			},
		},
		ImageData:     imgDataURL,
		ImageFilename: "panel.png",
	})
	req = httptest.NewRequest(http.MethodPost, "/api/devices/catalog", bytes.NewReader(saveBody))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	srv.echo.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/devices/catalog status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 3. GET /api/devices/catalog/custom-test-sw/image?format=dataurl
	req = httptest.NewRequest(http.MethodGet, "/api/devices/catalog/custom-test-sw/image?format=dataurl", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	srv.echo.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET image dataurl status=%d body=%s", rec.Code, rec.Body.String())
	}
	var imgResp map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &imgResp); err != nil {
		t.Fatalf("unmarshal image resp: %v", err)
	}
	if !strings.HasPrefix(imgResp["dataURL"], "data:image/png;base64,") {
		t.Fatalf("unexpected dataURL: %q", imgResp["dataURL"])
	}

	// 4. POST /api/networks/:id/detect-device
	nw := &datastore.NetworkEnt{
		ID:        "nw-detect-1",
		Name:      "RTX1220-HQ",
		Descr:     "RTX1220 Rev.15.04.05",
		Unmanaged: true,
	}
	if err := store.SaveNetwork(context.Background(), nw); err != nil {
		t.Fatalf("SaveNetwork: %v", err)
	}
	req = httptest.NewRequest(http.MethodPost, "/api/networks/nw-detect-1/detect-device", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	srv.echo.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST detect-device status=%d body=%s", rec.Code, rec.Body.String())
	}
	var matchRes DeviceMatchResult
	if err := json.Unmarshal(rec.Body.Bytes(), &matchRes); err != nil {
		t.Fatalf("unmarshal detect-device: %v", err)
	}
	if matchRes.ModelID != "yamaha-rtx1220" {
		t.Fatalf("expected yamaha-rtx1220, got %+v", matchRes)
	}

	// 5. DELETE /api/devices/catalog/custom-test-sw
	req = httptest.NewRequest(http.MethodDelete, "/api/devices/catalog/custom-test-sw", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	srv.echo.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE custom-test-sw status=%d body=%s", rec.Code, rec.Body.String())
	}
	if m := datastore.GetDeviceModel("custom-test-sw"); m != nil {
		t.Fatalf("expected custom-test-sw deleted, still exists")
	}
}
