import * as echarts from "echarts";
import { Map as MapGl, Marker, NavigationControl, Popup } from "maplibre-gl";
import type { LocConfEnt } from "../api";
import { resolveMapLibreStyle } from "../map/locStyles";
import { isDarkMode } from "./utils";
import { locale } from "svelte-i18n";
import { get } from "svelte/store";

export interface WAFLogItem {
  time: number; // UnixNano
  client_ip: string;
  src_loc?: string;
  method: string;
  uri: string;
  host: string;
  action: "blocked" | "detected";
  rule_ids: number[];
  message: string;
  level: string;
}

export interface ParsedWAFLoc {
  country: string;
  city: string;
  lat: number | null;
  lng: number | null;
  label: string;
}

export function parseWAFGeoLoc(locStr?: string): ParsedWAFLoc {
  if (!locStr) {
    return { country: "Unknown", city: "", lat: null, lng: null, label: "-" };
  }
  const parts = locStr.split(",");
  if (parts[0] === "LOCAL" || parts.length < 3) {
    return { country: "LOCAL", city: "", lat: null, lng: null, label: "LOCAL" };
  }
  const country = parts[0].trim() || "Unknown";
  const latNum = Number(parts[1]);
  const lngNum = Number(parts[2]);
  const city = parts.slice(3).join(",").trim();
  const label = city ? `${country} (${city})` : country;
  return {
    country,
    city,
    lat: Number.isFinite(latNum) ? latNum : null,
    lng: Number.isFinite(lngNum) ? lngNum : null,
    label,
  };
}

let timelineChart: echarts.ECharts | null = null;
let ruleChart: echarts.ECharts | null = null;
let ipChart: echarts.ECharts | null = null;
let countryChart: echarts.ECharts | null = null;

function ensureChart(inst: echarts.ECharts | null, el: HTMLElement): echarts.ECharts {
  const dark = isDarkMode();
  if (!inst || inst.isDisposed() || inst.getDom() !== el) {
    if (inst && !inst.isDisposed()) {
      inst.dispose();
    }
    return echarts.init(el, dark ? "dark" : undefined);
  }
  return inst;
}

export function showWAFTimelineChart(el: HTMLElement, logs: WAFLogItem[]): void {
  timelineChart = ensureChart(timelineChart, el);
  const dark = isDarkMode();
  const isJa = (get(locale) || "ja").startsWith("ja");

  // Group into minute buckets (or hour buckets if span > 6h)
  const buckets = new Map<number, { blocked: number; detected: number }>();
  let minTs = Infinity;
  let maxTs = -Infinity;
  for (const l of logs) {
    const ms = Math.floor(l.time / 1e6);
    if (ms < minTs) minTs = ms;
    if (ms > maxTs) maxTs = ms;
  }
  const spanMs = maxTs - minTs;
  const stepMs = spanMs > 6 * 3600 * 1000 ? 3600 * 1000 : 60 * 1000;

  for (const l of logs) {
    const ms = Math.floor(l.time / 1e6);
    const key = Math.floor(ms / stepMs) * stepMs;
    const cur = buckets.get(key) || { blocked: 0, detected: 0 };
    if (l.action === "blocked") cur.blocked++;
    else cur.detected++;
    buckets.set(key, cur);
  }

  const keys = Array.from(buckets.keys()).sort((a, b) => a - b);
  const labels = keys.map((k) => {
    const d = new Date(k);
    return stepMs >= 3600 * 1000
      ? `${d.getMonth() + 1}/${d.getDate()} ${String(d.getHours()).padStart(2, "0")}:00`
      : `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`;
  });

  timelineChart.setOption({
    backgroundColor: "transparent",
    tooltip: { trigger: "axis", axisPointer: { type: "shadow" } },
    legend: {
      top: 0,
      textStyle: { color: dark ? "#cbd5e1" : "#475569", fontSize: 11 },
    },
    grid: { left: 40, right: 16, top: 28, bottom: 24 },
    xAxis: {
      type: "category",
      data: labels,
      axisLabel: { color: dark ? "#94a3b8" : "#64748b", fontSize: 10 },
    },
    yAxis: {
      type: "value",
      minInterval: 1,
      axisLabel: { color: dark ? "#94a3b8" : "#64748b", fontSize: 10 },
      splitLine: { lineStyle: { color: dark ? "#1e293b" : "#e2e8f0" } },
    },
    series: [
      {
        name: isJa ? "ブロック (Blocked)" : "Blocked",
        type: "bar",
        stack: "total",
        itemStyle: { color: "#ef4444" },
        data: keys.map((k) => buckets.get(k)?.blocked || 0),
      },
      {
        name: isJa ? "検知のみ (Detected)" : "Detected",
        type: "bar",
        stack: "total",
        itemStyle: { color: "#f59e0b" },
        data: keys.map((k) => buckets.get(k)?.detected || 0),
      },
    ],
  });
}

