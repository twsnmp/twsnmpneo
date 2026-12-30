<script lang="ts">
  import { untrack } from "svelte";
  import {
    streamNeighbors,
    connectLines,
    type NeighborLineEnt,
    type NetworkEnt,
    type NodeEnt,
    type CollectionDiagnostic,
    type CollectionProgressEvent,
  } from "../api";
  import { _ } from "svelte-i18n";
  import {
    X,
    Search,
    Link,
    Check,
    AlertCircle,
    Server,
    Laptop,
    Compass,
    ArrowUpDown,
    ArrowUp,
    ArrowDown,
    Filter,
  } from "@lucide/svelte";

  type SortColumn = "src" | "dst" | "reason" | "confidence";
  type SortDirection = "asc" | "desc";

  interface EnrichedCandidate {
    index: number;
    line: NeighborLineEnt;
    e1: { name: string; port: string; isNet?: boolean };
    e2: { name: string; port: string; isNet?: boolean };
    srcText: string;
    dstText: string;
    reasonText: string;
    layer: string;
    layerBadge: string;
    confidence: string;
    confidenceLabel: string;
    confidenceScore: number;
    confidenceRank: number;
    evidenceTooltip: string;
    lagMembers: string[];
    vlans: number[];
    searchText: string;
  }

  let {
    show = $bindable(false),
    targetId = "",
    nodes = [],
    networks = [],
    onConnect = () => {},
  }: {
    show: boolean;
    targetId: string;
    nodes?: NodeEnt[];
    networks?: NetworkEnt[];
    onConnect?: () => void;
  } = $props();

  let loading = $state(false);
  let errorMsg = $state("");
  let successMsg = $state("");
  let candidateLines = $state<NeighborLineEnt[]>([]);
  let candidateNetworks = $state<NetworkEnt[]>([]);
  let diagnostics = $state<CollectionDiagnostic[]>([]);
  let progressEvents = $state<CollectionProgressEvent[]>([]);
  let currentProgress = $state<CollectionProgressEvent | null>(null);
  let activeAbort: AbortController | null = null;
  let selectedIndices = $state<number[]>([]);
  let searchQuery = $state("");
  let onlyStrict = $state(false);
  let layerFilter = $state<"all" | "l2_physical" | "l3_logical">("all");
  let sortColumn = $state<SortColumn | null>(null);
  let sortDirection = $state<SortDirection>("asc");
  let liveStatus = $state("");
  let filterAnnounceTimer: ReturnType<typeof setTimeout> | null = null;

  const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: "base" });
  const searchInputId = "find-neighbor-search";
  const tableCaptionId = "find-neighbor-table-caption";

  let isAll = $derived(targetId === "ALL" || targetId === "all");
  let isNode = $derived(!isAll && !targetId.startsWith("NET:"));
  let cleanID = $derived(isAll ? "ALL" : targetId.replace(/^(NODE:|NET:)/, ""));

  let targetName = $derived.by(() => {
    if (isAll) {
      return $_('map.context.discover') || "自動発見 (全体)";
    }
    if (isNode) {
      const n = nodes.find((item: NodeEnt) => (item.id || (item as any).ID) === cleanID);
      return n ? `${n.name || (n as any).Name || cleanID} (${n.ip || (n as any).IP || ""})` : cleanID;
    } else {
      const net = networks.find((item: NetworkEnt) => (item.id || (item as any).ID) === cleanID);
      return net ? `${net.name || (net as any).Name || cleanID}` : cleanID;
    }
  });

  const getEntityLabel = (id: string, pollingOrPortId?: string) => {
    if (!id) return { name: "-", port: "" };
    if (id.startsWith("NET:")) {
      const nid = id.replace("NET:", "");
      const net = networks.find((n: NetworkEnt) => (n.id || (n as any).ID) === nid);
      const name = net ? net.name || (net as any).Name || nid : nid;
      let port = "";
      if (net && net.ports && pollingOrPortId) {
        const p = net.ports.find((port: any) => (port.id || port.ID) === pollingOrPortId);
        if (p) port = p.name || (p as any).Name || pollingOrPortId;
      }
      return { name, port: port ? `Port ${port}` : "", isNet: true };
    } else {
      const n = nodes.find((node: NodeEnt) => (node.id || (node as any).ID) === id);
      const name = n ? `${n.name || (n as any).Name || id}` : id;
      return { name, port: "", isNet: false };
    }
  };

  const formatReason = (reason?: string) => {
    if (!reason) return "-";
    const fdbMatch = reason.match(/FDB(?:-Heuristic)?\s*\((\d+)(?:\s*MACs?)?\)/i);
    if (fdbMatch) return `FDB (${fdbMatch[1]})`;
    if (reason.startsWith("FDB")) return "FDB";

    const arpMatch = reason.match(/ARP(?:-Multi)?\s*\((\d+)\)/i);
    if (arpMatch) return `ARP (${arpMatch[1]})`;
    if (reason.startsWith("ARP")) return "ARP";

    if (reason.startsWith("Subnet")) return "Subnet";

    return reason;
  };

  const getLayerBadge = (layer?: string) => {
    switch ((layer || "l2_physical").toLowerCase()) {
      case "l3_logical":
        return "L3";
      case "flow":
        return "FLOW";
      case "otel":
        return "OTEL";
      case "wireless":
        return "WIFI";
      default:
        return "L2";
    }
  };

  let enrichedCandidates = $derived.by((): EnrichedCandidate[] => {
    const strictLabel = $_('neighbor.strict');
    const speculativeLabel = $_('neighbor.speculative');
    return candidateLines.map((line, index) => {
      const e1 = getEntityLabel(line.node_id1 || (line as any).NodeID1, line.polling_id1 || (line as any).PollingID1);
      const e2 = getEntityLabel(line.node_id2 || (line as any).NodeID2, line.polling_id2 || (line as any).PollingID2);
      const srcText = e1.port ? `${e1.name} ${e1.port}` : e1.name;
      const dstText = e2.port ? `${e2.name} ${e2.port}` : e2.name;
      const rawReason = line.Reason || line.Info || "";
      const reasonText = formatReason(rawReason);
      const layer = (line.Layer || line.layer || "l2_physical").toLowerCase();
      const layerBadge = getLayerBadge(layer);
      const confidence = line.Confidence || "speculative";
      const isStrict = confidence === "strict";
      const confidenceLabel = isStrict ? strictLabel : speculativeLabel;
      const rawScore = line.ConfidenceScore ?? line.confidence_score ?? 0;
      const confidenceScore = rawScore > 0 ? Math.round(rawScore * 100) : 0;
      const lagMembers = line.LAGMembers || line.lag_members || [];
      const vlans = line.VLANs || line.vlans || [];
      const evidences = line.Evidences || [];
      const evidenceTooltip = evidences
        .map((ev) => `${ev.source}: ${Math.round(ev.score * 100)}%${ev.detail ? ` (${ev.detail})` : ""}`)
        .join("\n");
      const searchText = [
        srcText,
        dstText,
        reasonText,
        rawReason,
        layer,
        layerBadge,
        confidence,
        confidenceLabel,
        ...lagMembers,
        ...vlans.map((v) => `vlan${v}`),
      ]
        .join(" ")
        .toLowerCase();

      return {
        index,
        line,
        e1,
        e2,
        srcText,
        dstText,
        reasonText,
        layer,
        layerBadge,
        confidence,
        confidenceLabel,
        confidenceScore,
        confidenceRank: isStrict ? 0 : 1,
        evidenceTooltip,
        lagMembers,
        vlans,
        searchText,
      };
    });
  });

  let filteredCandidates = $derived.by((): EnrichedCandidate[] => {
    const q = searchQuery.trim().toLowerCase();
    return enrichedCandidates.filter((item) => {
      if (onlyStrict && item.confidence !== "strict") {
        return false;
      }
      if (layerFilter !== "all" && item.layer !== layerFilter) {
        return false;
      }
      if (q && !item.searchText.includes(q)) {
        return false;
      }
      return true;
    });
  });

  let sortedCandidates = $derived.by((): EnrichedCandidate[] => {
    if (!sortColumn) return filteredCandidates;
    const dir = sortDirection === "asc" ? 1 : -1;
    return [...filteredCandidates].sort((a, b) => {
      let cmp = 0;
      switch (sortColumn) {
        case "src":
          cmp = collator.compare(a.e1.name, b.e1.name);
          if (cmp === 0) cmp = collator.compare(a.e1.port, b.e1.port);
          break;
        case "dst":
          cmp = collator.compare(a.e2.name, b.e2.name);
          if (cmp === 0) cmp = collator.compare(a.e2.port, b.e2.port);
          break;
        case "reason":
          cmp = collator.compare(a.reasonText, b.reasonText);
          break;
        case "confidence":
          cmp = b.confidenceScore - a.confidenceScore;
          if (cmp === 0) cmp = a.confidenceRank - b.confidenceRank;
          if (cmp === 0) cmp = collator.compare(a.confidenceLabel, b.confidenceLabel);
          break;
      }
      if (cmp !== 0) return dir * cmp;
      return a.index - b.index;
    });
  });

  let visibleIndices = $derived(sortedCandidates.map((item) => item.index));
  let allVisibleSelected = $derived(
    visibleIndices.length > 0 && visibleIndices.every((idx) => selectedIndices.includes(idx))
  );
  let hasActiveFilters = $derived(onlyStrict || layerFilter !== "all" || searchQuery.trim().length > 0);
  let strictCount = $derived(enrichedCandidates.filter((item) => item.confidence === "strict").length);
  let hasL3Candidates = $derived(enrichedCandidates.some((item) => item.layer === "l3_logical"));

  const loadNeighbors = async () => {
    if (!targetId) return;
    if (activeAbort) {
      activeAbort.abort();
      activeAbort = null;
    }
    const controller = new AbortController();
    activeAbort = controller;

    loading = true;
    errorMsg = "";
    successMsg = "";
    candidateLines = [];
    candidateNetworks = [];
    diagnostics = [];
    progressEvents = [];
    currentProgress = null;
    selectedIndices = [];
    searchQuery = "";
    onlyStrict = false;
    layerFilter = "all";
    sortColumn = null;
    sortDirection = "asc";
    liveStatus = "";

    try {
      const resp = await streamNeighbors(
        targetId,
        (ev) => {
          currentProgress = ev;
          if (ev.Phase === "collect" && (ev.Status === "ok" || ev.Status === "error" || ev.Status === "skipped")) {
            progressEvents = [...progressEvents.slice(-19), ev];
          }
        },
        controller.signal
      );
      if (controller.signal.aborted) return;
      candidateLines = resp.Lines || [];
      candidateNetworks = resp.Networks || [];
      diagnostics = resp.Diagnostics || [];
      selectedIndices = [];
    } catch (e: any) {
      if (controller.signal.aborted) return;
      errorMsg = "Error: " + (e.message || e);
    } finally {
      if (activeAbort === controller) {
        activeAbort = null;
        loading = false;
      }
    }
  };

  let lastOpened = false;
  let lastTargetId = "";

  $effect(() => {
    const isShowing = show;
    const currentId = targetId || "";

    if (isShowing && currentId) {
      if (!lastOpened || lastTargetId !== currentId) {
        lastOpened = true;
        lastTargetId = currentId;
        untrack(() => {
          loadNeighbors();
        });
      }
    } else if (!isShowing) {
      lastOpened = false;
      lastTargetId = "";
      if (activeAbort) {
        activeAbort.abort();
        activeAbort = null;
      }
      if (filterAnnounceTimer) {
        clearTimeout(filterAnnounceTimer);
        filterAnnounceTimer = null;
      }
    }
  });

  const toggleSelectAll = () => {
    if (visibleIndices.length === 0) return;
    if (allVisibleSelected) {
      const visibleSet = new Set(visibleIndices);
      selectedIndices = selectedIndices.filter((idx) => !visibleSet.has(idx));
    } else {
      const next = new Set(selectedIndices);
      for (const idx of visibleIndices) {
        next.add(idx);
      }
      selectedIndices = Array.from(next);
    }
  };

  const getColumnLabel = (column: SortColumn): string => {
    switch (column) {
      case "src":
        return $_('neighbor.colSrc');
      case "dst":
        return $_('neighbor.colDst');
      case "reason":
        return $_('neighbor.colReason');
      case "confidence":
        return $_('neighbor.colConfidence');
    }
  };

  const handleSort = (column: SortColumn) => {
    if (sortColumn === column) {
      sortDirection = sortDirection === "asc" ? "desc" : "asc";
    } else {
      sortColumn = column;
      sortDirection = "asc";
    }
    const directionLabel =
      sortDirection === "asc"
        ? $_('neighbor.sortAscending')
        : $_('neighbor.sortDescending');
    liveStatus = $_('neighbor.sortStatus', {
      values: {
        column: getColumnLabel(column),
        direction: directionLabel,
        count: sortedCandidates.length,
      },
    });
  };

  const scheduleFilterAnnouncement = () => {
    if (filterAnnounceTimer) {
      clearTimeout(filterAnnounceTimer);
    }
    filterAnnounceTimer = setTimeout(() => {
      liveStatus = $_('neighbor.filterStatus', {
        values: { shown: filteredCandidates.length },
      });
      filterAnnounceTimer = null;
    }, 300);
  };

  const toggleOnlyStrict = () => {
    onlyStrict = !onlyStrict;
    liveStatus = $_('neighbor.filterStatus', {
      values: { shown: filteredCandidates.length },
    });
  };

  const handleClearSearch = () => {
    searchQuery = "";
    liveStatus = $_('neighbor.filterStatus', {
      values: { shown: filteredCandidates.length },
    });
  };

  const handleResetFilters = () => {
    searchQuery = "";
    onlyStrict = false;
    layerFilter = "all";
    liveStatus = $_('neighbor.filterStatus', {
      values: { shown: candidateLines.length },
    });
  };

  const toggleSelectIndex = (idx: number) => {
    if (selectedIndices.includes(idx)) {
      selectedIndices = selectedIndices.filter((i) => i !== idx);
    } else {
      selectedIndices = [...selectedIndices, idx];
    }
  };

  const handleConnect = async () => {
    if (selectedIndices.length === 0) {
      return;
    }
    const linesToConnect = selectedIndices.map((i) => candidateLines[i]);
    loading = true;
    errorMsg = "";
    try {
      const res = await connectLines(linesToConnect);
      successMsg = `${res.connected} ${$_('neighbor.connectSuccess')}`;
      onConnect();
      setTimeout(() => {
        show = false;
      }, 1000);
    } catch (e: any) {
      errorMsg = "Error: " + (e.message || e);
    } finally {
      loading = false;
    }
  };
