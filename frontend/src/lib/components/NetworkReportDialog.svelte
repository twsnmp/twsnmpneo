<script lang="ts">
  import { untrack } from "svelte";
  import { _ } from "svelte-i18n";
  import {
    X,
    Network,
    Link,
    Router,
    ArrowUp,
    ArrowDown,
    ArrowUpDown,
    Box,
    Table2,
    RefreshCw,
    Sparkles,
    Copy,
    Check,
    RotateCw,
    ZoomIn,
    ZoomOut,
    ExternalLink,
    AlertCircle,
  } from "@lucide/svelte";
  import type * as echarts from "echarts";
  import {
    fetchNetworkFDB,
    fetchNetworkPorts,
    formatLineDisplayInfo,
    type FDBTableEnt,
    type LineEnt,
    type NetworkEnt,
    type NodeEnt,
    type PortEnt,
    type VPanelPortEnt,
  } from "../api";
  import {
    formatTimeStr,
    getStateColor,
    getStateLabel,
    getStatusBadgeClass,
    renderBytes,
    renderSpeed,
  } from "../common";
  import { initVPanel, setVPanel, deleteVPanel } from "../map/vpanel";
  import { renderFDBTableGraph } from "../charts/network";
  import ReportAIExplainModal from "./ReportAIExplainModal.svelte";

  let {
    show = $bindable(false),
    network = null,
    lines = [],
    nodes = [],
  } = $props<{
    show: boolean;
    network: NetworkEnt | null;
    lines?: LineEnt[];
    nodes?: NodeEnt[];
  }>();

  type TabType = "overview" | "panel" | "fdb";
  type SortDirection = "asc" | "desc";
  type PortSortColumn =
    | "index"
    | "state"
    | "name"
    | "type"
    | "mac"
    | "speed"
    | "inPackets"
    | "inBytes"
    | "outPackets"
    | "outBytes"
    | "errors"
    | "lastChanged";
  type LineSortColumn = "port" | "remoteNode" | "info" | "state";
  type FdbSortColumn = "ifIndex" | "port" | "vlanId" | "node" | "mac" | "vendor";

  const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: "base" });
  const stateSeverityRank: Record<string, number> = {
    high: 0,
    error: 1,
    down: 2,
    low: 3,
    warn: 4,
    warning: 4,
    unknown: 5,
    repair: 6,
    info: 7,
    normal: 8,
    up: 9,
    off: 10,
  };

  const compareStateValues = (aState: string, bState: string): number => {
    const rankA = stateSeverityRank[aState.toLowerCase()] ?? 99;
    const rankB = stateSeverityRank[bState.toLowerCase()] ?? 99;
    if (rankA !== rankB) return rankA - rankB;
    return collator.compare(aState, bState);
  };

  const networkId = $derived(network?.id || network?.ID || "");
  const networkPrefix = $derived(`NET:${networkId}`);
  const networkName = $derived(network?.name || network?.Name || "");
  const networkIP = $derived(network?.ip || network?.IP || "");
  const networkDescr = $derived(network?.descr || network?.Descr || "");
  const networkError = $derived(network?.error || network?.Error || "");
  const networkURL = $derived(network?.url || network?.URL || "");
  const networkSystemID = $derived(network?.system_id || network?.SystemID || "");
  const networkSnmpMode = $derived(network?.snmp_mode || network?.SnmpMode || "");
  const networkSnmpPort = $derived(network?.snmp_port || network?.SnmpPort || 161);
  const isUnmanaged = $derived(Boolean(network?.unmanaged ?? network?.Unmanaged));
  const isArpWatch = $derived(Boolean(network?.arp_watch ?? network?.ArpWatch));
  const isLLDP = $derived(Boolean(network?.lldp ?? network?.LLDP));
  const defaultHPorts = $derived(Number(network?.hports || network?.HPorts || 16) || 16);

  const savedPorts = $derived<PortEnt[]>(network?.ports || (network as any)?.Ports || []);
  const connectedLines = $derived(
    lines.filter(
      (line: LineEnt) =>
        (line.node_id1 || line.NodeID1) === networkPrefix ||
        (line.node_id2 || line.NodeID2) === networkPrefix
    )
  );

  // Tabs & UI state
  let activeTab = $state<TabType>("overview");
  let copiedIP = $state(false);
  let showAIModal = $state(false);

  // Live ports / VPanel state
  let loadingPorts = $state(false);
  let portsLoaded = $state(false);
  let portsSupported = $state(true);
  let portsError = $state("");
  let livePorts = $state<VPanelPortEnt[]>([]);
  let panelPower = $state(true);
  let physicalPortOnly = $state(true);
  let vpanelPortWrap = $state(16);
  let vpanelZoom = $state(1.0);
  let rotateVPanel = $state(false);

  // Live FDB state
  let loadingFdb = $state(false);
  let fdbLoaded = $state(false);
  let fdbSupported = $state(true);
  let fdbError = $state("");
  let fdbEntries = $state<FDBTableEnt[]>([]);
  let fdbChartInstance: echarts.ECharts | null = null;
  let fdbChartEl = $state<HTMLElement | null>(null);

  // Sort states
  let portSortColumn = $state<PortSortColumn | null>(null);
  let portSortDirection = $state<SortDirection>("asc");
  let lineSortColumn = $state<LineSortColumn | null>(null);
  let lineSortDirection = $state<SortDirection>("asc");
  let fdbSortColumn = $state<FdbSortColumn | null>("ifIndex");
  let fdbSortDirection = $state<SortDirection>("asc");

  let lastResetKey = "";
  $effect(() => {
    const key = show && network ? networkId : "";
    if (key && key !== lastResetKey) {
      lastResetKey = key;
      untrack(() => {
        activeTab = "overview";
        copiedIP = false;
        showAIModal = false;
        portsLoaded = false;
        portsSupported = true;
        portsError = "";
        livePorts = [];
        panelPower = !networkError;
        physicalPortOnly = true;
        vpanelPortWrap = [16, 24, 32, 48, 64].includes(defaultHPorts) ? defaultHPorts : 16;
        vpanelZoom = 1.0;
        rotateVPanel = false;
        fdbLoaded = false;
        fdbSupported = true;
        fdbError = "";
        fdbEntries = [];
        portSortColumn = null;
        portSortDirection = "asc";
        lineSortColumn = null;
        lineSortDirection = "asc";
        fdbSortColumn = "ifIndex";
        fdbSortDirection = "asc";
      });
    } else if (!key) {
      lastResetKey = "";
      untrack(() => {
        deleteVPanel();
        if (fdbChartInstance) {
          fdbChartInstance.dispose();
          fdbChartInstance = null;
        }
      });
    }
  });

  const loadNetworkPorts = async (force = false) => {
    if (!networkId || loadingPorts || (portsLoaded && !force)) return;
    loadingPorts = true;
    portsError = "";
    try {
      const resp = await fetchNetworkPorts(networkId);
      portsSupported = resp.supported;
      if (resp.error) portsError = resp.error;
      if (typeof resp.power === "boolean") panelPower = resp.power;
      livePorts = resp.ports || [];
      portsLoaded = true;
    } catch (e: any) {
      portsError = String(e?.message || e);
    } finally {
      loadingPorts = false;
    }
  };

  const loadNetworkFDB = async (force = false) => {
    if (!networkId || loadingFdb || (fdbLoaded && !force)) return;
    loadingFdb = true;
    fdbError = "";
    try {
      const resp = await fetchNetworkFDB(networkId);
      fdbSupported = resp.supported;
      if (resp.error) fdbError = resp.error;
      fdbEntries = resp.fdb || [];
      fdbLoaded = true;
    } catch (e: any) {
      fdbError = String(e?.message || e);
    } finally {
      loadingFdb = false;
    }
  };

  const selectTab = (tab: TabType) => {
    if (activeTab === "panel" && tab !== "panel") {
      deleteVPanel();
    }
    if (activeTab === "fdb" && tab !== "fdb" && fdbChartInstance) {
      fdbChartInstance.dispose();
      fdbChartInstance = null;
    }
    activeTab = tab;
    if (tab === "panel") {
      void loadNetworkPorts();
    } else if (tab === "fdb") {
      void loadNetworkFDB();
    }
  };

  const handleRefreshTab = () => {
    if (activeTab === "panel") {
      void loadNetworkPorts(true);
    } else if (activeTab === "fdb") {
      void loadNetworkFDB(true);
    }
  };

  // Fallback VPanel ports from saved network.Ports when SNMP is unsupported
  const effectiveVPanelSource = $derived.by((): VPanelPortEnt[] => {
    if (portsSupported && livePorts.length > 0) {
      if (physicalPortOnly) {
        const eth = livePorts.filter((p) => p.Type === 6);
        return eth.length > 0 ? eth : livePorts;
      }
      return livePorts;
    }
    return savedPorts.map((p: PortEnt, idx: number) => ({
      Index: Number(p.index || (p as any).Index || idx + 1) || idx + 1,
      Name: p.name || p.Name || `#${idx + 1}`,
      State: p.state || p.State || "unknown",
      Speed: 0,
    }));
  });

  const vpanelAction = (container: HTMLElement) => {
    initVPanel(container);
    setVPanel(effectiveVPanelSource, panelPower, rotateVPanel, vpanelZoom, vpanelPortWrap);
    return {
      destroy() {
        deleteVPanel();
      },
    };
  };

  $effect(() => {
    if (show && activeTab === "panel") {
      setVPanel(effectiveVPanelSource, panelPower, rotateVPanel, vpanelZoom, vpanelPortWrap);
    }
  });

  $effect(() => {
    if (show && activeTab === "fdb" && fdbChartEl && fdbEntries.length > 0) {
      fdbChartInstance = renderFDBTableGraph(fdbChartEl, fdbEntries, fdbChartInstance);
    } else if ((!show || activeTab !== "fdb" || fdbEntries.length === 0) && fdbChartInstance) {
      fdbChartInstance.dispose();
      fdbChartInstance = null;
    }
  });

  const handleResize = () => {
    if (fdbChartInstance) {
      fdbChartInstance.resize();
    }
  };

  const getRemoteName = (line: LineEnt) => {
    const id1 = line.node_id1 || line.NodeID1 || "";
    const remoteId = id1 === networkPrefix ? (line.node_id2 || line.NodeID2 || "") : id1;
    if (remoteId.startsWith("NET:")) return remoteId.slice(4);
    const node = nodes.find((entry: NodeEnt) => (entry.id || entry.ID) === remoteId);
    return node ? `${node.name || node.Name} (${node.ip || node.IP})` : remoteId;
  };

  const getPortName = (line: LineEnt) => {
    if (!network) return "";
    const localIsFirst = (line.node_id1 || line.NodeID1) === networkPrefix;
    const portId = localIsFirst ? (line.polling_id1 || line.PollingID1) : (line.polling_id2 || line.PollingID2);
    const port = savedPorts.find((entry: PortEnt) => (entry.id || entry.ID) === portId);
    return port?.name || port?.Name || portId || "—";
  };

  const getLineInfoText = (line: LineEnt) => {
    return formatLineDisplayInfo(line) || line.info || line.Info || "—";
  };

  const togglePortSort = (column: PortSortColumn) => {
    if (portSortColumn === column) {
      portSortDirection = portSortDirection === "asc" ? "desc" : "asc";
    } else {
      portSortColumn = column;
      portSortDirection = "asc";
    }
  };

  const toggleLineSort = (column: LineSortColumn) => {
    if (lineSortColumn === column) {
      lineSortDirection = lineSortDirection === "asc" ? "desc" : "asc";
    } else {
      lineSortColumn = column;
      lineSortDirection = "asc";
    }
  };

  const toggleFdbSort = (column: FdbSortColumn) => {
    if (fdbSortColumn === column) {
      fdbSortDirection = fdbSortDirection === "asc" ? "desc" : "asc";
    } else {
      fdbSortColumn = column;
      fdbSortDirection = "asc";
    }
  };

  const sortedPorts = $derived.by((): VPanelPortEnt[] => {
    const list = effectiveVPanelSource;
    if (!portSortColumn) return list;
    const dir = portSortDirection === "asc" ? 1 : -1;
    return [...list].sort((a, b) => {
      let cmp = 0;
      switch (portSortColumn) {
        case "index":
          cmp = (a.Index ?? 0) - (b.Index ?? 0);
          break;
        case "state":
          cmp = compareStateValues(a.State || "", b.State || "");
          break;
        case "name":
          cmp = collator.compare(a.Name || "", b.Name || "");
          break;
        case "type":
          cmp = (a.Type ?? 0) - (b.Type ?? 0);
          break;
        case "mac":
          cmp = collator.compare(a.MAC || "", b.MAC || "");
          break;
        case "speed":
          cmp = (a.Speed ?? 0) - (b.Speed ?? 0);
          break;
        case "inPackets":
          cmp = (a.InPackets ?? 0) - (b.InPackets ?? 0);
          break;
        case "inBytes":
          cmp = (a.InBytes ?? 0) - (b.InBytes ?? 0);
          break;
        case "outPackets":
          cmp = (a.OutPackets ?? 0) - (b.OutPackets ?? 0);
          break;
        case "outBytes":
          cmp = (a.OutBytes ?? 0) - (b.OutBytes ?? 0);
          break;
        case "errors":
          cmp = ((a.InError ?? 0) + (a.OutError ?? 0)) - ((b.InError ?? 0) + (b.OutError ?? 0));
          break;
        case "lastChanged":
          cmp = (a.LastChanged ?? 0) - (b.LastChanged ?? 0);
          break;
      }
      return dir * cmp;
    });
  });

  const sortedConnectedLines = $derived.by((): LineEnt[] => {
    if (!lineSortColumn) return connectedLines;
    const dir = lineSortDirection === "asc" ? 1 : -1;
    return [...connectedLines].sort((a: LineEnt, b: LineEnt) => {
      let cmp = 0;
      if (lineSortColumn === "port") {
        cmp = collator.compare(getPortName(a), getPortName(b));
      } else if (lineSortColumn === "remoteNode") {
        cmp = collator.compare(getRemoteName(a), getRemoteName(b));
      } else if (lineSortColumn === "info") {
        cmp = collator.compare(getLineInfoText(a), getLineInfoText(b));
      } else if (lineSortColumn === "state") {
        cmp = compareStateValues(a.state || a.State || "", b.state || b.State || "");
      }
      return dir * cmp;
    });
  });

  const sortedFdbEntries = $derived.by((): FDBTableEnt[] => {
    if (!fdbSortColumn) return fdbEntries;
    const dir = fdbSortDirection === "asc" ? 1 : -1;
    return [...fdbEntries].sort((a, b) => {
      let cmp = 0;
      switch (fdbSortColumn) {
        case "ifIndex":
          cmp = (a.IfIndex ?? 0) - (b.IfIndex ?? 0);
          break;
        case "port":
          cmp = (a.Port ?? 0) - (b.Port ?? 0);
          if (cmp === 0) cmp = collator.compare(a.PortName || "", b.PortName || "");
          break;
        case "vlanId":
          cmp = (a.VLanID ?? 0) - (b.VLanID ?? 0);
          break;
        case "node":
          cmp = collator.compare(a.Node || "", b.Node || "");
          break;
        case "mac":
          cmp = collator.compare(a.MAC || "", b.MAC || "");
          break;
        case "vendor":
          cmp = collator.compare(a.Vendor || "", b.Vendor || "");
          break;
      }
      return dir * cmp;
    });
  });

  const formatIfType = (t?: number) => {
    if (!t) return "—";
    if (t === 6) return "ethernetCsmacd (6)";
    if (t === 24) return "loopback (24)";
    if (t === 53) return "propVirtual (53)";
    if (t === 131) return "tunnel (131)";
    if (t === 161) return "ieee8023adLag (161)";
    return String(t);
  };

  const formatCount = (n?: number) => {
    if (n === undefined || n === null) return "—";
    return n.toLocaleString();
  };

  const handleCopyIP = async () => {
    if (!networkIP) return;
    try {
      await navigator.clipboard.writeText(networkIP);
      copiedIP = true;
      setTimeout(() => (copiedIP = false), 1800);
    } catch {
      // ignore clipboard errors
    }
  };

  const aiSummary = $derived(
    `Network: ${networkName} (${networkIP || "No IP"}), Managed: ${!isUnmanaged}, Ports: ${savedPorts.length}, Connected Lines: ${connectedLines.length}, Error: ${networkError || "None"}`
  );

  const aiItems = $derived.by(() => {
    const items: string[] = [];
    for (const p of effectiveVPanelSource.slice(0, 30)) {
      items.push(
        `Port #${p.Index} ${p.Name}: state=${p.State}, speed=${p.Speed ? renderSpeed(p.Speed) : "-"}, in=${renderBytes(p.InBytes ?? 0)}, out=${renderBytes(p.OutBytes ?? 0)}, err=${p.InError ?? 0}/${p.OutError ?? 0}`
      );
    }
    for (const l of connectedLines.slice(0, 20)) {
      items.push(`Line ${getPortName(l)} -> ${getRemoteName(l)}: state=${l.state || l.State || "normal"}`);
    }
    for (const f of fdbEntries.slice(0, 20)) {
      items.push(`FDB Port ${f.PortName || f.Port} (VLAN ${f.VLanID}): ${f.MAC} (${f.Node || f.Vendor || "Unknown"})`);
    }
    return items;
  });

  const aiExtraData = $derived({
    name: networkName,
    ip: networkIP,
    systemId: networkSystemID,
    unmanaged: isUnmanaged,
    snmpMode: networkSnmpMode,
    lldp: isLLDP,
    arpWatch: isArpWatch,
    error: networkError,
    portCount: savedPorts.length,
    livePortsCount: livePorts.length,
    connectedLinesCount: connectedLines.length,
    fdbCount: fdbEntries.length,
  });
