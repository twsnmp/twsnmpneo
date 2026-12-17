import * as echarts from 'echarts';
import 'echarts-gl';
import { locale } from 'svelte-i18n';
import { get } from 'svelte/store';
import { initThemedChart, toEpochMs } from './utils';

const getIsJa = () => (get(locale) || 'ja').startsWith('ja');

const getTrapLevelCode = (trapType: string): number => {
  const t = (trapType || '').toLowerCase();
  if (t.includes('down') || t.includes('fail') || t.includes('error') || t.includes('critical')) return 0;
  if (t.includes('warn') || t.includes('threshold')) return 1;
  if (t.includes('up') || t.includes('start') || t.includes('warm')) return 2;
  return 3;
};

export const showTrapTypeChart = (dom: HTMLElement | string, logs: any[]): echarts.ECharts | undefined => {
  const res = initThemedChart(dom);
  if (!res) return undefined;
  const { chart, dark } = res;
  const isJa = getIsJa();

  const map = new Map<string, number>();
  for (const l of logs || []) {
    const t = String(l.trapType ?? l.TrapType ?? '-');
    map.set(t, (map.get(t) || 0) + 1);
  }
  const pieData = Array.from(map.entries())
    .sort((a, b) => b[1] - a[1])
    .slice(0, 12)
    .map(([name, value]) => ({ name, value }));

  chart.setOption({
    backgroundColor: 'transparent',
    tooltip: {
      trigger: 'item',
      backgroundColor: dark ? '#0f172a' : '#ffffff',
      borderColor: dark ? '#334155' : '#cbd5e1',
      textStyle: { color: dark ? '#f8fafc' : '#1e293b' },
      formatter: isJa ? '{b}: {c} 件 ({d}%)' : '{b}: {c} ({d}%)',
    },
    legend: {
      orient: 'vertical',
      right: 10,
      top: 'center',
      textStyle: { color: dark ? '#cbd5e1' : '#334155', fontSize: 10 },
    },
    series: [
      {
        type: 'pie',
        radius: ['40%', '68%'],
        center: ['36%', '50%'],
        itemStyle: { borderRadius: 6, borderColor: dark ? '#0b1329' : '#ffffff', borderWidth: 2 },
        label: { show: false },
        data: pieData,
      },
    ],
  });
  chart.resize();
  return chart;
};

export const showTrapFromAddrChart = (dom: HTMLElement | string, logs: any[]): echarts.ECharts | undefined => {
  const res = initThemedChart(dom);
  if (!res) return undefined;
  const { chart, dark } = res;

  const fromMap = new Map<string, { name: string; total: number; types: Map<string, number> }>();
  const typeTotals = new Map<string, number>();

  for (const l of logs || []) {
    const from = String(l.src ?? l.FromAddress ?? '-');
    const typ = String(l.trapType ?? l.TrapType ?? '-');
    typeTotals.set(typ, (typeTotals.get(typ) || 0) + 1);
    let e = fromMap.get(from);
    if (!e) {
      e = { name: from, total: 0, types: new Map() };
      fromMap.set(from, e);
    }
    e.total++;
    e.types.set(typ, (e.types.get(typ) || 0) + 1);
  }

  const topFroms = Array.from(fromMap.values())
    .sort((a, b) => b.total - a.total)
    .slice(0, 25)
    .reverse();

  const topTypes = Array.from(typeTotals.entries())
    .sort((a, b) => b[1] - a[1])
    .slice(0, 8)
    .map((x) => x[0]);

  const series = topTypes.map((typ) => ({
    name: typ,
    type: 'bar',
    stack: 'total',
    data: topFroms.map((f) => f.types.get(typ) || 0),
  }));

  chart.setOption({
    backgroundColor: 'transparent',
    legend: {
      top: 4,
      textStyle: { fontSize: 10, color: dark ? '#cbd5e1' : '#334155' },
      data: topTypes,
    },
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      backgroundColor: dark ? '#0f172a' : '#ffffff',
      borderColor: dark ? '#334155' : '#cbd5e1',
      textStyle: { color: dark ? '#f8fafc' : '#1e293b' },
    },
    grid: { left: 130, right: 24, top: 38, bottom: 28 },
    xAxis: {
      type: 'value',
      axisLabel: { color: dark ? '#94a3b8' : '#64748b' },
      splitLine: { lineStyle: { color: dark ? '#1e293b' : '#f1f5f9' } },
    },
    yAxis: {
      type: 'category',
      data: topFroms.map((f) => f.name),
      axisLabel: { color: dark ? '#cbd5e1' : '#334155', fontSize: 10 },
      axisLine: { lineStyle: { color: dark ? '#334155' : '#cbd5e1' } },
    },
    series,
  });
  chart.resize();
  return chart;
};

export const showTrapLog3DChart = (dom: HTMLElement | string, logs: any[]): echarts.ECharts | undefined => {
  const res = initThemedChart(dom);
  if (!res) return undefined;
  const { chart, dark } = res;

  const fromSet = new Set<string>();
  const typeSet = new Set<string>();
  const data: any[] = [];
  for (const l of (logs || []).slice(0, 15000)) {
    const from = String(l.src ?? l.FromAddress ?? '-');
    const typ = String(l.trapType ?? l.TrapType ?? '-');
    const ms = toEpochMs(l.time ?? l.Time ?? 0);
    if (!ms) continue;
    fromSet.add(from);
    typeSet.add(typ);
    data.push([from, ms, typ, getTrapLevelCode(typ)]);
  }

  const axisColor = dark ? '#cbd5e1' : '#475569';
  chart.setOption({
    backgroundColor: 'transparent',
    tooltip: {},
    visualMap: {
      show: false,
      min: 0,
      max: 3,
      dimension: 3,
      inRange: { color: ['#ef4444', '#eab308', '#10b981', '#06b6d4'] },
    },
    xAxis3D: {
      type: 'category',
      name: 'From',
      data: Array.from(fromSet),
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
      type: 'category',
      name: 'TrapType',
      data: Array.from(typeSet),
      nameTextStyle: { color: axisColor, fontSize: 11 },
      axisLabel: { color: axisColor, fontSize: 9 },
      axisLine: { lineStyle: { color: axisColor } },
    },
    grid3D: {
      axisLine: { lineStyle: { color: axisColor } },
      viewControl: { projection: 'orthographic' },
    },
    series: [
      {
        type: 'scatter3D',
        symbolSize: 6,
        dimensions: ['From', 'Time', 'TrapType', 'Level'],
        data,
      },
    ],
  });
  chart.resize();
  return chart;
};
