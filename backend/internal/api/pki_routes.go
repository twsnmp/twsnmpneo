package api

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/pki"
	"github.com/twsnmp/twsnmpneo/backend/internal/sshops"
)

// CertEnt is the API representation of an issued certificate.
type CertEnt struct {
	Status  string `json:"Status"`
	ID      string `json:"ID"`
	Subject string `json:"Subject"`
	Node    string `json:"Node"`
	Created int64  `json:"Created"`
	Revoked int64  `json:"Revoked"`
	Expire  int64  `json:"Expire"`
	Type    string `json:"Type"`
}

func registerPKIRoutes(api *echo.Group, manager *pki.Manager, store datastore.DataStore) {
	group := api.Group("/pki")

	// GET /api/pki/hasCA
	group.GET("/hasCA", func(c echo.Context) error {
		if manager == nil {
			return c.JSON(http.StatusOK, false)
		}
		return c.JSON(http.StatusOK, manager.IsCAValid())
	})

	// GET /api/pki/createCA
	group.GET("/createCA", func(c echo.Context) error {
		conf := datastore.DefaultPKIConf()
		if store != nil {
			if loaded, err := store.GetPKIConf(c.Request().Context()); err == nil && loaded != nil {
				conf = *loaded
			}
		}
		return c.JSON(http.StatusOK, &datastore.CreateCAReq{
			RootCAKeyType: conf.RootCAKeyType,
			Name:          conf.Name,
			SANs:          conf.SANs,
			AcmeBaseURL:   conf.AcmeBaseURL,
			AcmePort:      conf.AcmePort,
			HTTPBaseURL:   conf.HTTPBaseURL,
			HTTPPort:      conf.HTTPPort,
			RootCATerm:    conf.RootCATerm,
			CrlInterval:   conf.CrlInterval,
			CertTerm:      conf.CertTerm,
		})
	})

	// POST /api/pki/createCA
	group.POST("/createCA", func(c echo.Context) error {
		if manager == nil {
			return echo.ErrInternalServerError
		}
		if manager.IsCAValid() {
			return echo.NewHTTPError(http.StatusBadRequest, "CA already exists")
		}
		req := new(datastore.CreateCAReq)
		if err := c.Bind(req); err != nil {
			return echo.ErrBadRequest
		}
		if err := manager.CreateCA(req); err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, err.Error())
		}
		return c.JSON(http.StatusOK, map[string]string{"resp": "ok"})
	})

	// POST /api/pki/destroyCA
	group.POST("/destroyCA", func(c echo.Context) error {
		if manager == nil {
			return echo.ErrInternalServerError
		}
		if err := manager.DestroyCA(); err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
		}
		return c.JSON(http.StatusOK, map[string]string{"resp": "ok"})
	})

	// GET /api/pki/certs
	group.GET("/certs", func(c echo.Context) error {
		if manager == nil || store == nil {
			return c.JSON(http.StatusOK, []*CertEnt{})
		}
		now := time.Now().UnixNano()
		certs, err := store.ListPKICerts(c.Request().Context())
		if err != nil {
			return c.JSON(http.StatusOK, []*CertEnt{})
		}

		ret := make([]*CertEnt, 0, len(certs))
		for _, cert := range certs {
			if cert == nil {
				continue
			}
			status := "valid"
			if cert.Revoked > 0 {
				status = "revoked"
			} else if cert.Expire < now {
				status = "expired"
			}
			nodeName := ""
			if cert.NodeID != "" {
				if n, _ := store.GetNode(c.Request().Context(), cert.NodeID); n != nil {
					nodeName = n.Name
				}
			}
			ret = append(ret, &CertEnt{
				Status:  status,
				ID:      cert.ID,
				Subject: cert.Subject,
				Node:    nodeName,
				Created: cert.Created,
				Revoked: cert.Revoked,
				Expire:  cert.Expire,
				Type:    cert.Type,
			})
		}
		return c.JSON(http.StatusOK, ret)
	})

	// POST /api/pki/createCSR
	group.POST("/createCSR", func(c echo.Context) error {
		if manager == nil {
			return echo.ErrInternalServerError
		}
		req := new(datastore.CSRReqEnt)
		if err := c.Bind(req); err != nil {
			return echo.ErrBadRequest
		}
		zipBytes, err := manager.CreateCertificateRequest(req)
		if err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, err.Error())
		}
		c.Response().Header().Set(echo.HeaderContentDisposition, fmt.Sprintf(`attachment; filename="csr_%s.zip"`, time.Now().Format("200601021504")))
		return c.Blob(http.StatusOK, "application/zip", zipBytes)
	})

	// POST /api/pki/createCRT
	group.POST("/createCRT", func(c echo.Context) error {
		if manager == nil {
			return echo.ErrInternalServerError
		}
		fileHeader, err := c.FormFile("file")
		if err != nil {
			return echo.ErrBadRequest
		}
		if fileHeader.Size > 10*1024*1024 {
			return echo.ErrBadRequest
		}
		f, err := fileHeader.Open()
		if err != nil {
			return echo.ErrBadRequest
		}
		defer f.Close()

		csrBytes, err := io.ReadAll(f)
		if err != nil {
			return echo.ErrBadRequest
		}

		crt, err := manager.CreateCertificate(csrBytes)
		if err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, err.Error())
		}
		c.Response().Header().Set(echo.HeaderContentDisposition, fmt.Sprintf(`attachment; filename="crt_%s.pem"`, time.Now().Format("200601021504")))
		return c.Blob(http.StatusOK, "application/x-pem-file", crt)
	})

	// DELETE /api/pki/revoke/:id
	group.DELETE("/revoke/:id", func(c echo.Context) error {
		if manager == nil {
			return echo.ErrInternalServerError
		}
		id := c.Param("id")
		if err := manager.RevokeCert(id); err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, err.Error())
		}
		return c.JSON(http.StatusOK, map[string]string{"resp": "ok"})
	})

	// GET /api/pki/cert/:id
	group.GET("/cert/:id", func(c echo.Context) error {
		if store == nil {
			return echo.ErrNotFound
		}
		id := c.Param("id")
		cert, err := store.GetPKICert(c.Request().Context(), id)
		if err != nil || cert == nil {
			return echo.ErrNotFound
		}
		c.Response().Header().Set(echo.HeaderContentDisposition, fmt.Sprintf(`attachment; filename="%s.pem"`, id))
		return c.Blob(http.StatusOK, "application/x-pem-file", []byte(cert.Certificate))
	})

	// GET /api/pki/control
	group.GET("/control", func(c echo.Context) error {
		if manager == nil {
			return echo.ErrInternalServerError
		}
		return c.JSON(http.StatusOK, manager.GetPKIControl())
	})

	// POST /api/pki/control
	group.POST("/control", func(c echo.Context) error {
		if manager == nil {
			return echo.ErrInternalServerError
		}
		req := new(datastore.PKIControlEnt)
		if err := c.Bind(req); err != nil {
			return echo.ErrBadRequest
		}
		if err := manager.UpdatePKIControl(req); err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, err.Error())
		}
		return c.JSON(http.StatusOK, map[string]string{"resp": "ok"})
	})

	// CA Cert download endpoint
	group.GET("/ca.pem", func(c echo.Context) error {
		if manager == nil || !manager.IsCAValid() {
			return c.JSON(http.StatusServiceUnavailable, map[string]string{"error": "CA is not initialized"})
		}
		c.Response().Header().Set(echo.HeaderCacheControl, "max-age=0, no-cache")
		c.Response().Header().Set(echo.HeaderContentDisposition, `attachment; filename="ca.pem"`)
		return c.Blob(http.StatusOK, "application/x-pem-file", []byte(manager.GetCACertPEM()))
	})

	// SCEP CA Cert download endpoint
	group.GET("/scepca.pem", func(c echo.Context) error {
		if manager == nil || !manager.IsCAValid() {
			return c.JSON(http.StatusServiceUnavailable, map[string]string{"error": "CA is not initialized"})
		}
		c.Response().Header().Set(echo.HeaderCacheControl, "max-age=0, no-cache")
		c.Response().Header().Set(echo.HeaderContentDisposition, `attachment; filename="scepca.pem"`)
		return c.Blob(http.StatusOK, "application/x-pem-file", []byte(manager.GetSCEPCACertPEM()))
	})

	// CRL download endpoint
	group.GET("/crl", func(c echo.Context) error {
		if manager == nil || !manager.IsCAValid() {
			return c.JSON(http.StatusServiceUnavailable, map[string]string{"error": "CA is not initialized"})
		}
		c.Response().Header().Set(echo.HeaderCacheControl, "max-age=0, no-cache")
		c.Response().Header().Set(echo.HeaderContentDisposition, `attachment; filename="ca.crl"`)
		return c.Blob(http.StatusOK, "application/pkix-crl", manager.GetCRL())
	})

	// CRL PEM download endpoint
	group.GET("/crl.pem", func(c echo.Context) error {
		if manager == nil || !manager.IsCAValid() {
			return c.JSON(http.StatusServiceUnavailable, map[string]string{"error": "CA is not initialized"})
		}
		c.Response().Header().Set(echo.HeaderCacheControl, "max-age=0, no-cache")
		c.Response().Header().Set(echo.HeaderContentDisposition, `attachment; filename="crl.pem"`)
		return c.Blob(http.StatusOK, "application/x-pem-file", manager.GetCRLPEM())
	})

	// GET /api/pki/expiring?days=30
	group.GET("/expiring", func(c echo.Context) error {
		if store == nil {
			return c.JSON(http.StatusOK, []any{})
		}
		warnDays := 30
		if dStr := c.QueryParam("days"); dStr != "" {
			if d, err := strconv.Atoi(dStr); err == nil && d >= 0 {
				warnDays = d
			}
		}
		certs, err := store.ListPKICerts(c.Request().Context())
		if err != nil {
			return c.JSON(http.StatusOK, []any{})
		}
		now := time.Now().UnixNano()
		cutoff := now + int64(warnDays)*24*int64(time.Hour)
		out := make([]map[string]any, 0)
		for _, cert := range certs {
			if cert == nil || cert.Revoked > 0 {
				continue
			}
			if cert.Expire <= cutoff {
				daysLeft := int((cert.Expire - now) / (24 * int64(time.Hour)))
				out = append(out, map[string]any{
					"id":        cert.ID,
					"subject":   cert.Subject,
					"node_id":   cert.NodeID,
					"expire":    cert.Expire,
					"days_left": daysLeft,
					"expired":   cert.Expire < now,
					"type":      cert.Type,
				})
			}
		}
		return c.JSON(http.StatusOK, out)
	})

	// POST /api/pki/deploy-ssh
	group.POST("/deploy-ssh", func(c echo.Context) error {
		if err := requireAdminRole(c); err != nil {
			return err
		}
		if store == nil || manager == nil {
			return echo.ErrInternalServerError
		}
		var req struct {
			CertID    string `json:"cert_id"`
			NodeID    string `json:"node_id"`
			CertPath  string `json:"cert_path"`
			CAPath    string `json:"ca_path"`
			ReloadCmd string `json:"reload_cmd"`
			Port      int    `json:"port"`
		}
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		if req.CertID == "" || req.NodeID == "" || strings.TrimSpace(req.CertPath) == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "cert_id, node_id, and cert_path are required"})
		}
		ctx := c.Request().Context()
		if strings.TrimSpace(req.ReloadCmd) != "" {
			if err := sshops.ValidateAllowedCommand(store.GetDataDir(), req.ReloadCmd); err != nil {
				_ = store.AddEventLog(ctx, &datastore.EventLogEnt{
					Time:  time.Now().UnixNano(),
					Type:  "user",
					Level: "warn",
					Event: fmt.Sprintf("PKI deploy reload_cmd blocked for %s (%s): cmd=%q err=%v", callerName(c), c.RealIP(), req.ReloadCmd, err),
				})
				return c.JSON(http.StatusForbidden, map[string]string{"error": err.Error()})
			}
		}
		cert, err := store.GetPKICert(ctx, req.CertID)
		if err != nil || cert == nil || cert.Certificate == "" {
			return c.JSON(http.StatusNotFound, map[string]string{"error": "certificate not found"})
		}
		node, err := store.GetNode(ctx, req.NodeID)
		if err != nil || node == nil {
			return c.JSON(http.StatusNotFound, map[string]string{"error": "target node not found"})
		}
		if err := sshops.UploadContent(ctx, store, node, req.CertPath, []byte(cert.Certificate), "0644", req.Port, 15); err != nil {
			return c.JSON(http.StatusBadGateway, map[string]string{"error": err.Error()})
		}
		if strings.TrimSpace(req.CAPath) != "" && manager.IsCAValid() {
			if err := sshops.UploadContent(ctx, store, node, req.CAPath, []byte(manager.GetCACertPEM()), "0644", req.Port, 15); err != nil {
				return c.JSON(http.StatusBadGateway, map[string]string{"error": err.Error()})
			}
		}
		var reloadRes *sshops.ExecResult
		if strings.TrimSpace(req.ReloadCmd) != "" {
			res := sshops.ExecuteCommand(ctx, store, node, req.ReloadCmd, req.Port, 15)
			reloadRes = &res
		}
		_ = store.AddEventLog(ctx, &datastore.EventLogEnt{
			Time:     time.Now().UnixNano(),
			Type:     "user",
			Level:    "info",
			NodeID:   node.ID,
			NodeName: node.Name,
			Event:    fmt.Sprintf("Deployed PKI certificate %s to %s (%s)", cert.Subject, node.Name, req.CertPath),
		})
		return c.JSON(http.StatusOK, map[string]any{
			"status":     "ok",
			"cert_path":  req.CertPath,
			"ca_path":    req.CAPath,
			"reload_res": reloadRes,
		})
	})
}
