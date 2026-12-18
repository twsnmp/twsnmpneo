<script lang="ts">
  import { onMount } from "svelte";
  import { _ } from "svelte-i18n";
  import {
    fetchEventLogs,
    queryParquetLogs,
    getLogCounts,
    deleteEventLogs,
    deleteParquetLogs,
    disableWAFRule,
    askAI,
    type EventLogEnt,
  } from "../api";
  import { authStore } from "../stores/authStore.svelte";
  import { getStateSeverityScore } from "../common";
  import { showConfirm, showLoading, hideLoading, showAlert } from "../stores/modalStore";
  import LogFilterModal from "../components/LogFilterModal.svelte";
  import LogReportModal from "../components/LogReportModal.svelte";
  import LogAIDialog from "../components/LogAIDialog.svelte";
  import LogSidebar from "./log/LogSidebar.svelte";
  import LogChart from "./log/LogChart.svelte";
  import LogActionBar from "./log/LogActionBar.svelte";
  import LogTable from "./log/LogTable.svelte";
  import {
    parseEventLogs,
    parseParquetLogs,
    getCategoryColumns,
    exportLogsCSV,
  } from "./log/logUtils";
  import type { LogCategory, ColumnDef, FilterState, LogItem } from "./log/types";

  let activeTab = $state<LogCategory>("event");
  let eventLogs = $state<EventLogEnt[]>([]);
  let rawParquetLogs = $state<any[]>([]);
  let logCounts = $state<Record<string, number>>({});
  let loading = $state(false);

  // Reception Chart state
  let chartZoomRange = $state<{ st: number; et: number } | null>(null);

  // Search & Filter state (per-category state preservation)
  let searchQuery = $state("");
  let fetchLimit = $state(10000);
  let showFilterModal = $state(false);

  const createDefaultFilters = (): Record<LogCategory, FilterState> => ({
    event: { start: "", end: "", level: "all", type: "", source: "", keyword: "" },
    syslog: { start: "", end: "", level: "all", type: "", source: "", keyword: "" },
    trap: { start: "", end: "", level: "all", type: "", source: "", keyword: "" },
    netflow: { start: "", end: "", level: "all", type: "", source: "", keyword: "", single: true, srcPort: "", dstAddr: "", dstPort: "", protocol: "", tcpFlags: "" },
    sflow: { start: "", end: "", level: "all", type: "", source: "", keyword: "", single: true, srcPort: "", dstAddr: "", dstPort: "", protocol: "" },
    arp: { start: "", end: "", level: "all", type: "", source: "", keyword: "", mac: "", state: "" },
    waf: { start: "", end: "", level: "all", type: "", source: "", keyword: "", action: "all" },
  });

  let categoryFilters = $state<Record<LogCategory, FilterState>>(createDefaultFilters());
  const currentFilterState = $derived<FilterState>(categoryFilters[activeTab]);

  const handleClearFilter = () => {
    categoryFilters[activeTab] = {
      start: "",
      end: "",
      level: "all",
      type: "",
      source: "",
      keyword: "",
      single: true,
      srcPort: "",
      dstAddr: "",
      dstPort: "",
      protocol: "",
      tcpFlags: "",
      mac: "",
      state: "",
      action: "all",
    };
    loadCurrentLogs();
  };

  // Report & AI Modal state
  let showReportModal = $state(false);
  let showAIDialog = $state(false);
  let selectedLogText = $state("");

  // Column Visibility & Sflow Mode
  let columnVisibility = $state<Record<string, boolean>>({});
  let sflowCounter = $state(false);

  // Pagination state
  let currentPage = $state(1);
  let pageSize = $state(25);

  // Sorting state
  let sortColumn = $state("time");
  let sortDirection = $state<"asc" | "desc">("desc");

  // Columns per category
  const categoryColumns = $derived<Record<string, ColumnDef[]>>(getCategoryColumns($_));

  const currentColumns = $derived<ColumnDef[]>(
    activeTab === "sflow" && sflowCounter
      ? categoryColumns["sflowCounter"]
      : categoryColumns[activeTab] || []
  );

  const visibleColumns = $derived<ColumnDef[]>(
    currentColumns.filter((col: ColumnDef) => {
      const colTab = activeTab === "sflow" && sflowCounter ? "sflowCounter" : activeTab;
      const key = `${colTab}_${col.key}`;
      return columnVisibility[key] !== false;
    })
  );

  const toggleColumn = (key: string) => {
    const colTab = activeTab === "sflow" && sflowCounter ? "sflowCounter" : activeTab;
    const colKey = `${colTab}_${key}`;
    columnVisibility[colKey] = columnVisibility[colKey] === false ? true : false;
  };

  const refreshCounts = async () => {
    try {
      const counts = await getLogCounts();
      if (counts) logCounts = counts;
    } catch (e) {
      console.error(e);
    }
  };

  const getTabDisplayName = (tab: LogCategory): string => {
    switch (tab) {
      case "event": return "Event Log";
      case "syslog": return "Syslog";
      case "trap": return "SNMP TRAP";
      case "netflow": return "NetFlow";
      case "sflow": return sflowCounter ? "sflow (Counter)" : "sFlow";
      case "arp": return "ARP Watch";
      case "waf": return "WAF";
      default: return String(tab).toUpperCase();
    }
  };

  const loadCurrentLogs = async () => {
    loading = true;
    showLoading({
      title: $_('log.searching') || 'ログ検索中...',
      message: `${getTabDisplayName(activeTab)} ログを読み込んでいます...`,
    });
    try {
      await refreshCounts();
      const currentFilter = categoryFilters[activeTab];
      let startTime = 0;
      let endTime = 0;
      if (currentFilter.start) startTime = new Date(currentFilter.start).getTime() * 1e6;
      if (currentFilter.end) endTime = new Date(currentFilter.end).getTime() * 1e6;

      if (activeTab === "event") {
        eventLogs = await fetchEventLogs({
          start: startTime || undefined,
          end: endTime || undefined,
          level: currentFilter.level !== "all" ? currentFilter.level : undefined,
          type: currentFilter.type || undefined,
          nodeName: currentFilter.source || undefined,
          filter: currentFilter.keyword || undefined,
          limit: fetchLimit,
        });
      } else {
        const queryType = activeTab === "arp" ? "arplog" : activeTab === "sflow" && sflowCounter ? "sflowCounter" : activeTab;
        const pq = await queryParquetLogs({
          type: queryType,
          src: currentFilter.source || undefined,
          filter: currentFilter.keyword || undefined,
          level: currentFilter.level !== "all" ? currentFilter.level : undefined,
          tag: currentFilter.type || undefined,
          start: startTime || undefined,
          end: endTime || undefined,
          limit: fetchLimit,
        });
        rawParquetLogs = pq;
      }
      currentPage = 1;
    } catch (e) {
      console.error(e);
    } finally {
      loading = false;
      hideLoading();
    }
  };

  // Structured Item Converter
  const structuredLogs = $derived<LogItem[]>(
    activeTab === "event"
      ? parseEventLogs(eventLogs)
      : parseParquetLogs(rawParquetLogs, activeTab, sflowCounter)
  );

  // Filtered Logs
  const filteredLogs = $derived<LogItem[]>(
    structuredLogs.filter((item) => {
      // 1. Chart zoom range filter
      if (chartZoomRange && chartZoomRange.st > 0 && chartZoomRange.et > 0) {
        const itemTime = item.time;
        if (itemTime < chartZoomRange.st || itemTime > chartZoomRange.et) {
          return false;
        }
      }

      // 2. Incremental quick text search filter
      if (searchQuery.trim()) {
        const q = searchQuery.toLowerCase();
        if (!item.fullText.toLowerCase().includes(q)) {
          return false;
        }
      }

      // 3. Structured sub-fields for protocols (NetFlow, sFlow, ARP)
      const filter = categoryFilters[activeTab];
      if (activeTab === "netflow" || (activeTab === "sflow" && !sflowCounter)) {
        if (filter.single) {
          if (filter.source) {
            const s = filter.source.toLowerCase();
            const hit = (item.srcAddr && item.srcAddr.toLowerCase().includes(s)) ||
                        (item.dstAddr && item.dstAddr.toLowerCase().includes(s));
            if (!hit) return false;
          }
          if (filter.srcPort) {
            const p = filter.srcPort;
            const hit = String(item.srcPort || "") === p || String(item.dstPort || "") === p;
            if (!hit) return false;
          }
        } else {
          if (filter.source && (!item.srcAddr || !item.srcAddr.toLowerCase().includes(filter.source.toLowerCase()))) {
            return false;
          }
          if (filter.srcPort && String(item.srcPort || "") !== filter.srcPort) {
            return false;
          }
          if (filter.dstAddr && (!item.dstAddr || !item.dstAddr.toLowerCase().includes(filter.dstAddr.toLowerCase()))) {
            return false;
          }
          if (filter.dstPort && String(item.dstPort || "") !== filter.dstPort) {
            return false;
          }
        }
        if (filter.protocol && (!item.protocol || !item.protocol.toLowerCase().includes(filter.protocol.toLowerCase()))) {
          return false;
        }
        if (filter.tcpFlags && (!item.tcpFlags || !item.tcpFlags.toLowerCase().includes(filter.tcpFlags.toLowerCase()))) {
          return false;
        }
      } else if (activeTab === "arp") {
        if (filter.mac) {
          const m = filter.mac.toLowerCase();
          const hit = (item.newMac && item.newMac.toLowerCase().includes(m)) ||
                      (item.oldMac && item.oldMac.toLowerCase().includes(m));
          if (!hit) return false;
        }
        if (filter.state) {
          const st = filter.state.toLowerCase();
          const hit = (item.state && item.state.toLowerCase().includes(st)) ||
                      (item.newVendor && item.newVendor.toLowerCase().includes(st));
          if (!hit) return false;
        }
      } else if (activeTab === "waf") {
        if (filter.action && filter.action !== "all" && item.action !== filter.action) {
          return false;
        }
        if (filter.source && (!item.client_ip || !item.client_ip.toLowerCase().includes(filter.source.toLowerCase()))) {
          return false;
        }
      }

      return true;
    })
  );

  // Sorted Logs
  const sortedLogs = $derived<LogItem[]>(
    [...filteredLogs].sort((a: any, b: any) => {
      const key = sortColumn === "request" ? "uri" : sortColumn;
      let valA = a[key];
      let valB = b[key];

      if (valA === undefined || valA === null) valA = "";
      if (valB === undefined || valB === null) valB = "";

      let comparison = 0;
      if (sortColumn === "level" || sortColumn === "state") {
        comparison = getStateSeverityScore(String(valA)) - getStateSeverityScore(String(valB));
      } else if (typeof valA === "number" && typeof valB === "number") {
        comparison = valA - valB;
      } else {
        comparison = String(valA).localeCompare(String(valB));
      }

      return sortDirection === "asc" ? comparison : -comparison;
    })
  );

  // Pagination Slice
  const totalPages = $derived(
    pageSize === -1 ? 1 : Math.max(1, Math.ceil(sortedLogs.length / pageSize))
  );

  const paginatedLogs = $derived<LogItem[]>(
    pageSize === -1
      ? sortedLogs
      : sortedLogs.slice((currentPage - 1) * pageSize, currentPage * pageSize)
  );

  const handleSort = (colKey: string) => {
    if (sortColumn === colKey) {
      sortDirection = sortDirection === "asc" ? "desc" : "asc";
    } else {
      sortColumn = colKey;
      sortDirection = "desc";
    }
  };

  const handleTabSelect = (tab: LogCategory) => {
    activeTab = tab;
    searchQuery = "";
    currentPage = 1;
    sortColumn = "time";
    sortDirection = "desc";
  };

  const handleAskAI = (logText: string) => {
    selectedLogText = logText;
    showAIDialog = true;
  };

  const handleExcludeWafRule = async (ruleId: number) => {
    const ok = await showConfirm({
      title: $_("wafView.excludeRuleTitle"),
      message: `${$_("wafView.excludeRuleConfirm")} (${ruleId})`,
    });
    if (!ok) return;
    try {
      await disableWAFRule(ruleId);
      await showAlert({ title: $_("common.info"), message: `${$_("wafView.excludeRuleSuccess")} (${ruleId})` });
    } catch (e: any) {
      await showAlert({ title: $_("common.error"), message: e?.message || $_("waf.saveError"), type: "danger" });
    }
  };

  const handleDeleteAll = async () => {
    const confirmMsg = $_('log.deleteConfirm', { values: { type: activeTab.toUpperCase() } });
    const confirmed = await showConfirm({
      title: $_('common.confirmDelete') || 'ログ削除の確認',
      message: confirmMsg,
      type: 'danger',
      confirmText: $_('common.delete') || '削除',
    });
    if (!confirmed) {
      return;
    }
    showLoading({
      title: $_('common.processing') || '処理中...',
      message: $_('log.deletingLogs') || `${activeTab.toUpperCase()} ログを削除しています...`,
    });
    try {
      if (activeTab === "event") {
        await deleteEventLogs();
      } else if (activeTab === "sflow") {
        await deleteParquetLogs("sflow");
        await deleteParquetLogs("sflowCounter");
      } else {
        await deleteParquetLogs(activeTab === "arp" ? "arplog" : activeTab);
      }
      chartZoomRange = null;
      await loadCurrentLogs();
    } catch (e: any) {
      showAlert({
        title: $_('common.error') || 'エラー',
        message: `${$_('log.deleteFailed') || '削除に失敗しました'}: ${e?.message || e}`,
        type: 'danger',
      });
    } finally {
      hideLoading();
    }
  };

  const handleExportCSV = () => {
    exportLogsCSV(sortedLogs, visibleColumns, activeTab, sflowCounter);
  };

  const handleExportExcel = () => {
    exportLogsCSV(sortedLogs, visibleColumns, activeTab, sflowCounter);
  };

  onMount(() => {
    loadCurrentLogs();
  });

  $effect(() => {
    activeTab;
    chartZoomRange = null;
    loadCurrentLogs();
  });
