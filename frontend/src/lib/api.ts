import { get } from 'svelte/store';
import { _, locale } from 'svelte-i18n';
import { normalizeIconValue } from './common';
import { resolvePollingLastVal } from './pollingMetric';

export interface NodeEnt {
  id: string;
  name: string;
  ip: string;
  mac?: string;
  icon?: string;
  image?: string;
  state: string; // normal, warn, low, high, error, unknown
  x: number;
  y: number;
  descr?: string;
  vendor?: string;
  snmp_mode?: string;
  community?: string;
  snmp_user?: string;
  snmp_password?: string;
  user?: string;
  password?: string;
  addr_mode?: string;
  snmp_port?: number;
  auto_ack?: boolean;
  url?: string;
  ssh_user?: string;
  ssh_password?: string;
  ssh_auth_mode?: string;
  credential_id?: string;
  public_key?: string;
  gnmi_port?: string;
  gnmi_encoding?: string;
  gnmi_user?: string;
  gnmi_password?: string;
  loc?: string;

  // Compatibility aliases matching Go backend
  ID?: string;
  Name?: string;
  IP?: string;
  MAC?: string;
  Vendor?: string;
  Icon?: string;
  Image?: string;
  State?: string;
  X?: number;
  Y?: number;
  Descr?: string;
  SnmpUser?: string;
  SnmpPassword?: string;
  GNMIPort?: string;
  GNMIEncoding?: string;
  GNMIUser?: string;
  GNMIPassword?: string;
  SnmpPort?: number;
  AutoAck?: boolean;
  URL?: string;
  SSHUser?: string;
  SSHPassword?: string;
  SSHAuthMode?: string;
  CredentialID?: string;
  PublicKey?: string;
  Loc?: string;
  manual_locked?: boolean;
  ManualLocked?: boolean;
}

export interface LineEnt {
  id: string;
  node_id1: string;
  node_id2: string;
  state: string;
  width: number;
  polling_id1?: string;
  polling_id2?: string;
  polling_id?: string;
  info?: string;
  polling_info?: string;
  bps?: number;
  port?: string;
  state1?: string;
  state2?: string;

  // Compatibility aliases
  ID?: string;
  NodeID1?: string;
  NodeID2?: string;
  PollingID1?: string;
  PollingID2?: string;
  PollingID?: string;
  State?: string;
  State1?: string;
  State2?: string;
  Width?: number;
  Info?: string;
  PollingInfo?: string;
  Bps?: number;
  flow_dir?: number;
  FlowDir?: number;
  Port?: string;
  layer?: string;
  Layer?: string;
  confidence_score?: number;
  ConfidenceScore?: number;
  origin?: string;
  Origin?: string;
  status?: string;
  Status?: string;
  manual_locked?: boolean;
  ManualLocked?: boolean;
  lag_members?: string[];
  LAGMembers?: string[];
  vlans?: number[];
  VLANs?: number[];
}

export interface EvidenceSummary {
  source: string;
  score: number;
  detail?: string;
  observed_at?: number;
}

export function formatLineDisplayInfo(l: LineEnt | null | undefined): string {
  if (!l) return '';
  const pInfo = l.polling_info || l.PollingInfo || '';
  const memo = l.info || l.Info || '';
  if (pInfo && memo) return `${pInfo} (${memo})`;
  return pInfo || memo;
}

export interface NeighborLineEnt extends LineEnt {
  Confidence?: string; // "strict" | "speculative"
  Reason?: string;     // "LLDP (Bidir)" | "CDP (Bidir)" | "OSPF" | "BGP" | "FDB" | "ARP" | "Subnet"
  Evidences?: EvidenceSummary[];
}

export interface CollectionDiagnostic {
  TargetID: string;
  TargetName: string;
  TargetIP: string;
  Protocol: string; // "snmp" | "gnmi" | "ssh" | "engine"
  Status: string;   // "ok" | "error" | "skipped"
  Message: string;
  DurationMs: number;
}

export interface CollectionProgressEvent {
  Phase: string; // "collect" | "infer" | "done"
  TargetID?: string;
  TargetName?: string;
  TargetIP?: string;
  Protocol?: string;
  Status?: string; // "running" | "ok" | "error" | "skipped"
  Message?: string;
  Current?: number;
  Total?: number;
  DurationMs?: number;
}

export interface FindNeighborNetworksAndLinesResp {
  Networks: NetworkEnt[];
  Lines: NeighborLineEnt[];
  Diagnostics?: CollectionDiagnostic[];
}

export interface PollingEnt {
  id: string;
  node_id: string;
  name: string;
  type: string; // ping, http, tcp, dns, ntp, snmp
  target?: string;
  mode?: string;
  params?: string;
  filter?: string;
  extractor?: string;
  script?: string;
  level?: string;
  poll_int?: number;
  timeout?: number;
  retry?: number;
  log_mode?: number;
  fail_action?: string;
  repair_action?: string;
  ai_mode?: string;
  vector_cols?: string;
  mqtt_url?: string;
  mqtt_topic?: string;
  mqtt_cols?: string;
  state: string;
  next_time?: number;
  last_time?: number;
  fail_time?: number;
  fail_tolerance?: number;
  repair_tolerance?: number;
  pending_state?: string;
  pending_since?: number;
  last_val?: number;
  result?: Record<string, unknown>;

  // Compatibility aliases
  ID?: string;
  NodeID?: string;
  Name?: string;
  Type?: string;
  Target?: string;
  Mode?: string;
  Params?: string;
  Filter?: string;
  Extractor?: string;
  Script?: string;
  Level?: string;
  PollInt?: number;
  Timeout?: number;
  Retry?: number;
  LogMode?: number;
  State?: string;
  NextTime?: number;
  LastTime?: number;
  FailTime?: number;
  FailTolerance?: number;
  RepairTolerance?: number;
  PendingState?: string;
  PendingSince?: number;
  Result?: Record<string, unknown>;
  FailAction?: string;
  RepairAction?: string;
  AIMode?: string;
  VectorCols?: string;
  MqttURL?: string;
  MqttTopic?: string;
  MqttCols?: string;
}

export interface PortEnt {
  id: string;
  name: string;
  x: number;
  y: number;
  state: string;
  polling?: string;
  index?: string;
  is_lag?: boolean;
  lag_members?: string[];

  ID?: string;
  Name?: string;
  X?: number;
  Y?: number;
  State?: string;
  Index?: string;
  IsLAG?: boolean;
  LAGMembers?: string[];
}

export interface NetworkEnt {
  id: string;
  name: string;
  ip: string;
  x: number;
  y: number;
  w: number;
  h: number;
  h_ports?: number;
  ports: PortEnt[];
  descr?: string;
  url?: string;
  snmp_mode?: string;
  community?: string;
  snmp_user?: string;
  snmp_password?: string;
  user?: string;
  password?: string;
  snmp_port?: number;
  ssh_user?: string;
  ssh_password?: string;
  ssh_auth_mode?: string;
  credential_id?: string;
  public_key?: string;
  gnmi_port?: string;
  gnmi_encoding?: string;
  gnmi_user?: string;
  gnmi_password?: string;
  unmanaged?: boolean;
  arp_watch?: boolean;
  lldp?: boolean;
  system_id?: string;
  error?: string;
  display_mode?: string;
  device_model_id?: string;
  image_width?: number;

  // Compatibility aliases
  ID?: string;
  Name?: string;
  IP?: string;
  X?: number;
  Y?: number;
  W?: number;
  H?: number;
  Ports?: PortEnt[];
  Descr?: string;
  URL?: string;
  SnmpMode?: string;
  Community?: string;
  SnmpUser?: string;
  SnmpPassword?: string;
  SSHUser?: string;
  SSHPassword?: string;
  SSHAuthMode?: string;
  CredentialID?: string;
  PublicKey?: string;
  GNMIPort?: string;
  GNMIEncoding?: string;
  GNMIUser?: string;
  GNMIPassword?: string;
  User?: string;
  Password?: string;
  SnmpPort?: number;
  Unmanaged?: boolean;
  DisplayMode?: string;
  DeviceModelID?: string;
  ImageWidth?: number;
  ArpWatch?: boolean;
  LLDP?: boolean;
  SystemID?: string;
  Error?: string;
}

export interface DrawItemEnt {
  id: string;
  type: number;
  x: number;
  y: number;
  w: number;
  h: number;
  text?: string;
  color?: string;
  size?: number;
  node_id?: string;
  polling_id?: string;
  path?: string;
  var_name?: string;
  format?: string;
  value?: number;
  scale?: number;
  values?: number[];
  cond?: number;
  formatted_text?: string;

  ID?: string;
  Type?: number;
  X?: number;
  Y?: number;
  W?: number;
  H?: number;
  Text?: string;
  Color?: string;
  Size?: number;
  NodeID?: string;
  PollingID?: string;
  Path?: string;
  VarName?: string;
  Format?: string;
  Value?: number;
  Scale?: number;
  Values?: number[];
  Cond?: number;
  FormattedText?: string;
}

export interface EventLogEnt {
  time: number;
  type: string;
  level: string; // info, warn, low, high, error
  node_id?: string;
  node_name?: string;
  event: string;

  Time?: number;
  Type?: string;
  Level?: string;
  NodeID?: string;
  NodeName?: string;
  Event?: string;
}

export interface ParquetLogRecord {
  time: number;
  type: string;
  src: string;
  log: string;

  Time?: number;
  Type?: string;
  Src?: string;
  Log?: string;
}

export interface SystemHealth {
  status: string;
  time: string;
  version: string;
}

export interface MonitorDataEnt {
  Time: number;
  CPU: number;
  Mem: number;
  MyCPU: number;
  MyMem: number;
  Swap: number;
  Disk: number;
  Load: number;
  Bytes: number;
  Net: number;
  Conn: number;
  Proc: number;
  DBSize: number;
  HeapAlloc: number;
  Sys: number;
  NumGoroutine: number;
}

export interface ReceiverStatusInfo {
  port?: string;
  status?: string;
  error?: string;
  range?: string;
}

export interface HAStatus {
  enable: boolean;
  role: "standalone" | "active" | "standby";
  node_id: string;
  priority: "primary" | "secondary" | string;
  epoch: number;
  peer_url: string;
  peer_reachable: boolean;
  peer_role: string;
  peer_node_id: string;
  peer_version: string;
  peer_last_seen: string;
  last_sync_time: string;
  sync_lag_sec: number;
  last_sync_error?: string;
  last_peer_error?: string;
  fail_count: number;
  fail_threshold: number;
  standby_receiver: "silent_drop" | "close" | string;
  sync_parquet: boolean;
}

export interface HAConfig {
  enable: boolean;
  node_id: string;
  priority: "primary" | "secondary";
  peer_url: string;
  secret?: string;
  has_secret?: boolean;
  allowed_peer_ips: string;
  witness_ips: string;
  heartbeat_sec: number;
  fail_threshold: number;
  sync_interval_sec: number;
  sync_parquet: boolean;
  standby_receiver: "silent_drop" | "close";
  insecure_skip_verify: boolean;
  epoch?: number;
}

export interface SystemInfo {
  version: string;
  commit?: string;
  status: string;
  time: string;
  uptime: string;
  num_cpu?: number;
  node_count: number;
  poll_count: number;
  network_count?: number;
  draw_item_count?: number;
  line_count?: number;
  ping_mode?: string;
  receivers?: Record<string, ReceiverStatusInfo>;
  ha?: HAStatus;
  waf?: WAFStatus;
}

export interface UpdateInfo {
  current_version: string;
  latest_version: string;
  has_update: boolean;
  release_title?: string;
  release_body?: string;
  release_url?: string;
  published_at?: string;
  is_container?: boolean;
  is_homebrew?: boolean;
  is_debug?: boolean;
  environment?: 'homebrew' | 'curl' | 'debug' | 'container';
  can_self_update?: boolean;
  update_guide?: string;
  asset_name?: string;
  asset_url?: string;
  asset_size?: number;
  error?: string;
}

export interface UpdateStatus {
  state: 'idle' | 'checking' | 'downloading' | 'extracting' | 'restarting' | 'completed' | 'error';
  progress: number;
  message: string;
  error?: string;
}

const API_BASE = '/api';

export interface UserEnt {
  user: string;
  name: string;
  role: string;
  created_at?: number;
  updated_at?: number;
}

export function getStoredToken(): string | null {
  try {
    return localStorage.getItem('twsnmp_token');
  } catch {
    return null;
  }
}

export function setStoredToken(token: string | null): void {
  try {
    if (token) {
      localStorage.setItem('twsnmp_token', token);
    } else {
      localStorage.removeItem('twsnmp_token');
    }
  } catch {}
}

export function getAuthHeaders(): Record<string, string> {
  const token = getStoredToken();
  if (token) {
    return { Authorization: `Bearer ${token}` };
  }
  return {};
}

export async function apiFetch(input: RequestInfo | URL, init?: RequestInit): Promise<Response> {
  const token = getStoredToken();
  const headers = new Headers(init?.headers || {});

  if (token && !headers.has('Authorization')) {
    headers.set('Authorization', `Bearer ${token}`);
  }

  const response = await fetch(input, {
    ...init,
    headers,
  });

  if (response.status === 401) {
    const urlStr = typeof input === 'string' ? input : (input instanceof Request ? input.url : input.toString());
    if (!urlStr.includes('/api/login')) {
      setStoredToken(null);
      if (typeof window !== 'undefined') {
        window.dispatchEvent(new CustomEvent('twsnmp:unauthorized'));
      }
    }
  }

  return response;
}

export async function login(user: string, password: string): Promise<{ token: string; user: UserEnt }> {
  const res = await apiFetch(`${API_BASE}/login`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ user, password }),
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || 'Login failed');
  }
  const data = await res.json();
  if (data.token) {
    setStoredToken(data.token);
  }
  return data;
}

export async function logout(): Promise<void> {
  const headers = getAuthHeaders();
  setStoredToken(null);
  await apiFetch(`${API_BASE}/logout`, { method: 'POST', headers }).catch(() => {});
}

export async function fetchMe(): Promise<UserEnt | null> {
  try {
    const res = await apiFetch(`${API_BASE}/me`, {
      headers: getAuthHeaders(),
    });
    if (res.status === 401) {
      setStoredToken(null);
      return null;
    }
    if (!res.ok) return null;
    return await res.json();
  } catch {
    return null;
  }
}

export async function fetchUsers(): Promise<UserEnt[]> {
  const res = await apiFetch(`${API_BASE}/users`, {
    headers: getAuthHeaders(),
  });
  if (!res.ok) {
    throw new Error(`Failed to fetch users: ${res.statusText}`);
  }
  return res.json();
}

export async function createUser(data: { user: string; name?: string; password: string; role?: string }): Promise<UserEnt> {
  const res = await apiFetch(`${API_BASE}/users`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', ...getAuthHeaders() },
    body: JSON.stringify(data),
  });
  if (!res.ok) {
    const err = await res.json().catch(() => ({}));
    throw new Error(err.error || 'Failed to create user');
  }
  return res.json();
}

export async function updateUser(user: string, data: { name?: string; password?: string; role?: string }): Promise<UserEnt> {
  const res = await apiFetch(`${API_BASE}/users/${encodeURIComponent(user)}`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json', ...getAuthHeaders() },
    body: JSON.stringify(data),
  });
  if (!res.ok) {
    const err = await res.json().catch(() => ({}));
    throw new Error(err.error || 'Failed to update user');
  }
  return res.json();
}

export async function deleteUser(user: string): Promise<void> {
  const res = await apiFetch(`${API_BASE}/users/${encodeURIComponent(user)}`, {
    method: 'DELETE',
    headers: getAuthHeaders(),
  });
  if (!res.ok) {
    const err = await res.json().catch(() => ({}));
    throw new Error(err.error || 'Failed to delete user');
  }
}


export interface CreateCAReq {
  RootCAKeyType: string;
  Name: string;
  SANs: string;
  AcmePort: number;
  HttpBaseURL: string;
  AcmeBaseURL: string;
  HttpPort: number;
  RootCATerm: number;
  CrlInterval: number;
  CertTerm: number;
}

export interface CSRReqEnt {
  KeyType: string;
  CommonName: string;
  OrganizationalUnit: string;
  Organization: string;
  Locality: string;
  Province: string;
  Country: string;
  Sans: string;
}

export interface PKIControlEnt {
  AcmeBaseURL: string;
  EnableAcme: boolean;
  EnableHttp: boolean;
  AcmeStatus: string;
  HttpStatus: string;
  CrlInterval: number;
  CertTerm: number;
}

export interface PKICertEnt {
  Status: string;
  ID: string;
  Subject: string;
  Node: string;
  Created: number;
  Revoked: number;
  Expire: number;
  Type: string;
}

export async function fetchHasCA(): Promise<boolean> {
  const res = await apiFetch(`${API_BASE}/pki/hasCA`);
  if (!res.ok) return false;
  return await res.json();
}

export async function fetchCreateCADefault(): Promise<CreateCAReq> {
  const res = await apiFetch(`${API_BASE}/pki/createCA`);
  if (!res.ok) throw new Error(`Fetch createCA default failed: ${res.statusText}`);
  return await res.json();
}

export async function createCA(req: CreateCAReq): Promise<void> {
  const res = await apiFetch(`${API_BASE}/pki/createCA`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(req),
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.message || data.error || `Create CA failed: ${res.statusText}`);
  }
}

export async function destroyCA(): Promise<void> {
  const res = await apiFetch(`${API_BASE}/pki/destroyCA`, {
    method: 'POST',
  });
  if (!res.ok) throw new Error(`Destroy CA failed: ${res.statusText}`);
}

export async function fetchPKICerts(): Promise<PKICertEnt[]> {
  const res = await apiFetch(`${API_BASE}/pki/certs`);
  if (!res.ok) return [];
  return await res.json();
}

export async function createCSR(req: CSRReqEnt): Promise<Blob> {
  const res = await apiFetch(`${API_BASE}/pki/createCSR`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(req),
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.message || data.error || `Create CSR failed: ${res.statusText}`);
  }
  return await res.blob();
}

export async function createCRT(file: File): Promise<Blob> {
  const formData = new FormData();
  formData.append('file', file);
  const res = await apiFetch(`${API_BASE}/pki/createCRT`, {
    method: 'POST',
    body: formData,
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.message || data.error || `Create Certificate failed: ${res.statusText}`);
  }
  return await res.blob();
}

