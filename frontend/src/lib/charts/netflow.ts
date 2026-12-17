import * as echarts from 'echarts';
import 'echarts-gl';
import { locale } from 'svelte-i18n';
import { get } from 'svelte/store';
import { doFFT } from './fft';
import {
  computeHistogramBins,
  getServiceName,
  initThemedChart,
  isMACFormat,
  isPrivateIP,
  isV4Format,
  toEpochMs,
} from './utils';

const getIsJa = () => (get(locale) || 'ja').startsWith('ja');

export interface NetFlowAggItem {
  Name: string;
  Bytes: number;
  Packets: number;
  Dur: number;
  Count: number;
  bps: number;
  pps: number;
}

export interface NetFlowEdgeItem {
  source: string;
  target: string;
  Bytes: number;
  Count: number;
}

const finalizeAgg = (m: Map<string, { Name: string; Bytes: number; Packets: number; Dur: number; Count: number }>): NetFlowAggItem[] => {
  return Array.from(m.values()).map((e) => ({
    ...e,
    Dur: Math.round(e.Dur * 100) / 100,
    bps: e.Dur > 0 ? Math.round((e.Bytes * 8) / e.Dur) : 0,
    pps: e.Dur > 0 ? Math.round(e.Packets / e.Dur) : 0,
  }));
};

export const getNetFlowTopList = (logs: any[], listType: string): NetFlowAggItem[] => {
  const m = new Map<string, { Name: string; Bytes: number; Packets: number; Dur: number; Count: number }>();
  for (const l of logs || []) {
    const srcAddr = String(l.srcAddr ?? l.SrcAddr ?? l.src ?? '-');
    const dstAddr = String(l.dstAddr ?? l.DstAddr ?? '-');
    const srcMac = String(l.srcMac ?? l.SrcMAC ?? '-');
    const dstMac = String(l.dstMac ?? l.DstMAC ?? '-');
    const srcPort = Number(l.srcPort ?? l.SrcPort ?? 0);
    const dstPort = Number(l.dstPort ?? l.DstPort ?? 0);
    const proto = String(l.protocol ?? l.Protocol ?? '-');
    const tcpFlags = String(l.tcpFlags ?? l.TCPFlags ?? '');
    const bytes = Number(l.bytes ?? l.Bytes ?? 0);
    const packets = Number(l.packets ?? l.Packets ?? 0);
    const dur = Number(l.dur ?? l.Dur ?? 0);

    let key = '';
    if (listType === 'sender') {
      key = srcAddr;
    } else if (listType === 'sender_mac') {
      key = srcMac || srcAddr;
    } else if (listType === 'service') {
      let svc = getServiceName(`${srcPort}/${proto}`);
      if (svc === 'Other') svc = getServiceName(`${dstPort}/${proto}`);
      key = svc;
    } else if (listType === 'flow') {
      key = `${srcAddr} <-> ${dstAddr}`;
    } else if (listType === 'flow_mac') {
      key = `${srcMac || srcAddr} <-> ${dstMac || dstAddr}`;
    } else if (listType === 'fumble_src' || listType === 'fumble_flow') {
      // Fumble: RST / zero-byte / ICMP unreachable / single-SYN without ACK
      const isFumble =
        tcpFlags.includes('R') ||
        (tcpFlags.includes('S') && !tcpFlags.includes('A')) ||
        bytes === 0 ||
        proto.toLowerCase().includes('icmp');
      if (!isFumble) continue;
      key = listType === 'fumble_src' ? srcAddr : `${srcAddr} -> ${dstAddr}:${dstPort}`;
    }
    if (!key) continue;

    let e = m.get(key);
    if (!e) {
      e = { Name: key, Bytes: 0, Packets: 0, Dur: 0, Count: 0 };
      m.set(key, e);
    }
    e.Bytes += bytes;
    e.Packets += packets;
    e.Dur += dur;
    e.Count++;
  }
  return finalizeAgg(m).sort((a, b) => b.Bytes - a.Bytes);
};

