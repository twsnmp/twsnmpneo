package api

import (
	"fmt"
	"net/http"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/i18n"
	"github.com/twsnmp/twsnmpneo/backend/internal/waf"
)

func registerWAFRoutes(apiGroup *echo.Group, wafMgr *waf.Manager, store datastore.DataStore) {
	apiGroup.GET("/waf/status", func(c echo.Context) error {
		if wafMgr == nil {
			return c.JSON(http.StatusOK, waf.WAFStatus{Mode: "off"})
		}
		return c.JSON(http.StatusOK, wafMgr.GetSummary())
	})

	apiGroup.GET("/waf/config", func(c echo.Context) error {
		if err := requireAdmin(c); err != nil {
			return err
		}
		conf := datastore.DefaultWAFConf()
		var events []waf.WAFEventEnt
		if wafMgr != nil {
			conf = wafMgr.GetConfig()
			events = wafMgr.GetEvents()
		} else if store != nil {
			if loaded, err := store.GetWAFConf(c.Request().Context()); err == nil && loaded != nil {
				conf = *loaded
			}
		}
		if events == nil {
			events = []waf.WAFEventEnt{}
		}
		return c.JSON(http.StatusOK, map[string]any{
			"config": conf,
			"events": events,
			"status": func() waf.WAFStatus {
				if wafMgr != nil {
					return wafMgr.GetSummary()
				}
				return waf.WAFStatus{Mode: conf.Mode}
			}(),
		})
	})

	apiGroup.POST("/waf/config", func(c echo.Context) error {
		if err := requireAdmin(c); err != nil {
			return err
		}
		if wafMgr == nil {
			return c.JSON(http.StatusServiceUnavailable, map[string]string{"error": "WAF manager is not initialized"})
		}
		var req datastore.WAFConfEnt
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid WAF configuration payload"})
		}
		if err := datastore.NormalizeWAFConf(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		// Dry-run compile and atomically swap before persisting
		if err := wafMgr.ApplyConfig(req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		if store != nil {
			if err := store.SaveWAFConf(c.Request().Context(), &req); err != nil {
				return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
			}
			_ = store.AddEventLog(c.Request().Context(), &datastore.EventLogEnt{
				Time:  time.Now().UnixNano(),
				Type:  "system",
				Level: "info",
				Event: fmt.Sprintf(i18n.Trans("Updated WAF configuration (mode=%s, paranoia=%d, threshold=%d)"), req.Mode, req.ParanoiaLevel, req.InboundAnomalyThreshold),
			})
		}
		return c.JSON(http.StatusOK, map[string]any{
			"status":     "ok",
			"config":     wafMgr.GetConfig(),
			"waf_status": wafMgr.GetSummary(),
		})
	})

	apiGroup.POST("/waf/stats/reset", func(c echo.Context) error {
		if err := requireAdmin(c); err != nil {
			return err
		}
		if wafMgr != nil {
			wafMgr.ResetStats()
		}
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})

	apiGroup.POST("/waf/rules/disable", func(c echo.Context) error {
		if err := requireAdmin(c); err != nil {
			return err
		}
		if wafMgr == nil {
			return c.JSON(http.StatusServiceUnavailable, map[string]string{"error": "WAF manager is not initialized"})
		}
		var req struct {
			RuleID int `json:"rule_id"`
		}
		if err := c.Bind(&req); err != nil || req.RuleID < 1 || req.RuleID > 99999999 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid rule_id"})
		}
		conf := wafMgr.GetConfig()
		conf.DisabledRuleIDs = append(conf.DisabledRuleIDs, req.RuleID)
		if err := datastore.NormalizeWAFConf(&conf); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		if err := wafMgr.ApplyConfig(conf); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		if store != nil {
			if err := store.SaveWAFConf(c.Request().Context(), &conf); err != nil {
				return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
			}
		}
		return c.JSON(http.StatusOK, map[string]any{
			"status": "ok",
			"config": wafMgr.GetConfig(),
		})
	})
}