export async function revokeCert(id: string): Promise<void> {
  const res = await apiFetch(`${API_BASE}/pki/revoke/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  });
  if (!res.ok) throw new Error(`Revoke certificate failed: ${res.statusText}`);
}

export async function exportCert(id: string): Promise<Blob> {
  const res = await apiFetch(`${API_BASE}/pki/cert/${encodeURIComponent(id)}`);
  if (!res.ok) throw new Error(`Export certificate failed: ${res.statusText}`);
  return await res.blob();
}

export async function fetchPKIControl(): Promise<PKIControlEnt> {
  const res = await apiFetch(`${API_BASE}/pki/control`);
  if (!res.ok) throw new Error(`Fetch PKI control failed: ${res.statusText}`);
  return await res.json();
}

export async function updatePKIControl(req: PKIControlEnt): Promise<void> {
  const res = await apiFetch(`${API_BASE}/pki/control`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(req),
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.message || data.error || `Update PKI control failed: ${res.statusText}`);
  }
}

export function normalizeNode(raw: any): NodeEnt {
  if (!raw) return { id: '', name: '', ip: '', state: 'unknown', x: 300, y: 250 };
  const id = raw.id || raw.ID || '';
  const name = raw.name || raw.Name || 'Node';
  const ip = raw.ip || raw.IP || '';
  const mac = raw.mac || raw.MAC || '';
  const vendor = raw.vendor || raw.Vendor || '';
  const icon = normalizeIconValue(raw.icon || raw.Icon || 'desktop');
  const image = raw.image || raw.Image || '';
  const state = raw.state || raw.State || 'normal';
  const x = typeof raw.x === 'number' ? raw.x : (typeof raw.X === 'number' ? raw.X : 300);
  const y = typeof raw.y === 'number' ? raw.y : (typeof raw.Y === 'number' ? raw.Y : 250);
  const descr = raw.descr || raw.Descr || '';
  const snmp_mode = raw.snmp_mode ?? raw.SnmpMode ?? '';
  const community = raw.community ?? raw.Community ?? '';
  const snmp_user = raw.snmp_user || raw.SnmpUser || '';
  const snmp_password = raw.snmp_password || raw.SnmpPassword || '';
  const user = raw.user || raw.User || '';
  const password = raw.password || raw.Password || '';
  const addr_mode = raw.addr_mode || raw.AddrMode || 'ip';
  const snmp_port = raw.snmp_port ?? raw.SnmpPort ?? 161;
  const auto_ack = raw.auto_ack ?? raw.AutoAck ?? false;
  const url = raw.url || raw.URL || '';
  const ssh_user = raw.ssh_user || raw.SSHUser || '';
  const ssh_password = raw.ssh_password || raw.SSHPassword || '';
  const ssh_auth_mode = raw.ssh_auth_mode || raw.SSHAuthMode || '';
  const credential_id = raw.credential_id || raw.CredentialID || '';
  const public_key = raw.public_key || raw.PublicKey || '';
  const gnmi_port = raw.gnmi_port || raw.GNMIPort || '';
  const gnmi_encoding = raw.gnmi_encoding || raw.GNMIEncoding || '';
  const gnmi_user = raw.gnmi_user || raw.GNMIUser || '';
  const gnmi_password = raw.gnmi_password || raw.GNMIPassword || '';
  const loc = raw.loc || raw.Loc || '';

  return {
    ...raw,
    id, ID: id,
    name, Name: name,
    ip, IP: ip,
    mac, MAC: mac,
    vendor, Vendor: vendor,
    icon, Icon: icon,
    image, Image: image,
    state, State: state,
    x, X: x,
    y, Y: y,
    descr, Descr: descr,
    snmp_mode, SnmpMode: snmp_mode,
    community, Community: community,
    snmp_user, SnmpUser: snmp_user,
    snmp_password, SnmpPassword: snmp_password,
    user, User: user,
    password, Password: password,
    addr_mode, AddrMode: addr_mode,
    snmp_port, SnmpPort: snmp_port,
    auto_ack, AutoAck: auto_ack,
    url, URL: url,
    ssh_user, SSHUser: ssh_user,
    ssh_password, SSHPassword: ssh_password,
    ssh_auth_mode, SSHAuthMode: ssh_auth_mode,
    credential_id, CredentialID: credential_id,
    public_key, PublicKey: public_key,
    gnmi_port, GNMIPort: gnmi_port,
    gnmi_encoding, GNMIEncoding: gnmi_encoding,
    gnmi_user, GNMIUser: gnmi_user,
    gnmi_password, GNMIPassword: gnmi_password,
    loc, Loc: loc,
  };
}

export function normalizeNetwork(raw: any): NetworkEnt {
  if (!raw) return { id: '', name: '', ip: '', x: 300, y: 150, w: 420, h: 90, ports: [] };
  const id = raw.id || raw.ID || '';
  const isJa = (get(locale) || 'ja').startsWith('ja');
  const name = raw.name || raw.Name || (isJa ? 'ネットワーク' : 'Network');
  const ip = raw.ip || raw.IP || '';
  const x = typeof raw.x === 'number' ? raw.x : (typeof raw.X === 'number' ? raw.X : 300);
  const y = typeof raw.y === 'number' ? raw.y : (typeof raw.Y === 'number' ? raw.Y : 150);
  const rawPorts = raw.ports || raw.Ports || [];
  const hPorts = typeof raw.h_ports === 'number' && raw.h_ports > 0 ? raw.h_ports : 8;
  const ports: PortEnt[] = rawPorts.map((p: any, idx: number) => {
    const pid = p.id || p.ID || `p${idx + 1}`;
    const pname = p.name || p.Name || `Port ${idx + 1}`;
    const px = typeof p.x === 'number' ? p.x : (typeof p.X === 'number' ? p.X : idx % hPorts);
    const py = typeof p.y === 'number' ? p.y : (typeof p.Y === 'number' ? p.Y : Math.floor(idx / hPorts));
    const pstate = p.state || p.State || 'none';
    const pindex = p.index || p.Index || '';
    const ppolling = p.polling || p.Polling || '';
    const pisLag = p.is_lag ?? p.IsLAG ?? false;
    const plagMembers = p.lag_members || p.LAGMembers || undefined;
    return {
      id: pid, ID: pid,
      name: pname, Name: pname,
      x: px, X: px,
      y: py, Y: py,
      state: pstate, State: pstate,
      index: pindex, Index: pindex,
      polling: ppolling, Polling: ppolling,
      is_lag: pisLag, IsLAG: pisLag,
      lag_members: plagMembers, LAGMembers: plagMembers,
    };
  });

  let xMax = 5;
  let yMax = 0;
  for (const p of ports) {
    if (xMax < p.x) xMax = p.x;
    if (yMax < p.y) yMax = p.y;
  }
  const calcW = (xMax + 1) * 45 + 20;
  const calcH = (yMax + 1) * 55 + 12 + 20;

  const w = (typeof raw.w === 'number' && raw.w > 0) ? raw.w : ((typeof raw.W === 'number' && raw.W > 0) ? raw.W : calcW);
  const h = (typeof raw.h === 'number' && raw.h > 0) ? raw.h : ((typeof raw.H === 'number' && raw.H > 0) ? raw.H : calcH);

  return {
    ...raw,
    id, ID: id,
    name, Name: name,
    ip, IP: ip,
    x, X: x,
    y, Y: y,
    w, W: w,
    h, H: h,
    display_mode: raw.display_mode || raw.DisplayMode || '',
    DisplayMode: raw.display_mode || raw.DisplayMode || '',
    device_model_id: raw.device_model_id || raw.DeviceModelID || '',
    DeviceModelID: raw.device_model_id || raw.DeviceModelID || '',
    image_width: typeof raw.image_width === 'number' ? raw.image_width : (typeof raw.ImageWidth === 'number' ? raw.ImageWidth : 0),
    ImageWidth: typeof raw.image_width === 'number' ? raw.image_width : (typeof raw.ImageWidth === 'number' ? raw.ImageWidth : 0),
    descr: raw.descr || raw.Descr || '',
    Descr: raw.descr || raw.Descr || '',
    url: raw.url || raw.URL || '',
    URL: raw.url || raw.URL || '',
    snmp_mode: raw.snmp_mode || raw.SnmpMode || '',
    SnmpMode: raw.snmp_mode || raw.SnmpMode || '',
    community: raw.community || raw.Community || '',
    Community: raw.community || raw.Community || '',
    snmp_user: raw.snmp_user || raw.SnmpUser || '',
    SnmpUser: raw.snmp_user || raw.SnmpUser || '',
    snmp_password: raw.snmp_password || raw.SnmpPassword || '',
    SnmpPassword: raw.snmp_password || raw.SnmpPassword || '',
    user: raw.user || raw.User || '',
    User: raw.user || raw.User || '',
    password: raw.password || raw.Password || '',
    Password: raw.password || raw.Password || '',
    snmp_port: raw.snmp_port || raw.SnmpPort || 0,
    SnmpPort: raw.snmp_port || raw.SnmpPort || 0,
    ssh_user: raw.ssh_user || raw.SSHUser || '',
    SSHUser: raw.ssh_user || raw.SSHUser || '',
    ssh_password: raw.ssh_password || raw.SSHPassword || '',
    SSHPassword: raw.ssh_password || raw.SSHPassword || '',
    ssh_auth_mode: raw.ssh_auth_mode || raw.SSHAuthMode || '',
    SSHAuthMode: raw.ssh_auth_mode || raw.SSHAuthMode || '',
    credential_id: raw.credential_id || raw.CredentialID || '',
    CredentialID: raw.credential_id || raw.CredentialID || '',
    public_key: raw.public_key || raw.PublicKey || '',
    PublicKey: raw.public_key || raw.PublicKey || '',
    gnmi_port: raw.gnmi_port || raw.GNMIPort || '',
    GNMIPort: raw.gnmi_port || raw.GNMIPort || '',
    gnmi_encoding: raw.gnmi_encoding || raw.GNMIEncoding || '',
    GNMIEncoding: raw.gnmi_encoding || raw.GNMIEncoding || '',
    gnmi_user: raw.gnmi_user || raw.GNMIUser || '',
    GNMIUser: raw.gnmi_user || raw.GNMIUser || '',
    gnmi_password: raw.gnmi_password || raw.GNMIPassword || '',
    GNMIPassword: raw.gnmi_password || raw.GNMIPassword || '',
    unmanaged: raw.unmanaged ?? raw.Unmanaged ?? false,
    Unmanaged: raw.unmanaged ?? raw.Unmanaged ?? false,
    arp_watch: raw.arp_watch ?? raw.ArpWatch ?? false,
    ArpWatch: raw.arp_watch ?? raw.ArpWatch ?? false,
    lldp: raw.lldp ?? raw.LLDP ?? false,
    LLDP: raw.lldp ?? raw.LLDP ?? false,
    system_id: raw.system_id || raw.SystemID || '',
    SystemID: raw.system_id || raw.SystemID || '',
    error: raw.error || raw.Error || '',
    Error: raw.error || raw.Error || '',
    ports, Ports: ports,
  };
}

export function normalizeLine(raw: any): LineEnt {
  if (!raw) return { id: '', node_id1: '', node_id2: '', state: 'normal', width: 2 };
  const id = raw.id || raw.ID || '';
  const node_id1 = raw.node_id1 || raw.NodeID1 || '';
  const node_id2 = raw.node_id2 || raw.NodeID2 || '';
  const polling_id1 = raw.polling_id1 || raw.PollingID1 || '';
  const polling_id2 = raw.polling_id2 || raw.PollingID2 || '';
  const polling_id = raw.polling_id || raw.PollingID || '';
  const state = raw.state || raw.State || 'normal';
  const state1 = raw.state1 || raw.State1 || '';
  const state2 = raw.state2 || raw.State2 || '';
  const width = typeof raw.width === 'number' ? raw.width : (typeof raw.Width === 'number' ? raw.Width : 2);
  const info = raw.info || raw.Info || '';
  const polling_info = raw.polling_info || raw.PollingInfo || '';
  const bps = typeof raw.bps === 'number' ? raw.bps : (typeof raw.Bps === 'number' ? raw.Bps : 0);
  const flow_dir = typeof raw.flow_dir === 'number' ? raw.flow_dir : (typeof raw.FlowDir === 'number' ? raw.FlowDir : 1);
  const port = raw.port || raw.Port || '';
  const status = raw.status || raw.Status || '';
  const origin = raw.origin || raw.Origin || '';

  return {
    ...raw,
    id, ID: id,
    node_id1, NodeID1: node_id1,
    node_id2, NodeID2: node_id2,
    polling_id1, PollingID1: polling_id1,
    polling_id2, PollingID2: polling_id2,
    polling_id, PollingID: polling_id,
    state, State: state,
    state1, State1: state1,
    state2, State2: state2,
    width, Width: width,
    info, Info: info,
    polling_info, PollingInfo: polling_info,
    bps, Bps: bps,
    flow_dir, FlowDir: flow_dir,
    port, Port: port,
    status, Status: status,
    origin, Origin: origin,
  };
}

export function normalizeDrawItem(raw: any): DrawItemEnt {
  if (!raw) return { id: '', type: 0, x: 200, y: 200, w: 120, h: 40, text: '' };
  const id = raw.id || raw.ID || '';
  const type = typeof raw.type === 'number' ? raw.type : (typeof raw.Type === 'number' ? raw.Type : 0);
  const x = typeof raw.x === 'number' ? raw.x : (typeof raw.X === 'number' ? raw.X : 200);
  const y = typeof raw.y === 'number' ? raw.y : (typeof raw.Y === 'number' ? raw.Y : 200);
  const w = typeof raw.w === 'number' ? raw.w : (typeof raw.W === 'number' ? raw.W : 120);
  const h = typeof raw.h === 'number' ? raw.h : (typeof raw.H === 'number' ? raw.H : 40);
  const text = raw.text ?? raw.Text ?? '';
  const color = raw.color ?? raw.Color ?? '#38bdf8';
  const size = typeof raw.size === 'number' ? raw.size : (typeof raw.Size === 'number' ? raw.Size : 14);
  const path = raw.path ?? raw.Path ?? '';
  const node_id = raw.node_id ?? raw.NodeID ?? '';
  const polling_id = raw.polling_id ?? raw.PollingID ?? '';
  const var_name = raw.var_name ?? raw.VarName ?? '';
  const format = raw.format ?? raw.Format ?? '';
  const value = typeof raw.value === 'number' ? raw.value : (typeof raw.Value === 'number' ? raw.Value : 0);
  const scale = typeof raw.scale === 'number' ? raw.scale : (typeof raw.Scale === 'number' ? raw.Scale : 1.0);
  const cond = typeof raw.cond === 'number' ? raw.cond : (typeof raw.Cond === 'number' ? raw.Cond : 0);
  const values = raw.values ?? raw.Values ?? [];
  const formatted_text = raw.formatted_text ?? raw.FormattedText ?? '';

  return {
    ...raw,
    id, ID: id,
    type, Type: type,
    x, X: x,
    y, Y: y,
    w, W: w,
    h, H: h,
    text, Text: text,
    color, Color: color,
    size, Size: size,
    path, Path: path,
    node_id, NodeID: node_id,
    polling_id, PollingID: polling_id,
    var_name, VarName: var_name,
    format, Format: format,
    value, Value: value,
    scale, Scale: scale,
    cond, Cond: cond,
    values, Values: values,
    formatted_text, FormattedText: formatted_text,
  };
}

export function normalizePolling(raw: any): PollingEnt {
  if (!raw) return { id: '', node_id: '', name: '', type: 'ping', state: 'normal' };
  const id = raw.id || raw.ID || '';
  const node_id = raw.node_id || raw.NodeID || '';
  const name = raw.name || raw.Name || '';
  const type = raw.type || raw.Type || 'ping';
  const state = raw.state || raw.State || 'normal';
  const mode = raw.mode ?? raw.Mode ?? '';
  const params = raw.params ?? raw.Params ?? '';
  const filter = raw.filter ?? raw.Filter ?? '';
  const extractor = raw.extractor ?? raw.Extractor ?? '';
  const script = raw.script ?? raw.Script ?? '';
  const level = raw.level ?? raw.Level ?? '';
  const poll_int = raw.poll_int ?? raw.PollInt ?? 60;
  const timeout = raw.timeout ?? raw.Timeout ?? 1;
  const retry = raw.retry ?? raw.Retry ?? 1;
  const log_mode = raw.log_mode ?? raw.LogMode ?? 0;
  const fail_action = raw.fail_action ?? raw.FailAction ?? '';
  const repair_action = raw.repair_action ?? raw.RepairAction ?? '';
  const ai_mode = raw.ai_mode ?? raw.AIMode ?? '';
  const vector_cols = raw.vector_cols ?? raw.VectorCols ?? '';
  const mqtt_url = raw.mqtt_url ?? raw.MqttURL ?? '';
  const mqtt_topic = raw.mqtt_topic ?? raw.MqttTopic ?? '';
  const mqtt_cols = raw.mqtt_cols ?? raw.MqttCols ?? '';
  const next_time = raw.next_time ?? raw.NextTime ?? 0;
  const last_time = raw.last_time || raw.LastTime || 0;
  const fail_time = raw.fail_time ?? raw.FailTime ?? 0;

  const result = raw.Result || raw.result;
  const last_val = resolvePollingLastVal({
    type,
    mode,
    last_val: raw.last_val,
    LastVal: raw.LastVal,
    result,
  });

  return {
    ...raw,
    id, ID: id,
    node_id, NodeID: node_id,
    name, Name: name,
    type, Type: type,
    mode, Mode: mode,
    params, Params: params,
    filter, Filter: filter,
    extractor, Extractor: extractor,
    script, Script: script,
    level, Level: level,
    poll_int, PollInt: poll_int,
    timeout, Timeout: timeout,
    retry, Retry: retry,
    log_mode, LogMode: log_mode,
    fail_action, FailAction: fail_action,
    repair_action, RepairAction: repair_action,
    ai_mode, AIMode: ai_mode,
    vector_cols, VectorCols: vector_cols,
    mqtt_url, MqttURL: mqtt_url,
    mqtt_topic, MqttTopic: mqtt_topic,
    mqtt_cols, MqttCols: mqtt_cols,
    state, State: state,
    next_time, NextTime: next_time,
    last_time, LastTime: last_time,
    fail_time, FailTime: fail_time,
    last_val, LastVal: last_val,
    Result: result,
    result: result,
  };
}

export function normalizeEventLog(raw: any): EventLogEnt {
  if (!raw) return { time: Date.now() * 1000000, type: 'system', level: 'info', event: '' };
  const time = typeof raw.time === 'number' ? raw.time : (typeof raw.Time === 'number' ? raw.Time : Date.now() * 1000000);
  const type = raw.type || raw.Type || 'system';
  const level = raw.level || raw.Level || 'info';
  const node_id = raw.node_id || raw.NodeID || '';
  const node_name = raw.node_name || raw.NodeName || '';
  const event = raw.event || raw.Event || '';

  return {
    ...raw,
    time, Time: time,
    type, Type: type,
    level, Level: level,
    node_id, NodeID: node_id,
    node_name, NodeName: node_name,
    event, Event: event,
  };
}

export async function fetchHealth(): Promise<SystemHealth> {
  const res = await apiFetch(`${API_BASE}/health`);
  if (!res.ok) throw new Error(`Health check failed: ${res.statusText}`);
  return res.json();
}

export async function fetchSystemInfo(): Promise<SystemInfo> {
  const res = await apiFetch(`${API_BASE}/system/info`);
  if (!res.ok) throw new Error(`Fetch system info failed: ${res.statusText}`);
  return res.json();
}

export interface ClearMapResult {
  nodes: number;
  networks: number;
  draw_items: number;
  lines: number;
  pollings: number;
}

export interface ClearMapResponse {
  status: string;
  deleted: ClearMapResult;
  polling_logs_cleared: boolean;
}

export async function clearMapElements(
  confirm: string,
  clearPollingLogs: boolean = true,
): Promise<ClearMapResponse> {
  const res = await apiFetch(`${API_BASE}/map/clear`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      confirm,
      clear_polling_logs: clearPollingLogs,
    }),
  });
  if (!res.ok) {
    const err = await res.json().catch(() => ({}));
    throw new Error(err.error || `Clear map elements failed: ${res.statusText}`);
  }
  return res.json();
}

export async function fetchMonitorData(): Promise<MonitorDataEnt[]> {
  const res = await apiFetch(`${API_BASE}/system/monitor`);
  if (!res.ok) throw new Error(`Fetch monitor data failed: ${res.statusText}`);
  const list = await res.json();
  return Array.isArray(list) ? list : [];
}

export async function updateMonitorData(): Promise<MonitorDataEnt> {
  const res = await apiFetch(`${API_BASE}/system/monitor/update`, { method: 'POST' });
  if (!res.ok) throw new Error(`Update monitor data failed: ${res.statusText}`);
  return res.json();
}

export interface BackupConfEnt {
  Mode: string;         // "" (disabled), "daily", "once", "once_daily"
  ScheduleTime: string; // "03:00"
  ConfigOnly: boolean;  // topology and config only
  Generation: number;   // 0: 1 generation, 1: 2 generations, 6: 7 generations, etc.
}

export interface BackupFileInfo {
  name: string;
  size: number;
  mod_time: number;
  config_only: boolean;
}

export interface BackupStatusEnt {
  config: BackupConfEnt;
  running: boolean;
  last_backup_time: number;
  last_backup_file: string;
  last_backup_size: number;
  next_backup_time: number;
  backups: BackupFileInfo[];
}

export async function fetchBackupStatus(): Promise<BackupStatusEnt> {
  const res = await apiFetch(`${API_BASE}/system/backup`);
  if (!res.ok) throw new Error(`Fetch backup status failed: ${res.statusText}`);
  return res.json();
}

export async function saveBackupConf(conf: BackupConfEnt): Promise<BackupStatusEnt> {
  const res = await apiFetch(`${API_BASE}/system/backup`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(conf),
  });
  if (!res.ok) throw new Error(`Save backup config failed: ${res.statusText}`);
  return res.json();
}

export async function runBackup(configOnly = false): Promise<{ file: string; size: number; config_only: boolean; time: string }> {
  const res = await apiFetch(`${API_BASE}/system/backup/run`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ config_only: configOnly }),
  });
  if (!res.ok) {
    const errData = await res.json().catch(() => ({}));
    throw new Error(errData.error || `Run backup failed: ${res.statusText}`);
  }
  return res.json();
}

export async function stopBackup(): Promise<{ stopped: boolean }> {
  const res = await apiFetch(`${API_BASE}/system/backup/stop`, { method: 'POST' });
  if (!res.ok) throw new Error(`Stop backup failed: ${res.statusText}`);
  return res.json();
}

export async function deleteBackup(name: string): Promise<void> {
  const res = await apiFetch(`${API_BASE}/system/backup/${encodeURIComponent(name)}`, { method: 'DELETE' });
  if (!res.ok) throw new Error(`Delete backup failed: ${res.statusText}`);
}

export function getBackupDownloadUrl(name: string): string {
  return `${API_BASE}/system/backup/download/${encodeURIComponent(name)}`;
}

export async function execBackup(configOnly = false): Promise<{ file: string; size: number; time: string }> {
  return runBackup(configOnly);
}

export async function fetchUpdateCheck(force = false): Promise<UpdateInfo> {
  const url = force ? `${API_BASE}/system/update/check?force=true` : `${API_BASE}/system/update/check`;
  const res = await apiFetch(url);
  if (!res.ok) throw new Error(`Check update failed: ${res.statusText}`);
  return res.json();
}

export async function applyUpdate(): Promise<{ status: string; message: string }> {
  const res = await apiFetch(`${API_BASE}/system/update/apply`, { method: 'POST' });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Update failed: ${res.statusText}`);
  }
  return res.json();
}

export async function fetchUpdateStatus(): Promise<UpdateStatus> {
  const res = await apiFetch(`${API_BASE}/system/update/status`);
  if (!res.ok) throw new Error(`Fetch update status failed: ${res.statusText}`);
  return res.json();
}

export async function fetchNodes(): Promise<NodeEnt[]> {
  const res = await apiFetch(`${API_BASE}/nodes`);
  if (!res.ok) throw new Error(`Fetch nodes failed: ${res.statusText}`);
  const list = await res.json();
  return (Array.isArray(list) ? list : []).map(normalizeNode);
}

export interface ArpEnt {
  IP: string;
  MAC: string;
  Vendor?: string;
  NodeID?: string;
  FirstTime?: number;
  LastTime?: number;
}

export async function fetchArpTable(): Promise<ArpEnt[]> {
  const res = await apiFetch(`${API_BASE}/arp`);
  if (!res.ok) throw new Error(`Fetch ARP table failed: ${res.statusText}`);
  const list = await res.json();
  return Array.isArray(list) ? list : [];
}

