import * as echarts from 'echarts';
import 'echarts-gl';
import { locale } from 'svelte-i18n';
import { get } from 'svelte/store';
import { doFFT } from './fft';
import { initThemedChart, toEpochMs } from './utils';

const getIsJa = () => (get(locale) || 'ja').startsWith('ja');

const getLevelCode = (l: string): number => {
  switch ((l || '').toLowerCase()) {
    case 'high':
      return 0;
    case 'low':
      return 1;
    case 'warn':
      return 2;
    case 'debug':
      return 4;
    default:
      return 3;
  }
};

export interface SyslogSummaryItem {
  pattern: string;
  count: number;
  sample: string;
}

export const getSyslogSummary = (logs: any[]): SyslogSummaryItem[] => {
  const m = new Map<string, { pattern: string; count: number; sample: string }>();
  for (const l of logs || []) {
    const msg = String(l.message ?? l.Message ?? l.log ?? '');
    // Normalize numbers, IPv4, hex/UUID tokens into placeholders
    const pattern = msg
      .replace(/\b\d{1,3}(?:\.\d{1,3}){3}\b/g, '<IP>')
      .replace(/\b[0-9a-fA-F]{2}(?::[0-9a-fA-F]{2}){5}\b/g, '<MAC>')
      .replace(/\b0x[0-9a-fA-F]+\b/g, '<HEX>')
      .replace(/\b\d+\b/g, '<NUM>');
    const existing = m.get(pattern);
    if (existing) {
      existing.count++;
    } else {
      m.set(pattern, { pattern, count: 1, sample: msg });
    }
  }
  return Array.from(m.values()).sort((a, b) => b.count - a.count);
};

export const showSyslogLevelChart = (dom: HTMLElement | string, logs: any[]): echarts.ECharts | undefined => {
  const res = initThemedChart(dom);
  if (!res) return undefined;
  const { chart, dark } = res;
  const isJa = getIsJa();

  const counts = { high: 0, low: 0, warn: 0, info: 0, debug: 0 };
  for (const l of logs || []) {
    const lv = String(l.level ?? l.Level ?? 'info').toLowerCase();
    if (lv in counts) {
      (counts as any)[lv]++;
    } else {
      counts.info++;
    }
  }

  const pieData = [
    { name: isJa ? '重度 (High)' : 'High', value: counts.high, itemStyle: { color: '#ef4444' } },
    { name: isJa ? '軽度 (Low)' : 'Low', value: counts.low, itemStyle: { color: '#f87171' } },
    { name: isJa ? '警告 (Warn)' : 'Warn', value: counts.warn, itemStyle: { color: '#eab308' } },
    { name: isJa ? '情報 (Info)' : 'Info', value: counts.info, itemStyle: { color: '#06b6d4' } },
    { name: 'Debug', value: counts.debug, itemStyle: { color: '#64748b' } },
  ].filter((d) => d.value > 0);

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
      right: 16,
      top: 'center',
      textStyle: { color: dark ? '#cbd5e1' : '#334155', fontSize: 11 },
    },
    series: [
      {
        type: 'pie',
        radius: ['42%', '70%'],
        center: ['40%', '50%'],
        itemStyle: { borderRadius: 6, borderColor: dark ? '#0b1329' : '#ffffff', borderWidth: 2 },
        label: { show: false },
        emphasis: { label: { show: true, fontSize: 13, fontWeight: 'bold' } },
        data: pieData,
      },
    ],
  });
  chart.resize();
  return chart;
};

