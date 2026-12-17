import * as echarts from 'echarts';
import { initThemedChart, toEpochMs } from './utils';

export interface SFlowCounterGroups {
  ifCounters: Map<string, any[]>;
  cpuCounters: Map<string, any[]>;
  memCounters: Map<string, any[]>;
  diskCounters: Map<string, any[]>;
  netCounters: Map<string, any[]>;
}

const parseCounterPayload = (raw: any): any => {
  if (!raw) return null;
  if (typeof raw === 'object') return raw;
  if (typeof raw === 'string') {
    try {
      return JSON.parse(raw);
    } catch {
      return null;
    }
  }
  return null;
};

export const parseSFlowCounterGroups = (logs: any[]): SFlowCounterGroups => {
  const ifCounters = new Map<string, any[]>();
  const cpuCounters = new Map<string, any[]>();
  const memCounters = new Map<string, any[]>();
  const diskCounters = new Map<string, any[]>();
  const netCounters = new Map<string, any[]>();

  for (const item of logs || []) {
    const ms = toEpochMs(item.time ?? item.Time ?? 0);
    const remote = String(item.remote ?? item.Remote ?? item.src ?? '-');
    const cType = String(item.counterType ?? item.type ?? item.Type ?? '');
    const d = parseCounterPayload(item.counterData ?? item.Data);
    if (!d || typeof d !== 'object') continue;
    const rec = { ...d, _ms: ms };

    switch (cType) {
      case 'GenericInterfaceCounter': {
        if (d.Index !== undefined && d.Index !== null) {
          const k = `${remote}:${d.Index}`;
          if (!ifCounters.has(k)) ifCounters.set(k, []);
          ifCounters.get(k)!.push(rec);
        }
        break;
      }
      case 'HostCPUCounter': {
        if (!cpuCounters.has(remote)) cpuCounters.set(remote, []);
        cpuCounters.get(remote)!.push(rec);
        break;
      }
      case 'HostMemoryCounter': {
        if (!memCounters.has(remote)) memCounters.set(remote, []);
        memCounters.get(remote)!.push(rec);
        break;
      }
      case 'HostDiskCounter': {
        if (!diskCounters.has(remote)) diskCounters.set(remote, []);
        diskCounters.get(remote)!.push(rec);
        break;
      }
      case 'HostNetCounter': {
        if (!netCounters.has(remote)) netCounters.set(remote, []);
        netCounters.get(remote)!.push(rec);
        break;
      }
    }
  }

  return { ifCounters, cpuCounters, memCounters, diskCounters, netCounters };
};

export const showSFlowIFCounterChart = (
  dom: HTMLElement | string,
  arr: any[],
  mode: 'bps' | 'pps'
): echarts.ECharts | undefined => {
  const res = initThemedChart(dom);
  if (!res) return undefined;
  const { chart, dark } = res;

  const sorted = [...(arr || [])].sort((a, b) => a._ms - b._ms);
  const rxData: [number, number][] = [];
  const txData: [number, number][] = [];

  for (let i = 1; i < sorted.length; i++) {
    const dt = (sorted[i]._ms - sorted[i - 1]._ms) / 1000;
    if (dt <= 0) continue;
    const t = sorted[i]._ms;
    if (mode === 'bps') {
      const rx = ((sorted[i].InOctets || 0) - (sorted[i - 1].InOctets || 0)) * 8 / dt;
      const tx = ((sorted[i].OutOctets || 0) - (sorted[i - 1].OutOctets || 0)) * 8 / dt;
      if (rx >= 0) rxData.push([t, Math.round(rx)]);
      if (tx >= 0) txData.push([t, Math.round(tx)]);
    } else {
      const rx = ((sorted[i].InUcastPkts || 0) - (sorted[i - 1].InUcastPkts || 0)) / dt;
      const tx = ((sorted[i].OutUcastPkts || 0) - (sorted[i - 1].OutUcastPkts || 0)) / dt;
      if (rx >= 0) rxData.push([t, Math.round(rx)]);
      if (tx >= 0) txData.push([t, Math.round(tx)]);
    }
  }

  chart.setOption({
    backgroundColor: 'transparent',
    tooltip: { trigger: 'axis', backgroundColor: dark ? '#0f172a' : '#ffffff', textStyle: { color: dark ? '#f8fafc' : '#1e293b' } },
    legend: { top: 4, textStyle: { color: dark ? '#cbd5e1' : '#334155', fontSize: 11 }, data: ['Rx', 'Tx'] },
    grid: { left: 70, right: 20, top: 36, bottom: 30 },
    xAxis: { type: 'time', axisLabel: { color: dark ? '#94a3b8' : '#64748b', fontSize: 10 } },
    yAxis: {
      type: 'value',
      name: mode === 'bps' ? 'bps' : 'pps',
      nameTextStyle: { color: dark ? '#94a3b8' : '#64748b', fontSize: 10 },
      axisLabel: { color: dark ? '#94a3b8' : '#64748b' },
      splitLine: { lineStyle: { color: dark ? '#1e293b' : '#f1f5f9' } },
    },
    series: [
      { name: 'Rx', type: 'line', showSymbol: false, data: rxData, color: '#06b6d4' },
      { name: 'Tx', type: 'line', showSymbol: false, data: txData, color: '#10b981' },
    ],
  });
  chart.resize();
  return chart;
};