</script>

<svelte:window onresize={handleResize} />

{#snippet sortableHeader<T extends string>(
  column: T,
  label: string,
  activeColumn: T | null,
  direction: SortDirection,
  onToggle: (col: T) => void,
  alignRight = false
)}
  <th
    scope="col"
    class="p-0 whitespace-nowrap"
    aria-sort={activeColumn === column ? (direction === "asc" ? "ascending" : "descending") : undefined}
  >
    <button
      type="button"
      onclick={() => onToggle(column)}
      class="flex w-full items-center gap-1.5 p-2 {alignRight ? 'justify-end' : 'text-left'} cursor-pointer select-none hover:text-slate-900 dark:hover:text-slate-100 hover:bg-slate-200/60 dark:hover:bg-slate-800/60 transition-colors focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-cyan-500"
    >
      <span>{label}</span>
      <span class="sort-icon-none text-slate-400 dark:text-slate-600" aria-hidden="true">
        <ArrowUpDown class="h-3 w-3" />
      </span>
      <span class="sort-icon-asc text-cyan-600 dark:text-cyan-400" aria-hidden="true">
        <ArrowUp class="h-3 w-3" />
      </span>
      <span class="sort-icon-desc text-cyan-600 dark:text-cyan-400" aria-hidden="true">
        <ArrowDown class="h-3 w-3" />
      </span>
    </button>
  </th>
{/snippet}