export const getNetFlowFlowList = (logs: any[], mac: boolean): NetFlowEdgeItem[] => {
  const m = new Map<string, NetFlowEdgeItem>();
  for (const l of logs || []) {
    const s = mac ? String(l.srcMac ?? l.SrcMAC ?? l.srcAddr ?? '-') : String(l.srcAddr ?? l.SrcAddr ?? l.src ?? '-');
    const t = mac ? String(l.dstMac ?? l.DstMAC ?? l.dstAddr ?? '-') : String(l.dstAddr ?? l.DstAddr ?? '-');
    if (!s || !t || s === '-' || t === '-') continue;
    const key = `${s}\t${t}`;
    let e = m.get(key);
    if (!e) {
      e = { source: s, target: t, Bytes: 0, Count: 0 };
      m.set(key, e);
    }
    e.Bytes += Number(l.bytes ?? l.Bytes ?? 0);
    e.Count++;
  }
  return Array.from(m.values()).sort((a, b) => b.Bytes - a.Bytes);
};

export const showNetFlowHistogramChart = (
  dom: HTMLElement | string,
  logs: any[],
  histType: string
): echarts.ECharts | undefined => {
  const res = initThemedChart(dom);
  if (!res) return undefined;
  const { chart, dark } = res;
  const isJa = getIsJa();

  const values: number[] = [];
  for (const l of logs || []) {
    const bytes = Number(l.bytes ?? l.Bytes ?? 0);
    const packets = Number(l.packets ?? l.Packets ?? 0);
    const dur = Number(l.dur ?? l.Dur ?? 0);
    if (histType === 'size' && packets > 0) values.push(bytes / packets);
    else if (histType === 'dur' && dur >= 0) values.push(dur);
    else if (histType === 'speed' && dur > 0) values.push(bytes / dur);
  }

  const bins = computeHistogramBins(values);
  chart.setOption({
    backgroundColor: 'transparent',
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      backgroundColor: dark ? '#0f172a' : '#ffffff',
      borderColor: dark ? '#334155' : '#cbd5e1',
      textStyle: { color: dark ? '#f8fafc' : '#1e293b' },
    },
    grid: { left: 60, right: 24, top: 24, bottom: 60 },
    xAxis: {
      type: 'category',
      name: histType,
      data: bins.map((b) => b.label),
      axisLabel: { color: dark ? '#94a3b8' : '#64748b', fontSize: 10, rotate: 30 },
      axisLine: { lineStyle: { color: dark ? '#334155' : '#cbd5e1' } },
    },
    yAxis: {
      type: 'value',
      name: isJa ? '件数' : 'Count',
      nameTextStyle: { color: dark ? '#94a3b8' : '#64748b', fontSize: 10 },
      axisLabel: { color: dark ? '#94a3b8' : '#64748b' },
      splitLine: { lineStyle: { color: dark ? '#1e293b' : '#f1f5f9' } },
    },
    series: [
      {
        type: 'bar',
        data: bins.map((b) => b.count),
        color: '#06b6d4',
        barWidth: '90%',
        itemStyle: { borderRadius: [4, 4, 0, 0] },
      },
    ],
  });
  chart.resize();
  return chart;
};