export async function deleteArpEntries(ips: string[]): Promise<any> {
  const res = await apiFetch(`${API_BASE}/arp`, {
    method: 'DELETE',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ ips }),
  });
  if (!res.ok) throw new Error(`Delete ARP entries failed: ${res.statusText}`);
  return res.json();
}

export async function resetArpTable(): Promise<any> {
  const res = await apiFetch(`${API_BASE}/arp?all=true`, {
    method: 'DELETE',
  });
  if (!res.ok) throw new Error(`Reset ARP table failed: ${res.statusText}`);
  return res.json();
}

export async function saveNode(node: Partial<NodeEnt>): Promise<NodeEnt> {
  const payload = {
    ID: node.id !== undefined ? node.id : (node.ID ?? ''),
    Name: node.name !== undefined ? node.name : (node.Name ?? ''),
    IP: node.ip !== undefined ? node.ip : (node.IP ?? ''),
    MAC: node.mac !== undefined ? node.mac : (node.MAC ?? ''),
    Vendor: (node as any).vendor !== undefined ? (node as any).vendor : ((node as any).Vendor ?? ''),
    Icon: normalizeIconValue(node.icon !== undefined ? node.icon : (node.Icon || 'desktop')),
    Image: node.image !== undefined ? node.image : (node.Image ?? ''),
    State: node.state !== undefined ? node.state : (node.State || 'normal'),
    X: typeof node.x === 'number' ? node.x : (typeof node.X === 'number' ? node.X : 300),
    Y: typeof node.y === 'number' ? node.y : (typeof node.Y === 'number' ? node.Y : 250),
    Descr: node.descr !== undefined ? node.descr : (node.Descr ?? ''),
    SnmpMode: node.snmp_mode !== undefined ? node.snmp_mode : ((node as any).SnmpMode ?? ''),
    Community: node.community !== undefined ? node.community : ((node as any).Community ?? ''),
    SnmpUser: node.snmp_user !== undefined ? node.snmp_user : (node.SnmpUser ?? ''),
    SnmpPassword: node.snmp_password !== undefined ? node.snmp_password : (node.SnmpPassword ?? ''),
    User: node.user !== undefined ? node.user : ((node as any).User ?? ''),
    Password: node.password !== undefined ? node.password : ((node as any).Password ?? ''),
    AddrMode: node.addr_mode !== undefined ? node.addr_mode : ((node as any).AddrMode || 'ip'),
    SnmpPort: node.snmp_port !== undefined ? node.snmp_port : (node.SnmpPort ?? 161),
    AutoAck: node.auto_ack ?? node.AutoAck ?? false,
    URL: node.url !== undefined ? node.url : (node.URL ?? ''),
    SSHUser: node.ssh_user !== undefined ? node.ssh_user : (node.SSHUser ?? ''),
    SSHPassword: node.ssh_password !== undefined ? node.ssh_password : (node.SSHPassword ?? ''),
    SSHAuthMode: node.ssh_auth_mode !== undefined ? node.ssh_auth_mode : (node.SSHAuthMode ?? ''),
    PublicKey: node.public_key !== undefined ? node.public_key : (node.PublicKey ?? ''),
    CredentialID: (node as any).CredentialID !== undefined ? (node as any).CredentialID : ((node as any).credential_id ?? ''),
    Groups: (node as any).Groups !== undefined ? (node as any).Groups : ((node as any).groups ?? []),
    GNMIPort: node.gnmi_port !== undefined ? node.gnmi_port : (node.GNMIPort ?? ''),
    GNMIEncoding: node.gnmi_encoding !== undefined ? node.gnmi_encoding : (node.GNMIEncoding ?? ''),
    GNMIUser: node.gnmi_user !== undefined ? node.gnmi_user : (node.GNMIUser ?? ''),
    GNMIPassword: node.gnmi_password !== undefined ? node.gnmi_password : (node.GNMIPassword ?? ''),
    Loc: node.loc !== undefined ? node.loc : (node.Loc || ''),
  };
  const res = await apiFetch(`${API_BASE}/nodes`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
  if (!res.ok) throw new Error(`Save node failed: ${res.statusText}`);
  const saved = await res.json();
  return normalizeNode(saved);
}

export async function deleteNode(id: string): Promise<void> {
  const res = await apiFetch(`${API_BASE}/nodes/${id}`, { method: 'DELETE' });
  if (!res.ok) throw new Error(`Delete node failed: ${res.statusText}`);
}

export async function fetchLines(): Promise<LineEnt[]> {
  const res = await apiFetch(`${API_BASE}/lines`);
  if (!res.ok) throw new Error(`Fetch lines failed: ${res.statusText}`);
  const list = await res.json();
  return (Array.isArray(list) ? list : []).map(normalizeLine);
}

export async function saveLine(line: Partial<LineEnt>): Promise<LineEnt> {
  const payload = {
    ID: line.id || line.ID || '',
    NodeID1: line.node_id1 || line.NodeID1 || '',
    PollingID1: line.polling_id1 ?? line.PollingID1 ?? '',
    State1: line.state1 ?? line.State1 ?? '',
    NodeID2: line.node_id2 || line.NodeID2 || '',
    PollingID2: line.polling_id2 ?? line.PollingID2 ?? '',
    State2: line.state2 ?? line.State2 ?? '',
    PollingID: line.polling_id ?? line.PollingID ?? '',
    State: line.state || line.State || 'normal',
    Width: typeof line.width === 'number' ? line.width : (typeof line.Width === 'number' ? line.Width : 2),
    Info: line.info ?? line.Info ?? '',
    Port: line.port ?? line.Port ?? '',
  };
  const res = await apiFetch(`${API_BASE}/lines`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
  if (!res.ok) throw new Error(`Save line failed: ${res.statusText}`);
  const saved = await res.json();
  return normalizeLine(saved);
}

export async function deleteLine(id: string): Promise<void> {
  const res = await apiFetch(`${API_BASE}/lines/${id}`, { method: 'DELETE' });
  if (!res.ok) throw new Error(`Delete line failed: ${res.statusText}`);
}

export async function approveLine(id: string): Promise<LineEnt> {
  const res = await apiFetch(`${API_BASE}/lines/${id}/approve`, { method: 'POST' });
  if (!res.ok) throw new Error(`Approve line failed: ${res.statusText}`);
  return normalizeLine(await res.json());
}

export async function rejectLine(id: string): Promise<void> {
  const res = await apiFetch(`${API_BASE}/lines/${id}/reject`, { method: 'POST' });
  if (!res.ok) throw new Error(`Reject line failed: ${res.statusText}`);
}

function normalizeNeighborResp(data: any): FindNeighborNetworksAndLinesResp {
  return {
    Networks: (data?.Networks || []).map(normalizeNetwork),
    Lines: (data?.Lines || []).map((l: any) => ({
      ...normalizeLine(l),
      Confidence: l.Confidence || 'speculative',
      Reason: l.Reason || l.Info || '',
    })),
    Diagnostics: Array.isArray(data?.Diagnostics) ? data.Diagnostics : [],
  };
}

export async function fetchNeighbors(id: string): Promise<FindNeighborNetworksAndLinesResp> {
  const cleanId = id.trim();
  const res = await apiFetch(`${API_BASE}/topology/neighbors/${encodeURIComponent(cleanId)}`);
  if (!res.ok) throw new Error(`Fetch neighbors failed: ${res.statusText}`);
  return normalizeNeighborResp(await res.json());
}

export async function streamNeighbors(
  id: string,
  onProgress?: (ev: CollectionProgressEvent) => void,
  signal?: AbortSignal
): Promise<FindNeighborNetworksAndLinesResp> {
  const cleanId = id.trim();
  const res = await apiFetch(`${API_BASE}/topology/neighbors/${encodeURIComponent(cleanId)}/stream`, {
    headers: { Accept: 'text/event-stream' },
    signal,
  });
  if (!res.ok || !res.body) {
    return fetchNeighbors(id);
  }
  const reader = res.body.getReader();
  const decoder = new TextDecoder();
  let buffer = '';
  let finalResult: FindNeighborNetworksAndLinesResp | null = null;

  const processBlock = (block: string) => {
    let eventName = 'message';
    const dataLines: string[] = [];
    for (const rawLine of block.split('\n')) {
      const line = rawLine.trimEnd();
      if (line.startsWith('event:')) {
        eventName = line.slice(6).trim();
      } else if (line.startsWith('data:')) {
        dataLines.push(line.slice(5).trim());
      }
    }
    if (dataLines.length === 0) return;
    try {
      const payload = JSON.parse(dataLines.join('\n'));
      if (eventName === 'progress' && onProgress) {
        onProgress(payload as CollectionProgressEvent);
      } else if (eventName === 'result') {
        finalResult = normalizeNeighborResp(payload);
      }
    } catch {
      // ignore malformed SSE chunk
    }
  };

  while (true) {
    const { value, done } = await reader.read();
    if (done) break;
    buffer += decoder.decode(value, { stream: true });
    let idx = buffer.indexOf('\n\n');
    while (idx !== -1) {
      const block = buffer.slice(0, idx);
      buffer = buffer.slice(idx + 2);
      processBlock(block);
      idx = buffer.indexOf('\n\n');
    }
  }
  if (buffer.trim()) {
    processBlock(buffer);
  }
  if (finalResult) {
    return finalResult;
  }
  return { Networks: [], Lines: [], Diagnostics: [] };
}

export async function connectLines(lines: Partial<LineEnt>[]): Promise<{ connected: number }> {
  const payload = lines.map((line) => ({
    ID: line.id || line.ID || '',
    NodeID1: line.node_id1 || line.NodeID1 || '',
    PollingID1: line.polling_id1 || line.PollingID1 || '',
    State1: line.state1 || line.State1 || '',
    NodeID2: line.node_id2 || line.NodeID2 || '',
    PollingID2: line.polling_id2 || line.PollingID2 || '',
    State2: line.state2 || line.State2 || '',
    PollingID: line.polling_id || line.PollingID || '',
    State: line.state || line.State || 'normal',
    Width: typeof line.width === 'number' ? line.width : (typeof line.Width === 'number' ? line.Width : 2),
    Info: line.info || line.Info || '',
    Port: line.port || line.Port || '',
  }));
  const res = await apiFetch(`${API_BASE}/topology/connect-lines`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
  if (!res.ok) throw new Error(`Connect lines failed: ${res.statusText}`);
  return res.json();
}

export async function fetchNetworks(): Promise<NetworkEnt[]> {
  const res = await apiFetch(`${API_BASE}/networks`);
  if (!res.ok) throw new Error(`Fetch networks failed: ${res.statusText}`);
  const list = await res.json();
  return (Array.isArray(list) ? list : []).map(normalizeNetwork);
}

export async function saveNetwork(net: Partial<NetworkEnt>): Promise<NetworkEnt> {
  const rawPorts = net.ports || (net as any).Ports || [];
  const ports = rawPorts.map((p: any, idx: number) => ({
    ID: p.id || p.ID || `p${idx + 1}`,
    Name: p.name || p.Name || `Port ${idx + 1}`,
    Index: p.index || p.Index || p.id || p.ID || '',
    Polling: p.polling || p.Polling || '',
    X: typeof p.x === 'number' ? p.x : (typeof p.X === 'number' ? p.X : idx % 8),
    Y: typeof p.y === 'number' ? p.y : (typeof p.Y === 'number' ? p.Y : Math.floor(idx / 8)),
    State: p.state || p.State || 'none',
    IsLAG: p.is_lag ?? p.IsLAG ?? false,
    LAGMembers: p.lag_members || p.LAGMembers || undefined,
  }));

  const payload = {
    ID: net.id || (net as any).ID || '',
    Name: net.name || (net as any).Name || '',
    IP: net.ip || (net as any).IP || '',
    X: typeof net.x === 'number' ? net.x : (typeof (net as any).X === 'number' ? (net as any).X : 300),
    Y: typeof net.y === 'number' ? net.y : (typeof (net as any).Y === 'number' ? (net as any).Y : 150),
    W: typeof net.w === 'number' ? net.w : (typeof (net as any).W === 'number' ? (net as any).W : 420),
    H: typeof net.h === 'number' ? net.h : (typeof (net as any).H === 'number' ? (net as any).H : 90),
    SnmpMode: (net as any).snmp_mode !== undefined ? (net as any).snmp_mode : ((net as any).SnmpMode || ''),
    Community: (net as any).community !== undefined ? (net as any).community : ((net as any).Community || ''),
    SnmpUser: (net as any).snmp_user !== undefined ? (net as any).snmp_user : ((net as any).SnmpUser || ''),
    SnmpPassword: (net as any).snmp_password !== undefined ? (net as any).snmp_password : ((net as any).SnmpPassword || ''),
    User: (net as any).user !== undefined ? (net as any).user : ((net as any).User || ''),
    Password: (net as any).password !== undefined ? (net as any).password : ((net as any).Password || ''),
    SnmpPort: (net as any).snmp_port !== undefined ? (net as any).snmp_port : ((net as any).SnmpPort || 0),
    SSHUser: (net as any).ssh_user !== undefined ? (net as any).ssh_user : ((net as any).SSHUser || ''),
    SSHPassword: (net as any).ssh_password !== undefined ? (net as any).ssh_password : ((net as any).SSHPassword || ''),
    SSHAuthMode: (net as any).ssh_auth_mode !== undefined ? (net as any).ssh_auth_mode : ((net as any).SSHAuthMode || ''),
    CredentialID: (net as any).credential_id !== undefined ? (net as any).credential_id : ((net as any).CredentialID || ''),
    PublicKey: (net as any).public_key !== undefined ? (net as any).public_key : ((net as any).PublicKey || ''),
    GNMIPort: (net as any).gnmi_port !== undefined ? (net as any).gnmi_port : ((net as any).GNMIPort || ''),
    GNMIEncoding: (net as any).gnmi_encoding !== undefined ? (net as any).gnmi_encoding : ((net as any).GNMIEncoding || ''),
    GNMIUser: (net as any).gnmi_user !== undefined ? (net as any).gnmi_user : ((net as any).GNMIUser || ''),
    GNMIPassword: (net as any).gnmi_password !== undefined ? (net as any).gnmi_password : ((net as any).GNMIPassword || ''),
    Unmanaged: (net as any).unmanaged ?? (net as any).Unmanaged ?? false,
    ArpWatch: (net as any).arp_watch ?? (net as any).ArpWatch ?? false,
    URL: (net as any).url || (net as any).URL || '',
    SystemID: (net as any).system_id || (net as any).SystemID || '',
    Descr: (net as any).descr || (net as any).Descr || '',
    HPorts: net.h_ports || (net as any).HPorts || 24,
    LLDP: (net as any).lldp ?? (net as any).LLDP ?? false,
    DisplayMode: (net as any).display_mode !== undefined ? (net as any).display_mode : ((net as any).DisplayMode || ''),
    DeviceModelID: (net as any).device_model_id !== undefined ? (net as any).device_model_id : ((net as any).DeviceModelID || ''),
    ImageWidth: typeof (net as any).image_width === 'number' ? (net as any).image_width : (typeof (net as any).ImageWidth === 'number' ? (net as any).ImageWidth : 0),
    Ports: ports,
  };
  const res = await apiFetch(`${API_BASE}/networks`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
  if (!res.ok) throw new Error(`Save network failed: ${res.statusText}`);
  const saved = await res.json();
  return normalizeNetwork(saved);
}

export async function deleteNetwork(id: string): Promise<void> {
  const res = await apiFetch(`${API_BASE}/networks/${id}`, { method: 'DELETE' });
  if (!res.ok) throw new Error(`Delete network failed: ${res.statusText}`);
}

export async function refreshNetworkPorts(id: string): Promise<NetworkEnt> {
  const res = await apiFetch(`${API_BASE}/networks/${id}/ports`, { method: 'POST' });
  if (!res.ok) throw new Error(`Refresh network ports failed: ${res.statusText}`);
  const saved = await res.json();
  return normalizeNetwork(saved);
}

export async function fetchDrawItems(): Promise<DrawItemEnt[]> {
  const res = await apiFetch(`${API_BASE}/drawitems`);
  if (!res.ok) throw new Error(`Fetch draw items failed: ${res.statusText}`);
  const list = await res.json();
  return (Array.isArray(list) ? list : []).map(normalizeDrawItem);
}

export async function fetchDrawItem(id: string): Promise<DrawItemEnt> {
  const res = await apiFetch(`${API_BASE}/drawitems/${encodeURIComponent(id)}`);
  if (!res.ok) throw new Error(`Fetch draw item failed: ${res.statusText}`);
  const item = await res.json();
  return normalizeDrawItem(item);
}

export async function saveDrawItem(item: Partial<DrawItemEnt>): Promise<DrawItemEnt> {
  const payload = {
    ID: item.id || item.ID || '',
    Type: typeof item.type === 'number' ? item.type : (typeof item.Type === 'number' ? item.Type : 0),
    X: typeof item.x === 'number' ? item.x : (typeof item.X === 'number' ? item.X : 200),
    Y: typeof item.y === 'number' ? item.y : (typeof item.Y === 'number' ? item.Y : 200),
    W: typeof item.w === 'number' ? item.w : (typeof item.W === 'number' ? item.W : 120),
    H: typeof item.h === 'number' ? item.h : (typeof item.H === 'number' ? item.H : 40),
    Text: item.text ?? item.Text ?? '',
    Color: item.color ?? item.Color ?? '#38bdf8',
    Size: typeof item.size === 'number' ? item.size : (typeof item.Size === 'number' ? item.Size : 14),
    Path: item.path ?? item.Path ?? '',
    PollingID: item.polling_id ?? item.PollingID ?? '',
    VarName: item.var_name ?? item.VarName ?? '',
    Format: item.format ?? item.Format ?? '',
    Value: typeof item.value === 'number' ? item.value : (typeof item.Value === 'number' ? item.Value : 0),
    Scale: typeof item.scale === 'number' ? item.scale : (typeof item.Scale === 'number' ? item.Scale : 1.0),
    Cond: typeof item.cond === 'number' ? item.cond : (typeof item.Cond === 'number' ? item.Cond : 0),
    Values: item.values ?? item.Values ?? [],
    FormattedText: item.formatted_text ?? item.FormattedText ?? '',
  };
  const res = await apiFetch(`${API_BASE}/drawitems`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
  if (!res.ok) throw new Error(`Save draw item failed: ${res.statusText}`);
  const saved = await res.json();
  return normalizeDrawItem(saved);
}

export async function copyDrawItem(id: string): Promise<DrawItemEnt> {
  try {
    const res = await apiFetch(`${API_BASE}/drawitems/${encodeURIComponent(id)}/copy`, { method: 'POST' });
    if (res.ok) {
      const item = await res.json();
      return normalizeDrawItem(item);
    }
  } catch (err) {
    console.warn('POST /drawitems/:id/copy failed, attempting client-side clone:', err);
  }

  // Fallback: fetch existing items, find target, and save as new item with X + 100
  const allItems = await fetchDrawItems();
  const target = allItems.find((it) => (it.id || (it as any).ID) === id);
  if (!target) {
    throw new Error(`DrawItem not found: ${id}`);
  }
  const copyPayload: DrawItemEnt = {
    ...target,
    id: '',
    ID: '',
    x: (typeof target.x === 'number' ? target.x : (typeof (target as any).X === 'number' ? (target as any).X : 200)) + 100,
    X: (typeof target.x === 'number' ? target.x : (typeof (target as any).X === 'number' ? (target as any).X : 200)) + 100,
    y: typeof target.y === 'number' ? target.y : (typeof (target as any).Y === 'number' ? (target as any).Y : 200),
    Y: typeof target.y === 'number' ? target.y : (typeof (target as any).Y === 'number' ? (target as any).Y : 200),
  };
  return await saveDrawItem(copyPayload);
}

export async function deleteDrawItem(id: string): Promise<void> {
  const res = await apiFetch(`${API_BASE}/drawitems/${id}`, { method: 'DELETE' });
  if (!res.ok) throw new Error(`Delete draw item failed: ${res.statusText}`);
}

export interface MapConfEnt {
  MapName?: string;
  MapSize?: number;
  IconSize?: number;
  PollInt?: number;
  Timeout?: number;
  Retry?: number;
  LogDays?: number;
  EventLogDays?: number;
  ParquetLogDays?: number;
  SnmpMode?: string;
  Community?: string;
  SnmpUser?: string;
  SnmpPassword?: string;
  EnableSyslogd?: boolean;
  EnableTrapd?: boolean;
  EnableNetflowd?: boolean;
  EnableSFlowd?: boolean;
  EnableArpWatch?: boolean;
  EnableSshd?: boolean;
  EnableTcpd?: boolean;
  EnableOTel?: boolean;
  EnableMqtt?: boolean;
  ArpWatchRange?: string;
  ArpTimeout?: number;
  OTelRetention?: number;
  OTelFrom?: string;
  ReportDays?: number;
  ReportLimit?: number;
  ScoreThreshold?: number;
  FumbleThreshold?: number;
  LLMProvider?: string;
  LLMBaseURL?: string;
  LLMModel?: string;
  LLMAPIKey?: string;
  EnableMCP?: boolean;
  MCPMode?: string;
  MCPFrom?: string;
  MCPTransport?: string;
  MCPEndpoint?: string;
  MCPToken?: string;
  LogFormat?: string;
  GeoIPInfo?: string;
  EnablePublicDashboard?: boolean;
  PublicDashboardKey?: string;
  PublicDashboardItems?: PublicDashboardItemEnt[];
  PublicDashboardAlert?: PublicDashboardAlertConf;
  [key: string]: any;
}

export interface PublicItemAlertConf {
  enable: boolean;
  level: "warn" | "high";
  sound?: boolean;
  soundTimeout?: number;
}

export interface PublicDashboardItemEnt {
  id: string;
  type: "map" | "polling";
  pollingId?: string;
  title?: string;
  alert?: PublicItemAlertConf;
}

export interface PublicDashboardAlertConf {
  mode: "none" | "all" | "state" | "polling";
  level: "warn" | "high";
  pollingId?: string;
  sound?: boolean;
  soundTimeout?: number;
}

export interface PublicDashboardSummaryKPI {
  nodeTotal: number;
  nodeHigh: number;
  nodeLow: number;
  nodeWarn: number;
  nodeRepair?: number;
  nodeNormal: number;
  nodeUnknown?: number;

  pollingTotal: number;
  pollingHigh: number;
  pollingLow: number;
  pollingWarn: number;
  pollingRepair?: number;
  pollingNormal: number;
  pollingUnknown?: number;

  logEventCount: number;
  logSyslogCount?: number;
  logTrapCount?: number;

  aiAnomalyCount: number;
  aiMaxScore: number;
}

export interface PublicAlertState {
  isActive: boolean;
  nodeName: string;
  targetName: string;
  state: string;
  valueText: string;
  message: string;
  lastTime: number;
}

export interface PublicDashboardData {
  mapName: string;
  items: PublicDashboardItemEnt[];
  alertConf: PublicDashboardAlertConf;
  summaryKpi: PublicDashboardSummaryKPI;
  lastUpdate: number;
  map?: any;
  pollings?: Record<string, {
    ID: string;
    Name: string;
    NodeID: string;
    NodeName?: string;
    Type: string;
    Mode?: string;
    State: string;
    LastTime?: number;
    Result?: Record<string, any>;
    Logs?: Array<{
      Time: number;
      State: string;
      Result: Record<string, any>;
    }>;
  }>;
  activeAlert?: PublicAlertState;
  itemAlerts?: Record<string, PublicAlertState>;
}

export class PublicDashboardError extends Error {
  i18nKey: string;
  i18nValues?: Record<string, string | number>;

  constructor(i18nKey: string, i18nValues?: Record<string, string | number>) {
    const t = get(_);
    super(t(i18nKey, i18nValues ? { values: i18nValues } : undefined));
    this.name = "PublicDashboardError";
    this.i18nKey = i18nKey;
    this.i18nValues = i18nValues;
  }
}

export async function fetchPublicDashboard(key: string): Promise<PublicDashboardData> {
  const encKey = encodeURIComponent(key);
  const controller = new AbortController();
  const timeoutId = setTimeout(() => controller.abort(), 15000); // 15-second safety timeout
  const startTime = performance.now();

  try {
    // Try /api/public/dashboard first (covered by Vite dev proxy and standard api prefix)
    let res = await fetch(`/api/public/dashboard/${encKey}`, { signal: controller.signal });
    const ct1 = res.headers.get("content-type") || "";
    if (!res.ok || ct1.includes("text/html")) {
      // Fallback to /public/api/dashboard if /api/public did not return JSON
      const res2 = await fetch(`/public/api/dashboard/${encKey}`, { signal: controller.signal });
      const ct2 = res2.headers.get("content-type") || "";
      if (res2.ok && ct2.includes("application/json")) {
        res = res2;
      }
    }

    const durationMs = Math.round(performance.now() - startTime);

    if (!res.ok) {
      const errText = await res.text().catch(() => "");
      console.warn(`[PublicDashboard API] HTTP error ${res.status} after ${durationMs}ms:`, errText);
      throw new PublicDashboardError("publicDashboard.fetchError", {
        status: res.status,
        detail: errText || res.statusText,
      });
    }

    const contentType = res.headers.get("content-type") || "";
    const rawText = await res.text();
    if (!contentType.includes("application/json") || rawText.trim().startsWith("<")) {
      console.warn(`[PublicDashboard API] Non-JSON response after ${durationMs}ms:`, rawText.slice(0, 100));
      throw new PublicDashboardError("publicDashboard.nonJsonError");
    }

    try {
      const parsed = JSON.parse(rawText);
      console.log(`[PublicDashboard API] Fetched successfully in ${durationMs}ms (HTTP ${res.status}, items: ${parsed?.items?.length || 0})`);
      return parsed;
    } catch (err: any) {
      console.error(`[PublicDashboard API] JSON parse error after ${durationMs}ms:`, err);
      throw new PublicDashboardError("publicDashboard.jsonParseError", {
        message: err?.message || "",
      });
    }
  } catch (err: any) {
    const durationMs = Math.round(performance.now() - startTime);
    if (err.name === "AbortError") {
      console.error(`[PublicDashboard API] Request aborted after ${durationMs}ms (timeout)`);
      throw new PublicDashboardError("publicDashboard.timeoutError");
    }
    console.error(`[PublicDashboard API] Request failed after ${durationMs}ms:`, err);
    throw err;
  } finally {
    clearTimeout(timeoutId);
  }
}

export async function fetchPublicMap(key: string): Promise<any> {
  const encKey = encodeURIComponent(key);
  let res = await fetch(`/api/public/map/${encKey}`);
  const ct1 = res.headers.get("content-type") || "";
  if (!res.ok || ct1.includes("text/html")) {
    res = await fetch(`/public/api/map/${encKey}`);
  }
  if (!res.ok) throw new Error(`Fetch public map failed: ${res.statusText}`);
  return res.json();
}

export async function fetchMapConf(): Promise<MapConfEnt> {
  const res = await apiFetch(`${API_BASE}/map/conf`);
  if (!res.ok) throw new Error(`Fetch map conf failed: ${res.statusText}`);
  return res.json();
}
export const getMapConf = fetchMapConf;

export async function saveMapConf(conf: Partial<MapConfEnt>): Promise<MapConfEnt> {
  const res = await apiFetch(`${API_BASE}/map/conf`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(conf),
  });
  if (!res.ok) throw new Error(`Save map conf failed: ${res.statusText}`);
  return res.json();
}

export interface IconEnt {
  id?: string;
  name: string;
  nameEn?: string;
  code?: number;
  icon?: string;
  value?: string;
  type?: "mdi" | "image";
  image?: string;
  ID?: string;
  Name?: string;
  Code?: number;
  Type?: "mdi" | "image";
  Image?: string;
}

export async function fetchCustomIcons(): Promise<IconEnt[]> {
  const res = await apiFetch(`${API_BASE}/icons`);
  if (!res.ok) throw new Error(`Fetch icons failed: ${res.statusText}`);
  return res.json();
}

export async function saveCustomIcon(icon: Partial<IconEnt>): Promise<IconEnt> {
  const res = await apiFetch(`${API_BASE}/icons`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(icon),
  });
  if (!res.ok) throw new Error(`Save icon failed: ${res.statusText}`);
  return res.json();
}

export async function saveCustomIcons(icons: Partial<IconEnt>[]): Promise<IconEnt[]> {
  const res = await apiFetch(`${API_BASE}/icons/batch`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(icons),
  });
  if (!res.ok) throw new Error(`Batch save icons failed: ${res.statusText}`);
  return res.json();
}

export async function deleteCustomIcon(name: string): Promise<void> {
  const res = await apiFetch(`${API_BASE}/icons/${encodeURIComponent(name)}`, {
    method: 'DELETE',
  });
  if (!res.ok) throw new Error(`Delete icon failed: ${res.statusText}`);
}


export interface NotifyConfEnt {
  Provider?: string;
  MailServer?: string;
  InsecureSkipVerify?: boolean;
  User?: string;
  Password?: string;
  MailTo?: string;
  MailFrom?: string;
  Subject?: string;
  Interval?: number;
  Level?: string;
  Report?: boolean;
  LLMSummary?: boolean;
  NotifyRepair?: boolean;
  CheckDependency?: boolean;
  ExecCmd?: string;
  WebHookNotify?: string;
  WebHookReport?: string;
  ClientID?: string;
  ClientSecret?: string;
  MSTenant?: string;
  URL?: string;
  HasPassword?: boolean;
}

export async function fetchNotifyConf(): Promise<NotifyConfEnt> {
  const res = await apiFetch(`${API_BASE}/notify/conf`);
  if (!res.ok) throw new Error(`Fetch notify conf failed: ${res.statusText}`);
  return res.json();
}

export async function saveNotifyConf(conf: NotifyConfEnt): Promise<NotifyConfEnt> {
  const res = await apiFetch(`${API_BASE}/notify/conf`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(conf),
  });
  if (!res.ok) throw new Error(`Save notify conf failed: ${res.statusText}`);
  return res.json();
}

export async function testNotifyMail(conf: NotifyConfEnt): Promise<{ status: string }> {
  const res = await apiFetch(`${API_BASE}/notify/test/mail`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(conf),
  });
  if (!res.ok) {
    const err = await res.json().catch(() => ({}));
    throw new Error(err.error || `Test mail failed: ${res.statusText}`);
  }
  return res.json();
}