export const showSFlowCpuCounterChart = (dom: HTMLElement | string, arr: any[]): echarts.ECharts | undefined => {
  const res = initThemedChart(dom);
  if (!res) return undefined;
  const { chart, dark } = res;

  const sorted = [...(arr || [])].sort((a, b) => a._ms - b._ms);
  const sysData: [number, number][] = [];
  const userData: [number, number][] = [];
  const ioData: [number, number][] = [];

  for (let i = 1; i < sorted.length; i++) {
    const sys = (sorted[i].CPUSys || 0) - (sorted[i - 1].CPUSys || 0);
    const user = (sorted[i].CPUUser || 0) - (sorted[i - 1].CPUUser || 0);
    const io = (sorted[i].CPUWio || 0) - (sorted[i - 1].CPUWio || 0);
    const idle = (sorted[i].CPUIdle || 0) - (sorted[i - 1].CPUIdle || 0);
    const total = sys + user + io + idle;
    if (total <= 0) continue;
    const t = sorted[i]._ms;
    sysData.push([t, Math.round((sys * 1000) / total) / 10]);
    userData.push([t, Math.round((user * 1000) / total) / 10]);
    ioData.push([t, Math.round((io * 1000) / total) / 10]);
  }

  chart.setOption({
    backgroundColor: 'transparent',
    tooltip: { trigger: 'axis', backgroundColor: dark ? '#0f172a' : '#ffffff', textStyle: { color: dark ? '#f8fafc' : '#1e293b' } },
    legend: { top: 4, textStyle: { color: dark ? '#cbd5e1' : '#334155', fontSize: 11 }, data: ['User', 'Sys', 'IOWait'] },
    grid: { left: 55, right: 20, top: 36, bottom: 30 },
    xAxis: { type: 'time', axisLabel: { color: dark ? '#94a3b8' : '#64748b', fontSize: 10 } },
    yAxis: {
      type: 'value',
      name: '%',
      max: 100,
      axisLabel: { color: dark ? '#94a3b8' : '#64748b' },
      splitLine: { lineStyle: { color: dark ? '#1e293b' : '#f1f5f9' } },
    },
    series: [
      { name: 'User', type: 'line', stack: 'cpu', areaStyle: {}, showSymbol: false, data: userData, color: '#06b6d4' },
      { name: 'Sys', type: 'line', stack: 'cpu', areaStyle: {}, showSymbol: false, data: sysData, color: '#f59e0b' },
      { name: 'IOWait', type: 'line', stack: 'cpu', areaStyle: {}, showSymbol: false, data: ioData, color: '#ef4444' },
    ],
  });
  chart.resize();
  return chart;
};

export const showSFlowMemCounterChart = (dom: HTMLElement | string, arr: any[]): echarts.ECharts | undefined => {
  const res = initThemedChart(dom);
  if (!res) return undefined;
  const { chart, dark } = res;

  const sorted = [...(arr || [])].sort((a, b) => a._ms - b._ms);
  const usedData: [number, number][] = [];
  for (const m of sorted) {
    if (m.Total > 0) {
      const pct = ((m.Total - (m.Free || 0) - (m.Buffers || 0) - (m.Cached || 0)) * 100) / m.Total;
      usedData.push([m._ms, Math.round(pct * 10) / 10]);
    }
  }

  chart.setOption({
    backgroundColor: 'transparent',
    tooltip: { trigger: 'axis', backgroundColor: dark ? '#0f172a' : '#ffffff', textStyle: { color: dark ? '#f8fafc' : '#1e293b' } },
    grid: { left: 55, right: 20, top: 24, bottom: 30 },
    xAxis: { type: 'time', axisLabel: { color: dark ? '#94a3b8' : '#64748b', fontSize: 10 } },
    yAxis: {
      type: 'value',
      name: '%',
      max: 100,
      axisLabel: { color: dark ? '#94a3b8' : '#64748b' },
      splitLine: { lineStyle: { color: dark ? '#1e293b' : '#f1f5f9' } },
    },
    series: [{ name: 'Used %', type: 'line', areaStyle: { opacity: 0.2 }, showSymbol: false, data: usedData, color: '#8b5cf6' }],
  });
  chart.resize();
  return chart;
};

