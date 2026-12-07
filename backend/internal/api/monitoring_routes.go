package api

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
)

// NetJSONDeviceMonitoring represents an OpenWISP / OpenWrt NetJSON DeviceMonitoring payload.
type NetJSONDeviceMonitoring struct {
	Type    string `json:"type"`
	General *struct {
		Hostname  string `json:"hostname,omitempty"`
		LocalTime int64  `json:"local_time,omitempty"`
		Uptime    int64  `json:"uptime,omitempty"`
	} `json:"general,omitempty"`
	Resources *struct {
		Load   []float64 `json:"load,omitempty"`
		Memory *struct {
			Total     int64 `json:"total"`
			Free      int64 `json:"free"`
			Available int64 `json:"available"`
			Shared    int64 `json:"shared"`
			Buffered  int64 `json:"buffered"`
			Cached    int64 `json:"cached"`
		} `json:"memory,omitempty"`
		CPUs int `json:"cpus,omitempty"`
	} `json:"resources,omitempty"`
	Interfaces []struct {
		Name     string `json:"name"`
		Type     string `json:"type,omitempty"`
		Up       bool   `json:"up"`
		Wireless *struct {
			SSID      string  `json:"ssid,omitempty"`
			Channel   int     `json:"channel,omitempty"`
			Frequency int     `json:"frequency,omitempty"`
			Noise     int     `json:"noise,omitempty"`
			Signal    int     `json:"signal,omitempty"`
			TxPower   int     `json:"tx_power,omitempty"`
			Clients   []any   `json:"clients,omitempty"`
			Bitrate   float64 `json:"bitrate,omitempty"`
		} `json:"wireless,omitempty"`
		Mobile *struct {
			ConnectionStatus string  `json:"connection_status,omitempty"`
			OperatorName     string  `json:"operator_name,omitempty"`
			SignalStrength   float64 `json:"signal_strength,omitempty"`
			RSRP             float64 `json:"rsrp,omitempty"`
			RSRQ             float64 `json:"rsrq,omitempty"`
			SINR             float64 `json:"sinr,omitempty"`
			RSSI             float64 `json:"rssi,omitempty"`
			Technology       string  `json:"technology,omitempty"` // 4G, 5G, LTE
		} `json:"mobile,omitempty"`
	} `json:"interfaces,omitempty"`
}

func registerMonitoringRoutes(apiGroup *echo.Group, store datastore.DataStore) {
	if store == nil {
		return
	}

	// POST /api/monitoring/netjson (OpenWISP / NetJSON DeviceMonitoring ingestion)
	apiGroup.POST("/monitoring/netjson", func(c echo.Context) error {
		var payload NetJSONDeviceMonitoring
		if err := c.Bind(&payload); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		if payload.Type != "" && !strings.EqualFold(payload.Type, "DeviceMonitoring") {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("unsupported NetJSON type %q (expected DeviceMonitoring)", payload.Type)})
		}

		ctx := c.Request().Context()
		host := c.RealIP()
		if payload.General != nil && payload.General.Hostname != "" {
			host = payload.General.Hostname
		}
		if host == "" {
			host = "netjson-device"
		}

		var cpuPct, memPct, load1 float64
		if payload.Resources != nil {
			if len(payload.Resources.Load) > 0 {
				load1 = payload.Resources.Load[0]
				cpus := payload.Resources.CPUs
				if cpus <= 0 {
					cpus = 1
				}
				cpuPct = (load1 / float64(cpus)) * 100.0
				if cpuPct > 100.0 {
					cpuPct = 100.0
				}
			}
			if payload.Resources.Memory != nil && payload.Resources.Memory.Total > 0 {
				avail := payload.Resources.Memory.Available
				if avail == 0 {
					avail = payload.Resources.Memory.Free + payload.Resources.Memory.Buffered + payload.Resources.Memory.Cached
				}
				used := payload.Resources.Memory.Total - avail
				if used < 0 {
					used = 0
				}
				memPct = (float64(used) * 100.0) / float64(payload.Resources.Memory.Total)
			}
		}

		if payload.Resources != nil {
			store.CheckSensorMonitor(host, "netjson", "system", cpuPct, memPct, load1, 0, 0, 0, 0, 0)
		}

		wifiClientsTotal := 0
		mobileIfaces := 0
		for _, iface := range payload.Interfaces {
			if iface.Wireless != nil {
				cCount := len(iface.Wireless.Clients)
				wifiClientsTotal += cCount
				param := fmt.Sprintf("wifi:%s", iface.Name)
				if iface.Wireless.SSID != "" {
					param = fmt.Sprintf("wifi:%s(%s)", iface.Name, iface.Wireless.SSID)
				}
				store.UpdateSensor(host, "netjson_wifi", param, int64(cCount))
			}
			if iface.Mobile != nil {
				mobileIfaces++
				param := fmt.Sprintf("mobile:%s", iface.Name)
				if iface.Mobile.OperatorName != "" {
					param = fmt.Sprintf("mobile:%s(%s/%s)", iface.Name, iface.Mobile.OperatorName, iface.Mobile.Technology)
				}
				val := iface.Mobile.RSRP
				if val == 0 {
					val = iface.Mobile.RSSI
				}
				store.UpdateSensor(host, "netjson_mobile", param, int64(val))
				if iface.Mobile.RSRP < -115 && iface.Mobile.RSRP != 0 {
					_ = store.AddEventLog(ctx, &datastore.EventLogEnt{
						Time:     time.Now().UnixNano(),
						Type:     "system",
						Level:    "warn",
						NodeName: host,
						Event:    fmt.Sprintf("Weak mobile signal on %s (%s): RSRP=%.1f dBm, SINR=%.1f dB", host, iface.Name, iface.Mobile.RSRP, iface.Mobile.SINR),
					})
				}
			}
		}

		return c.JSON(http.StatusOK, map[string]any{
			"status":            "ok",
			"host":              host,
			"wifi_clients":      wifiClientsTotal,
			"mobile_interfaces": mobileIfaces,
		})
	})
}
