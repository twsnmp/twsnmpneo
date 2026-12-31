package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
)

type saveUserDeviceModelReq struct {
	Def           datastore.DeviceCatalogEnt `json:"def"`
	ImageData     string                     `json:"imageData,omitempty"`
	ImageFilename string                     `json:"imageFilename,omitempty"`
	RemoveImage   bool                       `json:"removeImage,omitempty"`
}

func registerDeviceRoutes(
	apiGroup *echo.Group,
	cfg Config,
	verifyPublicKey func(context.Context, string) (*datastore.MapConfEnt, error),
) {
	if cfg.DataDir != "" && datastore.GetDeviceCatalogDataDir() == "" {
		datastore.SetDeviceCatalogDataDir(cfg.DataDir)
		datastore.LoadDeviceCatalog()
	}

	// GET /api/devices/catalog - list all builtin and user custom device definitions
	apiGroup.GET("/devices/catalog", func(c echo.Context) error {
		return c.JSON(http.StatusOK, datastore.GetDeviceCatalog())
	})

	// POST /api/devices/catalog/reload - reload definitions from embedded and disk
	apiGroup.POST("/devices/catalog/reload", func(c echo.Context) error {
		datastore.ReloadDeviceCatalog()
		return c.JSON(http.StatusOK, datastore.GetDeviceCatalog())
	})

	// GET /api/devices/catalog/:id/image - return image bytes or ?format=dataurl JSON
	apiGroup.GET("/devices/catalog/:id/image", func(c echo.Context) error {
		id := strings.TrimSpace(c.Param("id"))
		if !datastore.IsValidDeviceID(id) {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid device id"})
		}
		if c.QueryParam("format") == "dataurl" {
			return c.JSON(http.StatusOK, map[string]string{
				"dataURL": GetDeviceImageDataURL(id),
			})
		}
		b, ext, err := datastore.ReadDeviceImage(id)
		if err != nil || len(b) == 0 {
			return c.NoContent(http.StatusNotFound)
		}
		c.Response().Header().Set("Cache-Control", "no-cache")
		return c.Blob(http.StatusOK, deviceImageContentType(ext), b)
	})

	// POST /api/devices/catalog - create or update a custom device definition and optional image
	apiGroup.POST("/devices/catalog", func(c echo.Context) error {
		var req saveUserDeviceModelReq
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		}
		req.Def.ID = strings.TrimSpace(req.Def.ID)
		if req.Def.ID == "" {
			req.Def.ID = fmt.Sprintf("custom-%x", time.Now().UnixNano())
		}
		if err := datastore.SaveUserDeviceDef(&req.Def); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		if req.RemoveImage {
			if err := datastore.DeleteUserDeviceImage(req.Def.ID); err != nil {
				return c.JSON(http.StatusInternalServerError, map[string]string{"id": req.Def.ID, "error": err.Error()})
			}
		}
		if strings.TrimSpace(req.ImageData) != "" {
			raw, ext, err := DecodeDeviceImageDataURL(req.ImageData, req.ImageFilename)
			if err != nil {
				return c.JSON(http.StatusBadRequest, map[string]string{"id": req.Def.ID, "error": err.Error()})
			}
			if err := SaveUserDeviceImageBytes(req.Def.ID, raw, ext); err != nil {
				return c.JSON(http.StatusBadRequest, map[string]string{"id": req.Def.ID, "error": err.Error()})
			}
		}
		return c.JSON(http.StatusOK, map[string]string{"id": req.Def.ID})
	})

	// DELETE /api/devices/catalog/:id - delete a custom device definition and its image
	apiGroup.DELETE("/devices/catalog/:id", func(c echo.Context) error {
		id := strings.TrimSpace(c.Param("id"))
		if !datastore.IsValidDeviceID(id) {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid device id"})
		}
		if err := datastore.DeleteUserDeviceModel(id); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})

	// POST /api/networks/:id/detect-device - detect best matching device model for a network node
	apiGroup.POST("/networks/:id/detect-device", func(c echo.Context) error {
		if cfg.Store == nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "datastore not configured"})
		}
		id := strings.TrimSpace(c.Param("id"))
		nw, err := cfg.Store.GetNetwork(c.Request().Context(), id)
		if err != nil || nw == nil {
			return c.JSON(http.StatusNotFound, map[string]string{"error": "network not found"})
		}
		res := DetectDeviceModelForNetwork(nw)
		if res == nil {
			return c.JSON(http.StatusOK, DeviceMatchResult{})
		}
		return c.JSON(http.StatusOK, res)
	})

	// Public Dashboard read-only device catalog & image endpoints
	if verifyPublicKey != nil {
		apiGroup.GET("/public/devices/catalog/:key", func(c echo.Context) error {
			if _, err := verifyPublicKey(c.Request().Context(), c.Param("key")); err != nil {
				return err
			}
			return c.JSON(http.StatusOK, datastore.GetDeviceCatalog())
		})

		apiGroup.GET("/public/devices/catalog/:key/:id/image", func(c echo.Context) error {
			if _, err := verifyPublicKey(c.Request().Context(), c.Param("key")); err != nil {
				return err
			}
			id := strings.TrimSpace(c.Param("id"))
			if !datastore.IsValidDeviceID(id) {
				return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid device id"})
			}
			if c.QueryParam("format") == "dataurl" {
				return c.JSON(http.StatusOK, map[string]string{
					"dataURL": GetDeviceImageDataURL(id),
				})
			}
			b, ext, err := datastore.ReadDeviceImage(id)
			if err != nil || len(b) == 0 {
				return c.NoContent(http.StatusNotFound)
			}
			c.Response().Header().Set("Cache-Control", "no-cache")
			return c.Blob(http.StatusOK, deviceImageContentType(ext), b)
		})
	}
}