export function showWAFRuleChart(el: HTMLElement, logs: WAFLogItem[]): void {
  ruleChart = ensureChart(ruleChart, el);
  const dark = isDarkMode();

  const counts = new Map<string, number>();
  for (const l of logs) {
    for (const rid of l.rule_ids || []) {
      const k = String(rid);
      counts.set(k, (counts.get(k) || 0) + 1);
    }
  }
  const top = Array.from(counts.entries())
    .sort((a, b) => b[1] - a[1])
    .slice(0, 8)
    .reverse();

  ruleChart.setOption({
    backgroundColor: "transparent",
    tooltip: { trigger: "axis", axisPointer: { type: "shadow" } },
    grid: { left: 72, right: 20, top: 10, bottom: 20 },
    xAxis: {
      type: "value",
      minInterval: 1,
      axisLabel: { color: dark ? "#94a3b8" : "#64748b", fontSize: 10 },
      splitLine: { lineStyle: { color: dark ? "#1e293b" : "#e2e8f0" } },
    },
    yAxis: {
      type: "category",
      data: top.map((x) => x[0]),
      axisLabel: { color: dark ? "#cbd5e1" : "#334155", fontSize: 10 },
    },
    series: [
      {
        type: "bar",
        data: top.map((x) => x[1]),
        itemStyle: { color: "#06b6d4", borderRadius: [0, 4, 4, 0] },
      },
    ],
  });
}

export function showWAFIPChart(el: HTMLElement, logs: WAFLogItem[]): void {
  ipChart = ensureChart(ipChart, el);
  const dark = isDarkMode();

  const counts = new Map<string, number>();
  for (const l of logs) {
    const ip = l.client_ip || "unknown";
    counts.set(ip, (counts.get(ip) || 0) + 1);
  }
  const top = Array.from(counts.entries())
    .sort((a, b) => b[1] - a[1])
    .slice(0, 8)
    .reverse();

  ipChart.setOption({
    backgroundColor: "transparent",
    tooltip: { trigger: "axis", axisPointer: { type: "shadow" } },
    grid: { left: 108, right: 20, top: 10, bottom: 20 },
    xAxis: {
      type: "value",
      minInterval: 1,
      axisLabel: { color: dark ? "#94a3b8" : "#64748b", fontSize: 10 },
      splitLine: { lineStyle: { color: dark ? "#1e293b" : "#e2e8f0" } },
    },
    yAxis: {
      type: "category",
      data: top.map((x) => x[0]),
      axisLabel: { color: dark ? "#cbd5e1" : "#334155", fontSize: 10 },
    },
    series: [
      {
        type: "bar",
        data: top.map((x) => x[1]),
        itemStyle: { color: "#8b5cf6", borderRadius: [0, 4, 4, 0] },
      },
    ],
  });
}

