import * as echarts from "echarts";
import { isDarkMode } from "./utils";
import { locale } from "svelte-i18n";
import { get } from "svelte/store";

export interface WAFLogItem {
  time: number; // UnixNano
  client_ip: string;
  method: string;
  uri: string;
  host: string;
  action: "blocked" | "detected";
  rule_ids: number[];
  message: string;
  level: string;
}

let timelineChart: echarts.ECharts | null = null;
let ruleChart: echarts.ECharts | null = null;
let ipChart: echarts.ECharts | null = null;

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

export function resizeWAFCharts(): void {
  timelineChart?.resize();
  ruleChart?.resize();
  ipChart?.resize();
}

export function disposeWAFCharts(): void {
  timelineChart?.dispose();
  ruleChart?.dispose();
  ipChart?.dispose();
  timelineChart = null;
  ruleChart = null;
  ipChart = null;
}
