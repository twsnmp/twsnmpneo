package api

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/sshops"
)

func requireAdminRole(c echo.Context) error {
	caller, _ := c.Get("user").(*datastore.UserEnt)
	if caller == nil || caller.Role != "admin" {
		return c.JSON(http.StatusForbidden, map[string]string{"error": "admin privilege required"})
	}
	return nil
}

func callerName(c echo.Context) string {
	if caller, _ := c.Get("user").(*datastore.UserEnt); caller != nil && caller.User != "" {
		return caller.User
	}
	return "unknown"
}

func maskCredential(c *datastore.CredentialEnt) map[string]any {
	return map[string]any{
		"id":                c.ID,
		"name":              c.Name,
		"type":              c.Type,
		"ssh_user":          c.SSHUser,
		"has_password":      c.Password != "",
		"use_system_key":    c.UseSystemKey,
		"snmp_mode":         c.SNMPMode,
		"community":         c.Community,
		"snmp_user":         c.SNMPUser,
		"has_snmp_password": c.SNMPPassword != "",
		"description":       c.Description,
		"updated_at":        c.UpdatedAt,
	}
}

func registerSSHOpsRoutes(apiGroup *echo.Group, store datastore.DataStore) {
	if store == nil {
		return
	}

	// GET /api/credentials
	apiGroup.GET("/credentials", func(c echo.Context) error {
		list, err := store.ListCredentials(c.Request().Context())
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		out := make([]map[string]any, 0, len(list))
		for _, item := range list {
			if item != nil {
				out = append(out, maskCredential(item))
			}
		}
		return c.JSON(http.StatusOK, out)
	})

	// POST /api/credentials
	apiGroup.POST("/credentials", func(c echo.Context) error {
		if err := requireAdminRole(c); err != nil {
			return err
		}
		var req datastore.CredentialEnt
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		req.Name = strings.TrimSpace(req.Name)
		if req.Name == "" {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "credential name is required"})
		}
		if req.Type == "" {
			req.Type = "ssh"
		}
		ctx := c.Request().Context()
		if req.ID != "" {
			if existing, err := store.GetCredential(ctx, req.ID); err == nil && existing != nil {
				if req.Password == "" {
					req.Password = existing.Password
				}
				if req.SNMPPassword == "" {
					req.SNMPPassword = existing.SNMPPassword
				}
			}
		}
		if err := store.SaveCredential(ctx, &req); err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, maskCredential(&req))
	})

	// DELETE /api/credentials/:id
	apiGroup.DELETE("/credentials/:id", func(c echo.Context) error {
		if err := requireAdminRole(c); err != nil {
			return err
		}
		if err := store.DeleteCredential(c.Request().Context(), c.Param("id")); err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})

	// GET /api/ssh/allowed-commands (read-only allowlist view; editable only via <datadir>/ssh_allowed_commands.txt)
	apiGroup.GET("/ssh/allowed-commands", func(c echo.Context) error {
		builtin, custom, combined, filePath := sshops.LoadAllowedCommands(store.GetDataDir())
		return c.JSON(http.StatusOK, map[string]any{
			"builtin":   builtin,
			"custom":    custom,
			"commands":  combined,
			"file_path": filePath,
		})
	})

	// POST /api/ssh/exec
	apiGroup.POST("/ssh/exec", func(c echo.Context) error {
		if err := requireAdminRole(c); err != nil {
			return err
		}
		var req struct {
			NodeIDs     []string `json:"node_ids"`
			Command     string   `json:"command"`
			Port        int      `json:"port"`
			Timeout     int      `json:"timeout"`
			Concurrency int      `json:"concurrency"`
		}
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		ctx := c.Request().Context()
		actor := callerName(c)
		if err := sshops.ValidateAllowedCommand(store.GetDataDir(), req.Command); err != nil {
			_ = store.AddEventLog(ctx, &datastore.EventLogEnt{
				Time:  time.Now().UnixNano(),
				Type:  "user",
				Level: "warn",
				Event: fmt.Sprintf("SSH batch exec blocked for %s (%s): cmd=%q err=%v", actor, c.RealIP(), req.Command, err),
			})
			return c.JSON(http.StatusForbidden, map[string]string{"error": err.Error()})
		}
		if len(req.NodeIDs) == 0 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "at least one node_id is required"})
		}
		var targetNodes []*datastore.NodeEnt
		for _, id := range req.NodeIDs {
			if n, err := store.GetNode(ctx, id); err == nil && n != nil {
				targetNodes = append(targetNodes, n)
			}
		}
		results := sshops.BatchExecute(ctx, store, targetNodes, req.Command, req.Port, req.Timeout, req.Concurrency)
		okCount := 0
		for _, r := range results {
			if r.OK {
				okCount++
			}
		}
		_ = store.AddEventLog(ctx, &datastore.EventLogEnt{
			Time:  time.Now().UnixNano(),
			Type:  "user",
			Level: "info",
			Event: fmt.Sprintf("SSH batch exec by %s (%s) cmd=%q: %d/%d succeeded", actor, c.RealIP(), req.Command, okCount, len(results)),
		})
		return c.JSON(http.StatusOK, map[string]any{
			"results": results,
			"total":   len(results),
			"ok":      okCount,
		})
	})

	// POST /api/ssh/backup
	apiGroup.POST("/ssh/backup", func(c echo.Context) error {
		if err := requireAdminRole(c); err != nil {
			return err
		}
		var req struct {
			NodeIDs []string `json:"node_ids"`
			Command string   `json:"command"`
			Port    int      `json:"port"`
			Timeout int      `json:"timeout"`
		}
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		if strings.TrimSpace(req.Command) == "" {
			req.Command = "show running-config"
		}
		ctx := c.Request().Context()
		if err := sshops.ValidateAllowedCommand(store.GetDataDir(), req.Command); err != nil {
			_ = store.AddEventLog(ctx, &datastore.EventLogEnt{
				Time:  time.Now().UnixNano(),
				Type:  "user",
				Level: "warn",
				Event: fmt.Sprintf("SSH backup blocked for %s (%s): cmd=%q err=%v", callerName(c), c.RealIP(), req.Command, err),
			})
			return c.JSON(http.StatusForbidden, map[string]string{"error": err.Error()})
		}
		if len(req.NodeIDs) == 0 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "at least one node_id is required"})
		}
		var targetNodes []*datastore.NodeEnt
		for _, id := range req.NodeIDs {
			if n, err := store.GetNode(ctx, id); err == nil && n != nil {
				targetNodes = append(targetNodes, n)
			}
		}
		execResults := sshops.BatchExecute(ctx, store, targetNodes, req.Command, req.Port, req.Timeout, 5)
		saved := make([]*datastore.ConfigBackupEnt, 0, len(execResults))
		for _, r := range execResults {
			if !r.OK {
				continue
			}
			hash := sshops.HashContent(r.Output)
			prevList, _ := store.ListConfigBackups(ctx, r.NodeID)
			changed := false
			diffText := ""
			if len(prevList) > 0 && prevList[0].Hash != hash {
				changed = true
				diffText = sshops.ComputeLineDiff(prevList[0].Content, r.Output)
			}
			bkp := &datastore.ConfigBackupEnt{
				NodeID:    r.NodeID,
				NodeName:  r.NodeName,
				Command:   req.Command,
				Content:   r.Output,
				Hash:      hash,
				Changed:   changed,
				DiffText:  diffText,
				CreatedAt: time.Now().UnixNano(),
			}
			if err := store.SaveConfigBackup(ctx, bkp); err == nil {
				saved = append(saved, bkp)
				if changed {
					_ = store.AddEventLog(ctx, &datastore.EventLogEnt{
						Time:     time.Now().UnixNano(),
						Type:     "system",
						Level:    "warn",
						NodeID:   r.NodeID,
						NodeName: r.NodeName,
						Event:    fmt.Sprintf("Configuration drift detected on %s (%s)", r.NodeName, req.Command),
					})
				}
			}
		}
		return c.JSON(http.StatusOK, map[string]any{
			"exec_results": execResults,
			"backups":      saved,
		})
	})

	// GET /api/ssh/backups?node_id=...
	apiGroup.GET("/ssh/backups", func(c echo.Context) error {
		list, err := store.ListConfigBackups(c.Request().Context(), c.QueryParam("node_id"))
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, list)
	})

	// DELETE /api/ssh/backups/:id
	apiGroup.DELETE("/ssh/backups/:id", func(c echo.Context) error {
		if err := store.DeleteConfigBackup(c.Request().Context(), c.Param("id")); err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})

	// GET /api/ssh/public-key (returns only the auto-generated Ed25519 public key; private key never leaves backend)
	apiGroup.GET("/ssh/public-key", func(c echo.Context) error {
		_, pubAuth, err := store.GetOrCreateSSHKeyPair(c.Request().Context())
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]string{"public_key": pubAuth})
	})

	// POST /api/ssh/public-key/regenerate
	apiGroup.POST("/ssh/public-key/regenerate", func(c echo.Context) error {
		if err := requireAdminRole(c); err != nil {
			return err
		}
		ctx := c.Request().Context()
		pubAuth, err := store.RegenerateSSHKeyPair(ctx)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		_ = store.AddEventLog(ctx, &datastore.EventLogEnt{
			Time:  time.Now().UnixNano(),
			Type:  "user",
			Level: "warn",
			Event: "Regenerated TWSNMP NEO SSH client keypair",
		})
		return c.JSON(http.StatusOK, map[string]string{"public_key": pubAuth})
	})
}