export const showNetFlowTrafficChart = (
  dom: HTMLElement | string,
  logs: any[],
  trafficType: string
): echarts.ECharts | undefined => {
  const res = initThemedChart(dom);
  if (!res) return undefined;
  const { chart, dark } = res;
  const isJa = getIsJa();

  const buckets = new Map<number, { bytes: number; packets: number; dur: number }>();
  for (const l of logs || []) {
    const ms = toEpochMs(l.time ?? l.Time ?? 0);
    if (!ms) continue;
    const minKey = Math.floor(ms / 60000);
    let b = buckets.get(minKey);
    if (!b) {
      b = { bytes: 0, packets: 0, dur: 0 };
      buckets.set(minKey, b);
    }
    b.bytes += Number(l.bytes ?? l.Bytes ?? 0);
    b.packets += Number(l.packets ?? l.Packets ?? 0);
    b.dur += Number(l.dur ?? l.Dur ?? 0);
  }

  const keys = Array.from(buckets.keys()).sort((a, b) => a - b);
  const seriesData = keys.map((k) => {
    const b = buckets.get(k)!;
    let v = b.bytes;
    if (trafficType === 'packets') v = b.packets;
    else if (trafficType === 'bps') v = b.dur > 0 ? Math.round((b.bytes * 8) / b.dur) : 0;
    else if (trafficType === 'pps') v = b.dur > 0 ? Math.round(b.packets / b.dur) : 0;
    return [k * 60000, v];
  });

  const yName =
    trafficType === 'packets'
      ? isJa ? 'パケット数' : 'Packets'
      : trafficType === 'bps'
        ? 'bps'
        : trafficType === 'pps'
          ? 'pps'
          : 'Bytes';

  chart.setOption({
    backgroundColor: 'transparent',
    tooltip: {
      trigger: 'axis',
      backgroundColor: dark ? '#0f172a' : '#ffffff',
      borderColor: dark ? '#334155' : '#cbd5e1',
      textStyle: { color: dark ? '#f8fafc' : '#1e293b' },
    },
    dataZoom: [{ type: 'inside' }, { bottom: 8, height: 16 }],
    grid: { left: 70, right: 24, top: 30, bottom: 55 },
    xAxis: {
      type: 'time',
      axisLabel: { color: dark ? '#94a3b8' : '#64748b', fontSize: 10 },
      axisLine: { lineStyle: { color: dark ? '#334155' : '#cbd5e1' } },
    },
    yAxis: {
      type: 'value',
      name: yName,
      nameTextStyle: { color: dark ? '#94a3b8' : '#64748b', fontSize: 10 },
      axisLabel: { color: dark ? '#94a3b8' : '#64748b' },
      splitLine: { lineStyle: { color: dark ? '#1e293b' : '#f1f5f9' } },
    },
    series: [{ type: 'bar', data: seriesData, color: '#06b6d4', large: true }],
  });
  chart.resize();
  return chart;
};

export const showNetFlowTopChart = (
  dom: HTMLElement | string,
  list: NetFlowAggItem[],
  dataType: string
): echarts.ECharts | undefined => {
  const res = initThemedChart(dom);
  if (!res) return undefined;
  const { chart, dark } = res;

  const field = dataType === 'packets' ? 'Packets' : dataType === 'dur' ? 'Dur' : dataType === 'bps' ? 'bps' : dataType === 'pps' ? 'pps' : 'Bytes';
  const top = [...(list || [])]
    .sort((a: any, b: any) => b[field] - a[field])
    .slice(0, 20)
    .reverse();

  chart.setOption({
    backgroundColor: 'transparent',
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      backgroundColor: dark ? '#0f172a' : '#ffffff',
      borderColor: dark ? '#334155' : '#cbd5e1',
      textStyle: { color: dark ? '#f8fafc' : '#1e293b' },
    },
    grid: { left: 160, right: 24, top: 16, bottom: 28 },
    xAxis: {
      type: 'value',
      name: field,
      nameTextStyle: { color: dark ? '#94a3b8' : '#64748b', fontSize: 10 },
      axisLabel: { color: dark ? '#94a3b8' : '#64748b' },
      splitLine: { lineStyle: { color: dark ? '#1e293b' : '#f1f5f9' } },
    },
    yAxis: {
      type: 'category',
      data: top.map((x) => x.Name),
      axisLabel: { color: dark ? '#cbd5e1' : '#334155', fontSize: 10 },
      axisLine: { lineStyle: { color: dark ? '#334155' : '#cbd5e1' } },
    },
    series: [
      {
        name: field,
        type: 'bar',
        data: top.map((x: any) => x[field]),
        color: '#06b6d4',
        itemStyle: { borderRadius: [0, 4, 4, 0] },
      },
    ],
  });
  chart.resize();
  return chart;
};