export async function testNotifyWebhook(conf: NotifyConfEnt): Promise<{ status: string }> {
  const res = await apiFetch(`${API_BASE}/notify/test/webhook`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(conf),
  });
  if (!res.ok) {
    const err = await res.json().catch(() => ({}));
    throw new Error(err.error || `Test webhook failed: ${res.statusText}`);
  }
  return res.json();
}

export async function startNotifyOAuth2(): Promise<{ url: string }> {
  const res = await apiFetch(`${API_BASE}/notify/oauth2/start`, {
    method: 'POST',
  });
  if (!res.ok) {
    const err = await res.json().catch(() => ({}));
    throw new Error(err.error || `Start OAuth2 failed: ${res.statusText}`);
  }
  return res.json();
}

export async function deleteNotifyOAuth2Token(): Promise<{ status: string }> {
  const res = await apiFetch(`${API_BASE}/notify/oauth2/token`, {
    method: 'DELETE',
  });
  if (!res.ok) throw new Error(`Delete OAuth2 token failed: ${res.statusText}`);
  return res.json();
}

export async function fetchNotifyOAuth2Status(): Promise<{ hasToken: boolean }> {
  const res = await apiFetch(`${API_BASE}/notify/oauth2/status`);
  if (!res.ok) throw new Error(`Fetch OAuth2 status failed: ${res.statusText}`);
  return res.json();
}

export async function uploadGeoIP(file: File): Promise<any> {
  const formData = new FormData();
  formData.append('file', file);
  const res = await apiFetch(`${API_BASE}/conf/geoip`, {
    method: 'POST',
    body: formData,
  });
  if (!res.ok) {
    const err = await res.json().catch(() => ({}));
    throw new Error(err.error || `Upload GeoIP DB failed: ${res.statusText}`);
  }
  return res.json();
}

export async function deleteGeoIP(): Promise<any> {
  const res = await apiFetch(`${API_BASE}/conf/geoip`, {
    method: 'DELETE',
  });
  if (!res.ok) throw new Error(`Delete GeoIP DB failed: ${res.statusText}`);
  return res.json();
}

export async function fetchPollings(): Promise<PollingEnt[]> {
  const res = await apiFetch(`${API_BASE}/pollings`);
  if (!res.ok) throw new Error(`Fetch pollings failed: ${res.statusText}`);
  const list = await res.json();
  return (Array.isArray(list) ? list : []).map(normalizePolling);
}

export async function savePolling(poll: Partial<PollingEnt>): Promise<PollingEnt> {
  const payload: any = {
    ID: poll.id || poll.ID || '',
    NodeID: poll.node_id || poll.NodeID || '',
    Name: poll.name || poll.Name || '',
    Type: poll.type || poll.Type || 'ping',
    State: poll.state ?? poll.State ?? '',
    Mode: poll.mode ?? poll.Mode ?? '',
    Params: poll.params ?? poll.Params ?? '',
    Filter: poll.filter ?? poll.Filter ?? '',
    Extractor: poll.extractor ?? poll.Extractor ?? '',
    Script: poll.script ?? poll.Script ?? '',
    Level: poll.level ?? poll.Level ?? '',
    PollInt: poll.poll_int ?? poll.PollInt ?? 60,
    Timeout: poll.timeout ?? poll.Timeout ?? 1,
    Retry: poll.retry ?? poll.Retry ?? 1,
    LogMode: poll.log_mode ?? poll.LogMode ?? 0,
    FailAction: poll.fail_action ?? poll.FailAction ?? '',
    RepairAction: poll.repair_action ?? poll.RepairAction ?? '',
    AIMode: poll.ai_mode ?? poll.AIMode ?? '',
    VectorCols: poll.vector_cols ?? poll.VectorCols ?? '',
    MqttURL: poll.mqtt_url ?? poll.MqttURL ?? '',
    MqttTopic: poll.mqtt_topic ?? poll.MqttTopic ?? '',
    MqttCols: poll.mqtt_cols ?? poll.MqttCols ?? '',
  };
  if (poll.Result || poll.result) {
    payload.Result = poll.Result ?? poll.result;
  }
  if (poll.LastTime !== undefined || poll.last_time !== undefined) {
    payload.LastTime = poll.LastTime ?? poll.last_time;
  }
  const res = await apiFetch(`${API_BASE}/pollings`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
  if (!res.ok) throw new Error(`Save polling failed: ${res.statusText}`);
  const saved = await res.json();
  return normalizePolling(saved);
}

export async function deletePolling(id: string): Promise<void> {
  const res = await apiFetch(`${API_BASE}/pollings/${id}`, { method: 'DELETE' });
  if (!res.ok) throw new Error(`Delete polling failed: ${res.statusText}`);
}

export interface BulkUpdatePollingsReq {
  ids: string[];
  level?: string;
  log_mode?: number;
  params?: string;
  poll_int?: number;
  timeout?: number;
  retry?: number;
  fail_tolerance?: number;
  repair_tolerance?: number;
  fail_action?: string;
  repair_action?: string;
}

export interface BulkUpdatePollingsResp {
  updated: number;
  not_found: string[];
}

export async function bulkUpdatePollings(req: BulkUpdatePollingsReq): Promise<BulkUpdatePollingsResp> {
  const res = await apiFetch(`${API_BASE}/pollings/bulk`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(req),
  });
  if (!res.ok) {
    let msg = `Bulk update pollings failed: ${res.statusText}`;
    try {
      const errData = await res.json();
      if (errData?.error) msg = errData.error;
    } catch {
      // ignore json parse error
    }
    throw new Error(msg);
  }
  return res.json();
}

export interface PollingLogEnt {
  Time: number;
  PollingID: string;
  State: string;
  Result: Record<string, any>;
}

export interface PollingLogsResp {
  logs: PollingLogEnt[];
  truncated: boolean;
}

export interface STLSeries {
  Seasonal: number[];
  Trend: number[];
  Resid: number[];
}

export interface PollingTimeAnalyzeResp {
  PX2: number;
  TimeH: number[];
  TimePX2: number[];
  StlMapH: Record<string, STLSeries>;
  StlMapPX2: Record<string, STLSeries>;
  FFTH: Record<string, [number, number][]>;
  FFTPX2: Record<string, [number, number][]>;
}

export async function fetchPolling(id: string): Promise<PollingEnt> {
  const res = await apiFetch(`${API_BASE}/pollings/${encodeURIComponent(id)}`);
  if (!res.ok) throw new Error(`Fetch polling failed: ${res.statusText}`);
  const p = await res.json();
  return normalizePolling(p);
}

export async function fetchPollingLogs(
  id: string,
  params: { start?: number; end?: number; limit?: number } = {}
): Promise<PollingLogsResp> {
  const qs = new URLSearchParams();
  if (params.start && params.start > 0) qs.set('start', String(Math.floor(params.start)));
  if (params.end && params.end > 0) qs.set('end', String(Math.floor(params.end)));
  if (params.limit && params.limit > 0) qs.set('limit', String(Math.floor(params.limit)));
  const q = qs.toString();
  const res = await apiFetch(`${API_BASE}/pollings/${encodeURIComponent(id)}/logs${q ? `?${q}` : ''}`);
  if (!res.ok) throw new Error(`Fetch polling logs failed: ${res.statusText}`);
  const data = await res.json();
  return {
    logs: Array.isArray(data?.logs) ? data.logs : [],
    truncated: Boolean(data?.truncated),
  };
}

export async function deletePollingLogs(id: string): Promise<void> {
  const res = await apiFetch(`${API_BASE}/pollings/${encodeURIComponent(id)}/logs`, {
    method: 'DELETE',
  });
  if (!res.ok) {
    const err = await res.json().catch(() => ({}));
    throw new Error(err.error || `Delete polling logs failed: ${res.statusText}`);
  }
}

export async function fetchPollingTimeAnalyze(
  id: string,
  params: { start?: number; end?: number; limit?: number } = {}
): Promise<PollingTimeAnalyzeResp> {
  const qs = new URLSearchParams();
  if (params.start && params.start > 0) qs.set('start', String(Math.floor(params.start)));
  if (params.end && params.end > 0) qs.set('end', String(Math.floor(params.end)));
  if (params.limit && params.limit > 0) qs.set('limit', String(Math.floor(params.limit)));
  const q = qs.toString();
  const res = await apiFetch(`${API_BASE}/pollings/${encodeURIComponent(id)}/time-analyze${q ? `?${q}` : ''}`);
  if (!res.ok) throw new Error(`Fetch polling time analyze failed: ${res.statusText}`);
  const data = await res.json();
  return {
    PX2: Number(data?.PX2 || 120),
    TimeH: Array.isArray(data?.TimeH) ? data.TimeH : [],
    TimePX2: Array.isArray(data?.TimePX2) ? data.TimePX2 : [],
    StlMapH: data?.StlMapH || {},
    StlMapPX2: data?.StlMapPX2 || {},
    FFTH: data?.FFTH || {},
    FFTPX2: data?.FFTPX2 || {},
  };
}

export interface PollingTemplateEnt {
  ID: number;
  Name: string;
  Level: string;
  Type: string;
  Mode: string;
  Params: string;
  Filter: string;
  Extractor: string;
  Script: string;
  Descr: string;
  AutoParam: string;
}

export async function fetchPollingTemplates(lang = ''): Promise<PollingTemplateEnt[]> {
  const effectiveLang = lang || get(locale) || '';
  const q = effectiveLang ? `?lang=${encodeURIComponent(effectiveLang)}` : '';
  const res = await apiFetch(`${API_BASE}/polling/templates${q}`);
  if (!res.ok) throw new Error(`Fetch polling templates failed: ${res.statusText}`);
  const list = await res.json();
  return Array.isArray(list) ? list : [];
}

export async function fetchPollingTemplate(id: number, lang = ''): Promise<PollingTemplateEnt> {
  const effectiveLang = lang || get(locale) || '';
  const q = effectiveLang ? `?lang=${encodeURIComponent(effectiveLang)}` : '';
  const res = await apiFetch(`${API_BASE}/polling/template/${id}${q}`);
  if (!res.ok) throw new Error(`Fetch polling template failed: ${res.statusText}`);
  return res.json();
}

export async function generateAutoPollings(nodeID: string, templateID: number, lang = ''): Promise<PollingEnt[]> {
  const effectiveLang = lang || get(locale) || '';
  const res = await apiFetch(`${API_BASE}/polling/auto`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ nodeID, templateID, lang: effectiveLang }),
  });
  if (!res.ok) throw new Error(`Generate auto pollings failed: ${res.statusText}`);
  const list = await res.json();
  return (Array.isArray(list) ? list : []).map(normalizePolling);
}

export async function fetchAutoGrok(testData: string): Promise<string> {
  const res = await apiFetch(`${API_BASE}/polling/autogrok`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ testData }),
  });
  if (!res.ok) return '';
  const data = await res.json();
  return data.pattern || '';
}

export interface EventLogQueryFilter {
  start?: number;
  end?: number;
  level?: string;
  type?: string;
  nodeId?: string;
  nodeName?: string;
  filter?: string;
  limit?: number;
}

export async function fetchEventLogs(filter?: EventLogQueryFilter): Promise<EventLogEnt[]> {
  const params = new URLSearchParams();
  if (filter) {
    if (filter.start) params.set('start', String(filter.start));
    if (filter.end) params.set('end', String(filter.end));
    if (filter.level && filter.level !== 'all') params.set('level', filter.level);
    if (filter.type && filter.type !== 'all') params.set('type', filter.type);
    if (filter.nodeId) params.set('nodeId', filter.nodeId);
    if (filter.nodeName) params.set('nodeName', filter.nodeName);
    if (filter.filter) params.set('filter', filter.filter);
    if (filter.limit) params.set('limit', String(filter.limit));
  }
  const queryStr = params.toString();
  const res = await apiFetch(`${API_BASE}/logs/events${queryStr ? '?' + queryStr : ''}`);
  if (!res.ok) throw new Error(`Fetch event logs failed: ${res.statusText}`);
  const list = await res.json();
  return (Array.isArray(list) ? list : []).map(normalizeEventLog);
}

export async function deleteEventLogs(): Promise<void> {
  const res = await apiFetch(`${API_BASE}/logs/events`, { method: 'DELETE' });
  if (!res.ok) throw new Error(`Delete event logs failed: ${res.statusText}`);
}

export function normalizeParquetLog(raw: any): ParquetLogRecord {
  if (!raw) return { time: 0, type: '', src: '', log: '' };
  const time = typeof raw.time === 'number' ? raw.time : (typeof raw.Time === 'number' ? raw.Time : 0);
  const type = raw.type || raw.Type || '';
  const src = raw.src || raw.Src || '';
  const log = raw.log || raw.Log || '';

  return {
    ...raw,
    time, Time: time,
    type, Type: type,
    src, Src: src,
    log, Log: log,
  };
}

export interface ParquetLogQueryFilter {
  type?: string;
  filter?: string;
  src?: string;
  start?: number;
  end?: number;
  limit?: number;
  level?: string;
  tag?: string;
}