export const showSyslogHostChart = (dom: HTMLElement | string, logs: any[]): echarts.ECharts | undefined => {
  const res = initThemedChart(dom);
  if (!res) return undefined;
  const { chart, dark } = res;
  const isJa = getIsJa();

  const map = new Map<string, { name: string; total: number; high: number; low: number; warn: number; other: number }>();
  for (const l of logs || []) {
    const host = String(l.host ?? l.Host ?? l.src ?? '-');
    const lv = String(l.level ?? l.Level ?? 'info').toLowerCase();
    let e = map.get(host);
    if (!e) {
      e = { name: host, total: 0, high: 0, low: 0, warn: 0, other: 0 };
      map.set(host, e);
    }
    e.total++;
    if (lv === 'high') e.high++;
    else if (lv === 'low') e.low++;
    else if (lv === 'warn') e.warn++;
    else e.other++;
  }

  const top = Array.from(map.values())
    .sort((a, b) => b.total - a.total)
    .slice(0, 25)
    .reverse();

  const lblHigh = isJa ? '重度' : 'High';
  const lblLow = isJa ? '軽度' : 'Low';
  const lblWarn = isJa ? '警告' : 'Warn';
  const lblOther = isJa ? 'その他' : 'Other';

  chart.setOption({
    backgroundColor: 'transparent',
    color: ['#ef4444', '#f87171', '#eab308', '#06b6d4'],
    legend: {
      top: 6,
      textStyle: { fontSize: 11, color: dark ? '#cbd5e1' : '#334155' },
      data: [lblHigh, lblLow, lblWarn, lblOther],
    },
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      backgroundColor: dark ? '#0f172a' : '#ffffff',
      borderColor: dark ? '#334155' : '#cbd5e1',
      textStyle: { color: dark ? '#f8fafc' : '#1e293b' },
    },
    grid: { left: 130, right: 24, top: 36, bottom: 28 },
    xAxis: {
      type: 'value',
      axisLabel: { color: dark ? '#94a3b8' : '#64748b' },
      splitLine: { lineStyle: { color: dark ? '#1e293b' : '#f1f5f9' } },
    },
    yAxis: {
      type: 'category',
      data: top.map((x) => x.name),
      axisLabel: { color: dark ? '#cbd5e1' : '#334155', fontSize: 10 },
      axisLine: { lineStyle: { color: dark ? '#334155' : '#cbd5e1' } },
    },
    series: [
      { name: lblHigh, type: 'bar', stack: 'total', data: top.map((x) => x.high) },
      { name: lblLow, type: 'bar', stack: 'total', data: top.map((x) => x.low) },
      { name: lblWarn, type: 'bar', stack: 'total', data: top.map((x) => x.warn) },
      { name: lblOther, type: 'bar', stack: 'total', data: top.map((x) => x.other) },
    ],
  });
  chart.resize();
  return chart;
};

export const showSyslogSummaryChart = (dom: HTMLElement | string, list: SyslogSummaryItem[]): echarts.ECharts | undefined => {
  const res = initThemedChart(dom);
  if (!res) return undefined;
  const { chart, dark } = res;
  const isJa = getIsJa();

  const top = [...(list || [])].slice(0, 15).reverse();
  chart.setOption({
    backgroundColor: 'transparent',
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      backgroundColor: dark ? '#0f172a' : '#ffffff',
      borderColor: dark ? '#334155' : '#cbd5e1',
      textStyle: { color: dark ? '#f8fafc' : '#1e293b' },
    },
    grid: { left: 220, right: 24, top: 16, bottom: 28 },
    xAxis: {
      type: 'value',
      name: isJa ? '件数' : 'Count',
      nameTextStyle: { color: dark ? '#94a3b8' : '#64748b', fontSize: 10 },
      axisLabel: { color: dark ? '#94a3b8' : '#64748b' },
      splitLine: { lineStyle: { color: dark ? '#1e293b' : '#f1f5f9' } },
    },
    yAxis: {
      type: 'category',
      data: top.map((s) => (s.pattern.length > 42 ? s.pattern.slice(0, 42) + '...' : s.pattern)),
      axisLabel: { color: dark ? '#cbd5e1' : '#334155', fontSize: 10 },
      axisLine: { lineStyle: { color: dark ? '#334155' : '#cbd5e1' } },
    },
    series: [
      {
        name: isJa ? '件数' : 'Count',
        type: 'bar',
        data: top.map((s) => s.count),
        color: '#06b6d4',
        itemStyle: { borderRadius: [0, 4, 4, 0] },
      },
    ],
  });
  chart.resize();
  return chart;
};

