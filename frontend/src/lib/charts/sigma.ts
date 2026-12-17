import * as echarts from 'echarts';
import { locale } from 'svelte-i18n';
import { get } from 'svelte/store';
import { initThemedChart, toEpochMs } from './utils';

const getIsJa = () => (get(locale) || 'ja').startsWith('ja');

export interface SigmaChartStats {
  Critical?: number;
  High?: number;
  Medium?: number;
  Low?: number;
  Informational?: number;
}

export interface SigmaTagItem {
  Tag: string;
  Category: string;
  Count: number;
}

export interface SigmaTimelineItem {
  Time: number;
  Count: number;
  Critical: number;
  High: number;
  Medium: number;
  Low: number;
  Info: number;
}

export const showSigmaSeverityChart = (
  dom: HTMLElement | string,
  stats: SigmaChartStats | undefined
): echarts.ECharts | undefined => {
  const res = initThemedChart(dom);
  if (!res) return undefined;
  const { chart, dark } = res;
  const isJa = getIsJa();

  const data = [
    { name: 'Critical', value: stats?.Critical || 0, itemStyle: { color: '#cf222e' } },
    { name: 'High', value: stats?.High || 0, itemStyle: { color: '#f85149' } },
    { name: 'Medium', value: stats?.Medium || 0, itemStyle: { color: '#d29922' } },
    { name: 'Low', value: stats?.Low || 0, itemStyle: { color: '#58a6ff' } },
    { name: 'Info', value: stats?.Informational || 0, itemStyle: { color: '#8b949e' } },
  ].filter((d) => d.value > 0);

  chart.setOption({
    backgroundColor: 'transparent',
    title: {
      text: isJa ? '重大度別検知割合 (Severity)' : 'Detections by Severity',
      left: 'center',
      top: 4,
      textStyle: { fontSize: 12, color: dark ? '#cbd5e1' : '#334155' },
    },
    tooltip: {
      trigger: 'item',
      backgroundColor: dark ? '#0f172a' : '#ffffff',
      borderColor: dark ? '#334155' : '#cbd5e1',
      textStyle: { color: dark ? '#f8fafc' : '#1e293b' },
      formatter: '{b}: {c} ({d}%)',
    },
    legend: {
      orient: 'vertical',
      left: 16,
      top: 'center',
      textStyle: { color: dark ? '#cbd5e1' : '#334155', fontSize: 11 },
    },
    series: [
      {
        name: 'Severity',
        type: 'pie',
        radius: ['38%', '68%'],
        center: ['56%', '54%'],
        itemStyle: { borderRadius: 6, borderColor: dark ? '#0b1329' : '#ffffff', borderWidth: 2 },
        label: { show: true, formatter: '{b}: {c}', color: dark ? '#cbd5e1' : '#334155', fontSize: 11 },
        data: data.length > 0 ? data : [{ name: isJa ? '検知なし' : 'No Threat', value: 0 }],
      },
    ],
  });
  chart.resize();
  return chart;
};