export const showNetFlowTop3DChart = (
  dom: HTMLElement | string,
  logs: any[],
  listType: string,
  dataType: string
): echarts.ECharts | undefined => {
  const res = initThemedChart(dom);
  if (!res) return undefined;
  const { chart, dark } = res;

  const topNames = new Set(getNetFlowTopList(logs, listType).slice(0, 20).map((x) => x.Name));
  const data: any[] = [];
  let maxVal = 1;

  for (const l of (logs || []).slice(0, 15000)) {
    const ms = toEpochMs(l.time ?? l.Time ?? 0);
    if (!ms) continue;
    const srcAddr = String(l.srcAddr ?? l.SrcAddr ?? l.src ?? '-');
    const dstAddr = String(l.dstAddr ?? l.DstAddr ?? '-');
    const srcMac = String(l.srcMac ?? l.SrcMAC ?? '-');
    const dstMac = String(l.dstMac ?? l.DstMAC ?? '-');
    const srcPort = Number(l.srcPort ?? l.SrcPort ?? 0);
    const dstPort = Number(l.dstPort ?? l.DstPort ?? 0);
    const proto = String(l.protocol ?? l.Protocol ?? '-');
    let key = srcAddr;
    if (listType === 'sender_mac') key = srcMac || srcAddr;
    else if (listType === 'service') {
      key = getServiceName(`${srcPort}/${proto}`);
      if (key === 'Other') key = getServiceName(`${dstPort}/${proto}`);
    } else if (listType === 'flow') key = `${srcAddr} <-> ${dstAddr}`;
    else if (listType === 'flow_mac') key = `${srcMac || srcAddr} <-> ${dstMac || dstAddr}`;

    if (!topNames.has(key)) continue;
    const bytes = Number(l.bytes ?? l.Bytes ?? 0);
    const packets = Number(l.packets ?? l.Packets ?? 0);
    const dur = Number(l.dur ?? l.Dur ?? 0);
    const val = dataType === 'packets' ? packets : dataType === 'dur' ? dur : bytes;
    if (val > maxVal) maxVal = val;
    data.push([key, ms, val]);
  }

  const axisColor = dark ? '#cbd5e1' : '#475569';
  chart.setOption({
    backgroundColor: 'transparent',
    tooltip: {},
    visualMap: {
      show: false,
      min: 0,
      max: maxVal,
      dimension: 2,
      inRange: { color: ['#3b82f6', '#06b6d4', '#eab308', '#ef4444'] },
    },
    xAxis3D: {
      type: 'category',
      name: 'Name',
      data: Array.from(topNames),
      nameTextStyle: { color: axisColor, fontSize: 11 },
      axisLabel: { color: axisColor, fontSize: 9 },
      axisLine: { lineStyle: { color: axisColor } },
    },
    yAxis3D: {
      type: 'time',
      name: 'Time',
      nameTextStyle: { color: axisColor, fontSize: 11 },
      axisLabel: {
        color: axisColor,
        fontSize: 8,
        formatter: (v: number) => echarts.time.format(new Date(v), '{MM}/{dd} {HH}:{mm}', false),
      },
      axisLine: { lineStyle: { color: axisColor } },
    },
    zAxis3D: {
      type: 'value',
      name: dataType,
      nameTextStyle: { color: axisColor, fontSize: 11 },
      axisLabel: { color: axisColor, fontSize: 9 },
      axisLine: { lineStyle: { color: axisColor } },
    },
    grid3D: {
      axisLine: { lineStyle: { color: axisColor } },
      viewControl: { projection: 'orthographic' },
    },
    series: [{ type: 'scatter3D', symbolSize: 5, data }],
  });
  chart.resize();
  return chart;
};