{#snippet stateBadge(rawState: string | undefined)}
  {@const state = rawState || "unknown"}
  <span class="inline-flex items-center gap-1.5 rounded-md px-2 py-0.5 text-[10px] font-bold uppercase border {getStatusBadgeClass(state)}">
    <span class="h-1.5 w-1.5 rounded-full shrink-0" style="background-color: {getStateColor(state)}" aria-hidden="true"></span>
    {getStateLabel(state)}
  </span>
{/snippet}

{#if show && network}
  <div
    class="fixed inset-0 z-[60] flex items-center justify-center bg-black/70 p-4 backdrop-blur-sm"
    role="dialog"
    aria-modal="true"
    aria-label={$_("map.context.report")}
    tabindex="-1"
    onkeydown={(event) => event.key === "Escape" && !showAIModal && (show = false)}
  >
    <div class="flex h-[90vh] w-full max-w-7xl flex-col overflow-hidden rounded-2xl border border-slate-300 dark:border-slate-700 bg-white text-slate-800 shadow-2xl dark:bg-[#0b1329] dark:text-slate-100">
      <!-- Header -->
      <header class="flex shrink-0 items-center justify-between border-b border-slate-200 px-5 py-3.5 dark:border-slate-800">
        <div class="flex items-center gap-3 min-w-0">
          <Network class="h-5 w-5 text-cyan-500 shrink-0" />
          <div class="min-w-0">
            <h2 class="text-sm font-bold truncate">{$_("map.context.report")}: {networkName}</h2>
            <p class="text-[11px] font-mono text-slate-500 dark:text-slate-400 truncate">{networkIP || "—"}</p>
          </div>
        </div>
        <div class="flex items-center gap-2 shrink-0">
          {#if activeTab !== "overview"}
            <button
              type="button"
              onclick={handleRefreshTab}
              disabled={loadingPorts || loadingFdb}
              class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-100 dark:bg-slate-800 px-2.5 py-1.5 text-xs font-semibold text-slate-700 dark:text-slate-200 hover:bg-slate-200 dark:hover:bg-slate-700 disabled:opacity-50 cursor-pointer"
            >
              <RefreshCw class="h-3.5 w-3.5 text-cyan-500 {(loadingPorts || loadingFdb) ? 'animate-spin' : ''}" />
              <span>{$_("common.refresh")}</span>
            </button>
          {/if}
          <button
            type="button"
            onclick={() => (showAIModal = true)}
            class="inline-flex items-center gap-1.5 rounded-lg bg-gradient-to-r from-fuchsia-600 to-indigo-600 hover:from-fuchsia-500 hover:to-indigo-500 px-3 py-1.5 text-xs font-bold text-white shadow-sm cursor-pointer"
          >
            <Sparkles class="h-3.5 w-3.5" />
            <span>{$_("map.tools.aiExplain")}</span>
          </button>
          <button
            type="button"
            aria-label={$_("common.close")}
            onclick={() => (show = false)}
            class="rounded-lg p-1.5 text-slate-500 hover:bg-slate-100 dark:hover:bg-slate-800 cursor-pointer"
          >
            <X class="h-4 w-4" />
          </button>
        </div>
      </header>

      <!-- Main Body (Left Sidebar + Tab Content) -->
      <div class="flex flex-1 overflow-hidden min-h-0">
        <aside class="w-56 border-r border-slate-200 dark:border-slate-800 bg-white/80 dark:bg-slate-950/70 p-3 space-y-1 shrink-0 overflow-y-auto transition-colors">
          <div class="px-3 py-1.5 text-[10px] font-bold uppercase tracking-wider text-slate-500 dark:text-slate-400">
            {$_("nodeDetail.navTitle")}
          </div>
          {#each [
            {
              id: "overview" as TabType,
              name: $_("map.tools.tabOverview"),
              icon: Router,
              count: connectedLines.length > 0 ? connectedLines.length : undefined,
            },
            {
              id: "panel" as TabType,
              name: $_("map.tools.tabPanel"),
              icon: Box,
              count: (portsLoaded && livePorts.length > 0 ? livePorts.length : savedPorts.length) || undefined,
            },
            {
              id: "fdb" as TabType,
              name: $_("map.tools.tabFdb"),
              icon: Table2,
              count: fdbEntries.length > 0 ? fdbEntries.length : undefined,
            },
          ] as tab}
            <button
              type="button"
              onclick={() => selectTab(tab.id)}
              class="flex w-full items-center justify-between rounded-xl px-3.5 py-2.5 text-xs font-semibold transition-all cursor-pointer {activeTab === tab.id
                ? 'bg-gradient-to-r from-blue-600 to-blue-500 text-white shadow-md shadow-blue-600/30'
                : 'text-slate-600 dark:text-slate-400 hover:bg-slate-100 dark:hover:bg-slate-900 hover:text-slate-900 dark:hover:text-slate-200'}"
            >
              <div class="flex items-center gap-2.5 truncate">
                <tab.icon
                  class="h-4 w-4 shrink-0 {activeTab === tab.id ? 'text-white' : 'text-blue-600 dark:text-cyan-400'}"
                />
                <span class="truncate">{tab.name}</span>
              </div>
              {#if tab.count !== undefined}
                <span
                  class="rounded-full px-2 py-0.5 text-[10px] font-mono {activeTab === tab.id
                    ? 'bg-white/20 text-white'
                    : 'bg-slate-100 dark:bg-slate-800 text-slate-600 dark:text-slate-400 border border-slate-200 dark:border-transparent'}"
                >
                  {tab.count}
                </span>
              {/if}
            </button>
          {/each}
        </aside>

        <!-- Tab Content -->
        <div class="min-h-0 min-w-0 flex-1 flex flex-col overflow-hidden p-5">
        {#if activeTab === "overview"}
          <div class="flex min-h-0 flex-1 flex-col gap-4">
            <section class="shrink-0 rounded-xl border border-slate-200 dark:border-slate-800">
            <h3 class="flex items-center gap-2 border-b border-slate-200 px-4 py-3 text-xs font-semibold dark:border-slate-800">
              <Router class="h-4 w-4 text-cyan-500" />{$_("map.tools.overview")}
            </h3>
            <dl class="grid grid-cols-1 divide-y divide-slate-200 text-xs dark:divide-slate-800 md:grid-cols-2 md:divide-y-0">
              <div class="flex justify-between gap-4 border-b border-slate-200 px-4 py-3 dark:border-slate-800">
                <dt class="text-slate-500">{$_("map.tools.name")}</dt>
                <dd class="font-medium">{networkName}</dd>
              </div>
              <div class="flex items-center justify-between gap-4 border-b border-slate-200 px-4 py-3 dark:border-slate-800">
                <dt class="text-slate-500">IP</dt>
                <dd class="flex items-center gap-2 font-mono">
                  <span>{networkIP || "—"}</span>
                  {#if networkIP}
                    <button
                      type="button"
                      onclick={handleCopyIP}
                      title="Copy IP"
                      class="rounded p-1 text-slate-400 hover:bg-slate-100 hover:text-slate-700 dark:hover:bg-slate-800 dark:hover:text-slate-200 cursor-pointer"
                    >
                      {#if copiedIP}
                        <Check class="h-3.5 w-3.5 text-emerald-500" />
                      {:else}
                        <Copy class="h-3.5 w-3.5" />
                      {/if}
                    </button>
                  {/if}
                </dd>
              </div>
              <div class="flex justify-between gap-4 border-b border-slate-200 px-4 py-3 dark:border-slate-800">
                <dt class="text-slate-500">{$_("map.tools.portCount")}</dt>
                <dd>{savedPorts.length}</dd>
              </div>
              <div class="flex justify-between gap-4 border-b border-slate-200 px-4 py-3 dark:border-slate-800">
                <dt class="text-slate-500">{$_("map.tools.connectedLines")}</dt>
                <dd>{connectedLines.length}</dd>
              </div>
              <div class="flex justify-between gap-4 border-b border-slate-200 px-4 py-3 dark:border-slate-800">
                <dt class="text-slate-500">{$_("map.tools.management")}</dt>
                <dd>
                  <span class="inline-flex items-center rounded-md border px-2 py-0.5 text-[10px] font-bold uppercase {isUnmanaged ? 'border-slate-300 bg-slate-100 text-slate-700 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-300' : 'border-emerald-300 bg-emerald-100 text-emerald-800 dark:border-emerald-500/30 dark:bg-emerald-500/10 dark:text-emerald-400'}">
                    {isUnmanaged ? $_("map.tools.unmanaged") : $_("map.tools.managed")}
                  </span>
                </dd>
              </div>
              <div class="flex justify-between gap-4 border-b border-slate-200 px-4 py-3 dark:border-slate-800">
                <dt class="text-slate-500">{$_("map.tools.snmpMode")}</dt>
                <dd class="font-mono">{networkSnmpMode ? `${networkSnmpMode} (port ${networkSnmpPort})` : "—"}</dd>
              </div>
              <div class="flex justify-between gap-4 border-b border-slate-200 px-4 py-3 dark:border-slate-800">
                <dt class="text-slate-500">{$_("map.tools.systemId")}</dt>
                <dd class="font-mono">{networkSystemID || "—"}</dd>
              </div>
              <div class="flex justify-between gap-4 border-b border-slate-200 px-4 py-3 dark:border-slate-800">
                <dt class="text-slate-500">{$_("map.tools.lldp")} / {$_("map.tools.arpWatch")}</dt>
                <dd class="flex items-center gap-2">
                  <span class="rounded border px-1.5 py-0.5 text-[10px] font-semibold {isLLDP ? 'border-cyan-500/30 bg-cyan-500/10 text-cyan-600 dark:text-cyan-400' : 'border-slate-300 bg-slate-100 text-slate-500 dark:border-slate-700 dark:bg-slate-800'}">
                    LLDP: {isLLDP ? $_("common.enabled") : $_("common.disabled")}
                  </span>
                  <span class="rounded border px-1.5 py-0.5 text-[10px] font-semibold {isArpWatch ? 'border-cyan-500/30 bg-cyan-500/10 text-cyan-600 dark:text-cyan-400' : 'border-slate-300 bg-slate-100 text-slate-500 dark:border-slate-700 dark:bg-slate-800'}">
                    ARP: {isArpWatch ? $_("common.enabled") : $_("common.disabled")}
                  </span>
                </dd>
              </div>
              {#if networkURL}
                <div class="flex justify-between gap-4 border-b border-slate-200 px-4 py-3 dark:border-slate-800 md:col-span-2">
                  <dt class="text-slate-500">{$_("map.tools.url")}</dt>
                  <dd>
                    <a
                      href={networkURL}
                      target="_blank"
                      rel="noopener noreferrer"
                      class="inline-flex items-center gap-1 text-cyan-600 hover:underline dark:text-cyan-400"
                    >
                      <span>{networkURL}</span>
                      <ExternalLink class="h-3 w-3" />
                    </a>
                  </dd>
                </div>
              {/if}
              <div class="flex justify-between gap-4 px-4 py-3 md:col-span-2">
                <dt class="text-slate-500">{$_("map.tools.description")}</dt>
                <dd class="text-right">{networkDescr || "—"}</dd>
              </div>
            </dl>
            {#if networkError}
              <p class="border-t border-rose-200 bg-rose-50 px-4 py-3 text-xs text-rose-700 dark:border-rose-900 dark:bg-rose-950/30 dark:text-rose-300">
                {networkError}
              </p>
            {/if}
          </section>

          <section class="flex min-h-0 flex-1 flex-col rounded-xl border border-slate-200 dark:border-slate-800 overflow-hidden">
            <h3 class="flex shrink-0 items-center gap-2 border-b border-slate-200 px-4 py-3 text-xs font-semibold dark:border-slate-800">
              <Link class="h-4 w-4 text-indigo-500" />{$_("map.tools.connections")}
            </h3>
            <div class="min-h-0 flex-1 overflow-auto">
              <table class="w-full text-left text-xs">
                <thead class="sticky top-0 z-10 bg-slate-100 dark:bg-slate-900">
                  <tr>
                    {@render sortableHeader("port", $_("map.tools.port"), lineSortColumn, lineSortDirection, toggleLineSort)}
                    {@render sortableHeader("remoteNode", $_("map.tools.remoteNode"), lineSortColumn, lineSortDirection, toggleLineSort)}
                    {@render sortableHeader("info", $_("map.tools.lineInfo"), lineSortColumn, lineSortDirection, toggleLineSort)}
                    {@render sortableHeader("state", $_("map.tools.state"), lineSortColumn, lineSortDirection, toggleLineSort)}
                  </tr>
                </thead>
                <tbody>
                  {#each sortedConnectedLines as line}
                    <tr class="border-t border-slate-200 dark:border-slate-800 hover:bg-slate-50 dark:hover:bg-slate-800/40">
                      <td class="p-2 font-medium">{getPortName(line)}</td>
                      <td class="p-2">{getRemoteName(line)}</td>
                      <td class="p-2 font-mono text-slate-600 dark:text-slate-300">{getLineInfoText(line)}</td>
                      <td class="p-2 whitespace-nowrap">{@render stateBadge(line.state || line.State)}</td>
                    </tr>
                  {:else}
                    <tr>
                      <td colspan="4" class="p-4 text-center text-slate-500">{$_("map.tools.noConnections")}</td>
                    </tr>
                  {/each}
                </tbody>
              </table>
            </div>
          </section>
          </div>

        {:else if activeTab === "panel"}
          <div class="flex min-h-0 flex-1 flex-col gap-4">
          {#if loadingPorts}
            <div class="flex flex-1 items-center justify-center gap-2 text-xs text-slate-500">
              <div class="h-5 w-5 animate-spin rounded-full border-2 border-cyan-500 border-t-transparent"></div>
              <span>{$_("common.loading")}</span>
            </div>
          {:else}
            {#if !portsSupported}
              <div class="flex shrink-0 items-center gap-2 rounded-xl border border-amber-300 bg-amber-50 px-4 py-2.5 text-xs text-amber-800 dark:border-amber-700/60 dark:bg-amber-950/30 dark:text-amber-300">
                <AlertCircle class="h-4 w-4 shrink-0" />
                <span>{$_("map.tools.snmpNotConfigured")}</span>
              </div>
            {:else if portsError}
              <div class="flex shrink-0 items-center gap-2 rounded-xl border border-rose-300 bg-rose-50 px-4 py-2.5 text-xs text-rose-700 dark:border-rose-800 dark:bg-rose-950/30 dark:text-rose-300">
                <AlertCircle class="h-4 w-4 shrink-0" />
                <span>{portsError}</span>
              </div>
            {/if}

            <!-- VPanel 3D Canvas & Controls -->
            <section class="flex flex-[2] min-h-0 flex-col rounded-xl border border-slate-200 dark:border-slate-800 overflow-hidden">
              <div class="flex shrink-0 flex-wrap items-center justify-between gap-3 border-b border-slate-200 bg-slate-50 px-4 py-2.5 text-xs dark:border-slate-800 dark:bg-slate-900/70">
                <div class="flex items-center gap-4">
                  <label class="inline-flex items-center gap-1.5 cursor-pointer select-none">
                    <input type="checkbox" bind:checked={physicalPortOnly} class="rounded border-slate-400 text-cyan-600 focus:ring-cyan-500" />
                    <span>{$_("map.tools.physicalPortOnly")}</span>
                  </label>
                  <label class="inline-flex items-center gap-1.5">
                    <span class="text-slate-500">{$_("map.tools.wrapCount")}:</span>
                    <select
                      bind:value={vpanelPortWrap}
                      class="rounded-md border border-slate-300 bg-white px-2 py-1 text-xs dark:border-slate-700 dark:bg-slate-900"
                    >
                      {#each [8, 12, 16, 24, 32, 48, 64] as n}
                        <option value={n}>{n}</option>
                      {/each}
                    </select>
                  </label>
                </div>
                <div class="flex items-center gap-3">
                  <div class="flex items-center gap-1.5">
                    <button
                      type="button"
                      onclick={() => (vpanelZoom = Math.max(0.2, +(vpanelZoom - 0.2).toFixed(1)))}
                      class="rounded p-1 hover:bg-slate-200 dark:hover:bg-slate-800 cursor-pointer"
                      aria-label="Zoom out"
                    >
                      <ZoomOut class="h-3.5 w-3.5" />
                    </button>
                    <input
                      type="range"
                      bind:value={vpanelZoom}
                      min="0.2"
                      max="3"
                      step="0.1"
                      class="w-24 accent-cyan-500 cursor-pointer"
                    />
                    <button
                      type="button"
                      onclick={() => (vpanelZoom = Math.min(3.0, +(vpanelZoom + 0.2).toFixed(1)))}
                      class="rounded p-1 hover:bg-slate-200 dark:hover:bg-slate-800 cursor-pointer"
                      aria-label="Zoom in"
                    >
                      <ZoomIn class="h-3.5 w-3.5" />
                    </button>
                  </div>
                  <button
                    type="button"
                    onclick={() => (rotateVPanel = !rotateVPanel)}
                    class="inline-flex items-center gap-1 rounded-lg px-2.5 py-1 text-xs font-semibold cursor-pointer {rotateVPanel ? 'bg-cyan-600 text-white' : 'border border-slate-300 bg-white text-slate-700 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-300'}"
                  >
                    <RotateCw class="h-3.5 w-3.5" />
                    <span>{$_("map.tools.autoRotate")}</span>
                  </button>
                </div>
              </div>
              <div class="min-h-0 flex-1 w-full overflow-hidden bg-slate-200 dark:bg-[#080d1e]">
                <div use:vpanelAction class="h-full w-full"></div>
              </div>
            </section>

            <!-- Detailed Port Table -->
            <section class="flex min-h-0 flex-1 flex-col rounded-xl border border-slate-200 dark:border-slate-800 overflow-hidden">
              <div class="min-h-0 flex-1 overflow-auto">
                <table class="w-full text-left text-xs">
                  <thead class="sticky top-0 z-10 bg-slate-100 dark:bg-slate-900">
                    <tr>
                      {@render sortableHeader("index", $_("map.tools.index"), portSortColumn, portSortDirection, togglePortSort, true)}
                      {@render sortableHeader("state", $_("map.tools.state"), portSortColumn, portSortDirection, togglePortSort)}
                      {@render sortableHeader("name", $_("map.tools.port"), portSortColumn, portSortDirection, togglePortSort)}
                      {#if portsSupported && livePorts.length > 0}
                        {@render sortableHeader("type", $_("map.tools.type"), portSortColumn, portSortDirection, togglePortSort)}
                        {@render sortableHeader("mac", $_("map.tools.mac"), portSortColumn, portSortDirection, togglePortSort)}
                        {@render sortableHeader("speed", $_("map.tools.speed"), portSortColumn, portSortDirection, togglePortSort, true)}
                        {@render sortableHeader("inPackets", $_("map.tools.inPackets"), portSortColumn, portSortDirection, togglePortSort, true)}
                        {@render sortableHeader("inBytes", $_("map.tools.inBytes"), portSortColumn, portSortDirection, togglePortSort, true)}
                        {@render sortableHeader("outPackets", $_("map.tools.outPackets"), portSortColumn, portSortDirection, togglePortSort, true)}
                        {@render sortableHeader("outBytes", $_("map.tools.outBytes"), portSortColumn, portSortDirection, togglePortSort, true)}
                        {@render sortableHeader("errors", $_("map.tools.errors"), portSortColumn, portSortDirection, togglePortSort, true)}
                        {@render sortableHeader("lastChanged", $_("map.tools.lastChanged"), portSortColumn, portSortDirection, togglePortSort)}
                      {/if}
                    </tr>
                  </thead>
                  <tbody>
                    {#each sortedPorts as port}
                      <tr class="border-t border-slate-200 dark:border-slate-800 hover:bg-slate-50 dark:hover:bg-slate-800/40">
                        <td class="p-2 text-right font-mono">{port.Index}</td>
                        <td class="p-2 whitespace-nowrap">{@render stateBadge(port.State)}</td>
                        <td class="p-2 font-medium whitespace-nowrap">{port.Name}</td>
                        {#if portsSupported && livePorts.length > 0}
                          <td class="p-2 font-mono text-[11px] text-slate-500 dark:text-slate-400 whitespace-nowrap">{formatIfType(port.Type)}</td>
                          <td class="p-2 font-mono text-[11px] whitespace-nowrap">{port.MAC || "—"}</td>
                          <td class="p-2 text-right font-mono whitespace-nowrap">{port.Speed ? renderSpeed(port.Speed) : "—"}</td>
                          <td class="p-2 text-right font-mono whitespace-nowrap">{formatCount(port.InPackets)}</td>
                          <td class="p-2 text-right font-mono whitespace-nowrap">{port.InBytes !== undefined ? renderBytes(port.InBytes) : "—"}</td>
                          <td class="p-2 text-right font-mono whitespace-nowrap">{formatCount(port.OutPackets)}</td>
                          <td class="p-2 text-right font-mono whitespace-nowrap">{port.OutBytes !== undefined ? renderBytes(port.OutBytes) : "—"}</td>
                          <td class="p-2 text-right font-mono whitespace-nowrap">
                            <span class={(port.InError || 0) + (port.OutError || 0) > 0 ? "text-rose-500 font-bold" : ""}>
                              {port.InError ?? 0} / {port.OutError ?? 0}
                            </span>
                          </td>
                          <td class="p-2 font-mono text-[11px] whitespace-nowrap">
                            {port.LastChanged ? formatTimeStr(port.LastChanged) : "—"}
                          </td>
                        {/if}
                      </tr>
                    {:else}
                      <tr>
                        <td colspan={portsSupported && livePorts.length > 0 ? 12 : 3} class="p-4 text-center text-slate-500">
                          {$_("map.tools.noPorts")}
                        </td>
                      </tr>
                    {/each}
                  </tbody>
                </table>
              </div>
            </section>
          {/if}
          </div>

        {:else if activeTab === "fdb"}
          <div class="flex min-h-0 flex-1 flex-col gap-4">
          {#if loadingFdb}
            <div class="flex flex-1 items-center justify-center gap-2 text-xs text-slate-500">
              <div class="h-5 w-5 animate-spin rounded-full border-2 border-cyan-500 border-t-transparent"></div>
              <span>{$_("common.loading")}</span>
            </div>
          {:else if !fdbSupported}
            <div class="flex items-center gap-2 rounded-xl border border-amber-300 bg-amber-50 px-4 py-3 text-xs text-amber-800 dark:border-amber-700/60 dark:bg-amber-950/30 dark:text-amber-300">
              <AlertCircle class="h-4 w-4 shrink-0" />
              <span>{$_("map.tools.fdbNotSupported")}</span>
            </div>
          {:else if fdbError}
            <div class="flex items-center gap-2 rounded-xl border border-rose-300 bg-rose-50 px-4 py-3 text-xs text-rose-700 dark:border-rose-800 dark:bg-rose-950/30 dark:text-rose-300">
              <AlertCircle class="h-4 w-4 shrink-0" />
              <span>{fdbError}</span>
            </div>
          {:else if fdbEntries.length === 0}
            <div class="rounded-xl border border-slate-200 p-8 text-center text-xs text-slate-500 dark:border-slate-800">
              {$_("map.tools.noFdbEntries")}
            </div>
          {:else}
            <div class="flex min-h-0 flex-1 flex-col gap-4">
              <section class="min-h-[260px] flex-[2] rounded-xl border border-slate-200 p-2 dark:border-slate-800">
                <div bind:this={fdbChartEl} class="h-full w-full"></div>
              </section>
              <section class="flex min-h-[160px] flex-1 flex-col rounded-xl border border-slate-200 dark:border-slate-800 overflow-hidden">
                <div class="min-h-0 flex-1 overflow-auto">
                  <table class="w-full text-left text-xs">
                    <thead class="sticky top-0 z-10 bg-slate-100 dark:bg-slate-900">
                      <tr>
                        {@render sortableHeader("ifIndex", $_("map.tools.ifIndex"), fdbSortColumn, fdbSortDirection, toggleFdbSort, true)}
                        {@render sortableHeader("port", $_("map.tools.fdbPort"), fdbSortColumn, fdbSortDirection, toggleFdbSort)}
                        {@render sortableHeader("vlanId", $_("map.tools.vlanId"), fdbSortColumn, fdbSortDirection, toggleFdbSort, true)}
                        {@render sortableHeader("node", $_("map.tools.node"), fdbSortColumn, fdbSortDirection, toggleFdbSort)}
                        {@render sortableHeader("mac", $_("map.tools.mac"), fdbSortColumn, fdbSortDirection, toggleFdbSort)}
                        {@render sortableHeader("vendor", $_("map.tools.vendor"), fdbSortColumn, fdbSortDirection, toggleFdbSort)}
                      </tr>
                    </thead>
                    <tbody>
                      {#each sortedFdbEntries as f}
                        <tr class="border-t border-slate-200 dark:border-slate-800 hover:bg-slate-50 dark:hover:bg-slate-800/40">
                          <td class="p-2 text-right font-mono">{f.IfIndex}</td>
                          <td class="p-2 whitespace-nowrap font-mono">{f.PortName ? `${f.PortName} (${f.Port})` : f.Port}</td>
                          <td class="p-2 text-right font-mono">{f.VLanID || "—"}</td>
                          <td class="p-2 font-medium">{f.Node || "—"}</td>
                          <td class="p-2 font-mono whitespace-nowrap">{f.MAC}</td>
                          <td class="p-2 text-slate-600 dark:text-slate-300">{f.Vendor || "—"}</td>
                        </tr>
                      {/each}
                    </tbody>
                  </table>
                </div>
              </section>
            </div>
          {/if}
          </div>
        {/if}
        </div>
      </div>
    </div>
  </div>
{/if}

<ReportAIExplainModal
  bind:show={showAIModal}
  reportType="network"
  title={`${$_("map.context.report")}: ${networkName}`}
  summary={aiSummary}
  items={aiItems}
  extraData={aiExtraData}
  zIndexClass="z-[70]"
/>

<style>
  th button .sort-icon-asc,
  th button .sort-icon-desc {
    display: none;
  }

  th[aria-sort="ascending"] button .sort-icon-none,
  th[aria-sort="descending"] button .sort-icon-none {
    display: none;
  }

  th[aria-sort="ascending"] button .sort-icon-asc,
  th[aria-sort="descending"] button .sort-icon-desc {
    display: inline-flex;
  }
</style>
