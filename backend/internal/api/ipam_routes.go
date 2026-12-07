package api

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
)

// IPAMSubnetSummary enriches IPAMSubnetEnt with live utilization and rogue IP stats.
type IPAMSubnetSummary struct {
	*datastore.IPAMSubnetEnt
	Version       int     `json:"version"`
	TotalHosts    int64   `json:"total_hosts"`
	ReservedCount int64   `json:"reserved_count"`
	ActiveCount   int64   `json:"active_count"`
	RogueCount    int64   `json:"rogue_count"`
	ConflictCount int64   `json:"conflict_count"`
	UsagePercent  float64 `json:"usage_percent"`
	OverThreshold bool    `json:"over_threshold"`
}

func subnetHostBounds(cidr string) (net.IP, *net.IPNet, int64, int, error) {
	ip, ipNet, err := net.ParseCIDR(strings.TrimSpace(cidr))
	if err != nil {
		return nil, nil, 0, 0, err
	}
	if v4 := ip.To4(); v4 != nil {
		ones, bits := ipNet.Mask.Size()
		hostBits := bits - ones
		total := int64(1) << hostBits
		if ones < 31 && total >= 2 {
			total -= 2
		}
		return v4, ipNet, total, 4, nil
	}
	ones, bits := ipNet.Mask.Size()
	hostBits := bits - ones
	var total int64 = 1<<62 - 1
	if hostBits < 62 {
		total = int64(1) << hostBits
	}
	return ip.To16(), ipNet, total, 6, nil
}

func collectLiveIPMACs(ctx context.Context, store datastore.DataStore) map[string]string {
	live := make(map[string]string)
	nodes, _ := store.ListNodes(ctx)
	for _, n := range nodes {
		if n != nil && n.IP != "" {
			live[n.IP] = strings.ToUpper(strings.TrimSpace(n.MAC))
		}
	}
	arps, _ := store.LoadArpTable(ctx)
	for _, a := range arps {
		if a != nil && a.IP != "" {
			if _, ok := live[a.IP]; !ok {
				live[a.IP] = strings.ToUpper(strings.TrimSpace(a.MAC))
			}
		}
	}
	return live
}

func findNextAvailableIP(ipNet *net.IPNet, gateway string, usedSet map[string]bool) string {
	if v4 := ipNet.IP.To4(); v4 != nil {
		ones, _ := ipNet.Mask.Size()
		start := ip2uint32(v4)
		mask := uint32(0xffffffff) << (32 - ones)
		end := start | (^mask)
		first, last := start, end
		if ones < 31 {
			first = start + 1
			last = end - 1
		}
		for cur := first; cur <= last; cur++ {
			cand := uint32toip(cur).String()
			if cand == gateway || usedSet[cand] {
				continue
			}
			return cand
		}
		return ""
	}
	// IPv6: iterate up to 4096 candidates from network base + 1
	base := new(big.Int).SetBytes(ipNet.IP.To16())
	one := big.NewInt(1)
	cur := new(big.Int).Add(base, one)
	for i := 0; i < 4096; i++ {
		b := cur.Bytes()
		buf := make([]byte, 16)
		copy(buf[16-len(b):], b)
		ip := net.IP(buf)
		if !ipNet.Contains(ip) {
			break
		}
		cand := ip.String()
		if cand != gateway && !usedSet[cand] {
			return cand
		}
		cur.Add(cur, one)
	}
	return ""
}

