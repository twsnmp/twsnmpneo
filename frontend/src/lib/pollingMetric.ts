export interface ResolvedPollingMetric {
  key: string;
  value: number;
  unit: 'ms' | '%' | 'bps' | 'days' | 'count' | '';
}

type PollingLike = {
  type?: string;
  Type?: string;
  mode?: string;
  Mode?: string;
  last_val?: number;
  LastVal?: number;
  result?: Record<string, unknown>;
  Result?: Record<string, unknown>;
};

const RTT_KEYS = new Set(['rtt', 'offset']);
const PCT_KEYS = new Set(['cpu', 'mem', 'disk', 'disk_used_percent', 'loss', 'rate']);
const BPS_KEYS = new Set(['bps', 'obps', 'speed']);
const DAY_KEYS = new Set(['days', 'cert_days', 'remainingDays']);
const COUNT_KEYS = new Set([
  'count',
  'threatCount',
  'alertCount',
  'compCount',
  'fimCount',
  'scaCount',
  'resourceCount',
  'heartbeatCount',
  'blocked',
  'models',
  'ads_blocked_today',
  'high',
  'critical',
  'itemCount',
]);

const GENERIC_FALLBACK_KEYS = ['val', 'value', 'count', 'bps', 'cpu', 'rtt'];

function toFiniteNumber(v: unknown): number | undefined {
  if (typeof v === 'number' && Number.isFinite(v)) {
    return v;
  }
  if (typeof v === 'string' && v.trim() !== '') {
    const n = Number(v);
    if (Number.isFinite(n)) return n;
  }
  return undefined;
}

function unitForKey(key: string): ResolvedPollingMetric['unit'] {
  if (RTT_KEYS.has(key) || key === 'rtt_ms') return 'ms';
  if (PCT_KEYS.has(key)) return '%';
  if (BPS_KEYS.has(key)) return 'bps';
  if (DAY_KEYS.has(key)) return 'days';
  if (COUNT_KEYS.has(key)) return 'count';
  return '';
}

function normalizeValueForKey(key: string, num: number): number {
  if (RTT_KEYS.has(key)) {
    // Backend stores rtt/offset in nanoseconds; convert to milliseconds when large.
    return Math.abs(num) > 1000 ? num / 1_000_000 : num;
  }
  return num;
}

function getCandidateKeys(type: string, mode: string): string[] {
  switch (type) {
    case 'syslog':
      if (mode === 'twagent') return ['threatCount', 'count'];
      return ['count'];
    case 'trap':
    case 'snmptrap':
      if (mode === 'twagent') return ['threatCount', 'count'];
      return ['count'];
    case 'arplog':
      return ['count'];
    case 'netflow':
      return ['bps', 'count'];
    case 'waf':
      if (mode === 'log' || mode === 'count') return ['count', 'blocked', 'rtt'];
      return ['count', 'blocked', 'rtt'];
    case 'ping':
      return ['rtt'];
    case 'tcp':
    case 'tls':
      if (mode === 'expire') return ['days', 'cert_days', 'remainingDays', 'rtt'];
      return ['rtt'];
    case 'http':
    case 'https':
      if (mode === 'llm') return ['models', 'rtt_ms', 'rtt'];
      if (mode === 'status') return ['code', 'rtt'];
      return ['rtt'];
    case 'dns':
    case 'stun':
    case 'radius':
    case 'lxi':
    case 'email':
      return ['rtt'];
    case 'ntp':
      return ['offset', 'rtt'];
    case 'snmp':
      if (mode === 'traffic' || mode === 'if') return ['bps', 'obps', 'rtt'];
      return ['val', 'value', 'count', 'bps', 'rtt'];
    case 'monitor':
      return ['cpu', 'mem', 'load', 'rtt'];
    case 'mqtt':
      return ['threatCount', 'alertCount', 'cpu', 'bps', 'count', 'val', 'value', 'rtt'];
    case 'otel':
      return ['val', 'value', 'count', 'rtt'];
    case 'env':
      return ['max_scale', 'val', 'value', 'count', 'rtt'];
    case 'pihole':
      return ['ads_blocked_today', 'count', 'rtt'];
    case 'twsnmp':
    case 'twlogeye':
      return ['count', 'high', 'rtt'];
    case 'gnmi':
    case 'cmd':
    case 'command':
    case 'ssh':
      return ['val', 'value', 'count', 'rtt'];
    default:
      return GENERIC_FALLBACK_KEYS;
  }
}

function pickMetric(result: Record<string, unknown>, keys: string[]): ResolvedPollingMetric | undefined {
  for (const key of keys) {
    if (result[key] === undefined || result[key] === null) continue;
    const rawNum = toFiniteNumber(result[key]);
    if (rawNum === undefined) continue;
    return {
      key,
      value: normalizeValueForKey(key, rawNum),
      unit: unitForKey(key),
    };
  }
  return undefined;
}

/**
 * Resolves the most meaningful numeric metric from a polling entry's result
 * based on its type and mode.
 */
export function resolvePollingMetric(p: PollingLike | null | undefined): ResolvedPollingMetric | undefined {
  if (!p) return undefined;
  const result = (p.result || p.Result) as Record<string, unknown> | undefined;
  if (!result || typeof result !== 'object') return undefined;

  const type = String(p.type || p.Type || '').toLowerCase().trim();
  const mode = String(p.mode || p.Mode || '').toLowerCase().trim();

  const preferred = pickMetric(result, getCandidateKeys(type, mode));
  if (preferred) return preferred;
  return pickMetric(result, GENERIC_FALLBACK_KEYS);
}

/**
 * Resolves the numeric `last_val` for sorting and storage on normalized PollingEnt objects.
 */
export function resolvePollingLastVal(p: PollingLike | null | undefined): number | undefined {
  if (!p) return undefined;
  if (p.last_val !== undefined && p.last_val !== null) {
    const n = toFiniteNumber(p.last_val);
    if (n !== undefined) return n;
  }
  if (p.LastVal !== undefined && p.LastVal !== null) {
    const n = toFiniteNumber(p.LastVal);
    if (n !== undefined) return n;
  }
  return resolvePollingMetric(p)?.value;
}

function formatNumber(n: number, maxDecimals = 2): string {
  if (!Number.isFinite(n)) return '-';
  if (Number.isInteger(n)) return String(n);
  const fixed = n.toFixed(maxDecimals);
  return fixed.replace(/\.?0+$/, '');
}

function formatBps(bps: number): string {
  const abs = Math.abs(bps);
  if (abs >= 1e9) return `${formatNumber(bps / 1e9, 2)} Gbps`;
  if (abs >= 1e6) return `${formatNumber(bps / 1e6, 2)} Mbps`;
  if (abs >= 1e3) return `${formatNumber(bps / 1e3, 2)} kbps`;
  return `${formatNumber(bps, 0)} bps`;
}

/**
 * Formats the polling's latest value for display with appropriate precision and unit.
 */
export function formatPollingLastVal(p: PollingLike | null | undefined): string {
  if (!p) return '-';
  const metric = resolvePollingMetric(p);
  if (metric) {
    switch (metric.unit) {
      case 'ms':
        return `${metric.value.toFixed(2)} ms`;
      case '%':
        return `${formatNumber(metric.value, 1)}%`;
      case 'bps':
        return formatBps(metric.value);
      case 'days':
        return `${formatNumber(metric.value, 0)} d`;
      case 'count':
        return formatNumber(metric.value, 0);
      default:
        return formatNumber(metric.value, 2);
    }
  }
  const fallback = resolvePollingLastVal(p);
  if (fallback === undefined) return '-';
  return formatNumber(fallback, 2);
}