</script>

{#snippet sortableHeader(column: SortColumn, label: string, thClass = "", align: "left" | "center" = "left")}
  <th
    scope="col"
    class="p-0 whitespace-nowrap {thClass}"
    aria-sort={sortColumn === column
      ? sortDirection === "asc"
        ? "ascending"
        : "descending"
      : undefined}
  >
    <button
      type="button"
      {...({ "aria-description": $_('neighbor.sortable') } as Record<string, string>)}
      onclick={() => handleSort(column)}
      class="flex w-full min-h-8 items-center gap-1.5 px-3 py-2 cursor-pointer select-none hover:text-slate-900 dark:hover:text-slate-100 hover:bg-slate-200/50 dark:hover:bg-slate-800/60 transition-colors focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-cyan-500 {align === 'center' ? 'justify-center' : 'text-left'}"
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

{#if show}
  <div
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/75 p-4 backdrop-blur-md"
    role="dialog"
    aria-modal="true"
    tabindex="-1"
    onkeydown={(e) => { if (e.key === "Escape") show = false; }}
  >
    <div class="flex h-auto max-h-[85vh] w-full max-w-5xl flex-col rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-[#0b1329] shadow-2xl overflow-hidden text-slate-800 dark:text-slate-200">
      <!-- Header -->
      <div class="flex items-center justify-between border-b border-slate-200 dark:border-slate-800/80 bg-slate-50 dark:bg-slate-900/60 px-6 py-4 shrink-0">
        <div class="flex items-center gap-3">
          <div class="flex h-9 w-9 items-center justify-center rounded-xl bg-gradient-to-br from-cyan-500/20 to-blue-500/10 border border-cyan-500/30 text-cyan-600 dark:text-cyan-400">
            <Compass class="h-5 w-5" />
          </div>
          <div>
            <h2 class="text-base font-bold text-slate-900 dark:text-slate-100 flex items-center gap-2">
              <span>{isAll ? $_('map.context.discover') : isNode ? $_('neighbor.titleNode') : $_('neighbor.titleNet')}</span>
              {#if !isAll}
                <span class="text-xs font-normal text-cyan-600 dark:text-cyan-300">({targetName})</span>
              {/if}
            </h2>
            <p class="text-[11px] text-slate-500 dark:text-slate-400">
              {isAll ? ($_('neighbor.discoverAllSubtitle') || $_('neighbor.subtitle')) : $_('neighbor.subtitle')}
            </p>
          </div>
        </div>
        <button
          type="button"
          aria-label={$_('common.close')}
          onclick={() => (show = false)}
          class="rounded-xl p-1.5 text-slate-400 hover:text-slate-600 dark:hover:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800 transition-colors cursor-pointer"
        >
          <X class="h-5 w-5" />
        </button>
      </div>

      <!-- Content -->
      <div class="flex-1 min-h-0 flex flex-col gap-3.5 p-6 bg-slate-50/60 dark:bg-slate-900/30 text-xs overflow-hidden">
        {#if errorMsg}
          <div class="flex items-center gap-2 rounded-xl border border-rose-200 dark:border-rose-800/40 bg-rose-50 dark:bg-rose-950/40 p-3.5 text-xs font-medium text-rose-700 dark:text-rose-300 shadow-sm">
            <AlertCircle class="h-4 w-4 text-rose-500 shrink-0" />
            <span>{errorMsg}</span>
          </div>
        {/if}

        {#if successMsg}
          <div class="flex items-center gap-2 rounded-xl border border-emerald-200 dark:border-emerald-800/40 bg-emerald-50 dark:bg-emerald-950/40 p-3.5 text-xs font-medium text-emerald-700 dark:text-emerald-300 shadow-sm">
            <Check class="h-4 w-4 text-emerald-500 shrink-0" />
            <span>{successMsg}</span>
          </div>
        {/if}

        {#if loading}
          <div class="flex flex-col items-center justify-center py-8 space-y-3 text-slate-500 dark:text-slate-400">
            <div class="h-8 w-8 animate-spin rounded-full border-2 border-cyan-500 border-t-transparent"></div>
            <p class="text-xs font-semibold text-slate-700 dark:text-slate-200">
              {#if currentProgress?.Phase === "infer"}
                {$_('neighbor.progressInferring') || "トポロジー候補を推論中..."}
              {:else if currentProgress?.TargetName}
                {currentProgress.TargetName} ({(currentProgress.Protocol || "").toUpperCase()}) — {currentProgress.Message || $_('neighbor.searching')}
              {:else}
                {$_('neighbor.searching')}
              {/if}
            </p>
            {#if currentProgress && currentProgress.Total && currentProgress.Total > 1}
              <div class="w-full max-w-md space-y-1">
                <div class="flex justify-between text-[11px] font-mono">
                  <span>{$_('neighbor.progressStep') || "探索進捗"}</span>
                  <span>{currentProgress.Current || 0} / {currentProgress.Total}</span>
                </div>
                <div class="w-full h-2 rounded-full bg-slate-200 dark:bg-slate-800 overflow-hidden">
                  <div
                    class="h-full bg-cyan-500 transition-all duration-200"
                    style="width: {Math.min(100, Math.round(((currentProgress.Current || 0) / currentProgress.Total) * 100))}%"
                  ></div>
                </div>
              </div>
            {/if}
            {#if progressEvents.length > 0}
              <div class="w-full max-w-2xl max-h-36 overflow-y-auto rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-2.5 space-y-1 font-mono text-[11px]">
                {#each progressEvents as ev}
                  <div class="flex items-center justify-between gap-2">
                    <span class="truncate">
                      <span class="font-bold uppercase text-slate-700 dark:text-slate-300">[{ev.Protocol}]</span>
                      {ev.TargetName || ev.TargetIP}: {ev.Message}
                    </span>
                    <span class="shrink-0 font-semibold {ev.Status === 'error' ? 'text-rose-600 dark:text-rose-400' : ev.Status === 'skipped' ? 'text-slate-400' : 'text-emerald-600 dark:text-emerald-400'}">
                      {ev.Status}{ev.DurationMs ? ` (${ev.DurationMs}ms)` : ''}
                    </span>
                  </div>
                {/each}
              </div>
            {/if}
          </div>
        {:else if candidateLines.length === 0}
          <div class="flex flex-col items-center justify-center py-8 text-slate-400 dark:text-slate-500">
            <Search class="h-10 w-10 mb-3 opacity-30" />
            <p class="text-sm font-semibold text-slate-700 dark:text-slate-300">{$_('neighbor.notFound')}</p>
            <p class="text-xs text-slate-500 mt-1">{$_('neighbor.notFoundDesc')}</p>
          </div>
          {#if diagnostics.length > 0}
            <div class="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/60 p-3.5 space-y-2 max-h-56 overflow-y-auto">
              <div class="text-xs font-bold text-slate-700 dark:text-slate-200">
                {$_('neighbor.diagnosticsTitle') || "プロトコル別収集診断"}
              </div>
              <div class="space-y-1.5">
                {#each diagnostics as d}
                  <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-slate-100 dark:border-slate-800/80 px-2.5 py-1.5 text-[11px]">
                    <div class="flex items-center gap-2 min-w-0">
                      <span class="rounded px-1.5 py-0.5 font-mono font-bold uppercase text-[10px] {d.Status === 'error' ? 'bg-rose-100 text-rose-700 dark:bg-rose-950/60 dark:text-rose-300' : d.Status === 'skipped' ? 'bg-slate-100 text-slate-600 dark:bg-slate-800 dark:text-slate-400' : 'bg-emerald-100 text-emerald-700 dark:bg-emerald-950/60 dark:text-emerald-300'}">
                        {d.Protocol}
                      </span>
                      <span class="font-semibold text-slate-700 dark:text-slate-200 truncate">{d.TargetName || d.TargetIP}</span>
                      <span class="text-slate-500 dark:text-slate-400 break-all">{d.Message}</span>
                    </div>
                    {#if d.DurationMs > 0}
                      <span class="font-mono text-[10px] text-slate-400 shrink-0">{d.DurationMs}ms</span>
                    {/if}
                  </div>
                {/each}
              </div>
            </div>
          {/if}
        {:else}
          {#if diagnostics.length > 0}
            <div class="flex flex-wrap items-center gap-1.5 shrink-0">
              {#each diagnostics as d}
                <span
                  title={`${d.TargetName || d.TargetIP}: ${d.Message}${d.DurationMs ? ` (${d.DurationMs}ms)` : ''}`}
                  class="inline-flex items-center gap-1 rounded-lg border px-2 py-0.5 text-[11px] font-mono {d.Status === 'error'
                    ? 'border-rose-300 dark:border-rose-800/60 bg-rose-50 dark:bg-rose-950/40 text-rose-700 dark:text-rose-300'
                    : d.Status === 'skipped'
                      ? 'border-slate-200 dark:border-slate-800 bg-slate-100 dark:bg-slate-900 text-slate-500 dark:text-slate-400'
                      : 'border-emerald-300 dark:border-emerald-800/60 bg-emerald-50 dark:bg-emerald-950/40 text-emerald-700 dark:text-emerald-300'}"
                >
                  <span class="font-bold uppercase">{d.Protocol}:</span>
                  <span class="max-w-[260px] truncate">{d.Message}</span>
                </span>
              {/each}
            </div>
          {/if}
          <!-- Header & Select All -->
          <div class="flex flex-wrap items-center justify-between gap-2 px-1 shrink-0">
            <div class="flex items-center gap-2">
              <span class="text-xs font-bold text-slate-800 dark:text-slate-200">
                {$_('neighbor.candidatesTitle')}
              </span>
              <span class="text-[11px] font-mono text-slate-500 dark:text-slate-400">
                {#if hasActiveFilters}
                  ({$_('neighbor.countSummary', { values: { shown: sortedCandidates.length, total: candidateLines.length } })})
                {:else}
                  ({$_('neighbor.countTotal', { values: { total: candidateLines.length } })})
                {/if}
              </span>
            </div>
            <button
              type="button"
              onclick={toggleSelectAll}
              disabled={visibleIndices.length === 0}
              class="text-[11px] font-semibold text-cyan-600 dark:text-cyan-400 hover:text-cyan-700 dark:hover:text-cyan-300 transition-colors cursor-pointer disabled:opacity-40 disabled:cursor-not-allowed"
            >
              {allVisibleSelected ? $_('neighbor.deselectAll') : $_('neighbor.selectAll')}
            </button>
          </div>

          <!-- Search & Filter Toolbar -->
          <div class="flex flex-wrap items-center justify-between gap-3 shrink-0">
            <div class="relative flex-1 min-w-[220px] max-w-md">
              <label for={searchInputId} class="sr-only">{$_('neighbor.searchLabel')}</label>
              <Search
                class="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-slate-400"
                aria-hidden="true"
              />
              <input
                id={searchInputId}
                data-testid="neighbor-search"
                type="text"
                bind:value={searchQuery}
                oninput={scheduleFilterAnnouncement}
                placeholder={$_('neighbor.searchPlaceholder')}
                class="w-full rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 py-1.5 pl-9 pr-8 text-xs text-slate-900 dark:text-slate-100 placeholder-slate-400 dark:placeholder-slate-500 focus:border-cyan-500 focus:outline-none"
              />
              {#if searchQuery}
                <button
                  type="button"
                  data-testid="neighbor-clear-search"
                  onclick={handleClearSearch}
                  aria-label={$_('neighbor.clearSearch')}
                  title={$_('neighbor.clearSearch')}
                  class="absolute right-2 top-1/2 -translate-y-1/2 rounded-md p-0.5 text-slate-400 hover:text-slate-600 dark:hover:text-slate-200 transition-colors cursor-pointer focus-visible:outline-2 focus-visible:outline-cyan-500"
                >
                  <X class="h-3.5 w-3.5" aria-hidden="true" />
                </button>
              {/if}
            </div>

            <div class="flex flex-wrap items-center gap-2">
              {#if hasL3Candidates}
                <div class="inline-flex rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 p-0.5 text-[11px] font-semibold">
                  <button
                    type="button"
                    onclick={() => (layerFilter = "all")}
                    class="rounded-lg px-2.5 py-1 transition-colors cursor-pointer {layerFilter === 'all'
                      ? 'bg-cyan-50 dark:bg-cyan-950/60 text-cyan-700 dark:text-cyan-300'
                      : 'text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-slate-200'}"
                  >
                    {$_('neighbor.filterLayerAll')}
                  </button>
                  <button
                    type="button"
                    onclick={() => (layerFilter = "l2_physical")}
                    class="rounded-lg px-2.5 py-1 transition-colors cursor-pointer {layerFilter === 'l2_physical'
                      ? 'bg-sky-50 dark:bg-sky-950/60 text-sky-700 dark:text-sky-300'
                      : 'text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-slate-200'}"
                  >
                    {$_('neighbor.filterLayerL2')}
                  </button>
                  <button
                    type="button"
                    onclick={() => (layerFilter = "l3_logical")}
                    class="rounded-lg px-2.5 py-1 transition-colors cursor-pointer {layerFilter === 'l3_logical'
                      ? 'bg-indigo-50 dark:bg-indigo-950/60 text-indigo-700 dark:text-indigo-300'
                      : 'text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-slate-200'}"
                  >
                    {$_('neighbor.filterLayerL3')}
                  </button>
                </div>
              {/if}

              <button
                type="button"
                data-testid="neighbor-filter-strict"
                aria-pressed={onlyStrict}
                onclick={toggleOnlyStrict}
                class="inline-flex items-center gap-1.5 rounded-xl border px-3 py-1.5 text-xs font-semibold transition-colors cursor-pointer focus-visible:outline-2 focus-visible:outline-cyan-500 {onlyStrict
                  ? 'border-emerald-500/60 bg-emerald-50 dark:bg-emerald-950/50 text-emerald-700 dark:text-emerald-300 shadow-xs'
                  : 'border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800'}"
              >
                <Filter class="h-3.5 w-3.5" aria-hidden="true" />
                <span>{$_('neighbor.filterStrictOnly')}</span>
                <span class="rounded-md px-1.5 py-0.2 font-mono text-[10px] {onlyStrict
                  ? 'bg-emerald-500/20 text-emerald-700 dark:text-emerald-300'
                  : 'bg-slate-100 dark:bg-slate-800 text-slate-500 dark:text-slate-400'}">
                  {strictCount}
                </span>
              </button>
            </div>
          </div>

          <p role="status" class="sr-only">{liveStatus}</p>

          <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
          <div
            tabindex="0"
            role="region"
            aria-labelledby={tableCaptionId}
            class="flex-1 min-h-[200px] overflow-auto rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/60 shadow-xs focus-visible:outline-2 focus-visible:outline-cyan-500"
          >
            <table data-testid="neighbor-table" class="w-full text-left text-xs text-slate-700 dark:text-slate-300 border-collapse">
              <caption id={tableCaptionId} class="sr-only">
                {$_('neighbor.candidatesTitle')}
              </caption>
              <thead class="sticky top-0 z-10 bg-slate-100/95 dark:bg-slate-950/95 backdrop-blur-xs uppercase font-mono text-[11px] text-slate-600 dark:text-slate-400 border-b border-slate-200 dark:border-slate-800">
                <tr>
                  <th scope="col" class="py-2 px-3 w-10 text-center whitespace-nowrap">{$_('neighbor.colSelect')}</th>
                  {@render sortableHeader("src", $_('neighbor.colSrc'))}
                  {@render sortableHeader("dst", $_('neighbor.colDst'))}
                  {@render sortableHeader("reason", $_('neighbor.colReason'))}
                  {@render sortableHeader("confidence", $_('neighbor.colConfidence'), "w-28", "center")}
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-200/80 dark:divide-slate-800/60">
                {#each sortedCandidates as item (item.index)}
                  {@const isSelected = selectedIndices.includes(item.index)}
                  <tr
                    onclick={() => toggleSelectIndex(item.index)}
                    class="cursor-pointer transition-colors {isSelected ? 'bg-cyan-50 dark:bg-cyan-950/20 text-cyan-900 dark:text-cyan-100' : 'hover:bg-slate-50 dark:hover:bg-slate-800/30'}"
                  >
                    <td class="py-1 px-2 text-center whitespace-nowrap" onclick={(e) => e.stopPropagation()}>
                      <input
                        type="checkbox"
                        checked={isSelected}
                        onchange={() => toggleSelectIndex(item.index)}
                        class="rounded border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 text-cyan-600 focus:ring-cyan-500/30 cursor-pointer"
                      />
                    </td>
                    <td class="py-1 px-2 font-medium text-slate-800 dark:text-slate-100 whitespace-nowrap">
                      <div class="flex items-center gap-1.5 whitespace-nowrap">
                        {#if item.e1.isNet}
                          <Server class="w-3.5 h-3.5 text-cyan-600 dark:text-cyan-400 shrink-0" />
                        {:else}
                          <Laptop class="w-3.5 h-3.5 text-emerald-600 dark:text-emerald-400 shrink-0" />
                        {/if}
                        <span class="whitespace-nowrap">{item.e1.name}</span>
                        {#if item.e1.port}
                          <span class="text-[10px] text-cyan-700 dark:text-cyan-300 font-mono whitespace-nowrap shrink-0">[{item.e1.port}]</span>
                        {/if}
                      </div>
                    </td>
                    <td class="py-1 px-2 font-medium text-slate-800 dark:text-slate-100 whitespace-nowrap">
                      <div class="flex items-center gap-1.5 whitespace-nowrap">
                        {#if item.e2.isNet}
                          <Server class="w-3.5 h-3.5 text-cyan-600 dark:text-cyan-400 shrink-0" />
                        {:else}
                          <Laptop class="w-3.5 h-3.5 text-emerald-600 dark:text-emerald-400 shrink-0" />
                        {/if}
                        <span class="whitespace-nowrap">{item.e2.name}</span>
                        {#if item.e2.port}
                          <span class="text-[10px] text-cyan-700 dark:text-cyan-300 font-mono whitespace-nowrap shrink-0">[{item.e2.port}]</span>
                        {/if}
                      </div>
                    </td>
                    <td
                      class="py-1 px-2 font-mono text-[11px] text-slate-600 dark:text-slate-400 whitespace-nowrap"
                      title={item.evidenceTooltip || undefined}
                    >
                      <div class="flex items-center gap-1.5">
                        <span
                          class="rounded px-1.5 py-0.5 text-[9px] font-bold uppercase border leading-none {item.layer === 'l3_logical'
                            ? 'bg-indigo-50 text-indigo-700 border-indigo-200 dark:bg-indigo-950/40 dark:text-indigo-300 dark:border-indigo-800/60'
                            : 'bg-sky-50 text-sky-700 border-sky-200 dark:bg-sky-950/40 dark:text-sky-300 dark:border-sky-800/60'}"
                        >
                          {item.layerBadge}
                        </span>
                        <span>{item.reasonText}</span>
                        {#if item.lagMembers.length > 0}
                          <span class="rounded px-1 py-0.5 text-[9px] font-mono bg-slate-100 dark:bg-slate-800 text-slate-600 dark:text-slate-300 border border-slate-200 dark:border-slate-700 leading-none">
                            LAG:{item.lagMembers.length}
                          </span>
                        {/if}
                        {#if item.vlans.length > 0}
                          <span class="rounded px-1 py-0.5 text-[9px] font-mono bg-slate-100 dark:bg-slate-800 text-slate-600 dark:text-slate-300 border border-slate-200 dark:border-slate-700 leading-none">
                            VLAN:{item.vlans.slice(0, 3).join(",")}
                          </span>
                        {/if}
                      </div>
                    </td>
                    <td class="py-1 px-2 text-center whitespace-nowrap" title={item.evidenceTooltip || undefined}>
                      <span
                        class="inline-flex items-center gap-1 rounded-md px-2.5 py-0.5 text-[10px] font-bold border whitespace-nowrap {item.confidence === 'strict' ? 'border-emerald-200 dark:border-emerald-800/60 bg-emerald-50 dark:bg-emerald-950/40 text-emerald-700 dark:text-emerald-300' : 'border-amber-200 dark:border-amber-800/60 bg-amber-50 dark:bg-amber-950/40 text-amber-700 dark:text-amber-300'}"
                      >
                        <span>{item.confidenceLabel}</span>
                        {#if item.confidenceScore > 0}
                          <span class="font-mono opacity-80">{item.confidenceScore}%</span>
                        {/if}
                      </span>
                    </td>
                  </tr>
                {:else}
                  <tr>
                    <td colspan="5" class="py-8 px-4 text-center text-slate-400 dark:text-slate-500">
                      <p class="text-sm font-semibold">{$_('neighbor.noMatch')}</p>
                      <p class="text-xs text-slate-500 mt-1">{$_('neighbor.noMatchDesc')}</p>
                      {#if hasActiveFilters}
                        <button
                          type="button"
                          onclick={handleResetFilters}
                          class="mt-3 inline-flex items-center gap-1 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800 px-3 py-1 text-xs font-medium text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-700 transition-colors cursor-pointer"
                        >
                          {$_('neighbor.resetFilters')}
                        </button>
                      {/if}
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
      </div>

      <!-- Footer -->
      <div class="flex items-center justify-between border-t border-slate-200 dark:border-slate-800/80 bg-slate-50 dark:bg-slate-900/60 px-6 py-3.5 shrink-0">
        <button
          type="button"
          onclick={loadNeighbors}
          disabled={loading}
          class="flex items-center gap-1.5 px-3.5 py-2 bg-white dark:bg-slate-800 hover:bg-slate-100 dark:hover:bg-slate-700 border border-slate-300 dark:border-slate-700 rounded-xl text-xs font-semibold text-slate-700 dark:text-slate-200 transition-colors cursor-pointer disabled:opacity-50"
        >
          <Search class="w-3.5 h-3.5" />
          {$_('neighbor.research')}
        </button>

        <div class="flex items-center gap-3">
          <button
            type="button"
            onclick={() => (show = false)}
            class="px-4 py-2 bg-white dark:bg-slate-800 hover:bg-slate-100 dark:hover:bg-slate-700 border border-slate-300 dark:border-slate-700 rounded-xl text-xs font-medium text-slate-700 dark:text-slate-300 transition-colors cursor-pointer"
          >
            {$_('common.close')}
          </button>
          <button
            type="button"
            onclick={handleConnect}
            disabled={loading || selectedIndices.length === 0}
            class="px-5 py-2.5 bg-gradient-to-r from-cyan-600 to-emerald-600 hover:from-cyan-500 hover:to-emerald-500 text-white rounded-xl text-xs font-bold shadow-lg shadow-cyan-600/30 flex items-center gap-2 transition-all cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed"
          >
            <Link class="w-4 h-4" />
            {$_('neighbor.connectBtn')} ({selectedIndices.length})
          </button>
        </div>
      </div>
    </div>
  </div>
{/if}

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
