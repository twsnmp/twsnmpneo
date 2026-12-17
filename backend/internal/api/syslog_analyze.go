package api

import (
	"net/http"

	"github.com/labstack/echo/v4"
	"github.com/twsnmp/twsnmpneo/backend/internal/ai"
	"github.com/twsnmp/twsnmpneo/backend/internal/sigma"
)

const maxSyslogAnalyzeItems = 20000

type syslogAnomalyRequest struct {
	Logs  []ai.SyslogAnomalyInput `json:"logs"`
	Algo  string                  `json:"algo"`
	VMode string                  `json:"vmode"`
}

type syslogSigmaRequest struct {
	Logs  []sigma.SyslogInput `json:"logs"`
	Packs []string            `json:"packs"`
	Rules []string            `json:"rules"`
}

func registerSyslogAnalyzeRoutes(apiGroup *echo.Group, cfg Config) {
	apiGroup.POST("/log/syslog/anomaly", func(c echo.Context) error {
		var req syslogAnomalyRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		if len(req.Logs) > maxSyslogAnalyzeItems {
			req.Logs = req.Logs[:maxSyslogAnalyzeItems]
		}
		if req.Algo == "" {
			req.Algo = "iforest"
		}
		if req.VMode == "" {
			req.VMode = "tfidf"
		}
		res := ai.CalculateSyslogAnomaly(req.Logs, req.Algo, req.VMode)
		return c.JSON(http.StatusOK, res)
	})

	apiGroup.GET("/log/syslog/sigma/packs", func(c echo.Context) error {
		return c.JSON(http.StatusOK, sigma.GetAllSigmaPacksInfo())
	})

	apiGroup.POST("/log/syslog/sigma/analyze", func(c echo.Context) error {
		var req syslogSigmaRequest
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		if len(req.Logs) > maxSyslogAnalyzeItems {
			req.Logs = req.Logs[:maxSyslogAnalyzeItems]
		}
		res, err := sigma.AnalyzeSyslogLogs(req.Logs, req.Packs, req.Rules, cfg.DataDir)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, res)
	})
}