export function showWAFCountryChart(el: HTMLElement, logs: WAFLogItem[]): void {
  countryChart = ensureChart(countryChart, el);
  const dark = isDarkMode();
  const isJa = (get(locale) || "ja").startsWith("ja");

  const counts = new Map<string, { blocked: number; detected: number }>();
  for (const l of logs) {
    const country = parseWAFGeoLoc(l.src_loc).country;
    const cur = counts.get(country) || { blocked: 0, detected: 0 };
    if (l.action === "blocked") cur.blocked++;
    else cur.detected++;
    counts.set(country, cur);
  }
  const top = Array.from(counts.entries())
    .sort((a, b) => (b[1].blocked + b[1].detected) - (a[1].blocked + a[1].detected))
    .slice(0, 10)
    .reverse();

  countryChart.setOption({
    backgroundColor: "transparent",
    tooltip: { trigger: "axis", axisPointer: { type: "shadow" } },
    legend: {
      top: 0,
      textStyle: { color: dark ? "#cbd5e1" : "#475569", fontSize: 11 },
    },
    grid: { left: 88, right: 20, top: 28, bottom: 20 },
    xAxis: {
      type: "value",
      minInterval: 1,
      axisLabel: { color: dark ? "#94a3b8" : "#64748b", fontSize: 10 },
      splitLine: { lineStyle: { color: dark ? "#1e293b" : "#e2e8f0" } },
    },
    yAxis: {
      type: "category",
      data: top.map((x) => x[0]),
      axisLabel: { color: dark ? "#cbd5e1" : "#334155", fontSize: 10 },
    },
    series: [
      {
        name: isJa ? "ブロック (Blocked)" : "Blocked",
        type: "bar",
        stack: "total",
        itemStyle: { color: "#ef4444" },
        data: top.map((x) => x[1].blocked),
      },
      {
        name: isJa ? "検知のみ (Detected)" : "Detected",
        type: "bar",
        stack: "total",
        itemStyle: { color: "#f59e0b" },
        data: top.map((x) => x[1].detected),
      },
    ],
  });
}

function escapeHtml(s: string): string {
  return s
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}

export function renderWAFGeoMap(
  containerId: string,
  locConf: LocConfEnt | null,
  logs: WAFLogItem[],
  prevMap: MapGl | null
): MapGl | null {
  const el = document.getElementById(containerId);
  if (!el || !locConf) return null;

  if (prevMap) {
    try {
      prevMap.remove();
    } catch {
      // ignore
    }
  }

  let center: [number, number] = [139.75, 35.68];
  if (locConf.Center && locConf.Center.includes(",")) {
    const parts = locConf.Center.split(",");
    const lng = Number(parts[0]);
    const lat = Number(parts[1]);
    if (Number.isFinite(lng) && Number.isFinite(lat)) {
      center = [lng, lat];
    }
  }

  const map = new MapGl({
    container: el,
    style: resolveMapLibreStyle(locConf.Style),
    center,
    zoom: locConf.Zoom || 2,
  });
  map.addControl(new NavigationControl({ visualizePitch: true }));

  const locMap = new Map<
    string,
    { parsed: ParsedWAFLoc; ips: Set<string>; total: number; blocked: number; detected: number }
  >();

  for (const l of logs || []) {
    const rawLoc = l.src_loc || "";
    if (!rawLoc || rawLoc.startsWith("LOCAL") || rawLoc.startsWith(",0")) continue;
    const parsed = parseWAFGeoLoc(rawLoc);
    if (parsed.lat === null || parsed.lng === null) continue;
    let ent = locMap.get(rawLoc);
    if (!ent) {
      ent = { parsed, ips: new Set(), total: 0, blocked: 0, detected: 0 };
      locMap.set(rawLoc, ent);
    }
    if (l.client_ip) ent.ips.add(l.client_ip);
    ent.total++;
    if (l.action === "blocked") ent.blocked++;
    else ent.detected++;
  }

  locMap.forEach((ent) => {
    if (ent.parsed.lat === null || ent.parsed.lng === null) return;
    const ipList = Array.from(ent.ips).slice(0, 8).map(escapeHtml).join("<br/>");
    const html = `<strong>${escapeHtml(ent.parsed.label)}</strong><br/>Total: ${ent.total} (Blocked: ${ent.blocked}, Detected: ${ent.detected})${ipList ? `<br/>${ipList}` : ""}`;
    new Marker({ color: ent.blocked > 0 ? "#ef4444" : "#f59e0b" })
      .setLngLat([ent.parsed.lng, ent.parsed.lat])
      .setPopup(new Popup().setHTML(html))
      .addTo(map);
  });

  return map;
}

export function resizeWAFCharts(): void {
  timelineChart?.resize();
  ruleChart?.resize();
  ipChart?.resize();
  countryChart?.resize();
}

export function disposeWAFCharts(): void {
  timelineChart?.dispose();
  ruleChart?.dispose();
  ipChart?.dispose();
  countryChart?.dispose();
  timelineChart = null;
  ruleChart = null;
  ipChart = null;
  countryChart = null;
}