export const showNetFlowGraphChart = (
  dom: HTMLElement | string,
  list: NetFlowEdgeItem[],
  mode: string,
  graphType: string
): echarts.ECharts | undefined => {
  const res = initThemedChart(dom);
  if (!res) return undefined;
  const { chart, dark } = res;
  const isJa = getIsJa();

  const topEdges = [...(list || [])].slice(0, 120);
  const nodeMap = new Map<string, { name: string; value: number; category: number }>();
  const categories = [
    { name: isJa ? 'プライベートIP' : 'Private IP' },
    { name: isJa ? 'パブリックIP' : 'Public IP' },
    { name: 'MAC' },
  ];

  const getCategory = (name: string): number => {
    if (isMACFormat(name)) return 2;
    if (isV4Format(name) && isPrivateIP(name)) return 0;
    return 1;
  };

  let maxWeight = 1;
  const links = topEdges.map((e) => {
    const w = graphType === 'count' ? e.Count : e.Bytes;
    if (w > maxWeight) maxWeight = w;
    if (!nodeMap.has(e.source)) {
      nodeMap.set(e.source, { name: e.source, value: w, category: getCategory(e.source) });
    } else {
      nodeMap.get(e.source)!.value += w;
    }
    if (!nodeMap.has(e.target)) {
      nodeMap.set(e.target, { name: e.target, value: w, category: getCategory(e.target) });
    } else {
      nodeMap.get(e.target)!.value += w;
    }
    return { source: e.source, target: e.target, value: w };
  });

  const nodes = Array.from(nodeMap.values()).map((n) => ({
    ...n,
    symbolSize: Math.max(10, Math.min(34, 10 + Math.log10(Math.max(1, n.value)) * 3)),
  }));

  chart.setOption({
    backgroundColor: 'transparent',
    tooltip: {},
    legend: [
      {
        data: categories.map((c) => c.name),
        textStyle: { color: dark ? '#cbd5e1' : '#334155', fontSize: 11 },
      },
    ],
    series: [
      {
        type: 'graph',
        layout: mode === 'circular' ? 'circular' : 'force',
        roam: true,
        label: { show: nodes.length <= 40, position: 'right', color: dark ? '#e2e8f0' : '#1e293b', fontSize: 10 },
        force: { repulsion: 160, edgeLength: [50, 140] },
        categories,
        data: nodes,
        links: links.map((l) => ({
          ...l,
          lineStyle: { width: Math.max(1, Math.min(6, (l.value / maxWeight) * 6)), curveness: 0.15, opacity: 0.7 },
        })),
      },
    ],
  });
  chart.resize();
  return chart;
};

export interface FlowFFTEntry {
  name: string;
  sampleRate: number;
  fft: { period: number; frequency: number; magnitude: number }[];
}

export const getNetFlowFFTMap = (logs: any[]): Map<string, FlowFFTEntry> => {
  const result = new Map<string, FlowFFTEntry>();
  const sorted = [...(logs || [])]
    .map((l) => ({
      src: String(l.srcAddr ?? l.SrcAddr ?? l.src ?? '-'),
      bytes: Number(l.bytes ?? l.Bytes ?? 0),
      ms: toEpochMs(l.time ?? l.Time ?? 0),
    }))
    .filter((x) => x.ms > 0)
    .sort((a, b) => a.ms - b.ms);

  if (sorted.length < 16) return result;
  const minMs = sorted[0].ms;
  const maxMs = sorted[sorted.length - 1].ms;
  const durSec = Math.max(1, (maxMs - minMs) / 1000);
  let sampleSec = 1;
  if (durSec > 3600 * 24 * 30) sampleSec = 600;
  else if (durSec > 3600 * 24 * 7) sampleSec = 120;
  else if (durSec > 3600 * 24) sampleSec = 60;
  else if (durSec > 3600) sampleSec = 10;

  const startBucket = Math.floor(minMs / (sampleSec * 1000));
  const endBucket = Math.floor(maxMs / (sampleSec * 1000));
  const bucketLen = Math.min(2048, Math.max(16, endBucket - startBucket + 1));

  const srcTotals = new Map<string, number>();
  for (const x of sorted) {
    srcTotals.set(x.src, (srcTotals.get(x.src) || 0) + x.bytes);
  }
  const topSrcs = ['Total', ...Array.from(srcTotals.entries()).sort((a, b) => b[1] - a[1]).slice(0, 10).map((e) => e[0])];

  const signals = new Map<string, number[]>();
  for (const s of topSrcs) signals.set(s, new Array(bucketLen).fill(0));
  for (const x of sorted) {
    const idx = Math.min(bucketLen - 1, Math.max(0, Math.floor(x.ms / (sampleSec * 1000)) - startBucket));
    signals.get('Total')![idx] += x.bytes;
    if (signals.has(x.src)) signals.get(x.src)![idx] += x.bytes;
  }

  const sampleRate = 1 / sampleSec;
  for (const s of topSrcs) {
    const fft = doFFT(signals.get(s)!, sampleRate).filter((f) => f.frequency > 0);
    result.set(s, { name: s, sampleRate, fft });
  }
  return result;
};