export async function queryParquetLogs(typeOrFilter: string | ParquetLogQueryFilter = '', filterStr = ''): Promise<ParquetLogRecord[]> {
  const params = new URLSearchParams();
  if (typeof typeOrFilter === 'object') {
    if (typeOrFilter.type) params.set('type', typeOrFilter.type);
    if (typeOrFilter.filter) params.set('filter', typeOrFilter.filter);
    if (typeOrFilter.src) params.set('src', typeOrFilter.src);
    if (typeOrFilter.start) params.set('start', String(typeOrFilter.start));
    if (typeOrFilter.end) params.set('end', String(typeOrFilter.end));
    if (typeOrFilter.limit) params.set('limit', String(typeOrFilter.limit));
    if (typeOrFilter.level && typeOrFilter.level !== 'all') params.set('level', typeOrFilter.level);
    if (typeOrFilter.tag && typeOrFilter.tag !== 'all') params.set('tag', typeOrFilter.tag);
  } else {
    if (typeOrFilter) params.set('type', typeOrFilter);
    if (filterStr) params.set('filter', filterStr);
  }
  const res = await apiFetch(`${API_BASE}/logs/query?${params.toString()}`);
  if (!res.ok) throw new Error(`Query parquet logs failed: ${res.statusText}`);
  const list = await res.json();
  return (Array.isArray(list) ? list : []).map(normalizeParquetLog);
}

export async function deleteParquetLogs(logType: string): Promise<void> {
  const res = await apiFetch(`${API_BASE}/logs/query?type=${encodeURIComponent(logType)}`, { method: 'DELETE' });
  if (!res.ok) throw new Error(`Delete parquet logs failed: ${res.statusText}`);
}

export async function getLogCounts(): Promise<Record<string, number>> {
  const res = await apiFetch(`${API_BASE}/logs/counts`);
  if (!res.ok) return {};
  return res.json();
}

export async function askAI(prompt: string, system = ''): Promise<string> {
  const res = await apiFetch(`${API_BASE}/ai/ask`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ prompt, system }),
  });
  if (!res.ok) {
    const err = await res.json().catch(() => ({ error: res.statusText }));
    throw new Error(err.error || res.statusText);
  }
  const data = await res.json();
  return data.answer;
}

export interface DiagnoseAlertParams {
  event_log_id?: string;
  alert_event: string;
  node_id?: string;
  node_context?: string;
  type?: string;
  level?: string;
  time?: number;
  lang?: string;
}

export async function diagnoseAlert(
  paramsOrEvent: DiagnoseAlertParams | string,
  nodeContext = '',
  lang = 'ja'
): Promise<string> {
  let body: any;
  if (typeof paramsOrEvent === 'string') {
    body = { alert_event: paramsOrEvent, node_context: nodeContext, lang };
  } else {
    body = paramsOrEvent;
  }
  const res = await apiFetch(`${API_BASE}/ai/diagnose`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  if (!res.ok) {
    const err = await res.json().catch(() => ({ error: res.statusText }));
    throw new Error(err.error || res.statusText);
  }
  const data = await res.json();
  return data.diagnosis;
}

export async function diagnoseNodeAI(nodeId: string, lang = 'ja', probeResult?: any): Promise<string> {
  const res = await apiFetch(`${API_BASE}/ai/diagnose/node`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ node_id: nodeId, lang, probe_result: probeResult }),
  });
  if (!res.ok) {
    const err = await res.json().catch(() => ({ error: res.statusText }));
    throw new Error(err.error || res.statusText);
  }
  const data = await res.json();
  return data.diagnosis;
}

export interface AssistPollingResp {
  template_id: number;
  name: string;
  type: string;
  mode: string;
  params: string;
  filter: string;
  extractor: string;
  script: string;
  level: string;
  poll_int: number;
  timeout: number;
  retry: number;
  advice: string;
  error?: string;
}

export async function assistPolling(nodeId: string, prompt: string, lang = 'ja'): Promise<AssistPollingResp> {
  const res = await apiFetch(`${API_BASE}/ai/polling/assist`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ node_id: nodeId, prompt, lang }),
  });
  if (!res.ok) {
    const err = await res.json().catch(() => ({ error: res.statusText }));
    throw new Error(err.error || res.statusText);
  }
  return await res.json();
}

export interface PollingScriptResp {
  script: string;
  explanation: string;
}

export async function generatePollingScript(
  type: string,
  mode: string,
  purpose: string,
  lang = 'ja'
): Promise<PollingScriptResp> {
  const res = await apiFetch(`${API_BASE}/ai/polling/script`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ type, mode, purpose, lang }),
  });
  if (!res.ok) {
    const err = await res.json().catch(() => ({ error: res.statusText }));
    throw new Error(err.error || res.statusText);
  }
  return await res.json();
}

export interface MIBSearchResp {
  object_name: string;
  oid: string;
  description?: string;
}

export async function searchMIB(prompt: string, lang = 'ja'): Promise<MIBSearchResp> {
  const res = await apiFetch(`${API_BASE}/ai/mib/search`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ prompt, lang }),
  });
  if (!res.ok) {
    const err = await res.json().catch(() => ({ error: res.statusText }));
    throw new Error(err.error || res.statusText);
  }
  return await res.json();
}

export async function explainMIB(queryType: string, oid: string, resultText: string, lang = 'ja'): Promise<string> {
  const res = await apiFetch(`${API_BASE}/ai/mib/explain`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ query_type: queryType, oid, result_text: resultText, lang }),
  });
  if (!res.ok) {
    const err = await res.json().catch(() => ({ error: res.statusText }));
    throw new Error(err.error || res.statusText);
  }
  const data = await res.json();
  return data.explanation;
}

export async function explainPing(
  targetIp: string,
  results: any[],
  mode = 'normal',
  tab = 'rtt',
  lang = 'ja'
): Promise<string> {
  const res = await apiFetch(`${API_BASE}/ai/explain/ping`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ target_ip: targetIp, results, mode, tab, lang }),
  });
  if (!res.ok) {
    const err = await res.json().catch(() => ({ error: res.statusText }));
    throw new Error(err.error || res.statusText);
  }
  const data = await res.json();
  return data.explanation;
}

export async function explainReport(reportType: string, data: any, tab = '', lang = 'ja'): Promise<string> {
  const res = await apiFetch(`${API_BASE}/ai/explain/report`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ report_type: reportType, data, tab, lang }),
  });
  if (!res.ok) {
    const err = await res.json().catch(() => ({ error: res.statusText }));
    throw new Error(err.error || res.statusText);
  }
  const dataRes = await res.json();
  return dataRes.explanation;
}

export interface PingResult {
  Stat: number;
  TimeStamp: number;
  Time: number; // nanoseconds
  Size: number;
  SendTTL: number;
  RecvTTL: number;
  RecvSrc: string;
  Loc: string;
}

export async function execPing(ip: string, size = 64, ttl = 64): Promise<PingResult> {
  const res = await apiFetch(`${API_BASE}/tools/ping`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ ip, size, ttl }),
  });
  if (!res.ok) throw new Error(`Ping failed: ${res.statusText}`);
  return res.json();
}

export async function sendWol(mac: string, ip = '255.255.255.255', nodeId = ''): Promise<{ status: string }> {
  const res = await apiFetch(`${API_BASE}/tools/wol`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ mac, ip, node_id: nodeId }),
  });
  if (!res.ok) throw new Error(`WOL failed: ${res.statusText}`);
  return res.json();
}

// OpenTelemetry (OTel) Models
export interface OTelMetricDataPointEnt {
  Start: number;
  Time: number;
  Attributes: string[];
  Count?: number;
  BucketCounts?: number[];
  ExplicitBounds?: number[];
  Sum?: number;
  Min?: number;
  Max?: number;
  Gauge?: number;
  Positive?: number[];
  Negative?: number[];
  Scale?: number;
  ZeroCount?: number;
  ZeroThreshold?: number;
  Index: number;
}

export interface OTelMetricEnt {
  Host: string;
  Service: string;
  Scope: string;
  Name: string;
  Type: string;
  Description: string;
  Unit: string;
  DataPoints?: OTelMetricDataPointEnt[];
  Count: number;
  First: number;
  Last: number;
}

export interface OTelTraceSpanEnt {
  SpanID: string;
  ParentSpanID: string;
  Host: string;
  Service: string;
  Scope: string;
  Name: string;
  Start: number;
  End: number;
  Dur: number;
  Attributes: string[];
}

export interface OTelTraceEnt {
  Bucket: string;
  TraceID: string;
  Start: number;
  End: number;
  Dur: number;
  Spans: OTelTraceSpanEnt[];
  Last: number;
}

export interface OTelTraceSummaryEnt {
  Bucket: string;
  TraceID: string;
  Hosts: string;
  Services: string;
  Scopes: string;
  Start: number;
  End: number;
  Dur: number;
  NumSpan: number;
}

export interface OTelTraceDAGNodeEnt {
  Name: string;
  Count: number;
}

export interface OTelTraceDAGLinkEnt {
  Src: string;
  Dst: string;
  Count: number;
}

export interface OTelTraceDAGEnt {
  Nodes: OTelTraceDAGNodeEnt[];
  Links: OTelTraceDAGLinkEnt[];
}

export interface OTelLogEnt {
  time: number;
  host: string;
  service: string;
  scope: string;
  traceId: string;
  spanId: string;
  severity: number;
  severityText: string;
  message: string;
  attributes?: Record<string, string>;
}

// OTel API Functions
export async function fetchOTelMetrics(): Promise<OTelMetricEnt[]> {
  try {
    const res = await apiFetch(`${API_BASE}/otel/metrics`);
    if (!res.ok) return [];
    const data = await res.json();
    return Array.isArray(data) ? data : [];
  } catch {
    return [];
  }
}

export async function fetchOTelMetricDetail(host: string, service: string, scope: string, name: string): Promise<OTelMetricEnt | null> {
  try {
    const params = new URLSearchParams({ host, service, scope, name });
    const res = await apiFetch(`${API_BASE}/otel/metrics/detail?${params}`);
    if (!res.ok) return null;
    return res.json();
  } catch {
    return null;
  }
}

export async function deleteOTelMetric(host: string, service: string, scope: string, name: string): Promise<boolean> {
  try {
    const params = new URLSearchParams({ host, service, scope, name });
    const res = await apiFetch(`${API_BASE}/otel/metrics?${params}`, { method: 'DELETE' });
    return res.ok;
  } catch {
    return false;
  }
}

export async function fetchOTelTraceBuckets(): Promise<string[]> {
  try {
    const res = await apiFetch(`${API_BASE}/otel/traces/buckets`);
    if (!res.ok) return [];
    const data = await res.json();
    return Array.isArray(data) ? data : [];
  } catch {
    return [];
  }
}

export async function fetchOTelTraces(buckets?: string[], limit = 5000): Promise<OTelTraceSummaryEnt[]> {
  try {
    const params = new URLSearchParams();
    if (buckets && buckets.length > 0) {
      for (const b of buckets) {
        params.append('bucket', b);
      }
    }
    if (limit) {
      params.set('limit', String(limit));
    }
    const res = await apiFetch(`${API_BASE}/otel/traces?${params}`);
    if (!res.ok) return [];
    const data = await res.json();
    return Array.isArray(data) ? data : [];
  } catch {
    return [];
  }
}

export async function fetchOTelTraceDetail(bucket: string, traceId: string): Promise<OTelTraceEnt | null> {
  try {
    const params = new URLSearchParams({ bucket, traceId });
    const res = await apiFetch(`${API_BASE}/otel/traces/detail?${params}`);
    if (!res.ok) return null;
    return res.json();
  } catch {
    return null;
  }
}

export async function fetchOTelDAG(buckets?: string[]): Promise<OTelTraceDAGEnt> {
  try {
    const res = await apiFetch(`${API_BASE}/otel/traces/dag`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ buckets: buckets || [] }),
    });
    if (!res.ok) return { Nodes: [], Links: [] };
    const data = await res.json();
    return {
      Nodes: Array.isArray(data?.Nodes) ? data.Nodes : [],
      Links: Array.isArray(data?.Links) ? data.Links : [],
    };
  } catch {
    return { Nodes: [], Links: [] };
  }
}

export async function fetchOTelLogs(params: { filter?: string; src?: string; start?: number; end?: number; limit?: number }): Promise<ParquetLogRecord[]> {
  try {
    const q = new URLSearchParams();
    if (params.filter) q.set('filter', params.filter);
    if (params.src) q.set('src', params.src);
    if (params.start) q.set('start', String(params.start));
    if (params.end) q.set('end', String(params.end));
    if (params.limit) q.set('limit', String(params.limit));
    const res = await apiFetch(`${API_BASE}/otel/logs?${q}`);
    if (!res.ok) return [];
    const data = await res.json();
    return (Array.isArray(data) ? data : []).map(normalizeParquetLog);
  } catch {
    return [];
  }
}

export async function deleteAllOTelData(): Promise<boolean> {
  const res = await apiFetch(`${API_BASE}/otel/all`, { method: 'DELETE' });
  return res.ok;
}

// MQTT Statistics
export interface MqttStatEnt {
  ID: string;
  State: string; // normal, warn, low
  ClientID: string;
  Topic: string;
  Remote: string;
  Count: number;
  Bytes: number;
  First: number;
  Last: number;
  Value: string;
}

export async function fetchMqttStats(): Promise<MqttStatEnt[]> {
  try {
    const res = await apiFetch(`${API_BASE}/mqtt/stats`);
    if (!res.ok) return [];
    const data = await res.json();
    return Array.isArray(data) ? data : [];
  } catch {
    return [];
  }
}

export async function deleteMqttStats(ids: string[]): Promise<boolean> {
  try {
    const res = await apiFetch(`${API_BASE}/mqtt/stats`, {
      method: 'DELETE',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ ids }),
    });
    return res.ok;
  } catch {
    return false;
  }
}

export async function deleteAllMqttStats(): Promise<boolean> {
  try {
    const res = await apiFetch(`${API_BASE}/mqtt/stats/all`, { method: 'DELETE' });
    return res.ok;
  } catch {
    return false;
  }
}

export async function fetchMqttLogs(params: {
  filter?: string;
  src?: string;
  start?: number;
  end?: number;
  limit?: number;
}): Promise<ParquetLogRecord[]> {
  try {
    const q = new URLSearchParams();
    q.set('type', 'mqtt');
    if (params.filter) q.set('filter', params.filter);
    if (params.src) q.set('src', params.src);
    if (params.start) q.set('start', String(params.start));
    if (params.end) q.set('end', String(params.end));
    if (params.limit) q.set('limit', String(params.limit));
    const res = await apiFetch(`${API_BASE}/logs/query?${q}`);
    if (!res.ok) return [];
    const data = await res.json();
    return (Array.isArray(data) ? data : []).map(normalizeParquetLog);
  } catch {
    return [];
  }
}

export async function deleteMqttLogs(): Promise<boolean> {
  try {
    const res = await apiFetch(`${API_BASE}/logs/query?type=mqtt`, { method: 'DELETE' });
    return res.ok;
  } catch {
    return false;
  }
}

export interface IPAMSubnetBlock {
  Subnet: string;
  Size: number;
  Used: number;
  Usage: number;
}

export interface IPAMRangeEnt {
  Range: string;
  StartIP: string;
  EndIP: string;
  Size: number;
  Used: number;
  Usage: number;
  UsedIP: number[]; // 100 slots (0..99%)
  Subnets?: IPAMSubnetBlock[];
}

export interface IPAMReportResp {
  Ranges: IPAMRangeEnt[];
  TotalRanges: number;
  TotalSize: number;
  TotalUsed: number;
  TotalUsage: number;
}

export async function fetchIPAM(): Promise<IPAMReportResp> {
  try {
    const res = await apiFetch(`${API_BASE}/ipam`);
    if (!res.ok) {
      return { Ranges: [], TotalRanges: 0, TotalSize: 0, TotalUsed: 0, TotalUsage: 0 };
    }
    return await res.json();
  } catch {
    return { Ranges: [], TotalRanges: 0, TotalSize: 0, TotalUsed: 0, TotalUsage: 0 };
  }
}

export interface VPanelPortEnt {
  Index: number;
  Name: string;
  State: string; // up, down, off
  Speed: number;
  InBytes?: number;
  OutBytes?: number;
  InPackets?: number;
  OutPackets?: number;
  InError?: number;
  OutError?: number;
  Type?: number;
  Admin?: number;
  Oper?: number;
  MAC?: string;
  LastChanged?: number;
}

export interface NodePortsResp {
  supported: boolean;
  reason?: string;
  message?: string;
  error?: string;
  ports?: VPanelPortEnt[];
}

export interface NetworkPortsResp extends NodePortsResp {
  power?: boolean;
}

export interface FDBTableEnt {
  MAC: string;
  VLanID: number;
  Port: number;
  IfIndex: number;
  PortName?: string;
  Node: string;
  Vendor: string;
}

export interface NetworkFDBResp {
  supported: boolean;
  reason?: string;
  message?: string;
  error?: string;
  fdb?: FDBTableEnt[];
}

export interface HrSystem {
  Index: number;
  Key: string;
  Value: string;
}

export interface HrStorage {
  Index: string;
  Type: string;
  Descr: string;
  Size: number;
  Used: number;
  Unit: number;
  Rate: number;
}

export interface HrDevice {
  Index: string;
  Type: string;
  Descr: string;
  Status: string;
  Errors: string;
}

export interface HrFileSystem {
  Index: string;
  Type: string;
  Mount: string;
  Remote: string;
  Bootable: number;
  Access: number;
}

export interface HrProcess {
  PID: string;
  Name: string;
  Type: string;
  Status: string;
  Path: string;
  Param: string;
  CPU: number;
  Mem: number;
}

export interface HostResourceEnt {
  System: HrSystem[];
  Storage: HrStorage[];
  Device: HrDevice[];
  FileSystem: HrFileSystem[];
  Process: HrProcess[];
}

export interface NodeHostResourceResp {
  supported: boolean;
  reason?: string;
  message?: string;
  error?: string;
  data?: HostResourceEnt;
}

export async function fetchNodePorts(nodeId: string): Promise<NodePortsResp> {
  try {
    const res = await apiFetch(`${API_BASE}/nodes/${encodeURIComponent(nodeId)}/ports`);
    if (!res.ok) {
      return { supported: false, error: `HTTP ${res.status}` };
    }
    return await res.json();
  } catch (err: any) {
    return { supported: false, error: String(err?.message || err) };
  }
}

export async function fetchNetworkPorts(networkId: string): Promise<NetworkPortsResp> {
  try {
    const res = await apiFetch(`${API_BASE}/networks/${encodeURIComponent(networkId)}/ports`);
    if (!res.ok) {
      return { supported: false, error: `HTTP ${res.status}` };
    }
    return await res.json();
  } catch (err: any) {
    return { supported: false, error: String(err?.message || err) };
  }
}

export async function fetchNetworkFDB(networkId: string): Promise<NetworkFDBResp> {
  try {
    const res = await apiFetch(`${API_BASE}/networks/${encodeURIComponent(networkId)}/fdb`);
    if (!res.ok) {
      return { supported: false, error: `HTTP ${res.status}` };
    }
    return await res.json();
  } catch (err: any) {
    return { supported: false, error: String(err?.message || err) };
  }
}

export async function fetchNodeHostResource(nodeId: string): Promise<NodeHostResourceResp> {
  try {
    const res = await apiFetch(`${API_BASE}/nodes/${encodeURIComponent(nodeId)}/hostresource`);
    if (!res.ok) {
      return { supported: false, error: `HTTP ${res.status}` };
    }
    return await res.json();
  } catch (err: any) {
    return { supported: false, error: String(err?.message || err) };
  }
}

export interface BackImageEnt {
  X: number;
  Y: number;
  Width: number;
  Height: number;
  Path: string;
}

export async function checkAllPollings(): Promise<{ status: string; count: number }> {
  const res = await apiFetch(`${API_BASE}/polling/check-all`, { method: "POST" });
  if (!res.ok) throw new Error(`Check all pollings failed: ${res.statusText}`);
  return await res.json();
}

export async function checkNodePollings(nodeId: string): Promise<{ status: string; count: number }> {
  const res = await apiFetch(`${API_BASE}/polling/check/${encodeURIComponent(nodeId)}`, { method: "POST" });
  if (!res.ok) throw new Error(`Check node pollings failed: ${res.statusText}`);
  return res.json();
}

export interface MIBInfoEnt {
  oid: string;
  type: string;
  description: string;
  descriptionJa?: string;
  descriptionEn?: string;
  units?: string;
  enum?: string;
}

export interface MIBTreeEnt {
  oid: string;
  name: string;
  mibInfo?: MIBInfoEnt;
  children?: MIBTreeEnt[];
}

export interface SNMPToolResult {
  name?: string;
  oid: string;
  type: string;
  value: string;
  mib?: MIBInfoEnt;
}

export interface MIBModuleEnt {
  type: string;
  file: string;
  name: string;
  error?: string;
  Type?: string;
  File?: string;
  Name?: string;
  Error?: string;
}

export async function fetchMIBTree(): Promise<MIBTreeEnt[]> {
  const res = await apiFetch(`${API_BASE}/mib/tree`);
  if (!res.ok) throw new Error(`Fetch MIB tree failed: ${res.statusText}`);
  return res.json();
}

export async function fetchMIBModules(): Promise<MIBModuleEnt[]> {
  const res = await apiFetch(`${API_BASE}/mib/modules`);
  if (!res.ok) throw new Error(`Fetch MIB modules failed: ${res.statusText}`);
  return res.json();
}

