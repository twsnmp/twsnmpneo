import * as echarts from 'echarts';
import 'echarts-gl';
import { locale } from 'svelte-i18n';
import { get } from 'svelte/store';
import {
  getNetFlowFFTMap,
  showNetFlowFFTChart,
  showNetFlowFFT3DChart,
  showNetFlowGraphChart,
  type FlowFFTEntry,
  type NetFlowEdgeItem,
} from './netflow';
import { getServiceName, initThemedChart, toEpochMs } from './utils';

const getIsJa = () => (get(locale) || 'ja').startsWith('ja');

export interface SFlowAggItem {
  Name: string;
  Count: number;
  Bytes: number;
}

export const getSFlowTopList = (logs: any[], listType: string): SFlowAggItem[] => {
  const m = new Map<string, SFlowAggItem>();
  for (const l of logs || []) {
    const srcAddr = String(l.srcAddr ?? l.SrcAddr ?? l.src ?? '-');
    const dstAddr = String(l.dstAddr ?? l.DstAddr ?? '-');
    const srcMac = String(l.srcMac ?? l.SrcMAC ?? '-');
    const dstMac = String(l.dstMac ?? l.DstMAC ?? '-');
    const srcPort = Number(l.srcPort ?? l.SrcPort ?? 0);
    const dstPort = Number(l.dstPort ?? l.DstPort ?? 0);
    const proto = String(l.protocol ?? l.Protocol ?? '-');
    const reason = Number(l.reason ?? l.Reason ?? 0);
    const bytes = Number(l.bytes ?? l.Bytes ?? 0);

    let key = '';
    if (listType === 'sender') key = srcAddr;
    else if (listType === 'sender_mac') key = srcMac || srcAddr;
    else if (listType === 'service') {
      key = getServiceName(`${srcPort}/${proto}`);
      if (key === 'Other') key = getServiceName(`${dstPort}/${proto}`);
    } else if (listType === 'flow') key = `${srcAddr} <-> ${dstAddr}`;
    else if (listType === 'flow_mac') key = `${srcMac || srcAddr} <-> ${dstMac || dstAddr}`;
    else if (listType === 'reason') key = `Reason ${reason}`;

    if (!key) continue;
    let e = m.get(key);
    if (!e) {
      e = { Name: key, Count: 0, Bytes: 0 };
      m.set(key, e);
    }
    e.Count++;
    e.Bytes += bytes;
  }
  return Array.from(m.values()).sort((a, b) => b.Count - a.Count || b.Bytes - a.Bytes);
};

export const getSFlowFlowList = (logs: any[], mac: boolean): NetFlowEdgeItem[] => {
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
  return Array.from(m.values()).sort((a, b) => b.Count - a.Count || b.Bytes - a.Bytes);
};

export const showSFlowTrafficChart = (dom: HTMLElement | string, logs: any[]): echarts.ECharts | undefined => {
  const res = initThemedChart(dom);
  if (!res) return undefined;
  const { chart, dark } = res;

  const buckets = new Map<number, number>();
  for (const l of logs || []) {
    const ms = toEpochMs(l.time ?? l.Time ?? 0);
    if (!ms) continue;
    const minKey = Math.floor(ms / 60000);
    buckets.set(minKey, (buckets.get(minKey) || 0) + Number(l.bytes ?? l.Bytes ?? 0));
  }
  const keys = Array.from(buckets.keys()).sort((a, b) => a - b);
  const data = keys.map((k) => [k * 60000, buckets.get(k)!]);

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
      name: 'Bytes',
      nameTextStyle: { color: dark ? '#94a3b8' : '#64748b', fontSize: 10 },
      axisLabel: { color: dark ? '#94a3b8' : '#64748b' },
      splitLine: { lineStyle: { color: dark ? '#1e293b' : '#f1f5f9' } },
    },
    series: [{ type: 'bar', data, color: '#06b6d4', large: true }],
  });
  chart.resize();
  return chart;
};

export const showSFlowTopChart = (dom: HTMLElement | string, list: SFlowAggItem[]): echarts.ECharts | undefined => {
  const res = initThemedChart(dom);
  if (!res) return undefined;
  const { chart, dark } = res;
  const isJa = getIsJa();

  const top = [...(list || [])].slice(0, 20).reverse();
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
      name: isJa ? 'サンプル数' : 'Samples',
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
        name: 'Count',
        type: 'bar',
        data: top.map((x) => x.Count),
        color: '#06b6d4',
        itemStyle: { borderRadius: [0, 4, 4, 0] },
      },
    ],
  });
  chart.resize();
  return chart;
};

export const showSFlowTop3DChart = (
  dom: HTMLElement | string,
  logs: any[],
  listType: string
): echarts.ECharts | undefined => {
  const res = initThemedChart(dom);
  if (!res) return undefined;
  const { chart, dark } = res;

  const topNames = new Set(getSFlowTopList(logs, listType).slice(0, 20).map((x) => x.Name));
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
    const reason = Number(l.reason ?? l.Reason ?? 0);
    let key = srcAddr;
    if (listType === 'sender_mac') key = srcMac || srcAddr;
    else if (listType === 'service') {
      key = getServiceName(`${srcPort}/${proto}`);
      if (key === 'Other') key = getServiceName(`${dstPort}/${proto}`);
    } else if (listType === 'flow') key = `${srcAddr} <-> ${dstAddr}`;
    else if (listType === 'flow_mac') key = `${srcMac || srcAddr} <-> ${dstMac || dstAddr}`;
    else if (listType === 'reason') key = `Reason ${reason}`;

    if (!topNames.has(key)) continue;
    const bytes = Number(l.bytes ?? l.Bytes ?? 0);
    if (bytes > maxVal) maxVal = bytes;
    data.push([key, ms, bytes]);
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
      name: 'Bytes',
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

export const showSFlowGraphChart = showNetFlowGraphChart;
export const getSFlowFFTMap = getNetFlowFFTMap;
export const showSFlowFFTChart = (
  dom: HTMLElement | string,
  fftMap: Map<string, FlowFFTEntry>,
  src: string,
  dispType: string
) => showNetFlowFFTChart(dom, fftMap, src, dispType);
export const showSFlowFFT3DChart = showNetFlowFFT3DChart;
