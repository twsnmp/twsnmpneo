import { Map as MapGl, Marker, NavigationControl, Popup } from "maplibre-gl";
import type { LocConfEnt } from "../api";
import { resolveMapLibreStyle } from "../map/locStyles";

const getLngLat = (loc: string): [number, number] | null => {
  if (!loc || !loc.includes(",")) return null;
  const a = loc.split(",");
  if (a.length === 2) {
    const lng = Number(a[0]);
    const lat = Number(a[1]);
    return Number.isFinite(lng) && Number.isFinite(lat) ? [lng, lat] : null;
  }
  if (a.length >= 3) {
    // GeoIP format: "Country,Lat,Lng"
    const lat = Number(a[1]);
    const lng = Number(a[2]);
    return Number.isFinite(lng) && Number.isFinite(lat) ? [lng, lat] : null;
  }
  return null;
};

export const renderFlowGeoMap = (
  containerId: string,
  locConf: LocConfEnt | null,
  logs: any[],
  prevMap: MapGl | null
): MapGl | null => {
  const el = document.getElementById(containerId);
  if (!el || !locConf) return null;

  if (prevMap) {
    try {
      prevMap.remove();
    } catch {
      // ignore
    }
  }

  const center = getLngLat(locConf.Center || "139.75,35.68") ?? [139.75, 35.68];
  const mapStyle = resolveMapLibreStyle(locConf.Style);

  const map = new MapGl({
    container: el,
    style: mapStyle,
    center,
    zoom: locConf.Zoom || 2,
  });
  map.addControl(new NavigationControl({ visualizePitch: true }));

  const srcLocs = new Map<string, Set<string>>();
  const dstLocs = new Map<string, Set<string>>();

  for (const l of logs || []) {
    const sLoc = l.srcLoc || l.SrcLoc || "";
    const dLoc = l.dstLoc || l.DstLoc || "";
    const sAddr = l.srcAddr || l.SrcAddr || "";
    const dAddr = l.dstAddr || l.DstAddr || "";
    if (sLoc && !sLoc.startsWith("LOCAL") && !sLoc.startsWith(",0")) {
      if (!srcLocs.has(sLoc)) srcLocs.set(sLoc, new Set());
      if (sAddr) srcLocs.get(sLoc)!.add(sAddr);
    }
    if (dLoc && !dLoc.startsWith("LOCAL") && !dLoc.startsWith(",0")) {
      if (!dstLocs.has(dLoc)) dstLocs.set(dLoc, new Set());
      if (dAddr) dstLocs.get(dLoc)!.add(dAddr);
    }
  }

  srcLocs.forEach((ips, k) => {
    const coords = getLngLat(k);
    if (!coords) return;
    const both = dstLocs.has(k);
    new Marker({ color: both ? "#06b6d4" : "#eab308" })
      .setLngLat(coords)
      .setPopup(
        new Popup().setHTML(
          `<strong>${both ? "Src & Dst" : "Src"}</strong><br/>${k}<br/>${Array.from(ips).slice(0, 8).join("<br/>")}`
        )
      )
      .addTo(map);
  });

  dstLocs.forEach((ips, k) => {
    if (srcLocs.has(k)) return;
    const coords = getLngLat(k);
    if (!coords) return;
    new Marker({ color: "#ef4444" })
      .setLngLat(coords)
      .setPopup(
        new Popup().setHTML(
          `<strong>Dst</strong><br/>${k}<br/>${Array.from(ips).slice(0, 8).join("<br/>")}`
        )
      )
      .addTo(map);
  });

  return map;
};
