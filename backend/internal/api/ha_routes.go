package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/ha"
	"github.com/twsnmp/twsnmpneo/backend/internal/i18n"
)

func requireAdmin(c echo.Context) error {
	caller, _ := c.Get("user").(*datastore.UserEnt)
	if caller == nil {
		return c.JSON(http.StatusUnauthorized, map[string]string{"error": i18n.Trans("unauthorized")})
	}
	if caller.Role != "admin" {
		return c.JSON(http.StatusForbidden, map[string]string{"error": "admin role required"})
	}
	return nil
}

func registerHARoutes(apiGroup *echo.Group, haMgr *ha.Manager) {
	// --- Authenticated Web UI / Operator Endpoints ---

	apiGroup.GET("/ha/status", func(c echo.Context) error {
		if haMgr == nil {
			return c.JSON(http.StatusOK, ha.Status{
				Enable: false,
				Role:   ha.RoleStandalone,
			})
		}
		return c.JSON(http.StatusOK, haMgr.GetStatus())
	})

	apiGroup.GET("/ha/config", func(c echo.Context) error {
		if err := requireAdmin(c); err != nil {
			return err
		}
		if haMgr == nil {
			return c.JSON(http.StatusOK, ha.DefaultConfig().Public())
		}
		return c.JSON(http.StatusOK, haMgr.GetPublicConfig())
	})

	apiGroup.POST("/ha/config", func(c echo.Context) error {
		if err := requireAdmin(c); err != nil {
			return err
		}
		if haMgr == nil {
			return c.JSON(http.StatusServiceUnavailable, map[string]string{"error": "HA manager is not initialized"})
		}
		var req ha.Config
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid HA configuration payload"})
		}
		if _, err := ha.ValidatePeerURL(req.PeerURL); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		if err := haMgr.UpdateConfig(c.Request().Context(), req); err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]any{
			"status":    "ok",
			"config":    haMgr.GetPublicConfig(),
			"ha_status": haMgr.GetStatus(),
		})
	})

	apiGroup.POST("/ha/secret/generate", func(c echo.Context) error {
		if err := requireAdmin(c); err != nil {
			return err
		}
		sec, err := ha.GenerateSecret()
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]string{"secret": sec})
	})

	apiGroup.POST("/ha/switchover", func(c echo.Context) error {
		if err := requireAdmin(c); err != nil {
			return err
		}
		if haMgr == nil {
			return c.JSON(http.StatusServiceUnavailable, map[string]string{"error": "HA manager is not initialized"})
		}
		ctx, cancel := context.WithTimeout(c.Request().Context(), 2*time.Minute)
		defer cancel()
		resp, err := haMgr.Switchover(ctx)
		if err != nil {
			return c.JSON(http.StatusConflict, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, resp)
	})

	apiGroup.POST("/ha/sync", func(c echo.Context) error {
		if err := requireAdmin(c); err != nil {
			return err
		}
		if haMgr == nil {
			return c.JSON(http.StatusServiceUnavailable, map[string]string{"error": "HA manager is not initialized"})
		}
		if haMgr.GetRole() != ha.RoleStandby {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "manual sync is only available in standby mode"})
		}
		ctx, cancel := context.WithTimeout(c.Request().Context(), 2*time.Minute)
		defer cancel()
		if err := haMgr.SyncOnce(ctx, true); err != nil {
			return c.JSON(http.StatusBadGateway, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, haMgr.GetStatus())
	})

	// --- Peer-to-Peer Endpoints (HMAC-SHA256 + Timestamp + Nonce + Source IP Allowlist) ---

	peerGroup := apiGroup.Group("/ha/peer")
	peerGroup.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			if haMgr == nil {
				return c.JSON(http.StatusServiceUnavailable, map[string]string{"error": "HA not initialized"})
			}
			// Always check direct TCP RemoteAddr (never trust X-Forwarded-For for peer IP restriction)
			body, err := haMgr.Auth().VerifyRequest(c.Request(), c.Request().RemoteAddr, haMgr.GetConfig())
			if err != nil {
				status := http.StatusUnauthorized
				if errors.Is(err, ha.ErrPeerIPForbidden) {
					status = http.StatusForbidden
				} else if errors.Is(err, ha.ErrHADisabled) {
					status = http.StatusServiceUnavailable
				}
				slog.Warn("HA peer request rejected",
					"method", c.Request().Method,
					"path", c.Request().URL.Path,
					"remote", c.Request().RemoteAddr,
					"status", status,
					"error", err,
				)
				if errors.Is(err, ha.ErrInvalidSig) || errors.Is(err, ha.ErrTimestampSkew) {
					haMgr.RecordPeerAuthError(err)
				}
				return c.JSON(status, map[string]string{"error": err.Error()})
			}
			c.Set("ha_peer_body", body)
			return next(c)
		}
	})

	peerGroup.POST("/heartbeat", func(c echo.Context) error {
		raw, _ := c.Get("ha_peer_body").([]byte)
		var incoming ha.HeartbeatPayload
		if err := json.Unmarshal(raw, &incoming); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid heartbeat payload"})
		}
		reply := haMgr.HandlePeerHeartbeat(c.Request().Context(), incoming)
		return c.JSON(http.StatusOK, reply)
	})

	peerGroup.GET("/snapshot", func(c echo.Context) error {
		haMgr.RecordPeerSnapshotPull()
		c.Response().Header().Set("Content-Type", "application/octet-stream")
		c.Response().Header().Set("Content-Encoding", "gzip")
		c.Response().WriteHeader(http.StatusOK)
		if err := haMgr.WriteSnapshotStream(c.Request().Context(), c.Response().Writer); err != nil {
			return err
		}
		return nil
	})

	peerGroup.GET("/manifest", func(c echo.Context) error {
		pParam := strings.ToLower(strings.TrimSpace(c.QueryParam("parquet")))
		includeParquet := pParam == "1" || pParam == "true"
		fParam := strings.ToLower(strings.TrimSpace(c.QueryParam("flush")))
		flushFirst := fParam == "1" || fParam == "true"

		manifest, err := haMgr.BuildManifest(includeParquet, flushFirst)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, manifest)
	})

	peerGroup.GET("/file", func(c echo.Context) error {
		cat := strings.TrimSpace(c.QueryParam("category"))
		relPath := strings.TrimSpace(c.QueryParam("path"))
		f, st, err := haMgr.OpenSyncFile(cat, relPath)
		if err != nil {
			return c.JSON(http.StatusNotFound, map[string]string{"error": err.Error()})
		}
		defer f.Close()
		http.ServeContent(c.Response().Writer, c.Request(), st.Name(), st.ModTime(), f)
		return nil
	})

	peerGroup.POST("/switchover", func(c echo.Context) error {
		raw, _ := c.Get("ha_peer_body").([]byte)
		var req ha.SwitchoverRequest
		if err := json.Unmarshal(raw, &req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid switchover request"})
		}
		resp, err := haMgr.HandlePeerSwitchover(c.Request().Context(), req)
		if err != nil {
			return c.JSON(http.StatusConflict, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, resp)
	})
}
