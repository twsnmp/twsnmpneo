<script lang="ts">
  import { onMount, onDestroy, tick } from "svelte";
  import { _ } from "svelte-i18n";
  import {
    queryParquetLogs,
    deleteParquetLogs,
    fetchWAFStatus,
    fetchMe,
    disableWAFRule,
    type WAFStatus,
    type UserEnt,
  } from "../api";
  import {
    showWAFTimelineChart,
    showWAFRuleChart,
    showWAFIPChart,
    resizeWAFCharts,
    disposeWAFCharts,
    type WAFLogItem,
  } from "../charts/waf";
  import { showConfirm, showAlert } from "../stores/modalStore";
  import TablePagination from "../components/common/TablePagination.svelte";
  import {
    Shield,
    ShieldCheck,
    ShieldAlert,
    RefreshCw,
    Download,
    Trash2,
    Search,
    X,
    ArrowUpDown,
    Plus,
  } from "@lucide/svelte";

  let {
    onLogsChanged,
  }: {
    onLogsChanged?: () => void;
  } = $props();

  let loading = $state(false);
  let wafStatus = $state<WAFStatus | null>(null);
  let currentUser = $state<UserEnt | null>(null);
  let allLogs = $state<WAFLogItem[]>([]);

  // Filters
  let fetchLimit = $state(10000);
  let actionFilter = $state<"all" | "blocked" | "detected">("all");
  let srcFilter = $state("");
  let keywordFilter = $state("");
  let startInput = $state("");
  let endInput = $state("");

  // Sorting & Pagination
  let sortKey = $state<"time" | "action" | "client_ip" | "uri" | "host">("time");
  let sortAsc = $state(false);
  let currentPage = $state(1);
  let pageSize = $state(50);

  let timelineEl: HTMLElement | undefined = $state();
  let ruleChartEl: HTMLElement | undefined = $state();
  let ipChartEl: HTMLElement | undefined = $state();

  const isAdmin = $derived(currentUser?.role === "admin");

  const filteredLogs = $derived.by(() => {
    const kw = keywordFilter.trim().toLowerCase();
    const src = srcFilter.trim().toLowerCase();
    const list = allLogs.filter((l) => {
      if (actionFilter !== "all" && l.action !== actionFilter) return false;
      if (src && !l.client_ip.toLowerCase().includes(src)) return false;
      if (kw) {
        const hay = `${l.method} ${l.uri} ${l.host} ${l.message} ${(l.rule_ids || []).join(" ")}`.toLowerCase();
        if (!hay.includes(kw)) return false;
      }
      return true;
    });

    list.sort((a, b) => {
      let cmp = 0;
      if (sortKey === "time") cmp = a.time - b.time;
      else if (sortKey === "action") cmp = a.action.localeCompare(b.action);
      else if (sortKey === "client_ip") cmp = a.client_ip.localeCompare(b.client_ip);
      else if (sortKey === "uri") cmp = a.uri.localeCompare(b.uri);
      else if (sortKey === "host") cmp = a.host.localeCompare(b.host);
      return sortAsc ? cmp : -cmp;
    });
    return list;
  });

  const pagedLogs = $derived.by(() => {
    const start = (currentPage - 1) * pageSize;
    return filteredLogs.slice(start, start + pageSize);
  });

  const kpiStats = $derived.by(() => {
    let blocked = 0;
    let detected = 0;
    const ips = new Set<string>();
    const rules = new Set<number>();
    for (const l of filteredLogs) {
      if (l.action === "blocked") blocked++;
      else detected++;
      if (l.client_ip) ips.add(l.client_ip);
      for (const r of l.rule_ids || []) rules.add(r);
    }
    return {
      total: filteredLogs.length,
      blocked,
      detected,
      uniqueIPs: ips.size,
      uniqueRules: rules.size,
    };
  });

  const parseLocalDateTimeNs = (val: string): number | undefined => {
    if (!val) return undefined;
    const ms = Date.parse(val);
    return Number.isNaN(ms) ? undefined : ms * 1e6;
  };

  const loadLogs = async () => {
    loading = true;
    try {
      const [statusRes, rawList] = await Promise.all([
        fetchWAFStatus().catch(() => null),
        queryParquetLogs({
          type: "waf",
          limit: fetchLimit,
          start: parseLocalDateTimeNs(startInput),
          end: parseLocalDateTimeNs(endInput),
        }),
      ]);
      if (statusRes) wafStatus = statusRes;

      const parsed: WAFLogItem[] = [];
      for (const rec of rawList) {
        let data: any = {};
        try {
          data = typeof rec.log === "string" ? JSON.parse(rec.log) : rec.log || {};
        } catch {
          data = {};
        }
        parsed.push({
          time: rec.time || 0,
          client_ip: data.client_ip || rec.src || "",
          method: data.method || "",
          uri: data.uri || "",
          host: data.host || "",
          action: data.action === "blocked" ? "blocked" : "detected",
          rule_ids: Array.isArray(data.rule_ids) ? data.rule_ids : [],
          message: data.message || "",
          level: data.level || "warn",
        });
      }
      allLogs = parsed;
      currentPage = 1;
      onLogsChanged?.();
      await tick();
      renderCharts();
    } catch (e: any) {
      await showAlert({ title: $_("common.error"), message: e?.message || $_("wafView.loadError") });
    } finally {
      loading = false;
    }
  };

  const renderCharts = () => {
    if (timelineEl) showWAFTimelineChart(timelineEl, filteredLogs);
    if (ruleChartEl) showWAFRuleChart(ruleChartEl, filteredLogs);
    if (ipChartEl) showWAFIPChart(ipChartEl, filteredLogs);
  };

  $effect(() => {
    // Re-render charts whenever client-side filters change
    filteredLogs;
    tick().then(() => renderCharts());
  });

  const toggleSort = (key: typeof sortKey) => {
    if (sortKey === key) sortAsc = !sortAsc;
    else {
      sortKey = key;
      sortAsc = false;
    }
  };

  const clearFilters = () => {
    actionFilter = "all";
    srcFilter = "";
    keywordFilter = "";
    startInput = "";
    endInput = "";
    currentPage = 1;
    loadLogs();
  };

  const handleExportCSV = () => {
    const header = ["Time", "Action", "ClientIP", "Method", "URI", "Host", "RuleIDs", "Message"];
    const esc = (v: string) => `"${String(v ?? "").replace(/"/g, '""')}"`;
    const rows = filteredLogs.map((l) => [
      new Date(Math.floor(l.time / 1e6)).toISOString(),
      l.action,
      l.client_ip,
      l.method,
      l.uri,
      l.host,
      (l.rule_ids || []).join(";"),
      l.message,
    ].map(esc).join(","));
    const blob = new Blob([[header.join(","), ...rows].join("\n")], { type: "text/csv;charset=utf-8;" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `waf-logs-${new Date().toISOString().slice(0, 19).replace(/[:T]/g, "-")}.csv`;
    a.click();
    URL.revokeObjectURL(url);
  };

  const handleDeleteLogs = async () => {
    const ok = await showConfirm({
      title: $_("common.confirmDelete") || $_("wafView.btnDelete"),
      message: $_("wafView.deleteConfirm"),
      type: "danger",
      confirmText: $_("common.delete") || "削除",
    });
    if (!ok) return;
    try {
      await deleteParquetLogs("waf");
      allLogs = [];
      await loadLogs();
    } catch (e: any) {
      await showAlert({ title: $_("common.error"), message: e?.message || $_("wafView.deleteError"), type: "danger" });
    }
  };

  const handleExcludeRule = async (ruleId: number) => {
    const ok = await showConfirm({
      title: $_("wafView.excludeRuleTitle"),
      message: `${$_("wafView.excludeRuleConfirm")} (${ruleId})`,
    });
    if (!ok) return;
    try {
      await disableWAFRule(ruleId);
      await showAlert({ title: $_("common.info"), message: `${$_("wafView.excludeRuleSuccess")} (${ruleId})` });
    } catch (e: any) {
      await showAlert({ title: $_("common.error"), message: e?.message || $_("waf.saveError") });
    }
  };

  const formatTime = (ns: number) => {
    if (!ns) return "-";
    return new Date(Math.floor(ns / 1e6)).toLocaleString();
  };

  onMount(async () => {
    currentUser = await fetchMe().catch(() => null);
    await loadLogs();
    window.addEventListener("resize", resizeWAFCharts);
  });

  onDestroy(() => {
    if (typeof window !== "undefined") {
      window.removeEventListener("resize", resizeWAFCharts);
    }
    disposeWAFCharts();
  });
</script>

<div class="flex h-full flex-col overflow-y-auto bg-slate-50 dark:bg-[#070d1e] p-4 sm:p-6 space-y-4">
  <!-- Header -->
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div class="flex items-center gap-3">
      <div class="flex h-10 w-10 items-center justify-center rounded-xl bg-cyan-500/15 text-cyan-600 dark:text-cyan-400">
        <Shield class="h-5 w-5" />
      </div>
      <div>
        <div class="flex items-center gap-2">
          <h1 class="text-base font-bold text-slate-900 dark:text-slate-100">{$_("wafView.title")}</h1>
          {#if wafStatus}
            <span class="px-2 py-0.5 rounded-full text-[10px] font-bold uppercase {wafStatus.mode === 'on' ? 'bg-emerald-500/20 text-emerald-600 dark:text-emerald-400' : wafStatus.mode === 'detection' ? 'bg-amber-500/20 text-amber-600 dark:text-amber-400' : 'bg-slate-200 dark:bg-slate-800 text-slate-500'}">
              {wafStatus.mode}
            </span>
          {/if}
        </div>
        <p class="text-xs text-slate-500 dark:text-slate-400">{$_("wafView.subtitle")}</p>
      </div>
    </div>

    <div class="flex flex-wrap items-center gap-2">
      <select
        bind:value={fetchLimit}
        onchange={loadLogs}
        class="rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-3 py-1.5 text-xs font-mono text-slate-700 dark:text-slate-200"
      >
        <option value={1000}>1,000 {$_("log.recordsUnit")}</option>
        <option value={5000}>5,000 {$_("log.recordsUnit")}</option>
        <option value={10000}>10,000 {$_("log.recordsUnit")}</option>
        <option value={20000}>20,000 {$_("log.recordsUnit")}</option>
      </select>
      <button
        type="button"
        onclick={loadLogs}
        disabled={loading}
        class="inline-flex items-center gap-1.5 rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-3 py-1.5 text-xs font-semibold text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800 cursor-pointer"
      >
        <RefreshCw class="h-3.5 w-3.5 {loading ? 'animate-spin' : ''}" />
        {$_("waf.btnReload")}
      </button>
      <button
        type="button"
        onclick={handleExportCSV}
        disabled={filteredLogs.length === 0}
        class="inline-flex items-center gap-1.5 rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-3 py-1.5 text-xs font-semibold text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800 disabled:opacity-50 cursor-pointer"
      >
        <Download class="h-3.5 w-3.5" />
        CSV
      </button>
      <button
        type="button"
        onclick={handleDeleteLogs}
        class="inline-flex items-center gap-1.5 rounded-xl border border-rose-300 dark:border-rose-800 bg-rose-50 dark:bg-rose-950/30 px-3 py-1.5 text-xs font-semibold text-rose-700 dark:text-rose-300 hover:bg-rose-100 dark:hover:bg-rose-900/40 cursor-pointer"
      >
        <Trash2 class="h-3.5 w-3.5" />
        {$_("wafView.btnDelete")}
      </button>
    </div>
  </div>

  <!-- KPI Cards -->
  <div class="grid grid-cols-2 lg:grid-cols-4 gap-3">
    <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/80 p-4">
      <div class="text-[11px] font-medium text-slate-500 dark:text-slate-400">{$_("wafView.kpiTotal")}</div>
      <div class="mt-1 text-2xl font-bold font-mono text-slate-900 dark:text-slate-100">{kpiStats.total.toLocaleString()}</div>
    </div>
    <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/80 p-4">
      <div class="text-[11px] font-medium text-slate-500 dark:text-slate-400 flex items-center gap-1.5">
        <ShieldCheck class="h-3.5 w-3.5 text-rose-500" />
        {$_("waf.blocked")}
      </div>
      <div class="mt-1 text-2xl font-bold font-mono text-rose-600 dark:text-rose-400">{kpiStats.blocked.toLocaleString()}</div>
    </div>
    <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/80 p-4">
      <div class="text-[11px] font-medium text-slate-500 dark:text-slate-400 flex items-center gap-1.5">
        <ShieldAlert class="h-3.5 w-3.5 text-amber-500" />
        {$_("waf.detected")}
      </div>
      <div class="mt-1 text-2xl font-bold font-mono text-amber-600 dark:text-amber-400">{kpiStats.detected.toLocaleString()}</div>
    </div>
    <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/80 p-4">
      <div class="text-[11px] font-medium text-slate-500 dark:text-slate-400">{$_("wafView.kpiUnique")}</div>
      <div class="mt-1 text-2xl font-bold font-mono text-cyan-600 dark:text-cyan-400">
        {kpiStats.uniqueIPs} <span class="text-xs font-normal text-slate-400">/ {kpiStats.uniqueRules} rules</span>
      </div>
    </div>
  </div>

  <!-- Charts -->
  <div class="grid grid-cols-1 lg:grid-cols-3 gap-4">
    <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/80 p-4">
      <h3 class="text-xs font-bold text-slate-700 dark:text-slate-200 mb-2">{$_("wafView.chartTimeline")}</h3>
      <div bind:this={timelineEl} class="h-48 w-full"></div>
    </div>
    <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/80 p-4">
      <h3 class="text-xs font-bold text-slate-700 dark:text-slate-200 mb-2">{$_("wafView.chartTopRules")}</h3>
      <div bind:this={ruleChartEl} class="h-48 w-full"></div>
    </div>
    <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/80 p-4">
      <h3 class="text-xs font-bold text-slate-700 dark:text-slate-200 mb-2">{$_("wafView.chartTopIPs")}</h3>
      <div bind:this={ipChartEl} class="h-48 w-full"></div>
    </div>
  </div>

  <!-- Search & Filter Bar -->
  <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/80 p-3.5">
    <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-6 gap-2.5 items-end">
      <div>
        <label class="block text-[10px] font-semibold text-slate-500 dark:text-slate-400 mb-1" for="waf-f-action">{$_("waf.colAction")}</label>
        <select
          id="waf-f-action"
          bind:value={actionFilter}
          class="w-full rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-2.5 py-1.5 text-xs text-slate-900 dark:text-slate-100"
        >
          <option value="all">{$_("common.all")}</option>
          <option value="blocked">Blocked</option>
          <option value="detected">Detected</option>
        </select>
      </div>
      <div>
        <label class="block text-[10px] font-semibold text-slate-500 dark:text-slate-400 mb-1" for="waf-f-src">{$_("waf.colIP")}</label>
        <input
          id="waf-f-src"
          type="text"
          bind:value={srcFilter}
          placeholder="192.168..."
          class="w-full rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-2.5 py-1.5 text-xs font-mono text-slate-900 dark:text-slate-100"
        />
      </div>
      <div>
        <label class="block text-[10px] font-semibold text-slate-500 dark:text-slate-400 mb-1" for="waf-f-kw">{$_("wafView.filterKeyword")}</label>
        <div class="relative">
          <Search class="h-3.5 w-3.5 text-slate-400 absolute left-2.5 top-2" />
          <input
            id="waf-f-kw"
            type="text"
            bind:value={keywordFilter}
            placeholder="URI / Rule ID / Msg"
            class="w-full rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 pl-8 pr-2.5 py-1.5 text-xs text-slate-900 dark:text-slate-100"
          />
        </div>
      </div>
      <div>
        <label class="block text-[10px] font-semibold text-slate-500 dark:text-slate-400 mb-1" for="waf-f-start">{$_("wafView.filterStart")}</label>
        <input
          id="waf-f-start"
          type="datetime-local"
          bind:value={startInput}
          onchange={loadLogs}
          class="w-full rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-2.5 py-1.5 text-xs text-slate-900 dark:text-slate-100"
        />
      </div>
      <div>
        <label class="block text-[10px] font-semibold text-slate-500 dark:text-slate-400 mb-1" for="waf-f-end">{$_("wafView.filterEnd")}</label>
        <input
          id="waf-f-end"
          type="datetime-local"
          bind:value={endInput}
          onchange={loadLogs}
          class="w-full rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-2.5 py-1.5 text-xs text-slate-900 dark:text-slate-100"
        />
      </div>
      <div>
        <button
          type="button"
          onclick={clearFilters}
          class="w-full inline-flex items-center justify-center gap-1.5 rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-100 dark:bg-slate-800 px-3 py-1.5 text-xs font-medium text-slate-700 dark:text-slate-200 hover:bg-slate-200 dark:hover:bg-slate-700 cursor-pointer"
        >
          <X class="h-3.5 w-3.5" />
          {$_("wafView.btnClear")}
        </button>
      </div>
    </div>
  </div>

  <!-- Table -->
  <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/80 overflow-hidden flex flex-col">
    <div class="overflow-x-auto">
      <table class="w-full text-left border-collapse text-xs">
        <thead class="bg-slate-100 dark:bg-slate-950 text-slate-600 dark:text-slate-400 border-b border-slate-200 dark:border-slate-800">
          <tr>
            <th class="p-3 font-semibold cursor-pointer" onclick={() => toggleSort("time")}>
              <span class="inline-flex items-center gap-1">{$_("waf.colTime")}<ArrowUpDown class="h-3 w-3" /></span>
            </th>
            <th class="p-3 font-semibold cursor-pointer" onclick={() => toggleSort("action")}>
              <span class="inline-flex items-center gap-1">{$_("waf.colAction")}<ArrowUpDown class="h-3 w-3" /></span>
            </th>
            <th class="p-3 font-semibold cursor-pointer" onclick={() => toggleSort("client_ip")}>
              <span class="inline-flex items-center gap-1">{$_("waf.colIP")}<ArrowUpDown class="h-3 w-3" /></span>
            </th>
            <th class="p-3 font-semibold cursor-pointer" onclick={() => toggleSort("uri")}>
              <span class="inline-flex items-center gap-1">{$_("waf.colRequest")}<ArrowUpDown class="h-3 w-3" /></span>
            </th>
            <th class="p-3 font-semibold cursor-pointer" onclick={() => toggleSort("host")}>
              <span class="inline-flex items-center gap-1">Host<ArrowUpDown class="h-3 w-3" /></span>
            </th>
            <th class="p-3 font-semibold">{$_("waf.colRules")}</th>
            <th class="p-3 font-semibold">{$_("waf.colMessage")}</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-slate-200 dark:divide-slate-800">
          {#if pagedLogs.length === 0}
            <tr>
              <td colspan="7" class="p-8 text-center text-slate-500 dark:text-slate-400">
                {loading ? $_("log.searching") : $_("waf.noEvents")}
              </td>
            </tr>
          {:else}
            {#each pagedLogs as l}
              <tr class="hover:bg-slate-50 dark:hover:bg-slate-800/40">
                <td class="p-3 font-mono whitespace-nowrap text-slate-500 dark:text-slate-400">{formatTime(l.time)}</td>
                <td class="p-3">
                  <span class="px-2 py-0.5 rounded font-semibold uppercase text-[10px] {l.action === 'blocked' ? 'bg-rose-500/20 text-rose-600 dark:text-rose-400' : 'bg-amber-500/20 text-amber-600 dark:text-amber-400'}">
                    {l.action}
                  </span>
                </td>
                <td class="p-3 font-mono text-slate-800 dark:text-slate-200">{l.client_ip}</td>
                <td class="p-3 font-mono text-slate-800 dark:text-slate-200 max-w-xs truncate" title="{l.method} {l.uri}">
                  <span class="font-bold text-cyan-600 dark:text-cyan-400">{l.method}</span> {l.uri}
                </td>
                <td class="p-3 font-mono text-slate-600 dark:text-slate-400 max-w-[160px] truncate" title={l.host}>{l.host || "-"}</td>
                <td class="p-3">
                  <div class="flex flex-wrap gap-1">
                    {#each l.rule_ids || [] as rid}
                      {#if isAdmin}
                        <button
                          type="button"
                          onclick={() => handleExcludeRule(rid)}
                          title={$_("wafView.excludeRuleTitle")}
                          class="inline-flex items-center gap-0.5 px-1.5 py-0.5 rounded bg-slate-200 dark:bg-slate-800 hover:bg-cyan-500/20 text-slate-700 dark:text-slate-300 font-mono text-[10px] cursor-pointer"
                        >
                          <Plus class="h-2.5 w-2.5" />{rid}
                        </button>
                      {:else}
                        <span class="px-1.5 py-0.5 rounded bg-slate-200 dark:bg-slate-800 text-slate-700 dark:text-slate-300 font-mono text-[10px]">{rid}</span>
                      {/if}
                    {/each}
                  </div>
                </td>
                <td class="p-3 text-slate-600 dark:text-slate-400 max-w-sm truncate" title={l.message}>{l.message}</td>
              </tr>
            {/each}
          {/if}
        </tbody>
      </table>
    </div>
    <TablePagination
      bind:currentPage
      bind:pageSize
      totalCount={filteredLogs.length}
    />
  </div>
</div>