export async function uploadMIBModule(file: File): Promise<MIBModuleEnt[]> {
  const fd = new FormData();
  fd.append("file", file);
  const res = await apiFetch(`${API_BASE}/mib/upload`, {
    method: "POST",
    body: fd,
  });
  if (!res.ok) {
    const err = await res.json().catch(() => ({ error: res.statusText }));
    throw new Error(err.error || `Upload MIB failed: ${res.statusText}`);
  }
  return res.json();
}

export async function deleteMIBModule(file: string): Promise<MIBModuleEnt[]> {
  const res = await apiFetch(`${API_BASE}/mib/modules`, {
    method: "DELETE",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ file }),
  });
  if (!res.ok) {
    const err = await res.json().catch(() => ({ error: res.statusText }));
    throw new Error(err.error || `Delete MIB failed: ${res.statusText}`);
  }
  return res.json();
}

export async function reloadMIBModules(): Promise<MIBModuleEnt[]> {
  const res = await apiFetch(`${API_BASE}/mib/reload`, {
    method: "POST",
  });
  if (!res.ok) {
    const err = await res.json().catch(() => ({ error: res.statusText }));
    throw new Error(err.error || `Reload MIBs failed: ${res.statusText}`);
  }
  return res.json();
}

export async function runSNMPTool(
  target: { nodeId?: string; networkId?: string },
  oid: string,
  mode: "get" | "getnext" | "walk" | "table" = "walk",
  raw = false
): Promise<SNMPToolResult[]> {
  const res = await apiFetch(`${API_BASE}/tools/snmp`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ node_id: target.nodeId, network_id: target.networkId, oid, mode, raw }),
  });
  if (!res.ok) {
    const err = await res.json().catch(() => ({ error: res.statusText }));
    throw new Error(err.error || `SNMP request failed: ${res.statusText}`);
  }
  return res.json();
}

export async function checkNetwork(id: string): Promise<NetworkEnt> {
  const res = await apiFetch(`${API_BASE}/networks/${encodeURIComponent(id)}/check`, { method: "POST" });
  if (!res.ok) {
    const err = await res.json().catch(() => ({ error: res.statusText }));
    throw new Error(err.error || `Network check failed: ${res.statusText}`);
  }
  return normalizeNetwork(await res.json());
}

export interface GNMICapabilitiesEnt {
  version: string;
  encodings: string;
  models: { name: string; organization: string; version: string }[];
}

export interface GNMIValueEnt {
  Path: string;
  Value: string;
  Index?: string;
}

export async function fetchGNMICapabilities(nodeId: string, target?: string): Promise<GNMICapabilitiesEnt> {
  const res = await apiFetch(`${API_BASE}/tools/gnmi/capabilities`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ node_id: nodeId, target }),
  });
  if (!res.ok) {
    const err = await res.json().catch(() => ({ error: res.statusText }));
    throw new Error(err.error || `gNMI capabilities failed: ${res.statusText}`);
  }
  return res.json();
}

export async function runGNMIGet(nodeId: string, path: string, encoding: string, target?: string): Promise<GNMIValueEnt[]> {
  const res = await apiFetch(`${API_BASE}/tools/gnmi/get`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ node_id: nodeId, path, encoding, target }),
  });
  if (!res.ok) {
    const err = await res.json().catch(() => ({ error: res.statusText }));
    throw new Error(err.error || `gNMI Get failed: ${res.statusText}`);
  }
  return res.json();
}

export async function updateNodePositions(positions: { ID: string; X: number; Y: number }[]): Promise<any> {
  const res = await apiFetch(`${API_BASE}/nodes/positions`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(positions),
  });
  return await res.json();
}

export async function applyAutoLayout(mode: number): Promise<{ count: number; hasUndo: boolean }> {
  const res = await apiFetch(`${API_BASE}/map/autolayout`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ mode }),
  });
  return await res.json();
}

export async function undoAutoLayout(): Promise<{ count: number; hasUndo: boolean }> {
  const res = await apiFetch(`${API_BASE}/map/autolayout/undo`, {
    method: "POST",
  });
  return await res.json();
}

export async function checkUndoAutoLayout(): Promise<{ hasUndo: boolean }> {
  const res = await apiFetch(`${API_BASE}/map/autolayout/undo`);
  return await res.json();
}

export async function fetchBackImage(): Promise<BackImageEnt> {
  const res = await apiFetch(`${API_BASE}/map/backimage`);
  return await res.json();
}

export async function saveBackImage(bi: BackImageEnt): Promise<BackImageEnt> {
  const res = await apiFetch(`${API_BASE}/map/backimage`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(bi),
  });
  return await res.json();
}

export async function deleteBackImage(): Promise<any> {
  const res = await apiFetch(`${API_BASE}/map/backimage`, {
    method: "DELETE",
  });
  return await res.json();
}

export async function uploadBackImage(file: File): Promise<{ path: string }> {
  const fd = new FormData();
  fd.append("image", file);
  const res = await apiFetch(`${API_BASE}/map/backimage/upload`, {
    method: "POST",
    body: fd,
  });
  return await res.json();
}

export async function importMapData(data: {
  nodes?: any[];
  lines?: any[];
  networks?: any[];
  drawItems?: any[];
}): Promise<any> {
  const res = await apiFetch(`${API_BASE}/map/import`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
  return await res.json();
}

// Discovery Interfaces and APIs
export interface SnmpConfEnt {
  SnmpMode: string;
  Community: string;
  SnmpUser: string;
  SnmpPassword?: string;
}

export interface DiscoverConfEnt {
  StartIP: string;
  EndIP: string;
  Mode?: string;
  SeedIPs?: string[];
  MaxHops?: number;
  AllowedCIDRs?: string[];
  Timeout: number;
  Retry: number;
  X: number;
  Y: number;
  AddPolling: boolean;
  PortScan: boolean;
  ReCheck: boolean;
  AddNetwork: boolean;
  AutoDetect: boolean;
  AutoDetectAI: boolean;
  AutoLine: number;
  AutoLayout: number;
  SnmpConfigs: SnmpConfEnt[];
}

export interface DiscoverStat {
  Running: boolean;
  Mode?: string;
  Phase?: string;
  Total: number;
  Sent: number;
  Found: number;
  Snmp: number;
  Web: number;
  Mail: number;
  SSH: number;
  File: number;
  RDP: number;
  LDAP: number;
  Wait: number;
  Depth?: number;
  MaxDepth?: number;
  MaxNodes?: number;
  StartTime: number;
  Now: number;
}

export async function getDiscoverConf(): Promise<DiscoverConfEnt> {
  const res = await apiFetch(`${API_BASE}/discover/conf`);
  return await res.json();
}

export async function saveDiscoverConf(conf: DiscoverConfEnt): Promise<DiscoverConfEnt> {
  const res = await apiFetch(`${API_BASE}/discover/conf`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(conf),
  });
  return await res.json();
}

export async function startDiscover(conf: DiscoverConfEnt): Promise<{ ok: boolean }> {
  const res = await apiFetch(`${API_BASE}/discover/start`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(conf),
  });
  return await res.json();
}

export async function stopDiscover(): Promise<{ ok: boolean }> {
  const res = await apiFetch(`${API_BASE}/discover/stop`, {
    method: "POST",
  });
  return await res.json();
}

export async function getDiscoverStats(): Promise<DiscoverStat> {
  const res = await apiFetch(`${API_BASE}/discover/stat`);
  return await res.json();
}

export async function getDiscoverAddressRange(): Promise<string[]> {
  const res = await apiFetch(`${API_BASE}/discover/ranges`);
  return await res.json();
}

// RMON Statistics
export interface RmonEtherStatsEnt {
  Index: number;
  DataSource: string;
  DropEvents: number;
  Octets: number;
  Pkts: number;
  BroadcastPkts: number;
  MulticastPkts: number;
  CRCAlignErrors: number;
  UndersizePkts: number;
  OversizePkts: number;
  Fragments: number;
  Jabbers: number;
  Collisions: number;
  Pkts64Octets: number;
  Pkts65to127Octets: number;
  Pkts128to255Octets: number;
  Pkts256to511Octets: number;
  Pkts512to1023Octets: number;
  Pkts1024to1518Octets: number;
  Status: string;
}

export interface NodeRmonResp {
  supported: boolean;
  reason?: string;
  message?: string;
  error?: string;
  stats?: RmonEtherStatsEnt[];
}

export async function fetchNodeRmon(nodeId: string): Promise<NodeRmonResp> {
  try {
    const res = await apiFetch(`${API_BASE}/nodes/${encodeURIComponent(nodeId)}/rmon`);
    if (!res.ok) {
      return { supported: false, error: res.statusText, stats: [] };
    }
    return await res.json();
  } catch (err: any) {
    return { supported: false, error: err?.message || String(err), stats: [] };
  }
}

// Node Diagnostic Health Probes
export interface PingDiagnoseResult {
  success: boolean;
  sent: number;
  received: number;
  loss: number;
  avgRtt: number;
  error?: string;
}

export interface SNMPDiagnoseResult {
  configured: boolean;
  success: boolean;
  sysDescr?: string;
  sysUpTime?: string;
  rtt: number;
  error?: string;
}

export interface WebPortDiagnose {
  port: number;
  success: boolean;
  statusCode: number;
  rtt: number;
  certIssuer?: string;
  remainingDays?: number;
  error?: string;
}

export interface NodeDiagnoseResult {
  nodeId: string;
  nodeName: string;
  ip: string;
  status: "healthy" | "warning" | "critical";
  ping: PingDiagnoseResult;
  snmp: SNMPDiagnoseResult;
  web: {
    http?: WebPortDiagnose;
    https?: WebPortDiagnose;
  };
  summary: string;
  time: string;
}

export async function diagnoseNode(nodeId: string): Promise<NodeDiagnoseResult> {
  const res = await apiFetch(`${API_BASE}/nodes/${encodeURIComponent(nodeId)}/diagnose`, {
    method: "POST",
  });
  if (!res.ok) {
    throw new Error(`Diagnose failed: ${res.statusText}`);
  }
  return await res.json();
}

// Certificate Monitors (External TLS Endpoints)
export interface CertMonitorEnt {
  id: string;
  state: "normal" | "warn" | "error";
  target: string;
  port: number;
  subject: string;
  issuer: string;
  serialNumber: string;
  verify: boolean;
  notAfter: number;
  notBefore: number;
  error: string;
  firstTime: number;
  lastTime: number;
}

export async function fetchCertMonitors(): Promise<CertMonitorEnt[]> {
  try {
    const res = await apiFetch(`${API_BASE}/cert_monitors`);
    if (!res.ok) return [];
    const data = await res.json();
    return Array.isArray(data) ? data : [];
  } catch {
    return [];
  }
}

export async function saveCertMonitor(ent: Partial<CertMonitorEnt>): Promise<CertMonitorEnt> {
  const res = await apiFetch(`${API_BASE}/cert_monitors`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(ent),
  });
  if (!res.ok) throw new Error(`Save cert monitor failed: ${res.statusText}`);
  return await res.json();
}

export async function deleteCertMonitor(id: string): Promise<void> {
  const res = await apiFetch(`${API_BASE}/cert_monitors/${encodeURIComponent(id)}`, {
    method: "DELETE",
  });
  if (!res.ok) throw new Error(`Delete cert monitor failed: ${res.statusText}`);
}

export async function checkCertMonitors(): Promise<CertMonitorEnt[]> {
  const res = await apiFetch(`${API_BASE}/cert_monitors/check`, {
    method: "POST",
  });
  if (!res.ok) throw new Error(`Check cert monitors failed: ${res.statusText}`);
  return await res.json();
}

export interface LocConfEnt {
  Style: string;
  Center: string;
  Zoom: number;
  IconSize: number;
}

export async function fetchLocConf(): Promise<LocConfEnt> {
  try {
    const res = await apiFetch(`${API_BASE}/conf/loc`);
    if (!res.ok) throw new Error();
    return await res.json();
  } catch {
    return {
      Style: "",
      Center: "139.75,35.68",
      Zoom: 10,
      IconSize: 24,
    };
  }
}

export async function saveLocConf(conf: LocConfEnt): Promise<boolean> {
  try {
    const res = await apiFetch(`${API_BASE}/conf/loc`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(conf),
    });
    return res.ok;
  } catch {
    return false;
  }
}

export interface AIListEnt {
  ID: string;
  Node: string;
  Polling: string;
  Score: number;
  Count: number;
  LastTime: number;
}

export interface AIResultEnt {
  PollingID: string;
  ScoreData: [number, number][];
  LastTime: number;
}

export async function fetchAIList(): Promise<AIListEnt[]> {
  const res = await apiFetch(`${API_BASE}/ai/list`);
  if (!res.ok) {
    throw new Error(`Failed to fetch AI list: ${res.statusText}`);
  }
  return await res.json();
}

export async function fetchAIResult(id: string): Promise<AIResultEnt> {
  const res = await apiFetch(`${API_BASE}/ai/result/${encodeURIComponent(id)}`);
  if (!res.ok) {
    throw new Error(`Failed to fetch AI result: ${res.statusText}`);
  }
  return await res.json();
}

export async function deleteAIResult(id: string): Promise<void> {
  const res = await apiFetch(`${API_BASE}/ai/result/${encodeURIComponent(id)}`, {
    method: "DELETE",
  });
  if (!res.ok) {
    throw new Error(`Failed to delete AI result: ${res.statusText}`);
  }
}

export async function recheckAI(): Promise<AIListEnt[]> {
  const res = await apiFetch(`${API_BASE}/ai/recheck`, {
    method: "POST",
  });
  if (!res.ok) {
    throw new Error(`Failed to recheck AI: ${res.statusText}`);
  }
  return await res.json();
}

// Log-derived Reports Types & Functions
export interface RSSIEnt {
  Value: number;
  Time: number;
}

export interface ScoreInfo {
  Penalty: number;
  Score: number;
  ValidScore: boolean;
}

export interface WifiAPEnt {
  ID: string;
  Host: string;
  BSSID: string;
  SSID: string;
  Channel: string;
  Info: string;
  Vendor: string;
  Count: number;
  Change: number;
  RSSI: RSSIEnt[];
  FirstTime: number;
  LastTime: number;
}

export interface BlueDeviceEnt {
  ID: string;
  Host: string;
  Address: string;
  AddressType: string;
  Name: string;
  Vendor: string;
  Info: string;
  Count: number;
  RSSI: RSSIEnt[];
  FirstTime: number;
  LastTime: number;
}

export interface EnvDataEnt {
  Time: number;
  RSSI: number;
  Temp: number;
  Humidity: number;
  Illuminance: number;
  BarometricPressure: number;
  Sound: number;
  ETVOC: number;
  ECo2: number;
  Battery: number;
}

export interface EnvMonitorEnt {
  ID: string;
  Host: string;
  Address: string;
  Name: string;
  Count: number;
  EnvData: EnvDataEnt[];
  FirstTime: number;
  LastTime: number;
}

export interface EarthEnvDataEnt {
  Time: number;
  State: string;
  Temp?: number;
  Humidity?: number;
  Pressure?: number;
  PressureMSL?: number;
  PressureDiff3h?: number;
  CAPE?: number;
  WindSpeed?: number;
  WindGust?: number;
  Precipitation?: number;
  WeatherCode?: number;
  Intensity?: number;
  MaxIntensity?: number;
  Magnitude?: number;
  DepthKm?: number;
  DistanceKm?: number;
  Hypocenter?: string;
  QuakeTime?: string;
  StrikeCount?: number;
  CloseCount?: number;
  CGCount?: number;
  ICCount?: number;
  NearestKm?: number;
  XrayFlux?: number;
  FlareScore?: number;
  FlareClass?: string;
  KpIndex?: number;
  GScale?: number;
}

export interface EarthEnvMonitorEnt {
  ID: string;
  PollingID: string;
  NodeID: string;
  Host: string;
  Address: string;
  Mode: string;
  Name: string;
  Location: string;
  Summary: string;
  State: string;
  Count: number;
  Data: EarthEnvDataEnt[];
  FirstTime: number;
  LastTime: number;
}

export interface PowerMonitorDataEnt {
  Time: number;
  Load: number;
  Switch: boolean;
  Over: boolean;
  RSSI: number;
}

export interface PowerMonitorEnt {
  ID: string;
  Host: string;
  Address: string;
  Name: string;
  Count: number;
  Data: PowerMonitorDataEnt[];
  FirstTime: number;
  LastTime: number;
}

export interface MotionSensorDataEnt {
  Time: number;
  Event: string;
  Moving: boolean;
  Light: boolean;
  Battery: number;
  LastMove: number;
  LastMoveDiff: number;
  RSSI: number;
}

export interface MotionSensorEnt {
  ID: string;
  Host: string;
  Address: string;
  Name: string;
  Count: number;
  Data: MotionSensorDataEnt[];
  FirstTime: number;
  LastTime: number;
}

export interface EtherTypeEnt {
  ID: string;
  Host: string;
  Type: string;
  Name: string;
  Count: number;
  FirstTime: number;
  LastTime: number;
}

export interface DNSQEnt {
  ID: string;
  Host: string;
  Type: string;
  Server: string;
  Name: string;
  Count: number;
  Change: number;
  LastClient: string;
  LastMAC: string;
  FirstTime: number;
  LastTime: number;
}

export interface RADIUSFlowEnt extends ScoreInfo {
  ID: string;
  Client: string;
  ClientName: string;
  ClientNodeID: string;
  Server: string;
  ServerName: string;
  ServerNodeID: string;
  Accept: number;
  Reject: number;
  Request: number;
  Challenge: number;
  Count: number;
  FirstTime: number;
  LastTime: number;
  UpdateTime: number;
}

export interface TLSFlowEnt extends ScoreInfo {
  ID: string;
  Client: string;
  ClientName: string;
  ClientNodeID: string;
  ClientLoc: string;
  Server: string;
  ServerName: string;
  ServerNodeID: string;
  ServerLoc: string;
  Service: string;
  Version: string;
  Cipher: string;
  Count: number;
  FirstTime: number;
  LastTime: number;
  UpdateTime: number;
}

export interface WinEventIDEnt {
  ID: string;
  Level: string;
  Provider: string;
  EventID: number;
  Computer: string;
  Channel: string;
  Count: number;
  FirstTime: number;
  LastTime: number;
}

export interface WinLogonEnt extends ScoreInfo {
  ID: string;
  Target: string;
  Computer: string;
  IP: string;
  Count: number;
  Logon: number;
  Logoff: number;
  Failed: number;
  LogonType: Record<string, number>;
  FailedCode: Record<string, number>;
  FirstTime: number;
  LastTime: number;
}

export interface WinAccountEnt {
  ID: string;
  Subject: string;
  Target: string;
  Computer: string;
  Count: number;
  Edit: number;
  Password: number;
  Other: number;
  FirstTime: number;
  LastTime: number;
}

export interface WinKerberosEnt extends ScoreInfo {
  ID: string;
  Target: string;
  Computer: string;
  IP: string;
  Service: string;
  TicketType: string;
  Count: number;
  Failed: number;
  FirstTime: number;
  LastTime: number;
}

export interface WinPrivilegeEnt {
  ID: string;
  Subject: string;
  Computer: string;
  Count: number;
  FirstTime: number;
  LastTime: number;
}

export interface WinProcessEnt {
  ID: string;
  Process: string;
  Computer: string;
  Count: number;
  Start: number;
  Exit: number;
  LastSubject: string;
  LastParent: string;
  LastStatus: string;
  FirstTime: number;
  LastTime: number;
}

export interface WinTaskEnt {
  ID: string;
  TaskName: string;
  Computer: string;
  Subject: string;
  Count: number;
  FirstTime: number;
  LastTime: number;
}

export interface TwAgentDiskEnt {
  MountPoint: string;
  FsType?: string;
  TotalBytes: number;
  UsedBytes: number;
  UsedPercent: number;
  ReadBps?: number;
  WriteBps?: number;
}

export interface TwAgentIfaceEnt {
  Index?: number;
  Name: string;
  MTU?: number;
  MAC?: string;
  Status?: string;
  Addrs?: string[];
  BytesRecv?: number;
  BytesSent?: number;
  RxMbps: number;
  TxMbps: number;
}

export interface TwAgentSampleEnt {
  Time: number;
  CPU: number;
  Mem: number;
  Load1: number;
  Disk: number;
  RxMbps: number;
  TxMbps: number;
}

export interface TwAgentInfoEnt {
  ID: string;
  AgentID: string;
  Hostname: string;
  IP: string;
  MAC: string;
  NodeID?: string;
  NodeName?: string;
  OS: string;
  Version: string;
  Status: string;
  Protocols: string[];
  CPUPercent: number;
  PerCoreCPU?: number[];
  LoadAvg1?: number;
  LoadAvg5?: number;
  LoadAvg15?: number;
  MemTotalBytes: number;
  MemUsedBytes: number;
  MemPercent: number;
  SwapUsedBytes?: number;
  DiskUsedPercent: number;
  RxMbps: number;
  TxMbps: number;
  Disks?: TwAgentDiskEnt[];
  Interfaces?: TwAgentIfaceEnt[];
  Samples?: TwAgentSampleEnt[];
  AlertCount: number;
  ThreatCount: number;
  FIMCount: number;
  SCACount?: number;
  Count: number;
  FirstTime: number;
  LastTime: number;
}

export interface TwAgentAlertEnt {
  ID: string;
  AgentID: string;
  Host: string;
  IP?: string;
  NodeID?: string;
  NodeName?: string;
  Protocol: string;
  Protocols?: string[];
  RuleID?: string;
  RuleTitle: string;
  Level: string;
  Category: string;
  SourceLog: string;
  AIJudged: boolean;
  IsThreat: boolean;
  ComplianceViolated: boolean;
  ComplianceTypes?: string[];
  Confidence: number;
  SummaryJa: string;
  ActionJa: string;
  Count: number;
  FirstTime: number;
  LastTime: number;
}

