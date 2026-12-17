import * as echarts from 'echarts';

export const isDarkMode = (): boolean => {
  return typeof document !== 'undefined' && document.documentElement.classList.contains('dark');
};

export const initThemedChart = (dom: HTMLElement | string): { chart: echarts.ECharts; dark: boolean } | null => {
  const el = typeof dom === 'string' ? document.getElementById(dom) : dom;
  if (!el) return null;
  const existing = echarts.getInstanceByDom(el);
  if (existing) {
    existing.dispose();
  }
  const dark = isDarkMode();
  const chart = echarts.init(el, dark ? 'dark' : undefined);
  return { chart, dark };
};

export const toEpochMs = (rawTime: number): number => {
  if (!rawTime || rawTime <= 0) return 0;
  if (rawTime > 1e16) return Math.floor(rawTime / 1e6);
  if (rawTime > 1e13) return Math.floor(rawTime / 1e3);
  if (rawTime > 1e10) return rawTime;
  return rawTime * 1000;
};

export const toEpochSec = (rawTime: number): number => {
  const ms = toEpochMs(rawTime);
  return ms > 0 ? Math.floor(ms / 1000) : 0;
};

export const isPrivateIP = (ip: string): boolean => {
  if (!ip) return false;
  if (ip.startsWith('10.') || ip.startsWith('192.168.') || ip.startsWith('127.')) return true;
  if (ip.startsWith('172.')) {
    const parts = ip.split('.');
    const second = Number(parts[1]);
    if (second >= 16 && second <= 31) return true;
  }
  if (ip.startsWith('fc') || ip.startsWith('fd') || ip.startsWith('fe80:') || ip === '::1') return true;
  return false;
};

export const isV4Format = (ip: string): boolean => /^\d{1,3}(\.\d{1,3}){3}$/.test(ip || '');

export const isMACFormat = (s: string): boolean => /^([0-9a-fA-F]{2}[:-]){5}[0-9a-fA-F]{2}$/.test(s || '');

const servicePortMap: Record<string, string> = {
  '20/tcp': 'FTP-Data', '21/tcp': 'FTP', '22/tcp': 'SSH', '23/tcp': 'Telnet',
  '25/tcp': 'SMTP', '53/udp': 'DNS', '53/tcp': 'DNS', '67/udp': 'DHCP', '68/udp': 'DHCP',
  '80/tcp': 'HTTP', '110/tcp': 'POP3', '123/udp': 'NTP', '143/tcp': 'IMAP',
  '161/udp': 'SNMP', '162/udp': 'SNMP-Trap', '389/tcp': 'LDAP', '443/tcp': 'HTTPS',
  '443/udp': 'QUIC', '445/tcp': 'SMB', '465/tcp': 'SMTPS', '514/udp': 'Syslog',
  '587/tcp': 'Submission', '636/tcp': 'LDAPS', '993/tcp': 'IMAPS', '995/tcp': 'POP3S',
  '1433/tcp': 'MSSQL', '1883/tcp': 'MQTT', '3306/tcp': 'MySQL', '3389/tcp': 'RDP',
  '4317/tcp': 'OTel-gRPC', '4318/tcp': 'OTel-HTTP', '5432/tcp': 'PostgreSQL',
  '6379/tcp': 'Redis', '8080/tcp': 'HTTP-Alt', '8443/tcp': 'HTTPS-Alt', '8883/tcp': 'MQTTS',
};

export const getServiceName = (portProto: string): string => {
  const key = (portProto || '').toLowerCase();
  if (servicePortMap[key]) return `${servicePortMap[key]} (${portProto})`;
  const [portStr, proto] = key.split('/');
  const port = Number(portStr);
  if (!port || port <= 0) return 'Other';
  if (port < 1024) return `${port}/${proto || 'tcp'}`;
  return 'Other';
};

export const computeHistogramBins = (values: number[]): { label: string; min: number; max: number; count: number }[] => {
  if (!values || values.length === 0) return [];
  let min = Infinity;
  let max = -Infinity;
  for (const v of values) {
    if (v < min) min = v;
    if (v > max) max = v;
  }
  if (!Number.isFinite(min) || !Number.isFinite(max)) return [];
  const binCount = Math.max(5, Math.min(30, Math.ceil(Math.sqrt(values.length))));
  if (max === min) {
    return [{ label: min.toFixed(1), min, max, count: values.length }];
  }
  const width = (max - min) / binCount;
  const counts = new Array(binCount).fill(0);
  for (const v of values) {
    let idx = Math.floor((v - min) / width);
    if (idx >= binCount) idx = binCount - 1;
    if (idx < 0) idx = 0;
    counts[idx]++;
  }
  return counts.map((count, i) => {
    const bMin = min + i * width;
    const bMax = bMin + width;
    return {
      label: `${bMin < 10 ? bMin.toFixed(2) : Math.round(bMin)}-${bMax < 10 ? bMax.toFixed(2) : Math.round(bMax)}`,
      min: bMin,
      max: bMax,
      count,
    };
  });
};

export const setZoomCallback = (chart: any, cb: (st: number, et: number) => void, st?: number, lt?: number) => {
  if (!chart || !cb) return;
  chart.off('datazoom');
  chart.on('datazoom', (e: any) => {
    if (e.batch && e.batch.length > 0) {
      const b = e.batch[0];
      if (b.startValue !== undefined && b.endValue !== undefined) {
        cb(Math.floor(b.startValue * 1e6), Math.floor(b.endValue * 1e6));
      } else if (b.start === 0 && b.end === 100) {
        cb(0, 0);
      }
    } else if (e.start !== undefined && e.end !== undefined) {
      if (st && lt && lt > st) {
        const range = lt - st;
        cb(Math.floor(st + range * (e.start / 100)), Math.floor(st + range * (e.end / 100)));
      }
    }
  });
};