export const showSyslogHost3DChart = (dom: HTMLElement | string, logs: any[]): echarts.ECharts | undefined => {
  const res = initThemedChart(dom);
  if (!res) return undefined;
  const { chart, dark } = res;

  const hostsSet = new Set<string>();
  const data: any[] = [];
  const slice = (logs || []).slice(0, 15000);
  for (const l of slice) {
    const host = String(l.host ?? l.Host ?? l.src ?? '-');
    hostsSet.add(host);
    const ms = toEpochMs(l.time ?? l.Time ?? 0);
    if (!ms) continue;
    const raw = l.raw || l;
    let pri = 14;
    if (typeof raw.severity === 'number' && typeof raw.facility === 'number') {
      pri = raw.severity + raw.facility * 8;
    } else if (typeof raw.Severity === 'number' && typeof raw.Facility === 'number') {
      pri = raw.Severity + raw.Facility * 8;
    }
    const levelCode = getLevelCode(String(l.level ?? l.Level ?? 'info'));
    data.push([host, ms, pri, levelCode]);
  }

  const axisColor = dark ? '#cbd5e1' : '#475569';
  chart.setOption({
    backgroundColor: 'transparent',
    tooltip: {},
    visualMap: {
      show: false,
      min: 0,
      max: 4,
      dimension: 3,
      inRange: { color: ['#ef4444', '#f87171', '#eab308', '#06b6d4', '#64748b'] },
    },
    xAxis3D: {
      type: 'category',
      name: 'Host',
      data: Array.from(hostsSet),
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
      name: 'Priority',
      nameTextStyle: { color: axisColor, fontSize: 11 },
      axisLabel: { color: axisColor, fontSize: 9 },
      axisLine: { lineStyle: { color: axisColor } },
    },
    grid3D: {
      axisLine: { lineStyle: { color: axisColor } },
      axisPointer: { lineStyle: { color: axisColor } },
      viewControl: { projection: 'orthographic' },
    },
    series: [
      {
        type: 'scatter3D',
        symbolSize: 5,
        dimensions: ['Host', 'Time', 'Priority', 'Level'],
        data,
      },
    ],
  });
  chart.resize();
  return chart;
};

export const showSyslogFFT3DChart = (dom: HTMLElement | string, logs: any[]): echarts.ECharts | undefined => {
  const res = initThemedChart(dom);
  if (!res) return undefined;
  const { chart, dark } = res;
  const isJa = getIsJa();

  const sorted = [...(logs || [])]
    .map((l) => ({ host: String(l.host ?? l.Host ?? l.src ?? '-'), ms: toEpochMs(l.time ?? l.Time ?? 0) }))
    .filter((x) => x.ms > 0)
    .sort((a, b) => a.ms - b.ms);

  if (sorted.length < 16) {
    chart.setOption({
      backgroundColor: 'transparent',
      title: {
        text: isJa ? 'FFT解析には16件以上のログが必要です' : 'At least 16 logs are required for FFT analysis',
        left: 'center',
        top: 'center',
        textStyle: { color: dark ? '#94a3b8' : '#64748b', fontSize: 13 },
      },
    });
    return chart;
  }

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

  // Top 10 hosts + Total
  const hostCounts = new Map<string, number>();
  for (const x of sorted) {
    hostCounts.set(x.host, (hostCounts.get(x.host) || 0) + 1);
  }
  const topHosts = ['Total', ...Array.from(hostCounts.entries()).sort((a, b) => b[1] - a[1]).slice(0, 10).map((e) => e[0])];

  const signals = new Map<string, number[]>();
  for (const h of topHosts) {
    signals.set(h, new Array(bucketLen).fill(0));
  }
  for (const x of sorted) {
    const idx = Math.min(bucketLen - 1, Math.max(0, Math.floor(x.ms / (sampleSec * 1000)) - startBucket));
    signals.get('Total')![idx]++;
    if (signals.has(x.host)) {
      signals.get(x.host)![idx]++;
    }
  }

  const data3d: any[] = [];
  let maxMag = 1;
  const sampleRate = 1 / sampleSec;
  for (const h of topHosts) {
    const fftRes = doFFT(signals.get(h)!, sampleRate);
    for (const item of fftRes) {
      if (item.frequency <= 0) continue;
      if (item.magnitude > maxMag) maxMag = item.magnitude;
      data3d.push([h, item.frequency, item.magnitude]);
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
      name: 'Host',
      data: topHosts,
      nameTextStyle: { color: axisColor, fontSize: 11 },
      axisLabel: { color: axisColor, fontSize: 9 },
      axisLine: { lineStyle: { color: axisColor } },
    },
    yAxis3D: {
      type: 'value',
      name: 'Frequency (Hz)',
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
    series: [
      {
        type: 'scatter3D',
        symbolSize: 5,
        dimensions: ['Host', 'Frequency', 'Magnitude'],
        data: data3d,
      },
    ],
  });
  chart.resize();
  return chart;
};