export interface TwAgentFIMEnt {
  ID: string;
  AgentID: string;
  Host: string;
  IP?: string;
  NodeID?: string;
  NodeName?: string;
  Protocol: string;
  Protocols?: string[];
  Op: string;
  Path: string;
  Hash: string;
  Count: number;
  FirstTime: number;
  LastTime: number;
}

export interface TwAgentSCAEnt {
  ID: string;
  AgentID: string;
  Host: string;
  IP?: string;
  NodeID?: string;
  NodeName?: string;
  Protocol: string;
  Protocols?: string[];
  RuleID?: string;
  Title: string;
  Description: string;
  Severity: string;
  FilePath: string;
  Proof: string;
  Remediation?: string;
  Compliance?: string[];
  AIJudged?: boolean;
  IsThreat?: boolean;
  ComplianceViolated?: boolean;
  Confidence?: number;
  SummaryJa?: string;
  ActionJa?: string;
  Count: number;
  FirstTime: number;
  LastTime: number;
}

export interface TwAgentTCPEnt extends ScoreInfo {
  ID: string;
  AgentID: string;
  Host: string;
  IP?: string;
  NodeID?: string;
  NodeName?: string;
  Process: string;
  RemoteIP: string;
  RemoteLoc: string;
  Services: string[];
  ConnCount: number;
  Count: number;
  FirstTime: number;
  LastTime: number;
}

export async function fetchLogReport<T = any>(kind: string): Promise<T[]> {
  try {
    const res = await apiFetch(`${API_BASE}/report/log/${encodeURIComponent(kind)}`);
    if (!res.ok) return [];
    const data = await res.json();
    return Array.isArray(data) ? data : [];
  } catch {
    return [];
  }
}

export async function resetLogReport(kind: string): Promise<void> {
  const res = await apiFetch(`${API_BASE}/report/log/${encodeURIComponent(kind)}`, {
    method: "DELETE",
  });
  if (!res.ok) {
    throw new Error(`Reset log report failed: ${res.statusText}`);
  }
}

export async function deleteLogReportItem(kind: string, id: string): Promise<void> {
  const res = await apiFetch(`${API_BASE}/report/log/${encodeURIComponent(kind)}/${encodeURIComponent(id)}`, {
    method: "DELETE",
  });
  if (!res.ok) {
    throw new Error(`Delete log report item failed: ${res.statusText}`);
  }
}

export async function updateLogReportName(kind: string, id: string, name: string): Promise<void> {
  const res = await apiFetch(`${API_BASE}/report/log/name`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ Kind: kind, ID: id, Name: name }),
  });
  if (!res.ok) {
    throw new Error(`Update log report name failed: ${res.statusText}`);
  }
}

export interface SensorStatsEnt {
  Time: number; // unix nano
  Total: number;
  Count: number;
  PS: number;
  Send: number;
  LastSend: number;
}

export interface SensorMonitorEnt {
  Time: number; // unix nano
  CPU: number;
  Mem: number;
  Load: number;
  Process: number;
  Recv: number;
  Sent: number;
  TxSpeed: number;
  RxSpeed: number;
}

export interface SensorEnt {
  ID: string;
  Host: string;
  Type: string;
  Param: string;
  Total: number;
  Send: number;
  State: string;
  Ignore: boolean;
  Stats?: SensorStatsEnt[];
  Monitors?: SensorMonitorEnt[];
  StatsLen: number;
  MonitorsLen: number;
  FirstTime: number; // unix nano
  LastTime: number; // unix nano
}

export async function fetchSensors(): Promise<SensorEnt[]> {
  try {
    const res = await apiFetch(`${API_BASE}/report/sensors`);
    if (!res.ok) return [];
    const data = await res.json();
    return Array.isArray(data) ? data : [];
  } catch {
    return [];
  }
}

export async function fetchSensorStats(id: string): Promise<SensorStatsEnt[]> {
  try {
    const res = await apiFetch(`${API_BASE}/report/sensor/stats/${encodeURIComponent(id)}`);
    if (!res.ok) return [];
    const data = await res.json();
    return Array.isArray(data) ? data : [];
  } catch {
    return [];
  }
}

export async function fetchSensorMonitors(id: string): Promise<SensorMonitorEnt[]> {
  try {
    const res = await apiFetch(`${API_BASE}/report/sensor/monitors/${encodeURIComponent(id)}`);
    if (!res.ok) return [];
    const data = await res.json();
    return Array.isArray(data) ? data : [];
  } catch {
    return [];
  }
}

export async function deleteSensor(id: string): Promise<void> {
  const res = await apiFetch(`${API_BASE}/report/sensor/${encodeURIComponent(id)}`, {
    method: "DELETE",
  });
  if (!res.ok) {
    throw new Error(`Delete sensor failed: ${res.statusText}`);
  }
}

export async function toggleSensor(id: string): Promise<void> {
  const res = await apiFetch(`${API_BASE}/report/sensor/${encodeURIComponent(id)}`, {
    method: "POST",
  });
  if (!res.ok) {
    throw new Error(`Toggle sensor failed: ${res.statusText}`);
  }
}

export interface FlowEnt {
  ID: string;
  Client: string;
  ClientName?: string;
  ClientNodeID?: string;
  ClientLoc?: string;
  Server: string;
  ServerName?: string;
  ServerNodeID?: string;
  ServerLoc?: string;
  Services: Record<string, number>;
  Count: number;
  Bytes: number;
  Packets: number;
  Duration: number;
  Penalty?: number;
  Score?: number;
  ValidScore?: boolean;
  FirstTime: number;
  LastTime: number;
  UpdateTime: number;
}

export interface ServerEnt {
  ID: string;
  Server: string;
  ServerName?: string;
  ServerNodeID?: string;
  Loc?: string;
  Services: Record<string, number>;
  Count: number;
  Bytes: number;
  Packets: number;
  Penalty?: number;
  Score?: number;
  ValidScore?: boolean;
  FirstTime: number;
  LastTime: number;
  UpdateTime: number;
}

export interface FumbleEnt {
  ID: string;
  TCPCount: number;
  IcmpCount: number;
  FirstTime: number;
  LastTime: number;
}

export interface SyslogHostStat {
  Host: string;
  NodeName?: string;
  Count: number;
  ErrorCount: number;
  WarnCount: number;
  NormalCount: number;
  FirstTime: number;
  LastTime: number;
}

export interface SyslogTagStat {
  Tag: string;
  Count: number;
  FirstTime: number;
  LastTime: number;
}

export interface SyslogStatsSummary {
  ID: string;
  Total: number;
  ErrorCount: number;
  WarnCount: number;
  NormalCount: number;
  Hosts: Record<string, SyslogHostStat>;
  Tags: Record<string, SyslogTagStat>;
  Facilities: Record<number, number>;
  Severities: Record<number, number>;
  FirstTime: number;
  LastTime: number;
  UpdateTime: number;
}

export interface TrapHostStat {
  Host: string;
  NodeName?: string;
  Count: number;
  ErrorCount: number;
  WarnCount: number;
  NormalCount: number;
  FirstTime: number;
  LastTime: number;
}

export interface TrapTypeStat {
  TrapType: string;
  Count: number;
  FirstTime: number;
  LastTime: number;
}

export interface TrapStatsSummary {
  ID: string;
  Total: number;
  ErrorCount: number;
  WarnCount: number;
  NormalCount: number;
  Hosts: Record<string, TrapHostStat>;
  Types: Record<string, TrapTypeStat>;
  Enterprises: Record<string, number>;
  FirstTime: number;
  LastTime: number;
  UpdateTime: number;
}

export async function fetchFlowReport(): Promise<FlowEnt[]> {
  try {
    const res = await apiFetch(`${API_BASE}/report/flow`);
    if (!res.ok) return [];
    const data = await res.json();
    return Array.isArray(data) ? data : [];
  } catch {
    return [];
  }
}

export async function fetchServerReport(): Promise<ServerEnt[]> {
  try {
    const res = await apiFetch(`${API_BASE}/report/server`);
    if (!res.ok) return [];
    const data = await res.json();
    return Array.isArray(data) ? data : [];
  } catch {
    return [];
  }
}

export async function fetchFumbleReport(): Promise<FumbleEnt[]> {
  try {
    const res = await apiFetch(`${API_BASE}/report/fumble`);
    if (!res.ok) return [];
    const data = await res.json();
    return Array.isArray(data) ? data : [];
  } catch {
    return [];
  }
}

export async function resetFlowReport(): Promise<void> {
  const res = await apiFetch(`${API_BASE}/report/flow`, {
    method: "DELETE",
  });
  if (!res.ok) {
    throw new Error(`Reset flow report failed: ${res.statusText}`);
  }
}

export async function fetchSyslogStats(): Promise<SyslogStatsSummary | null> {
  try {
    const res = await apiFetch(`${API_BASE}/report/syslog/stats`);
    if (!res.ok) return null;
    return await res.json();
  } catch {
    return null;
  }
}

export async function resetSyslogStats(): Promise<void> {
  const res = await apiFetch(`${API_BASE}/report/syslog/stats`, {
    method: "DELETE",
  });
  if (!res.ok) {
    throw new Error(`Reset syslog stats failed: ${res.statusText}`);
  }
}

export async function fetchTrapStats(): Promise<TrapStatsSummary | null> {
  try {
    const res = await apiFetch(`${API_BASE}/report/trap/stats`);
    if (!res.ok) return null;
    return await res.json();
  } catch {
    return null;
  }
}

export async function resetTrapStats(): Promise<void> {
  const res = await apiFetch(`${API_BASE}/report/trap/stats`, {
    method: "DELETE",
  });
  if (!res.ok) {
    throw new Error(`Reset trap stats failed: ${res.statusText}`);
  }
}

// Local LLM & GPU Hardware Types & APIs
export interface AIHardwareStatus {
  acceleration: string;
  detail: string;
  model_dir: string;
  lib_dir: string;
  wgpu_lib_path: string;
  has_gpu_lib: boolean;
}

export interface ModelInfo {
  name: string;
  path: string;
  size: number;
  size_human: string;
  mod_time: string;
  type: string;
}

export interface PresetModelInfo {
  name: string;
  url: string;
  description: string;
  size: string;
  params: string;
}

export interface DownloadProgressInfo {
  downloading: boolean;
  target?: string;
  downloaded: number;
  total: number;
  percent: number;
  downloaded_human: string;
  total_human: string;
  error?: string;
}

export interface AIDownloadStatus {
  model: DownloadProgressInfo;
  gpu: DownloadProgressInfo;
}

export async function fetchAIHardwareStatus(): Promise<AIHardwareStatus> {
  const res = await apiFetch(`${API_BASE}/ai/hardware`);
  if (!res.ok) {
    throw new Error(`Fetch hardware status failed: ${res.statusText}`);
  }
  return await res.json();
}

export async function fetchLocalModels(): Promise<ModelInfo[]> {
  const res = await apiFetch(`${API_BASE}/ai/models`);
  if (!res.ok) {
    throw new Error(`Fetch local models failed: ${res.statusText}`);
  }
  return await res.json();
}

export async function fetchModelPresets(): Promise<PresetModelInfo[]> {
  const res = await apiFetch(`${API_BASE}/ai/models/presets`);
  if (!res.ok) {
    throw new Error(`Fetch model presets failed: ${res.statusText}`);
  }
  return await res.json();
}

export async function downloadModel(target: string): Promise<void> {
  const res = await apiFetch(`${API_BASE}/ai/models/download`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ target }),
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Download model failed: ${res.statusText}`);
  }
}

export async function cancelModelDownload(): Promise<void> {
  const res = await apiFetch(`${API_BASE}/ai/models/cancel`, {
    method: "POST",
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Cancel model download failed: ${res.statusText}`);
  }
}

export async function deleteLocalModel(name: string): Promise<void> {
  const res = await apiFetch(`${API_BASE}/ai/models/${encodeURIComponent(name)}`, {
    method: "DELETE",
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Delete local model failed: ${res.statusText}`);
  }
}

export async function downloadGPULibrary(): Promise<void> {
  const res = await apiFetch(`${API_BASE}/ai/hardware/download-gpu`, {
    method: "POST",
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Download GPU library failed: ${res.statusText}`);
  }
}

export async function cancelGPUDownload(): Promise<void> {
  const res = await apiFetch(`${API_BASE}/ai/hardware/cancel-gpu`, {
    method: "POST",
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Cancel GPU download failed: ${res.statusText}`);
  }
}

export async function fetchAIDownloadStatus(): Promise<AIDownloadStatus> {
  const res = await apiFetch(`${API_BASE}/ai/download/status`);
  if (!res.ok) {
    throw new Error(`Fetch download status failed: ${res.statusText}`);
  }
  return await res.json();
}

// --- Polling Correlation Analysis ---

export interface CorrelationCandidate {
  PollingID: string;
  PollingName: string;
  NodeID: string;
  NodeName: string;
  Type: string;
  Mode: string;
  PollInt: number;
  Vars: string[];
}

export interface CorrelationPairReq {
  PollingID1: string;
  PollingID2: string;
  Vars1?: string[];
  Vars2?: string[];
  StartTime?: number;
  EndTime?: number;
  BucketSec?: number;
  Algorithm?: string;
  MaxLag?: number;
  IncludeState?: boolean;
}

export interface CorrelationVarPairScore {
  Var1: string;
  Var2: string;
  Score: number;
  PValue: number;
  Samples: number;
}

export interface CorrelationLagPoint {
  LagBuckets: number;
  LagSeconds: number;
  Score: number;
  Samples: number;
}

export interface CorrelationSeriesPoint {
  Time: number;
  Value1: number;
  Value2: number;
}

export interface CorrelationFeatureImportance {
  Feature: string;
  Var: string;
  Lag: number;
  Importance: number;
}

export interface CorrelationRegimeResult {
  Accuracy: number;
  BalancedAccuracy: number;
  Labels: string[];
  Confusion: number[][];
  TargetVar: string;
}

export interface CorrelationPairRes {
  PollingID1: string;
  PollingName1: string;
  NodeID1: string;
  NodeName1: string;
  PollingID2: string;
  PollingName2: string;
  NodeID2: string;
  NodeName2: string;
  StartTime: number;
  EndTime: number;
  BucketSec: number;
  Algorithm: string;
  AllVars1: string[];
  AllVars2: string[];
  UsedVars1: string[];
  UsedVars2: string[];
  BestVar1: string;
  BestVar2: string;
  SampleCount: number;
  Pearson: number;
  PearsonP: number;
  Spearman: number;
  SpearmanP: number;
  Kendall: number;
  KendallP: number;
  CrossCorr: number;
  CrossCorrP: number;
  BestLagBuckets: number;
  BestLagSeconds: number;
  DistanceCorr: number;
  DistanceCorrP: number;
  MLP: number;
  LSTM: number;
  KNN: number;
  FeatureImportances?: CorrelationFeatureImportance[];
  RegimeResult?: CorrelationRegimeResult;
  Slope: number;
  Intercept: number;
  Series: CorrelationSeriesPoint[];
  NormSeries: CorrelationSeriesPoint[];
  LagProfile: CorrelationLagPoint[];
  VarMatrix: CorrelationVarPairScore[];
  Error?: string;
}

export interface CorrelationDiscoverReq {
  BasePollingID?: string;
  StartTime?: number;
  EndTime?: number;
  BucketSec?: number;
  Algorithm?: string;
  MaxLag?: number;
  MinAbsScore?: number;
  MinSamples?: number;
  CrossNodeOnly?: boolean;
  IncludeState?: boolean;
  Limit?: number;
}

export interface CorrelationDiscoverItem {
  PollingID1: string;
  PollingName1: string;
  NodeID1: string;
  NodeName1: string;
  PollingID2: string;
  PollingName2: string;
  NodeID2: string;
  NodeName2: string;
  SameNode: boolean;
  BestVar1: string;
  BestVar2: string;
  Algorithm: string;
  Score: number;
  AbsScore: number;
  PValue: number;
  BestLagSec: number;
  Samples: number;
}

export interface CorrelationDiscoverRes {
  StartTime: number;
  EndTime: number;
  BucketSec: number;
  Algorithm: string;
  TotalPollings: number;
  PairsEvaluated: number;
  Canceled: boolean;
  Items: CorrelationDiscoverItem[];
  Error?: string;
}

export async function getCorrelationCandidates(): Promise<CorrelationCandidate[]> {
  const res = await apiFetch(`${API_BASE}/correlation/candidates`);
  if (!res.ok) {
    throw new Error(`Failed to fetch correlation candidates: ${res.statusText}`);
  }
  return (await res.json()) || [];
}

export async function analyzePollingCorrelation(
  req: CorrelationPairReq,
  signal?: AbortSignal,
): Promise<CorrelationPairRes> {
  const res = await apiFetch(`${API_BASE}/correlation/analyze`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(req),
    signal,
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Correlation analysis failed: ${res.statusText}`);
  }
  return await res.json();
}

export async function discoverPollingCorrelations(
  req: CorrelationDiscoverReq,
  signal?: AbortSignal,
): Promise<CorrelationDiscoverRes> {
  const res = await apiFetch(`${API_BASE}/correlation/discover`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(req),
    signal,
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Correlation discovery failed: ${res.statusText}`);
  }
  return await res.json();
}

export async function fetchHAStatus(): Promise<HAStatus> {
  const res = await apiFetch(`${API_BASE}/ha/status`);
  if (!res.ok) {
    throw new Error(`Failed to fetch HA status: ${res.statusText}`);
  }
  return await res.json();
}

export async function fetchHAConfig(): Promise<HAConfig> {
  const res = await apiFetch(`${API_BASE}/ha/config`);
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Failed to fetch HA config: ${res.statusText}`);
  }
  return await res.json();
}

export async function saveHAConfig(
  cfg: HAConfig,
): Promise<{ status: string; config: HAConfig; ha_status: HAStatus }> {
  const res = await apiFetch(`${API_BASE}/ha/config`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(cfg),
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Failed to save HA config: ${res.statusText}`);
  }
  return await res.json();
}

export async function generateHASecret(): Promise<string> {
  const res = await apiFetch(`${API_BASE}/ha/secret/generate`, {
    method: "POST",
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Failed to generate HA secret: ${res.statusText}`);
  }
  const data = await res.json();
  return data.secret || "";
}

export function getHAPeerErrorKey(rawError: string): string | null {
  const msg = rawError.toLowerCase();
  if (msg.includes("invalid ha hmac signature")) {
    return "ha.peerErrorSecretMismatch";
  }
  if (msg.includes("timestamp outside allowed window")) {
    return "ha.peerErrorTimestampSkew";
  }
  if (msg.includes("peer ip is not allowed")) {
    return "ha.peerErrorIPForbidden";
  }
  if (msg.includes("ha is disabled or secret not configured")) {
    return "ha.peerErrorDisabled";
  }
  if (msg.includes("missing ha authentication headers")) {
    return "ha.peerErrorMissingHeaders";
  }
  if (msg.includes("x509:") || msg.includes("tls:")) {
    return "ha.peerErrorTLS";
  }
  return null;
}

export async function triggerHASwitchover(): Promise<{
  status: string;
  role: string;
  epoch: number;
}> {
  const res = await apiFetch(`${API_BASE}/ha/switchover`, {
    method: "POST",
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Switchover failed: ${res.statusText}`);
  }
  return await res.json();
}

export async function triggerHASync(): Promise<HAStatus> {
  const res = await apiFetch(`${API_BASE}/ha/sync`, {
    method: "POST",
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `HA sync failed: ${res.statusText}`);
  }
  return await res.json();
}

export interface WAFConfEnt {
  Mode: "off" | "detection" | "on";
  ParanoiaLevel: number;
  InboundAnomalyThreshold: number;
  MaxRequestBodyKB: number;
  ApplyTWSNMPPreset: boolean;
  TrustedProxies: string[];
  AllowedIPs: string[];
  ExcludedPaths: string[];
  DisabledRuleIDs: number[];
  RateLimitPerMin: number;
}

export interface WAFEventEnt {
  time: number;
  client_ip: string;
  src_loc?: string;
  method: string;
  uri: string;
  action: "blocked" | "detected";
  rule_ids: number[];
  message: string;
}

export interface WAFStatus {
  mode: "off" | "detection" | "on";
  active: boolean;
  checked: number;
  detected: number;
  blocked: number;
  rate_limited_drops: number;
  recent_event_count: number;
}

export async function fetchWAFStatus(): Promise<WAFStatus> {
  const res = await apiFetch(`${API_BASE}/waf/status`);
  if (!res.ok) {
    throw new Error(`Failed to fetch WAF status: ${res.statusText}`);
  }
  return await res.json();
}

export async function fetchWAFConfig(): Promise<{
  config: WAFConfEnt;
  events: WAFEventEnt[];
  status: WAFStatus;
}> {
  const res = await apiFetch(`${API_BASE}/waf/config`);
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Failed to fetch WAF config: ${res.statusText}`);
  }
  return await res.json();
}

export async function saveWAFConfig(
  cfg: WAFConfEnt,
): Promise<{ status: string; config: WAFConfEnt; waf_status: WAFStatus }> {
  const res = await apiFetch(`${API_BASE}/waf/config`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(cfg),
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Failed to save WAF config: ${res.statusText}`);
  }
  return await res.json();
}

export async function resetWAFStats(): Promise<void> {
  const res = await apiFetch(`${API_BASE}/waf/stats/reset`, {
    method: "POST",
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Failed to reset WAF stats: ${res.statusText}`);
  }
}

