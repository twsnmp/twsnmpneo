import * as echarts from 'echarts';
import 'echarts-gl';
import { locale } from 'svelte-i18n';
import { get } from 'svelte/store';
import { initThemedChart, toEpochMs } from './utils';

const getIsJa = () => (get(locale) || 'ja').startsWith('ja');

export const showArpLogIPChart = (dom: HTMLElement | string, logs: any[]): echarts.ECharts | undefined => {
  const res = initThemedChart(dom);
  if (!res) return undefined;
  const { chart, dark } = res;
  const isJa = getIsJa();

  const map = new Map<string, { ip: string; total: number; newLog: number; changeLog: number }>();
  for (const l of logs || []) {
    const ip = String(l.ip ?? l.IP ?? l.src ?? '-');
    const st = String(l.state ?? l.State ?? '');
    let e = map.get(ip);
    if (!e) {
      e = { ip, total: 0, newLog: 0, changeLog: 0 };
      map.set(ip, e);
    }
    e.total++;
    if (st === 'New') e.newLog++;
    else if (st === 'Change') e.changeLog++;
  }

  const top = Array.from(map.values())
    .sort((a, b) => b.changeLog - a.changeLog || b.total - a.total)
    .slice(0, 25)
    .reverse();

  const lblNew = isJa ? '新規 (New)' : 'New';
  const lblChange = isJa ? '変更 (Change)' : 'Change';

  chart.setOption({
    backgroundColor: 'transparent',
    color: ['#06b6d4', '#ef4444'],
    legend: {
      top: 6,
      textStyle: { fontSize: 11, color: dark ? '#cbd5e1' : '#334155' },
      data: [lblNew, lblChange],
    },
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      backgroundColor: dark ? '#0f172a' : '#ffffff',
      borderColor: dark ? '#334155' : '#cbd5e1',
      textStyle: { color: dark ? '#f8fafc' : '#1e293b' },
    },
    grid: { left: 120, right: 24, top: 36, bottom: 28 },
    xAxis: {
      type: 'value',
      axisLabel: { color: dark ? '#94a3b8' : '#64748b' },
      splitLine: { lineStyle: { color: dark ? '#1e293b' : '#f1f5f9' } },
    },
    yAxis: {
      type: 'category',
      data: top.map((x) => x.ip),
      axisLabel: { color: dark ? '#cbd5e1' : '#334155', fontSize: 10 },
      axisLine: { lineStyle: { color: dark ? '#334155' : '#cbd5e1' } },
    },
    series: [
      { name: lblNew, type: 'bar', stack: 'total', data: top.map((x) => x.newLog) },
      { name: lblChange, type: 'bar', stack: 'total', data: top.map((x) => x.changeLog) },
    ],
  });
  chart.resize();
  return chart;
};

export const showArpLogIP3DChart = (dom: HTMLElement | string, logs: any[]): echarts.ECharts | undefined => {
  const res = initThemedChart(dom);
  if (!res) return undefined;
  const { chart, dark } = res;

  const ipSet = new Set<string>();
  const data: any[] = [];
  for (const l of (logs || []).slice(0, 15000)) {
    const ip = String(l.ip ?? l.IP ?? l.src ?? '-');
    const st = String(l.state ?? l.State ?? 'New');
    const ms = toEpochMs(l.time ?? l.Time ?? 0);
    if (!ms) continue;
    ipSet.add(ip);
    data.push([ip, ms, st, st === 'Change' ? 1 : 0]);
  }

  const axisColor = dark ? '#cbd5e1' : '#475569';
  chart.setOption({
    backgroundColor: 'transparent',
    tooltip: {},
    visualMap: {
      show: false,
      min: 0,
      max: 1,
      dimension: 3,
      inRange: { color: ['#06b6d4', '#ef4444'] },
    },
    xAxis3D: {
      type: 'category',
      name: 'IP',
      data: Array.from(ipSet),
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
      name: 'State',
      data: ['New', 'Change'],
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
        dimensions: ['IP', 'Time', 'State', 'Level'],
        data,
      },
    ],
  });
  chart.resize();
  return chart;
};