export const showSyslogAnomalyChart = (dom: HTMLElement | string, anomalyLogs: any[]): echarts.ECharts | undefined => {
  const res = initThemedChart(dom);
  if (!res) return undefined;
  const { chart, dark } = res;
  const isJa = getIsJa();

  const data = (anomalyLogs || []).map((l: any) => {
    const ms = toEpochMs(l.Time ?? l.time ?? 0);
    const msg = String(l.Message ?? '');
    return [ms, l.Score, l.Host || '-', l.Tag || '-', msg.length > 80 ? msg.slice(0, 80) + '...' : msg];
  });

  chart.setOption({
    backgroundColor: 'transparent',
    tooltip: {
      trigger: 'item',
      backgroundColor: dark ? '#0f172a' : '#ffffff',
      borderColor: dark ? '#334155' : '#cbd5e1',
      textStyle: { color: dark ? '#f8fafc' : '#1e293b' },
      formatter: (p: any) => {
        const v = p.value;
        return `<div style="font-size:12px;"><b>Time:</b> ${new Date(v[0]).toLocaleString()}<br/><b>Score:</b> ${v[1]}<br/><b>Host:</b> ${v[2]}<br/><b>Tag:</b> ${v[3]}<br/><b>Message:</b> ${v[4]}</div>`;
      },
    },
    grid: { left: 55, right: 24, top: 48, bottom: 32 },
    xAxis: {
      type: 'time',
      axisLabel: { color: dark ? '#94a3b8' : '#64748b', fontSize: 10 },
      axisLine: { lineStyle: { color: dark ? '#334155' : '#cbd5e1' } },
    },
    yAxis: {
      type: 'value',
      name: isJa ? '異常スコア' : 'Score',
      nameTextStyle: { color: dark ? '#94a3b8' : '#64748b', fontSize: 10 },
      axisLabel: { color: dark ? '#94a3b8' : '#64748b' },
      splitLine: { lineStyle: { color: dark ? '#1e293b' : '#f1f5f9' } },
    },
    visualMap: {
      min: 40,
      max: 80,
      dimension: 1,
      orient: 'horizontal',
      right: 16,
      top: 4,
      text: [isJa ? '高' : 'High', isJa ? '正常' : 'Normal'],
      textStyle: { color: dark ? '#94a3b8' : '#64748b', fontSize: 10 },
      inRange: { color: ['#3b82f6', '#eab308', '#ef4444'], symbolSize: [6, 13] },
    },
    series: [
      {
        name: 'Anomaly Score',
        type: 'scatter',
        data,
        markLine: {
          silent: true,
          lineStyle: { color: '#f59e0b', type: 'dashed' },
          data: [
            { yAxis: 60, name: 'Warn (60)' },
            { yAxis: 70, lineStyle: { color: '#ef4444' }, name: 'Critical (70)' },
          ],
        },
      },
    ],
  });
  chart.resize();
  return chart;
};