export async function disableWAFRule(ruleId: number): Promise<void> {
  const res = await apiFetch(`${API_BASE}/waf/rules/disable`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ rule_id: ruleId }),
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Failed to disable WAF rule: ${res.statusText}`);
  }
}

export interface TopologySnapshotEnt {
  id: string;
  time: number;
  label: string;
  node_count: number;
  link_count: number;
}

export interface TopologyDiffNodeChange {
  id: string;
  label: string;
  old_state: string;
  new_state: string;
}

export interface TopologyDiffLinkChange {
  source: string;
  target: string;
  old_state: string;
  new_state: string;
}

export interface TopologyDiff {
  added_nodes: Array<{ id: string; label?: string }>;
  removed_nodes: Array<{ id: string; label?: string }>;
  changed_nodes: TopologyDiffNodeChange[];
  added_links: Array<{ source: string; target: string }>;
  removed_links: Array<{ source: string; target: string }>;
  changed_links: TopologyDiffLinkChange[];
  summary: {
    added_nodes: number;
    removed_nodes: number;
    changed_nodes: number;
    added_links: number;
    removed_links: number;
    changed_links: number;
  };
}

export interface TopologyDiffResp {
  from: string;
  to: string;
  diff: TopologyDiff;
}

export interface NwdiagOptions {
  PrefixLen?: number;
  GroupByVLAN?: boolean;
  IncludeARP?: boolean;
  IncludeLineBridges?: boolean;
  CollapseLeafRanges?: boolean;
  CollapseThreshold?: number;
  ShortIP?: boolean;
}

export interface NwdiagNode {
  ID: string;
  PlantID: string;
  Name: string;
  Kind: string;
  Role: string;
  State: string;
  PrimaryIP: string;
  MAC: string;
  Vendor: string;
  VLAN: number;
  Descr: string;
  SubnetIDs: string[];
  IsBridge: boolean;
}

export interface NwdiagMember {
  NodeID: string;
  PlantID: string;
  Name: string;
  IP: string;
  ShortIP: string;
  Inferred: boolean;
  IsBridge: boolean;
  Role: string;
  State: string;
  Kind: string;
}

export interface NwdiagCollapsedGroup {
  ID: string;
  PlantID: string;
  Label: string;
  AddressRange: string;
  Count: number;
  IPs: string[];
  Kind: string;
}

export interface NwdiagSubnet {
  ID: string;
  PlantID: string;
  Name: string;
  CIDR: string;
  VLAN: number;
  Color: string;
  BorderColor: string;
  Hidden: boolean;
  Members: NwdiagMember[];
  Collapsed: NwdiagCollapsedGroup[];
}

export interface NwdiagModel {
  Title: string;
  Subnets: NwdiagSubnet[];
  Nodes: Record<string, NwdiagNode>;
  PlantUML: string;
  TotalNodes: number;
  TotalSubnets: number;
  TotalBridges: number;
}

export async function fetchNwdiagModel(opts: NwdiagOptions = {}): Promise<NwdiagModel> {
  const res = await apiFetch(`${API_BASE}/nwdiag`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(opts),
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Failed to fetch nwdiag model: ${res.statusText}`);
  }
  return await res.json();
}

export async function renderNwdiagPlantUML(model: NwdiagModel): Promise<string> {
  const res = await apiFetch(`${API_BASE}/nwdiag/render`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(model),
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Failed to render PlantUML: ${res.statusText}`);
  }
  const data = await res.json();
  return data.plantuml || "";
}

export async function fetchTopologyPlantUML(): Promise<string> {
  const res = await apiFetch(`${API_BASE}/topology?format=plantuml`);
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Failed to fetch PlantUML topology: ${res.statusText}`);
  }
  return await res.text();
}

export async function fetchTopologyNetJSON(includeMetrics = true): Promise<Record<string, unknown>> {
  const res = await apiFetch(`${API_BASE}/topology?format=netjson&include_metrics=${includeMetrics ? "true" : "false"}`);
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Failed to fetch NetJSON topology: ${res.statusText}`);
  }
  return await res.json();
}

export async function fetchTopologySnapshots(): Promise<TopologySnapshotEnt[]> {
  const res = await apiFetch(`${API_BASE}/topology/snapshots`);
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Failed to fetch topology snapshots: ${res.statusText}`);
  }
  return await res.json();
}

export async function createTopologySnapshot(label = ""): Promise<TopologySnapshotEnt> {
  const res = await apiFetch(`${API_BASE}/topology/snapshots`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ label }),
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Failed to create topology snapshot: ${res.statusText}`);
  }
  return await res.json();
}

export async function deleteTopologySnapshot(id: string): Promise<void> {
  const res = await apiFetch(`${API_BASE}/topology/snapshots/${encodeURIComponent(id)}`, {
    method: "DELETE",
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Failed to delete topology snapshot: ${res.statusText}`);
  }
}

export async function fetchTopologyDiff(from = "latest", to = "current"): Promise<TopologyDiffResp> {
  const res = await apiFetch(
    `${API_BASE}/topology/diff?from=${encodeURIComponent(from)}&to=${encodeURIComponent(to)}`,
  );
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Failed to fetch topology diff: ${res.statusText}`);
  }
  return await res.json();
}

export interface ManagedIPAMSubnet {
  id: string;
  cidr: string;
  parent_id?: string;
  name: string;
  vlan_id?: number;
  gateway?: string;
  description?: string;
  alert_threshold?: number;
  updated_at?: number;
  version?: number;
  total_hosts?: number;
  reserved_count?: number;
  active_count?: number;
  rogue_count?: number;
  conflict_count?: number;
  usage_percent?: number;
  over_threshold?: boolean;
}

export interface ManagedIPAMAddress {
  id: string;
  ip: string;
  subnet_id: string;
  status: string;
  hostname?: string;
  mac?: string;
  owner?: string;
  description?: string;
  node_id?: string;
  updated_at?: number;
}

export async function fetchManagedIPAMSubnets(): Promise<ManagedIPAMSubnet[]> {
  const res = await apiFetch(`${API_BASE}/ipam/subnets`);
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Failed to fetch IPAM subnets: ${res.statusText}`);
  }
  return await res.json();
}

export async function saveManagedIPAMSubnet(subnet: Partial<ManagedIPAMSubnet>): Promise<ManagedIPAMSubnet> {
  const res = await apiFetch(`${API_BASE}/ipam/subnets`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(subnet),
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Failed to save IPAM subnet: ${res.statusText}`);
  }
  return await res.json();
}

export async function deleteManagedIPAMSubnet(id: string): Promise<void> {
  const res = await apiFetch(`${API_BASE}/ipam/subnets/${encodeURIComponent(id)}`, { method: "DELETE" });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Failed to delete IPAM subnet: ${res.statusText}`);
  }
}

export async function fetchManagedIPAMAddresses(subnetId = ""): Promise<ManagedIPAMAddress[]> {
  const q = subnetId ? `?subnet_id=${encodeURIComponent(subnetId)}` : "";
  const res = await apiFetch(`${API_BASE}/ipam/addresses${q}`);
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Failed to fetch IPAM addresses: ${res.statusText}`);
  }
  return await res.json();
}

export async function saveManagedIPAMAddress(addr: Partial<ManagedIPAMAddress>): Promise<ManagedIPAMAddress> {
  const res = await apiFetch(`${API_BASE}/ipam/addresses`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(addr),
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Failed to save IPAM address: ${res.statusText}`);
  }
  return await res.json();
}

export async function deleteManagedIPAMAddress(id: string): Promise<void> {
  const res = await apiFetch(`${API_BASE}/ipam/addresses/${encodeURIComponent(id)}`, { method: "DELETE" });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Failed to delete IPAM address: ${res.statusText}`);
  }
}

export async function requestNextIPAMAddress(
  subnetId: string,
  meta: { hostname?: string; mac?: string; owner?: string; description?: string; status?: string },
): Promise<ManagedIPAMAddress> {
  const res = await apiFetch(`${API_BASE}/ipam/subnets/${encodeURIComponent(subnetId)}/request-ip`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(meta),
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Failed to allocate IP: ${res.statusText}`);
  }
  return await res.json();
}

export async function exportManagedIPAMCSV(): Promise<string> {
  const res = await apiFetch(`${API_BASE}/ipam/export`);
  if (!res.ok) {
    throw new Error(`Failed to export IPAM CSV: ${res.statusText}`);
  }
  return await res.text();
}

export async function importManagedIPAMCSV(csvText: string): Promise<{ created_subnets: number; imported_addrs: number }> {
  const res = await apiFetch(`${API_BASE}/ipam/import`, {
    method: "POST",
    headers: { "Content-Type": "text/csv" },
    body: csvText,
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Failed to import IPAM CSV: ${res.statusText}`);
  }
  return await res.json();
}

export interface CredentialEnt {
  id: string;
  name: string;
  type: string;
  ssh_user?: string;
  password?: string;
  has_password?: boolean;
  use_system_key?: boolean;
  snmp_mode?: string;
  community?: string;
  snmp_user?: string;
  snmp_password?: string;
  has_snmp_password?: boolean;
  description?: string;
  updated_at?: number;
}

export interface SSHExecResult {
  node_id: string;
  node_name: string;
  ip: string;
  exit_code: number;
  output: string;
  error?: string;
  rtt_ms: number;
  ok: boolean;
}

export interface ConfigBackupEnt {
  id: string;
  node_id: string;
  node_name: string;
  command: string;
  content: string;
  hash: string;
  changed: boolean;
  diff_text?: string;
  created_at: number;
}

export interface ExpiringPKICertEnt {
  id: string;
  subject: string;
  node_id: string;
  expire: number;
  days_left: number;
  expired: boolean;
  type: string;
}

export async function fetchCredentials(): Promise<CredentialEnt[]> {
  const res = await apiFetch(`${API_BASE}/credentials`);
  if (!res.ok) throw new Error(`Failed to fetch credentials: ${res.statusText}`);
  return await res.json();
}

export async function saveCredential(cred: Partial<CredentialEnt>): Promise<CredentialEnt> {
  const res = await apiFetch(`${API_BASE}/credentials`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(cred),
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Failed to save credential: ${res.statusText}`);
  }
  return await res.json();
}

export async function deleteCredential(id: string): Promise<void> {
  const res = await apiFetch(`${API_BASE}/credentials/${encodeURIComponent(id)}`, { method: "DELETE" });
  if (!res.ok) throw new Error(`Failed to delete credential: ${res.statusText}`);
}

export async function execSSHBatch(payload: {
  node_ids: string[];
  command: string;
  port?: number;
  timeout?: number;
  concurrency?: number;
}): Promise<{ results: SSHExecResult[]; total: number; ok: number }> {
  const res = await apiFetch(`${API_BASE}/ssh/exec`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Failed to execute SSH batch: ${res.statusText}`);
  }
  return await res.json();
}

export async function backupSSHConfigs(payload: {
  node_ids: string[];
  command?: string;
  port?: number;
  timeout?: number;
}): Promise<{ exec_results: SSHExecResult[]; backups: ConfigBackupEnt[] }> {
  const res = await apiFetch(`${API_BASE}/ssh/backup`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Failed to backup configs: ${res.statusText}`);
  }
  return await res.json();
}

export async function fetchConfigBackups(nodeId = ""): Promise<ConfigBackupEnt[]> {
  const q = nodeId ? `?node_id=${encodeURIComponent(nodeId)}` : "";
  const res = await apiFetch(`${API_BASE}/ssh/backups${q}`);
  if (!res.ok) throw new Error(`Failed to fetch config backups: ${res.statusText}`);
  return await res.json();
}

export async function deleteConfigBackup(id: string): Promise<void> {
  const res = await apiFetch(`${API_BASE}/ssh/backups/${encodeURIComponent(id)}`, { method: "DELETE" });
  if (!res.ok) throw new Error(`Failed to delete config backup: ${res.statusText}`);
}

export async function fetchExpiringPKICerts(days = 30): Promise<ExpiringPKICertEnt[]> {
  const res = await apiFetch(`${API_BASE}/pki/expiring?days=${days}`);
  if (!res.ok) return [];
  return await res.json();
}

export async function deployPKICertSSH(payload: {
  cert_id: string;
  node_id: string;
  cert_path: string;
  ca_path?: string;
  reload_cmd?: string;
  port?: number;
}): Promise<{ status: string; cert_path: string; ca_path?: string }> {
  const res = await apiFetch(`${API_BASE}/pki/deploy-ssh`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Failed to deploy certificate via SSH: ${res.statusText}`);
  }
  return await res.json();
}

export async function fetchSystemSSHPublicKey(): Promise<string> {
  const res = await apiFetch(`${API_BASE}/ssh/public-key`);
  if (!res.ok) throw new Error(`Failed to fetch SSH public key: ${res.statusText}`);
  const data = await res.json();
  return data.public_key || "";
}

export async function regenerateSystemSSHPublicKey(): Promise<string> {
  const res = await apiFetch(`${API_BASE}/ssh/public-key/regenerate`, { method: "POST" });
  if (!res.ok) throw new Error(`Failed to regenerate SSH keypair: ${res.statusText}`);
  const data = await res.json();
  return data.public_key || "";
}

export interface RADIUSSessionEnt {
  id: string;
  username: string;
  calling_station_id?: string;
  called_station_id?: string;
  nas_ip?: string;
  framed_ip?: string;
  vlan?: string;
  status: string;
  input_octets: number;
  output_octets: number;
  session_time: number;
  terminate_cause?: string;
  start_time: number;
  last_update: number;
}

export interface MaintenanceWindowEnt {
  id: string;
  name: string;
  target_type: string;
  target_id?: string;
  start_time: number;
  end_time: number;
  enabled: boolean;
  description?: string;
}

export async function fetchRADIUSSessions(status = ""): Promise<RADIUSSessionEnt[]> {
  const q = status ? `?status=${encodeURIComponent(status)}` : "";
  const res = await apiFetch(`${API_BASE}/radius/sessions${q}`);
  if (!res.ok) throw new Error(`Failed to fetch RADIUS sessions: ${res.statusText}`);
  return await res.json();
}

export async function fetchMaintenanceWindows(): Promise<MaintenanceWindowEnt[]> {
  const res = await apiFetch(`${API_BASE}/maintenance`);
  if (!res.ok) throw new Error(`Failed to fetch maintenance windows: ${res.statusText}`);
  return await res.json();
}

export async function saveMaintenanceWindow(w: Partial<MaintenanceWindowEnt>): Promise<MaintenanceWindowEnt> {
  const res = await apiFetch(`${API_BASE}/maintenance`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(w),
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `Failed to save maintenance window: ${res.statusText}`);
  }
  return await res.json();
}

export async function deleteMaintenanceWindow(id: string): Promise<void> {
  const res = await apiFetch(`${API_BASE}/maintenance/${encodeURIComponent(id)}`, { method: "DELETE" });
  if (!res.ok) throw new Error(`Failed to delete maintenance window: ${res.statusText}`);
}

export interface AllowedSSHCommandsResp {
  builtin: string[];
  custom: string[];
  commands: string[];
  file_path: string;
}

export async function fetchAllowedSSHCommands(): Promise<AllowedSSHCommandsResp> {
  const res = await apiFetch(`${API_BASE}/ssh/allowed-commands`);
  if (!res.ok) {
    throw new Error(`Failed to fetch allowed SSH commands: ${res.statusText}`);
  }
  return await res.json();
}





export interface SyslogAnalyzeInput {
  Time: number;
  Host: string;
  Tag: string;
  Severity: number;
  Facility: number;
  Message: string;
}

export interface SyslogAnomalyItem extends SyslogAnalyzeInput {
  Score: number;
}

export interface SyslogAnomalyResp {
  DurationMs: number;
  Logs: SyslogAnomalyItem[];
}

export interface SigmaPackInfo {
  name: string;
  rule_count: number;
}

export interface SigmaRuleCount {
  ID: string;
  Title: string;
  Level: string;
  Source: string;
  Count: number;
  Tags: string[];
}

export interface SigmaTagCount {
  Tag: string;
  Category: string;
  Count: number;
}

export interface SigmaTimelinePoint {
  Time: number;
  Count: number;
  Critical: number;
  High: number;
  Medium: number;
  Low: number;
  Info: number;
}

export interface SigmaHitItem {
  Time: number;
  RuleID: string;
  Title: string;
  Level: string;
  Source: string;
  LogSource: string;
  Tags: string[];
  Host: string;
  Tag: string;
  Message: string;
  Log: string;
  IsCompliance: boolean;
}

export interface SigmaReportResp {
  Stats: {
    TotalLogs: number;
    HitLogs: number;
    TotalDetections: number;
    ActiveRules: number;
    Critical: number;
    High: number;
    Medium: number;
    Low: number;
    Informational: number;
    ComplianceHits: number;
    TopRules: SigmaRuleCount[];
    TopTags: SigmaTagCount[];
    Timeline: SigmaTimelinePoint[];
  };
  Items: SigmaHitItem[];
}

export async function calculateSyslogAnomaly(
  logs: SyslogAnalyzeInput[],
  algo: string,
  vmode: string
): Promise<SyslogAnomalyResp> {
  const res = await apiFetch(`${API_BASE}/log/syslog/anomaly`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ logs, algo, vmode }),
  });
  if (!res.ok) {
    throw new Error(`Failed to calculate syslog anomaly: ${res.statusText}`);
  }
  return await res.json();
}

export async function getSigmaPacks(): Promise<SigmaPackInfo[]> {
  const res = await apiFetch(`${API_BASE}/log/syslog/sigma/packs`);
  if (!res.ok) {
    return [];
  }
  return await res.json();
}

export async function analyzeSigmaLogs(
  logs: SyslogAnalyzeInput[],
  packs: string[],
  rules: string[] = []
): Promise<SigmaReportResp> {
  const res = await apiFetch(`${API_BASE}/log/syslog/sigma/analyze`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ logs, packs, rules }),
  });
  if (!res.ok) {
    throw new Error(`Failed to analyze sigma logs: ${res.statusText}`);
  }
  return await res.json();
}

// ============================================================
// Device Catalog & Real Hardware Panel APIs
// ============================================================

export interface DevicePortDefEnt {
  id: string;
  label: string;
  aliases?: string[];
  type?: string;
  x: number;
  y: number;
  row?: string;
  coordinatesVerified?: boolean;
}

export interface DeviceCatalogEnt {
  schemaVersion?: number;
  id: string;
  vendor: string;
  model: string;
  category?: string;
  rackUnits?: number;
  aspectRatio?: number;
  style?: {
    chassisColor?: string;
    bezelColor?: string;
    accentColor?: string;
    rackEars?: boolean;
    labelText?: string;
  };
  match?: {
    snmp?: {
      sysObjectIDs?: string[];
      entPhysicalModelName?: string[];
      sysDescr?: string[];
      minPorts?: number;
      maxPorts?: number;
    };
    gnmi?: {
      partNo?: string[];
    };
    ssh?: {
      command?: string;
      pattern?: string;
    };
  };
  image?: {
    file?: string;
  };
  ports?: DevicePortDefEnt[];
  source?: string;
  hasImage?: boolean;
}

export interface DeviceMatchResult {
  ModelID: string;
  ModelName: string;
  Vendor: string;
  Score: number;
  MatchedBy: string;
  Error?: string;
}

export async function fetchDeviceCatalog(publicKey?: string): Promise<DeviceCatalogEnt[]> {
  const url = publicKey
    ? `${API_BASE}/public/devices/catalog/${encodeURIComponent(publicKey)}`
    : `${API_BASE}/devices/catalog`;
  const res = await apiFetch(url);
  if (!res.ok) {
    throw new Error(`Fetch device catalog failed: ${res.statusText}`);
  }
  const list = await res.json();
  return Array.isArray(list) ? list : [];
}

export async function reloadDeviceCatalog(): Promise<DeviceCatalogEnt[]> {
  const res = await apiFetch(`${API_BASE}/devices/catalog/reload`, { method: 'POST' });
  if (!res.ok) {
    throw new Error(`Reload device catalog failed: ${res.statusText}`);
  }
  const list = await res.json();
  return Array.isArray(list) ? list : [];
}

export async function fetchDeviceImageDataURL(id: string, publicKey?: string): Promise<string> {
  if (!id) return '';
  const url = publicKey
    ? `${API_BASE}/public/devices/catalog/${encodeURIComponent(publicKey)}/${encodeURIComponent(id)}/image?format=dataurl`
    : `${API_BASE}/devices/catalog/${encodeURIComponent(id)}/image?format=dataurl`;
  const res = await apiFetch(url);
  if (!res.ok) return '';
  const data = await res.json();
  return data?.dataURL || '';
}

export async function saveUserDeviceModel(
  def: DeviceCatalogEnt,
  imageData?: string,
  imageFilename?: string,
  removeImage = false
): Promise<{ id: string; error?: string }> {
  const res = await apiFetch(`${API_BASE}/devices/catalog`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      def,
      imageData: imageData || '',
      imageFilename: imageFilename || '',
      removeImage,
    }),
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    return { id: data?.id || '', error: data?.error || res.statusText };
  }
  return { id: data?.id || def.id || '', error: data?.error };
}

export async function deleteUserDeviceModel(id: string): Promise<string> {
  const res = await apiFetch(`${API_BASE}/devices/catalog/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    return data?.error || res.statusText;
  }
  return '';
}

export async function detectNetworkDeviceModel(networkId: string): Promise<DeviceMatchResult> {
  const res = await apiFetch(`${API_BASE}/networks/${encodeURIComponent(networkId)}/detect-device`, {
    method: 'POST',
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    return { ModelID: '', ModelName: '', Vendor: '', Score: 0, MatchedBy: '', Error: data?.error || res.statusText };
  }
  return data as DeviceMatchResult;
}