export const showNetFlowFFTChart = (
  dom: HTMLElement | string,
  fftMap: Map<string, FlowFFTEntry>,
  src: string,
  dispType: string
): echarts.ECharts | undefined => {
  const res = initThemedChart(dom);
  if (!res) return undefined;
  const { chart, dark } = res;
  const entry = fftMap.get(src) || fftMap.get('Total');
  if (!entry || entry.fft.length === 0) {
    chart.setOption({
      backgroundColor: 'transparent',
      title: {
        text: getIsJa() ? 'FFT解析に十分なデータがありません' : 'Not enough data for FFT analysis',
        left: 'center',
        top: 'center',
        textStyle: { color: dark ? '#94a3b8' : '#64748b', fontSize: 13 },
      },
    });
    return chart;
  }

  const usePeriod = dispType === 'period';
  const points = entry.fft
    .map((item) => [usePeriod ? item.period : item.frequency, item.magnitude])
    .sort((a, b) => a[0] - b[0]);

  chart.setOption({
    backgroundColor: 'transparent',
    tooltip: {
      trigger: 'axis',
      backgroundColor: dark ? '#0f172a' : '#ffffff',
      borderColor: dark ? '#334155' : '#cbd5e1',
      textStyle: { color: dark ? '#f8fafc' : '#1e293b' },
    },
    grid: { left: 70, right: 24, top: 24, bottom: 45 },
    xAxis: {
      type: 'value',
      name: usePeriod ? 'Period (s)' : 'Frequency (Hz)',
      nameTextStyle: { color: dark ? '#94a3b8' : '#64748b', fontSize: 10 },
      axisLabel: { color: dark ? '#94a3b8' : '#64748b' },
      splitLine: { lineStyle: { color: dark ? '#1e293b' : '#f1f5f9' } },
    },
    yAxis: {
      type: 'value',
      name: 'Magnitude',
      nameTextStyle: { color: dark ? '#94a3b8' : '#64748b', fontSize: 10 },
      axisLabel: { color: dark ? '#94a3b8' : '#64748b' },
      splitLine: { lineStyle: { color: dark ? '#1e293b' : '#f1f5f9' } },
    },
    series: [{ type: 'line', showSymbol: false, data: points, color: '#06b6d4', areaStyle: { opacity: 0.15 } }],
  });
  chart.resize();
  return chart;
};

export const showNetFlowFFT3DChart = (
  dom: HTMLElement | string,
  fftMap: Map<string, FlowFFTEntry>,
  dispType: string
): echarts.ECharts | undefined => {
  const res = initThemedChart(dom);
  if (!res) return undefined;
  const { chart, dark } = res;
  const usePeriod = dispType === 'period';
  const cats = Array.from(fftMap.keys());
  const data: any[] = [];
  let maxMag = 1;
  for (const c of cats) {
    const entry = fftMap.get(c)!;
    for (const item of entry.fft) {
      if (item.magnitude > maxMag) maxMag = item.magnitude;
      data.push([c, usePeriod ? item.period : item.frequency, item.magnitude]);
    }
  }
  const axisColor = dark ? '#cbd5e1' : '#475569';
  chart.setOption({
    backgroundColor: 'transparent',
    tooltip: {},
    visualMap: {
      show: false,
      min: 0,
      max: maxMag,
      dimension: 2,
      inRange: { color: ['#3b82f6', '#06b6d4', '#10b981', '#eab308', '#ef4444'] },
    },
    xAxis3D: {
      type: 'category',
      name: 'Source',
      data: cats,
      nameTextStyle: { color: axisColor, fontSize: 11 },
      axisLabel: { color: axisColor, fontSize: 9 },
      axisLine: { lineStyle: { color: axisColor } },
    },
    yAxis3D: {
      type: 'value',
      name: usePeriod ? 'Period (s)' : 'Frequency (Hz)',
      nameTextStyle: { color: axisColor, fontSize: 11 },
      axisLabel: { color: axisColor, fontSize: 9 },
      axisLine: { lineStyle: { color: axisColor } },
    },
    zAxis3D: {
      type: 'value',
      name: 'Magnitude',
      nameTextStyle: { color: axisColor, fontSize: 11 },
      axisLabel: { color: axisColor, fontSize: 9 },
      axisLine: { lineStyle: { color: axisColor } },
    },
    grid3D: {
      axisLine: { lineStyle: { color: axisColor } },
      viewControl: { projection: 'orthographic' },
    },
    series: [{ type: 'scatter3D', symbolSize: 5, data }],
  });
  chart.resize();
  return chart;
};