func registerIPAMRoutes(apiGroup *echo.Group, store datastore.DataStore) {
	if store == nil {
		return
	}

	// GET /api/ipam/subnets
	apiGroup.GET("/ipam/subnets", func(c echo.Context) error {
		ctx := c.Request().Context()
		subnets, err := store.ListIPAMSubnets(ctx)
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		addrs, _ := store.ListIPAMAddresses(ctx, "")
		liveIPs := collectLiveIPMACs(ctx, store)

		bySub := make(map[string][]*datastore.IPAMAddressEnt)
		managedByIP := make(map[string]*datastore.IPAMAddressEnt)
		for _, a := range addrs {
			if a == nil {
				continue
			}
			bySub[a.SubnetID] = append(bySub[a.SubnetID], a)
			managedByIP[a.IP] = a
		}

		out := make([]*IPAMSubnetSummary, 0, len(subnets))
		for _, sub := range subnets {
			_, ipNet, total, ver, err := subnetHostBounds(sub.CIDR)
			if err != nil {
				continue
			}
			subAddrs := bySub[sub.ID]
			reserved := int64(len(subAddrs))
			usedSet := make(map[string]bool)
			var conflicts int64
			for _, a := range subAddrs {
				usedSet[a.IP] = true
				if liveMAC, ok := liveIPs[a.IP]; ok && a.MAC != "" && liveMAC != "" &&
					!strings.EqualFold(a.MAC, liveMAC) {
					conflicts++
				}
			}
			var active, rogue int64
			for ipStr := range liveIPs {
				parsed := net.ParseIP(ipStr)
				if parsed != nil && ipNet.Contains(parsed) {
					active++
					if !usedSet[ipStr] && ipStr != sub.Gateway {
						rogue++
					}
					usedSet[ipStr] = true
				}
			}
			usedTotal := int64(len(usedSet))
			usage := 0.0
			if total > 0 {
				usage = (float64(usedTotal) * 100.0) / float64(total)
				if usage > 100.0 {
					usage = 100.0
				}
			}
			over := sub.AlertThreshold > 0 && usage >= float64(sub.AlertThreshold)
			out = append(out, &IPAMSubnetSummary{
				IPAMSubnetEnt: sub,
				Version:       ver,
				TotalHosts:    total,
				ReservedCount: reserved,
				ActiveCount:   active,
				RogueCount:    rogue,
				ConflictCount: conflicts,
				UsagePercent:  usage,
				OverThreshold: over,
			})
		}
		return c.JSON(http.StatusOK, out)
	})

	// POST /api/ipam/subnets & PUT /api/ipam/subnets/:id
	saveSubnetHandler := func(c echo.Context) error {
		var req datastore.IPAMSubnetEnt
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		if idParam := c.Param("id"); idParam != "" {
			req.ID = idParam
		}
		req.CIDR = strings.TrimSpace(req.CIDR)
		_, ipNet, _, _, err := subnetHostBounds(req.CIDR)
		if err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid CIDR: %v", err)})
		}
		req.CIDR = ipNet.String()
		if req.Name == "" {
			req.Name = req.CIDR
		}
		if req.Gateway != "" {
			gw := net.ParseIP(strings.TrimSpace(req.Gateway))
			if gw == nil || !ipNet.Contains(gw) {
				return c.JSON(http.StatusBadRequest, map[string]string{"error": "gateway must be a valid IP inside the subnet"})
			}
			req.Gateway = gw.String()
		}
		if req.ParentID != "" && req.ParentID == req.ID {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "subnet cannot be its own parent"})
		}
		if err := store.SaveIPAMSubnet(c.Request().Context(), &req); err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, req)
	}
	apiGroup.POST("/ipam/subnets", saveSubnetHandler)
	apiGroup.PUT("/ipam/subnets/:id", saveSubnetHandler)

	// DELETE /api/ipam/subnets/:id
	apiGroup.DELETE("/ipam/subnets/:id", func(c echo.Context) error {
		if err := store.DeleteIPAMSubnet(c.Request().Context(), c.Param("id")); err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})

	// GET /api/ipam/addresses?subnet_id=...
	apiGroup.GET("/ipam/addresses", func(c echo.Context) error {
		addrs, err := store.ListIPAMAddresses(c.Request().Context(), c.QueryParam("subnet_id"))
		if err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, addrs)
	})

	// POST /api/ipam/addresses
	apiGroup.POST("/ipam/addresses", func(c echo.Context) error {
		var req datastore.IPAMAddressEnt
		if err := c.Bind(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		parsed := net.ParseIP(strings.TrimSpace(req.IP))
		if parsed == nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid IP address"})
		}
		req.IP = parsed.String()
		if req.Status == "" {
			req.Status = "reserved"
		}
		ctx := c.Request().Context()
		if req.SubnetID != "" {
			sub, err := store.GetIPAMSubnet(ctx, req.SubnetID)
			if err != nil {
				return c.JSON(http.StatusNotFound, map[string]string{"error": "subnet not found"})
			}
			_, ipNet, _, _, err := subnetHostBounds(sub.CIDR)
			if err == nil && !ipNet.Contains(parsed) {
				return c.JSON(http.StatusBadRequest, map[string]string{"error": "IP does not belong to target subnet"})
			}
		}
		if err := store.SaveIPAMAddress(ctx, &req); err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, req)
	})

	// DELETE /api/ipam/addresses/:id
	apiGroup.DELETE("/ipam/addresses/:id", func(c echo.Context) error {
		if err := store.DeleteIPAMAddress(c.Request().Context(), c.Param("id")); err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})

	// POST /api/ipam/subnets/:id/request-ip
	apiGroup.POST("/ipam/subnets/:id/request-ip", func(c echo.Context) error {
		ctx := c.Request().Context()
		sub, err := store.GetIPAMSubnet(ctx, c.Param("id"))
		if err != nil {
			return c.JSON(http.StatusNotFound, map[string]string{"error": "subnet not found"})
		}
		_, ipNet, _, _, err := subnetHostBounds(sub.CIDR)
		if err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}

		var req struct {
			Hostname    string `json:"hostname"`
			MAC         string `json:"mac"`
			Owner       string `json:"owner"`
			Description string `json:"description"`
			Status      string `json:"status"`
		}
		_ = c.Bind(&req)

		usedSet := make(map[string]bool)
		existingAddrs, _ := store.ListIPAMAddresses(ctx, sub.ID)
		for _, a := range existingAddrs {
			if a != nil {
				usedSet[a.IP] = true
			}
		}
		liveIPs := collectLiveIPMACs(ctx, store)
		for ipStr := range liveIPs {
			if p := net.ParseIP(ipStr); p != nil && ipNet.Contains(p) {
				usedSet[ipStr] = true
			}
		}

		nextIP := findNextAvailableIP(ipNet, sub.Gateway, usedSet)
		if nextIP == "" {
			return c.JSON(http.StatusConflict, map[string]string{"error": "no available IP addresses in subnet"})
		}

		status := strings.TrimSpace(req.Status)
		if status == "" {
			status = "reserved"
		}
		alloc := &datastore.IPAMAddressEnt{
			IP:          nextIP,
			SubnetID:    sub.ID,
			Status:      status,
			Hostname:    strings.TrimSpace(req.Hostname),
			MAC:         strings.TrimSpace(req.MAC),
			Owner:       strings.TrimSpace(req.Owner),
			Description: strings.TrimSpace(req.Description),
		}
		if err := store.SaveIPAMAddress(ctx, alloc); err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, alloc)
	})

	// GET /api/ipam/export (CSV)
	apiGroup.GET("/ipam/export", func(c echo.Context) error {
		ctx := c.Request().Context()
		subnets, _ := store.ListIPAMSubnets(ctx)
		addrs, _ := store.ListIPAMAddresses(ctx, "")
		subMap := make(map[string]*datastore.IPAMSubnetEnt, len(subnets))
		for _, s := range subnets {
			subMap[s.ID] = s
		}

		var buf bytes.Buffer
		w := csv.NewWriter(&buf)
		_ = w.Write([]string{"subnet_name", "subnet_cidr", "ip_address", "status", "hostname", "mac", "owner", "description"})
		for _, a := range addrs {
			sub := subMap[a.SubnetID]
			subName, subCIDR := "", ""
			if sub != nil {
				subName = sub.Name
				subCIDR = sub.CIDR
			}
			_ = w.Write([]string{subName, subCIDR, a.IP, a.Status, a.Hostname, a.MAC, a.Owner, a.Description})
		}
		w.Flush()

		c.Response().Header().Set(echo.HeaderContentDisposition, `attachment; filename="twsnmp-ipam.csv"`)
		return c.Blob(http.StatusOK, "text/csv; charset=utf-8", buf.Bytes())
	})

	// POST /api/ipam/import (CSV; auto-creates missing subnets)
	apiGroup.POST("/ipam/import", func(c echo.Context) error {
		raw, err := io.ReadAll(io.LimitReader(c.Request().Body, 5*1024*1024))
		if err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		r := csv.NewReader(bytes.NewReader(raw))
		r.FieldsPerRecord = -1
		rows, err := r.ReadAll()
		if err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid CSV: %v", err)})
		}

		ctx := c.Request().Context()
		existingSubs, _ := store.ListIPAMSubnets(ctx)
		subByCIDR := make(map[string]*datastore.IPAMSubnetEnt, len(existingSubs))
		for _, s := range existingSubs {
			subByCIDR[s.CIDR] = s
		}

		createdSubnets := 0
		importedAddrs := 0
		for i, row := range rows {
			if len(row) < 3 {
				continue
			}
			// Skip header row
			if i == 0 && (strings.EqualFold(strings.TrimSpace(row[1]), "subnet_cidr") || strings.EqualFold(strings.TrimSpace(row[2]), "ip_address")) {
				continue
			}
			subName := strings.TrimSpace(row[0])
			subCIDR := strings.TrimSpace(row[1])
			ipStr := strings.TrimSpace(row[2])
			ip := net.ParseIP(ipStr)
			if ip == nil {
				continue
			}

			var subID string
			if subCIDR != "" {
				if _, ipNet, _, _, err := subnetHostBounds(subCIDR); err == nil {
					normCIDR := ipNet.String()
					if existing, ok := subByCIDR[normCIDR]; ok {
						subID = existing.ID
					} else {
						if subName == "" {
							subName = normCIDR
						}
						newSub := &datastore.IPAMSubnetEnt{
							CIDR: normCIDR,
							Name: subName,
						}
						if err := store.SaveIPAMSubnet(ctx, newSub); err == nil {
							subByCIDR[normCIDR] = newSub
							subID = newSub.ID
							createdSubnets++
						}
					}
				}
			}

			col := func(idx int) string {
				if idx < len(row) {
					return strings.TrimSpace(row[idx])
				}
				return ""
			}
			status := col(3)
			if status == "" {
				status = "reserved"
			}
			addr := &datastore.IPAMAddressEnt{
				IP:          ip.String(),
				SubnetID:    subID,
				Status:      status,
				Hostname:    col(4),
				MAC:         col(5),
				Owner:       col(6),
				Description: col(7),
			}
			if err := store.SaveIPAMAddress(ctx, addr); err == nil {
				importedAddrs++
			}
		}

		_ = store.AddEventLog(ctx, &datastore.EventLogEnt{
			Time:  time.Now().UnixNano(),
			Type:  "user",
			Level: "info",
			Event: fmt.Sprintf("IPAM CSV imported: %d subnets created, %d addresses imported", createdSubnets, importedAddrs),
		})
		return c.JSON(http.StatusOK, map[string]any{
			"status":          "ok",
			"created_subnets": createdSubnets,
			"imported_addrs":  importedAddrs,
		})
	})
}