export const showSigmaTagsChart = (
  dom: HTMLElement | string,
  list: SigmaTagItem[] | undefined
): echarts.ECharts | undefined => {
  const res = initThemedChart(dom);
  if (!res) return undefined;
  const { chart, dark } = res;
  const isJa = getIsJa();

  const topItems = [...(list || [])].slice(0, 15).reverse();
  const names = topItems.map((i) => i.Tag);
  const counts = topItems.map((i) => i.Count);

  chart.setOption({
    backgroundColor: 'transparent',
    title: {
      text: isJa ? '上位 MITRE ATT&CK / コンプライアンスタグ' : 'Top MITRE ATT&CK & Compliance Tags',
      left: 'center',
      top: 4,
      textStyle: { fontSize: 12, color: dark ? '#cbd5e1' : '#334155' },
    },
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      backgroundColor: dark ? '#0f172a' : '#ffffff',
      borderColor: dark ? '#334155' : '#cbd5e1',
      textStyle: { color: dark ? '#f8fafc' : '#1e293b' },
    },
    grid: { left: 190, right: 32, top: 38, bottom: 24 },
    xAxis: {
      type: 'value',
      axisLabel: { color: dark ? '#94a3b8' : '#64748b' },
      splitLine: { lineStyle: { color: dark ? '#1e293b' : '#f1f5f9' } },
    },
    yAxis: {
      type: 'category',
      data: names.length > 0 ? names : [isJa ? 'データなし' : 'No Data'],
      axisLabel: { color: dark ? '#cbd5e1' : '#334155', fontSize: 10 },
      axisLine: { lineStyle: { color: dark ? '#334155' : '#cbd5e1' } },
    },
    series: [
      {
        type: 'bar',
        data: counts.length > 0 ? counts : [0],
        itemStyle: {
          borderRadius: [0, 4, 4, 0],
          color: (params: any) => {
            const tag = (names[params.dataIndex] || '').toLowerCase();
            if (tag.startsWith('attack.')) return '#ef4444';
            if (tag.startsWith('pci') || tag.startsWith('nist') || tag.startsWith('gdpr') || tag.startsWith('cis') || tag.startsWith('compliance')) {
              return '#10b981';
            }
            return '#06b6d4';
          },
        },
        label: { show: true, position: 'right', color: dark ? '#cbd5e1' : '#334155', fontSize: 10 },
      },
    ],
  });
  chart.resize();
  return chart;
};

export const showSigmaTimelineChart = (
  dom: HTMLElement | string,
  timeline: SigmaTimelineItem[] | undefined
): echarts.ECharts | undefined => {
  const res = initThemedChart(dom);
  if (!res) return undefined;
  const { chart, dark } = res;
  const isJa = getIsJa();

  const times = (timeline || []).map((tp) => echarts.time.format(new Date(toEpochMs(tp.Time)), '{MM}/{dd} {HH}:{mm}', false));
  chart.setOption({
    backgroundColor: 'transparent',
    title: {
      text: isJa ? '脅威検知推移 (Timeline)' : 'Threat Detection Timeline',
      left: 'center',
      top: 4,
      textStyle: { fontSize: 12, color: dark ? '#cbd5e1' : '#334155' },
    },
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      backgroundColor: dark ? '#0f172a' : '#ffffff',
      borderColor: dark ? '#334155' : '#cbd5e1',
      textStyle: { color: dark ? '#f8fafc' : '#1e293b' },
    },
    legend: {
      top: 28,
      data: ['Critical', 'High', 'Medium', 'Low'],
      textStyle: { color: dark ? '#cbd5e1' : '#334155', fontSize: 11 },
    },
    grid: { left: 50, right: 24, top: 60, bottom: 28 },
    xAxis: {
      type: 'category',
      data: times,
      axisLabel: { color: dark ? '#94a3b8' : '#64748b', fontSize: 10 },
      axisLine: { lineStyle: { color: dark ? '#334155' : '#cbd5e1' } },
    },
    yAxis: {
      type: 'value',
      axisLabel: { color: dark ? '#94a3b8' : '#64748b' },
      splitLine: { lineStyle: { color: dark ? '#1e293b' : '#f1f5f9' } },
    },
    series: [
      { name: 'Critical', type: 'bar', stack: 's', data: (timeline || []).map((t) => t.Critical), color: '#cf222e' },
      { name: 'High', type: 'bar', stack: 's', data: (timeline || []).map((t) => t.High), color: '#f85149' },
      { name: 'Medium', type: 'bar', stack: 's', data: (timeline || []).map((t) => t.Medium), color: '#d29922' },
      { name: 'Low', type: 'bar', stack: 's', data: (timeline || []).map((t) => t.Low), color: '#58a6ff' },
    ],
  });
  chart.resize();
  return chart;
};