</script>

<div class="flex h-[calc(100vh-4.25rem)] overflow-hidden bg-slate-100 dark:bg-[#0b1329] text-slate-800 dark:text-slate-100 font-sans transition-colors">
  <!-- Left Sidebar -->
  <LogSidebar
    bind:activeTab
    {logCounts}
    currentTabCount={structuredLogs.length}
    hitCount={filteredLogs.length}
    bind:fetchLimit
    {loading}
    {sflowCounter}
    onTabSelect={handleTabSelect}
    onLimitChange={loadCurrentLogs}
  />

  <!-- Right Main Content Canvas -->
  <div class="flex-1 overflow-hidden flex flex-col p-4 gap-3 min-w-0">
      <!-- Top Reception Status Graph (Collapsible) -->
      <LogChart
        {activeTab}
        logs={structuredLogs}
        bind:chartZoomRange
      />

      <!-- Action Bar: Search, Filters, Column Selector, Report, Export -->
      <LogActionBar
        {activeTab}
        bind:searchQuery
        filterState={currentFilterState}
        {currentColumns}
        {columnVisibility}
        bind:sflowCounter
        {loading}
        onOpenFilter={() => (showFilterModal = true)}
        onClearFilter={handleClearFilter}
        onToggleColumn={toggleColumn}
        onSflowCounterToggle={() => {
          currentPage = 1;
          loadCurrentLogs();
        }}
        onOpenReport={() => (showReportModal = true)}
        onDeleteAll={handleDeleteAll}
        onExportCSV={handleExportCSV}
        onExportExcel={handleExportExcel}
        onRefresh={loadCurrentLogs}
      />

      <!-- Table Container -->
      <LogTable
        {activeTab}
        {visibleColumns}
        {paginatedLogs}
        totalLogsCount={sortedLogs.length}
        {loading}
        isAdmin={authStore.isAdmin}
        bind:sortColumn
        bind:sortDirection
        bind:currentPage
        bind:pageSize
        {totalPages}
        onSort={handleSort}
        onAskAI={handleAskAI}
        onExcludeWafRule={handleExcludeWafRule}
        onPageChange={(page) => (currentPage = page)}
        onPageSizeChange={(size) => {
          pageSize = size;
          currentPage = 1;
        }}
      />
  </div>

  <!-- Search Criteria Modal -->
  <LogFilterModal
    bind:show={showFilterModal}
    logCategory={activeTab}
    {sflowCounter}
    bind:filterState={categoryFilters[activeTab]}
    onApply={loadCurrentLogs}
  />

  <!-- Analytics Report Modal -->
  <LogReportModal
    bind:show={showReportModal}
    logs={filteredLogs}
    logCategory={activeTab}
    {sflowCounter}
  />

  <!-- AI Analysis Modal -->
  <LogAIDialog
    bind:show={showAIDialog}
    {selectedLogText}
  />
</div>