export const showSFlowDiskCounterChart = (dom: HTMLElement | string, arr: any[]): echarts.ECharts | undefined => {
  const res = initThemedChart(dom);
  if (!res) return undefined;
  const { chart, dark } = res;

  const sorted = [...(arr || [])].sort((a, b) => a._ms - b._ms);
  const usedData: [number, number][] = [];
  for (const d of sorted) {
    if (d.Total > 0) {
      const pct = ((d.Total - (d.Free || 0)) * 100) / d.Total;
      usedData.push([d._ms, Math.round(pct * 10) / 10]);
    }
  }

  chart.setOption({
    backgroundColor: 'transparent',
    tooltip: { trigger: 'axis', backgroundColor: dark ? '#0f172a' : '#ffffff', textStyle: { color: dark ? '#f8fafc' : '#1e293b' } },
    grid: { left: 55, right: 20, top: 24, bottom: 30 },
    xAxis: { type: 'time', axisLabel: { color: dark ? '#94a3b8' : '#64748b', fontSize: 10 } },
    yAxis: {
      type: 'value',
      name: '%',
      max: 100,
      axisLabel: { color: dark ? '#94a3b8' : '#64748b' },
      splitLine: { lineStyle: { color: dark ? '#1e293b' : '#f1f5f9' } },
    },
    series: [{ name: 'Disk Used %', type: 'line', areaStyle: { opacity: 0.2 }, showSymbol: false, data: usedData, color: '#ec4899' }],
  });
  chart.resize();
  return chart;
};

export const showSFlowNetCounterChart = (dom: HTMLElement | string, arr: any[]): echarts.ECharts | undefined => {
  const res = initThemedChart(dom);
  if (!res) return undefined;
  const { chart, dark } = res;

  const sorted = [...(arr || [])].sort((a, b) => a._ms - b._ms);
  const inData: [number, number][] = [];
  const outData: [number, number][] = [];
  for (let i = 1; i < sorted.length; i++) {
    const dt = (sorted[i]._ms - sorted[i - 1]._ms) / 1000;
    if (dt <= 0) continue;
    const t = sorted[i]._ms;
    const rx = ((sorted[i].BytesIn || 0) - (sorted[i - 1].BytesIn || 0)) / dt;
    const tx = ((sorted[i].BytesOut || 0) - (sorted[i - 1].BytesOut || 0)) / dt;
    if (rx >= 0) inData.push([t, Math.round(rx)]);
    if (tx >= 0) outData.push([t, Math.round(tx)]);
  }

  chart.setOption({
    backgroundColor: 'transparent',
    tooltip: { trigger: 'axis', backgroundColor: dark ? '#0f172a' : '#ffffff', textStyle: { color: dark ? '#f8fafc' : '#1e293b' } },
    legend: { top: 4, textStyle: { color: dark ? '#cbd5e1' : '#334155', fontSize: 11 }, data: ['BytesIn/s', 'BytesOut/s'] },
    grid: { left: 70, right: 20, top: 36, bottom: 30 },
    xAxis: { type: 'time', axisLabel: { color: dark ? '#94a3b8' : '#64748b', fontSize: 10 } },
    yAxis: {
      type: 'value',
      name: 'Bytes/s',
      axisLabel: { color: dark ? '#94a3b8' : '#64748b' },
      splitLine: { lineStyle: { color: dark ? '#1e293b' : '#f1f5f9' } },
    },
    series: [
      { name: 'BytesIn/s', type: 'line', showSymbol: false, data: inData, color: '#06b6d4' },
      { name: 'BytesOut/s', type: 'line', showSymbol: false, data: outData, color: '#10b981' },
    ],
  });
  chart.resize();
  return chart;
};
