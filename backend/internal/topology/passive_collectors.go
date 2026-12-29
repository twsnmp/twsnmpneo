package topology

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/logreport"
)

// CollectPassiveTopology harvests passive topology identities and multi-layer link evidences
// from existing TWSNMP NEO stores: NetFlow/sFlow (logReport/flow), twagentneo (NIC/TCP),
// twpcap (TLS/RADIUS), twWifiScan (wifiAP), OpenTelemetry service DAG, and ARP table.
func CollectPassiveTopology(ctx context.Context, store datastore.DataStore, now int64) *CollectResult {
	res := &CollectResult{}
	if store == nil {
		return res
	}
	if now <= 0 {
		now = time.Now().UnixNano()
	}

	// 1. ARP Table -> IP<->MAC identity enrichment
	if arps, err := store.LoadArpTable(ctx); err == nil {
		for _, a := range arps {
			if a == nil || a.IP == "" || !isValidPhysicalMAC(a.MAC) {
				continue
			}
			res.Identities = append(res.Identities, DeviceIdentity{
				NodeID: a.NodeID,
				IPs:    []string{a.IP},
				MACs:   []string{a.MAC},
				Vendor: a.Vendor,
			})
		}
	}

	// 2. twagentneo host inventory (multi-NIC MACs & IPs for Entity Resolution)
	if rawMap, err := store.ListLogReportData(ctx, logreport.KindTwAgentInfo); err == nil {
		for _, raw := range rawMap {
			var info logreport.TwAgentInfoEnt
			if err := json.Unmarshal(raw, &info); err != nil {
				continue
			}
			id := DeviceIdentity{
				NodeID:  info.NodeID,
				SysName: info.Hostname,
				Attributes: map[string]string{
					"collector": "twagentneo",
					"os":        info.OS,
					"agent_id":  info.AgentID,
				},
			}
			if info.IP != "" {
				id.IPs = append(id.IPs, info.IP)
			}
			if isValidPhysicalMAC(info.MAC) {
				id.MACs = append(id.MACs, info.MAC)
			}
			for _, iface := range info.Interfaces {
				if isValidPhysicalMAC(iface.MAC) {
					id.MACs = append(id.MACs, iface.MAC)
				}
				for _, addr := range iface.Addrs {
					if norm := normalizeRoutableIP(addr); norm != "" {
						id.IPs = append(id.IPs, norm)
					}
				}
			}
			if len(id.IPs) > 0 || len(id.MACs) > 0 {
				res.Identities = append(res.Identities, id)
			}
		}
	}

	// 3. twagentneo process TCP connections -> LayerFlow + SourceTwAgent
	if rawMap, err := store.ListLogReportData(ctx, logreport.KindTwAgentTCP); err == nil {
		for _, raw := range rawMap {
			var tcp logreport.TwAgentTCPEnt
			if err := json.Unmarshal(raw, &tcp); err != nil {
				continue
			}
			srcRef := firstNonEmpty(tcp.NodeID, tcp.IP, tcp.Host)
			dstRef := tcp.RemoteIP
			if srcRef == "" || dstRef == "" || srcRef == dstRef {
				continue
			}
			meta := map[string]string{
				"process": tcp.Process,
				"count":   strconv.Itoa(tcp.Count),
			}
			if len(tcp.Services) > 0 {
				limit := len(tcp.Services)
				if limit > 3 {
					limit = 3
				}
				meta["services"] = strings.Join(tcp.Services[:limit], ",")
			}
			obs := tcp.LastTime
			if obs <= 0 {
				obs = now
			}
			res.Evidences = append(res.Evidences, TopologyEvidence{
				Layer:      LayerFlow,
				Source:     SourceTwAgent,
				SrcDevice:  srcRef,
				DstDevice:  dstRef,
				Direction:  "a_to_b",
				BaseScore:  DefaultBaseScore(SourceTwAgent),
				ObservedAt: obs,
				TTLSeconds: 7200,
				Metadata:   meta,
			})
		}
	}

	// 4. NetFlow / sFlow / IPFIX aggregated flows (logReport/flow) -> LayerFlow + SourceFlow
	if rawMap, err := store.ListLogReportData(ctx, logreport.KindFlow); err == nil {
		for _, raw := range rawMap {
			var fl logreport.FlowEnt
			if err := json.Unmarshal(raw, &fl); err != nil {
				continue
			}
			srcRef := firstNonEmpty(fl.ClientNodeID, fl.Client)
			dstRef := firstNonEmpty(fl.ServerNodeID, fl.Server)
			if srcRef == "" || dstRef == "" || srcRef == dstRef {
				continue
			}
			meta := map[string]string{
				"bytes":   strconv.FormatInt(fl.Bytes, 10),
				"packets": strconv.FormatInt(fl.Packets, 10),
				"count":   strconv.FormatInt(fl.Count, 10),
			}
			if svcs := formatServiceMap(fl.Services, 3); svcs != "" {
				meta["services"] = svcs
			}
			obs := fl.LastTime
			if obs <= 0 {
				obs = now
			}
			res.Evidences = append(res.Evidences, TopologyEvidence{
				Layer:      LayerFlow,
				Source:     SourceFlow,
				SrcDevice:  srcRef,
				DstDevice:  dstRef,
				Direction:  "a_to_b",
				BaseScore:  DefaultBaseScore(SourceFlow),
				ObservedAt: obs,
				TTLSeconds: 7200,
				Metadata:   meta,
			})
		}
	}

	// 5. twpcap TLSFlow & RADIUSFlow -> LayerFlow reinforcement
	if rawMap, err := store.ListLogReportData(ctx, logreport.KindTLSFlow); err == nil {
		for _, raw := range rawMap {
			var tf logreport.TLSFlowEnt
			if err := json.Unmarshal(raw, &tf); err != nil {
				continue
			}
			srcRef := firstNonEmpty(tf.ClientNodeID, tf.Client)
			dstRef := firstNonEmpty(tf.ServerNodeID, tf.Server)
			if srcRef == "" || dstRef == "" || srcRef == dstRef {
				continue
			}
			obs := tf.LastTime
			if obs <= 0 {
				obs = now
			}
			res.Evidences = append(res.Evidences, TopologyEvidence{
				Layer:      LayerFlow,
				Source:     SourceFlow,
				SrcDevice:  srcRef,
				DstDevice:  dstRef,
				Direction:  "a_to_b",
				BaseScore:  0.65,
				ObservedAt: obs,
				TTLSeconds: 7200,
				Metadata:   map[string]string{"collector": "twpcap_tls", "service": tf.Service, "version": tf.Version},
			})
		}
	}

	// 6. OpenTelemetry Trace Service DAG -> LayerOTel + SourceOTel
	if buckets, err := store.GetOTelTraceBuckets(ctx); err == nil && len(buckets) > 0 {
		if dag, err := store.GetOTelTraceDAG(ctx, buckets); err == nil && dag != nil {
			for _, lk := range dag.Links {
				if lk.Src == "" || lk.Dst == "" || lk.Src == lk.Dst {
					continue
				}
				res.Evidences = append(res.Evidences, TopologyEvidence{
					Layer:      LayerOTel,
					Source:     SourceOTel,
					SrcDevice:  lk.Src,
					DstDevice:  lk.Dst,
					Direction:  "a_to_b",
					BaseScore:  DefaultBaseScore(SourceOTel),
					ObservedAt: now,
					TTLSeconds: 3600,
					Metadata:   map[string]string{"spans": strconv.Itoa(lk.Count)},
				})
			}
		}
	}

	// 7. twWifiScan (logReport/wifiAP) -> LayerWireless
	if rawMap, err := store.ListLogReportData(ctx, logreport.KindWifiAP); err == nil {
		for _, raw := range rawMap {
			var ap logreport.WifiAPEnt
			if err := json.Unmarshal(raw, &ap); err != nil {
				continue
			}
			if ap.Host == "" || !isValidPhysicalMAC(ap.BSSID) {
				continue
			}
			obs := ap.LastTime
			if obs <= 0 {
				obs = now
			}
			res.Evidences = append(res.Evidences, TopologyEvidence{
				Layer:      LayerWireless,
				Source:     SourceExternalAPI,
				SrcDevice:  ap.Host,
				DstDevice:  normalizeMAC(ap.BSSID),
				Direction:  "a_to_b",
				BaseScore:  0.75,
				ObservedAt: obs,
				TTLSeconds: 3600,
				Metadata:   map[string]string{"collector": "twWifiScan", "ssid": ap.SSID, "channel": ap.Channel},
			})
		}
	}

	return res
}

func formatServiceMap(m map[string]int64, maxItems int) string {
	if len(m) == 0 {
		return ""
	}
	type kv struct {
		k string
		v int64
	}
	list := make([]kv, 0, len(m))
	for k, v := range m {
		list = append(list, kv{k: k, v: v})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].v != list[j].v {
			return list[i].v > list[j].v
		}
		return list[i].k < list[j].k
	})
	if len(list) > maxItems {
		list = list[:maxItems]
	}
	parts := make([]string, 0, len(list))
	for _, it := range list {
		parts = append(parts, fmt.Sprintf("%s(%d)", it.k, it.v))
	}
	return strings.Join(parts, ",")
}
