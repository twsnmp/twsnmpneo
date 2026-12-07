package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
)

func registerRADIUSAndMaintenanceRoutes(apiGroup *echo.Group, store datastore.DataStore) {
	if store == nil {
		return
	}

	// --- RADIUS 802.1X Accounting & Sessions ---

	// GET /api/radius/sessions?status=active|stopped
	apiGroup.GET("/radius/sessions", func(c echo.Context) error {
		list, err := store.ListRADIUSSessions(c.Request().Context())
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		statusFilter := strings.ToLower(strings.TrimSpace(c.QueryParam("status")))
		if statusFilter != "" {
			filtered := make([]*datastore.RADIUSSessionEnt, 0, len(list))
			for _, s := range list {
				if s != nil && strings.ToLower(s.Status) == statusFilter {
					filtered = append(filtered, s)
				}
			}
			list = filtered
		}
		return c.JSON(http.StatusOK, list)
	})

	// POST /api/radius/accounting (ingests Start / Interim-Update / Stop from FreeRADIUS rlm_rest or gateways)
	apiGroup.POST("/radius/accounting", func(c echo.Context) error {
		var req struct {
			AcctSessionID    string `json:"acct_session_id"`
			AcctStatusType   string `json:"acct_status_type"` // Start, Interim-Update, Stop
			Username         string `json:"username"`
			CallingStationID string `json:"calling_station_id"`
			CalledStationID  string `json:"called_station_id"`
			NASIP            string `json:"nas_ip"`
			FramedIP         string `json:"framed_ip"`
			VLAN             string `json:"vlan"`
			InputOctets      int64  `json:"input_octets"`
			OutputOctets     int64  `json:"output_octets"`
			SessionTime      int64  `json:"session_time"`
			TerminateCause   string `json:"terminate_cause"`
		}
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		if strings.TrimSpace(req.AcctSessionID) == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "acct_session_id is required"})
		}

		status := "active"
		if strings.EqualFold(strings.TrimSpace(req.AcctStatusType), "Stop") {
			status = "stopped"
		}
		now := time.Now().UnixNano()
		sess := &datastore.RADIUSSessionEnt{
			ID:               strings.TrimSpace(req.AcctSessionID),
			Username:         strings.TrimSpace(req.Username),
			CallingStationID: strings.TrimSpace(req.CallingStationID),
			CalledStationID:  strings.TrimSpace(req.CalledStationID),
			NASIP:            strings.TrimSpace(req.NASIP),
			FramedIP:         strings.TrimSpace(req.FramedIP),
			VLAN:             strings.TrimSpace(req.VLAN),
			Status:           status,
			InputOctets:      req.InputOctets,
			OutputOctets:     req.OutputOctets,
			SessionTime:      req.SessionTime,
			TerminateCause:   strings.TrimSpace(req.TerminateCause),
			LastUpdate:       now,
		}
		if err := store.SaveRADIUSSession(c.Request().Context(), sess); err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, sess)
	})

	// POST /api/radius/sessions/cleanup
	apiGroup.POST("/radius/sessions/cleanup", func(c echo.Context) error {
		var req struct {
			MaxAgeHours int `json:"max_age_hours"`
		}
		_ = c.Bind(&req)
		if req.MaxAgeHours <= 0 {
			req.MaxAgeHours = 24
		}
		ctx := c.Request().Context()
		list, err := store.ListRADIUSSessions(ctx)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		cutoff := time.Now().Add(-time.Duration(req.MaxAgeHours) * time.Hour).UnixNano()
		closed := 0
		for _, s := range list {
			if s != nil && s.Status == "active" && s.LastUpdate < cutoff {
				s.Status = "stopped"
				if s.TerminateCause == "" {
					s.TerminateCause = "Stale-Cleanup"
				}
				if err := store.SaveRADIUSSession(ctx, s); err == nil {
					closed++
				}
			}
		}
		return c.JSON(http.StatusOK, map[string]any{"status": "ok", "closed": closed})
	})

	// DELETE /api/radius/sessions/:id
	apiGroup.DELETE("/radius/sessions/:id", func(c echo.Context) error {
		if err := store.DeleteRADIUSSession(c.Request().Context(), c.Param("id")); err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})

	// --- Maintenance Windows ---

	// GET /api/maintenance
	apiGroup.GET("/maintenance", func(c echo.Context) error {
		list, err := store.ListMaintenanceWindows(c.Request().Context())
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, list)
	})

	// POST /api/maintenance
	apiGroup.POST("/maintenance", func(c echo.Context) error {
		var req datastore.MaintenanceWindowEnt
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		req.Name = strings.TrimSpace(req.Name)
		if req.Name == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "maintenance window name is required"})
		}
		if req.TargetType == "" {
			req.TargetType = "all"
		}
		if req.EndTime <= req.StartTime {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "end_time must be after start_time"})
		}
		if err := store.SaveMaintenanceWindow(c.Request().Context(), &req); err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, req)
	})

	// DELETE /api/maintenance/:id
	apiGroup.DELETE("/maintenance/:id", func(c echo.Context) error {
		if err := store.DeleteMaintenanceWindow(c.Request().Context(), c.Param("id")); err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})
}
