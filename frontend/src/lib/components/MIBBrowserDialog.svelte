<script lang="ts">
  import { copyTextToClipboard } from "../common";
  import { untrack } from "svelte";
  import { _, locale } from "svelte-i18n";
  import {
    fetchMIBTree,
    runSNMPTool,
    searchMIB,
    explainMIB,
    type MIBTreeEnt,
    type SNMPToolResult,
    type NodeEnt,
    type NetworkEnt,
    type PollingEnt,
  } from "../api";
  import { showLoading, hideLoading } from "../stores/modalStore";
  import {
    X,
    FolderTree,
    Play,
    Copy,
    Check,
    Search,
    RefreshCw,
    Plus,
    FileSpreadsheet,
    HelpCircle,
    ChevronLeft,
    ChevronRight,
    ChevronsLeft,
    ChevronsRight,
    ArrowUpDown,
    ArrowUp,
    ArrowDown,
    Sparkles,
  } from "@lucide/svelte";
  import MIBTree from "./MIBTree.svelte";
  import AIMarkdown from "./common/AIMarkdown.svelte";
  import AnimatedCatLogo from "./common/AnimatedCatLogo.svelte";

  let {
    show = $bindable(false),
    node = null,
    network = null,
    onAddPolling = undefined,
  } = $props<{
    show: boolean;
    node: NodeEnt | null;
    network?: NetworkEnt | null;
    onAddPolling?: (p: Partial<PollingEnt>) => void;
  }>();

  let nameOrOid = $state("");
  let history = $state<string[]>([]);
  let scalarOnly = $state(false);
  let rawData = $state(false);
  let tableSearchQuery = $state("");
  let sortColumn = $state<string | null>(null);
  let sortAsc = $state(true);

  let lastQueryIsTable = $state(false);
  let lastQueryName = $state("");

  let isLoading = $state(false);
  let errorMessage = $state("");
  let results = $state<SNMPToolResult[]>([]);
  let selectedIndices = $state<number[]>([]);
  let copied = $state(false);
  let pageSize = $state(25);
  let currentPage = $state(1);

  // Hover Tooltip state
  let hoveredInfo = $state<{
    name: string;
    oid: string;
    type?: string;
    tooltip: string;
    x: number;
    y: number;
  } | null>(null);

  // MIB Tree Modal State
  let showMIBTreeModal = $state(false);
  let mibTreeData = $state<MIBTreeEnt[]>([]);

  // AI MIB Search State
  let showAISearch = $state(false);
  let aiSearchQuery = $state("");
  let aiSearchLoading = $state(false);
  let aiSearchError = $state("");
  let aiSuggestions = $state<{ name: string; oid: string; description: string }[]>([]);

  // AI MIB Explain State
  let showAIExplainModal = $state(false);
  let aiExplainLoading = $state(false);
  let aiExplainError = $state("");
  let aiExplainResult = $state<string>("");
  let aiLang = $state<"ja" | "en">("ja");
  let aiExplainCopied = $state(false);

  const targetName = $derived(node?.name || (node as any)?.Name || network?.name || (network as any)?.Name || "");
  const targetIP = $derived(node?.ip || (node as any)?.IP || network?.ip || (network as any)?.IP || "");
  const targetNodeId = $derived(node?.id || (node as any)?.ID || "");
  const targetNetworkId = $derived(network?.id || (network as any)?.ID || "");

  const isTable = $derived(lastQueryIsTable);

  let lastOpened = false;
  let lastTargetKey = "";

  $effect(() => {
    const isShowing = show;
    const currentKey = node
      ? `node:${node.id || (node as any).ID || ""}`
      : network
        ? `net:${network.id || (network as any).ID || ""}`
        : "";

    if (isShowing && currentKey) {
      if (!lastOpened || lastTargetKey !== currentKey) {
        lastOpened = true;
        lastTargetKey = currentKey;
        untrack(() => {
          errorMessage = "";
          results = [];
          selectedIndices = [];
          currentPage = 1;
          tableSearchQuery = "";
          sortColumn = null;
          lastQueryIsTable = false;
          lastQueryName = "";
          hoveredInfo = null;
          nameOrOid = history[0] ?? "";
        });
      }
    } else if (!isShowing) {
      lastOpened = false;
      lastTargetKey = "";
    }
  });

  const runQuery = async () => {
    if (!nameOrOid.trim() || (!targetNodeId && !targetNetworkId)) return;
    isLoading = true;
    errorMessage = "";
    selectedIndices = [];
    currentPage = 1;
    tableSearchQuery = "";
    sortColumn = null;
    hoveredInfo = null;
    showLoading({
      title: $_('mib.dialogTitle') || 'MIBブラウザー',
      message: `${targetName || targetIP} から MIB「${nameOrOid.trim()}」を取得中...`,
    });
    try {
      const q = nameOrOid.trim();
      const res = await runSNMPTool(
        { nodeId: targetNodeId || undefined, networkId: targetNetworkId || undefined },
        q,
        "walk",
        rawData
      );
      results = res;
      lastQueryName = q;
      lastQueryIsTable = q.toLowerCase().endsWith("table");
      history = [q, ...history.filter((item) => item !== q)].slice(0, 10);
    } catch (e) {
      errorMessage = e instanceof Error ? e.message : String(e);
    } finally {
      isLoading = false;
      hideLoading();
    }
  };

  const handleOpenMIBTree = async () => {
    showMIBTreeModal = true;
    if (mibTreeData.length === 0) {
      showLoading({
        title: $_('mib.treeTitle') || 'MIBツリー',
        message: 'MIBツリー情報を読み込んでいます...',
      });
      try {
        mibTreeData = await fetchMIBTree();
      } catch (e) {
        errorMessage = e instanceof Error ? e.message : String(e);
      } finally {
        hideLoading();
      }
    }
  };

  const handleAISearch = async () => {
    if (!aiSearchQuery.trim() || aiSearchLoading) return;
    aiSearchLoading = true;
    aiSearchError = "";
    aiSuggestions = [];
    try {
      const resp = await searchMIB(aiSearchQuery.trim(), aiLang);
      if (resp && (resp.object_name || resp.oid)) {
        aiSuggestions = [{
          name: resp.object_name,
          oid: resp.oid,
          description: resp.description || "",
        }];
      }
    } catch (e: any) {
      aiSearchError = e.message || String(e);
    } finally {
      aiSearchLoading = false;
    }
  };

  const handleSelectAISuggestion = (s: { name: string; oid: string }) => {
    nameOrOid = s.name || s.oid;
    showAISearch = false;
    runQuery();
  };

  const handleRunAIExplain = async () => {
    if (results.length === 0 || aiExplainLoading) return;
    aiExplainLoading = true;
    aiExplainError = "";
    aiExplainResult = "";
    try {
      const resultText = results.slice(0, 50).map((r) => `${r.name || r.oid}=${r.value}`).join(", ");
      const resp = await explainMIB(
        isTable ? "table" : "walk",
        lastQueryName || nameOrOid,
        resultText,
        aiLang
      );
      aiExplainResult = resp;
    } catch (e: any) {
      aiExplainError = e.message || String(e);
    } finally {
      aiExplainLoading = false;
    }
  };

  const handleCopyAIExplain = async () => {
    if (!aiExplainResult) return;
    const ok = await copyTextToClipboard(aiExplainResult);
    if (ok) {
      aiExplainCopied = true;
      setTimeout(() => (aiExplainCopied = false), 2000);
    }
  };

  const selectTreeName = (selectedName: string) => {
    nameOrOid = selectedName;
    showMIBTreeModal = false;
  };

  const toggleSelect = (idx: number, isShift: boolean) => {
    if (selectedIndices.includes(idx)) {
      selectedIndices = selectedIndices.filter((i) => i !== idx);
    } else {
      selectedIndices = [...selectedIndices, idx];
    }
  };

  // Tooltip helper
  const getTooltipForMIB = (r: SNMPToolResult) => {
    const isJa = $locale === "ja" || (!$locale && typeof navigator !== "undefined" && navigator.language?.startsWith("ja"));
    const mib = r.mib;
    let desc = "";
    if (mib) {
      if (isJa) {
        desc = mib.descriptionJa || mib.description || mib.descriptionEn || "";
      } else {
        desc = mib.descriptionEn || mib.description || "";
      }
    }
    return desc || `OID: ${r.oid}`;
  };

  const handleMouseEnterRow = (e: MouseEvent, r: SNMPToolResult) => {
    const tooltip = getTooltipForMIB(r);
    hoveredInfo = {
      name: r.name || r.oid,
      oid: r.oid,
      type: r.type,
      tooltip,
      x: e.clientX,
      y: e.clientY,
    };
  };

  const handleMouseMoveRow = (e: MouseEvent) => {
    if (hoveredInfo) {
      hoveredInfo = {
        ...hoveredInfo,
        x: e.clientX,
        y: e.clientY,
      };
    }
  };

  const handleMouseLeaveRow = () => {
    hoveredInfo = null;
  };

  // Table structure computation for Table MIB
  const tableData = $derived.by(() => {
    if (!isTable) {
      return { columns: [], rows: [] as Record<string, any>[] };
    }
    const colNames: string[] = [];
    const rowIndices: string[] = [];
    const rowMap = new Map<string, Record<string, string>>();

    results.forEach((r) => {
      const n = r.name || r.oid;
      const dotIdx = n.indexOf(".");
      if (dotIdx > 0) {
        const base = n.substring(0, dotIdx);
        const index = n.substring(dotIdx + 1);
        if (index === "0") return;
        if (!colNames.includes(base)) {
          colNames.push(base);
        }
        if (!rowMap.has(index)) {
          rowIndices.push(index);
          rowMap.set(index, {});
        }
        rowMap.get(index)![base] = r.value;
      }
    });

    const columns = ["Index", ...colNames];
    const rows: Record<string, any>[] = rowIndices.map((idx, i) => {
      const data = rowMap.get(idx) || {};
      return {
        Index: i + 1,
        _rawIndex: idx,
        ...data,
      } as Record<string, any>;
    });

    return { columns, rows };
  });

  const colMibMap = $derived.by(() => {
    const map = new Map<string, SNMPToolResult>();
    if (!isTable) return map;
    for (const r of results) {
      const n = r.name || r.oid;
      const dot = n.indexOf(".");
      const base = dot > 0 ? n.substring(0, dot) : n;
      if (!map.has(base)) {
        map.set(base, r);
      }
    }
    return map;
  });

  const handleMouseEnterCol = (e: MouseEvent, col: string) => {
    if (col === "Index") return;
    const r = colMibMap.get(col);
    if (!r) return;
    const tooltip = getTooltipForMIB(r);
    let colOid = r.oid;
    const dot = colOid.lastIndexOf(".");
    if (dot > 0 && r.name && r.name.includes(".")) {
      colOid = colOid.substring(0, dot);
    }
    hoveredInfo = {
      name: col,
      oid: colOid,
      type: r.type,
      tooltip,
      x: e.clientX,
      y: e.clientY,
    };
  };

  const displayedTableRows = $derived.by(() => {
    if (!isTable) return [];
    const q = tableSearchQuery.trim().toLowerCase();
    if (!q) return tableData.rows;
    return tableData.rows.filter((row) => {
      return tableData.columns.some((col) => {
        const val = row[col];
        return val !== undefined && String(val).toLowerCase().includes(q);
      });
    });
  });

  const sortedTableRows = $derived.by(() => {
    const list = [...displayedTableRows];
    if (!sortColumn) return list;
    return list.sort((a, b) => {
      const valA = a[sortColumn!] ?? "";
      const valB = b[sortColumn!] ?? "";
      const numA = Number(valA);
      const numB = Number(valB);
      let cmp = 0;
      if (!isNaN(numA) && !isNaN(numB) && valA !== "" && valB !== "") {
        cmp = numA - numB;
      } else {
        cmp = String(valA).localeCompare(String(valB));
      }
      return sortAsc ? cmp : -cmp;
    });
  });

  const handleSort = (col: string) => {
    if (sortColumn === col) {
      sortAsc = !sortAsc;
    } else {
      sortColumn = col;
      sortAsc = true;
    }
  };

  const paginatedTableRows = $derived.by(() => {
    if (pageSize === -1) return sortedTableRows;
    const start = (currentPage - 1) * pageSize;
    return sortedTableRows.slice(start, start + pageSize);
  });

  // Non-table list results
  const displayedResults = $derived.by(() => {
    let list = results;
    if (scalarOnly) {
      list = list.filter((r) => {
        const name = r.name ?? "";
        return r.oid.endsWith(".0") || name.endsWith(".0");
      });
    }
    return list;
  });

  const paginatedResults = $derived.by(() => {
    if (pageSize === -1) return displayedResults;
    const start = (currentPage - 1) * pageSize;
    return displayedResults.slice(start, start + pageSize);
  });

  const currentTotalCount = $derived(isTable ? displayedTableRows.length : displayedResults.length);
  const totalPages = $derived(
    pageSize === -1 ? 1 : Math.max(1, Math.ceil(currentTotalCount / pageSize))
  );

  const copySelected = async () => {
    if (isTable) {
      const list = selectedIndices.length > 0
        ? selectedIndices.map((i) => sortedTableRows[i]).filter(Boolean)
        : sortedTableRows;
      if (list.length === 0) return;
      const lines = [tableData.columns.join("\t")];
      list.forEach((r) => {
        lines.push(tableData.columns.map((col) => r[col] ?? "").join("\t"));
      });
      const ok = await copyTextToClipboard(lines.join("\n"));
      if (ok) {
        copied = true;
        setTimeout(() => (copied = false), 2000);
      }
      return;
    }

    const list = selectedIndices.length > 0
      ? selectedIndices.map((i) => displayedResults[i]).filter(Boolean)
      : displayedResults;
    if (list.length === 0) return;
    const lines = [`${$_("mib.name")}\t${$_("mib.oid")}\t${$_("mib.type")}\t${$_("mib.value")}`];
    list.forEach((r) => {
      lines.push(`${r.name || r.oid}\t${r.oid}\t${r.type}\t${r.value}`);
    });
    const ok = await copyTextToClipboard(lines.join("\n"));
    if (ok) {
      copied = true;
      setTimeout(() => (copied = false), 2000);
    }
  };

  const exportCSV = () => {
    if (isTable) {
      if (displayedTableRows.length === 0) return;
      const lines = [tableData.columns.join(",")];
      displayedTableRows.forEach((r) => {
        const rowVals = tableData.columns.map((col) => {
          const v = r[col] !== undefined ? String(r[col]) : "";
          return `"${v.replace(/"/g, '""')}"`;
        });
        lines.push(rowVals.join(","));
      });
      const blob = new Blob([lines.join("\n")], { type: "text/csv;charset=utf-8;" });
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `mib_${targetName}_${lastQueryName || nameOrOid.trim()}_${Date.now()}.csv`;
      a.click();
      URL.revokeObjectURL(url);
      return;
    }

    if (results.length === 0) return;
    const lines = [`${$_("mib.name")},${$_("mib.oid")},${$_("mib.type")},${$_("mib.value")}`];
    results.forEach((r) => {
      const v = `"${r.value.replace(/"/g, '""')}"`;
      lines.push(`"${r.name || r.oid}","${r.oid}",${r.type},${v}`);
    });
    const blob = new Blob([lines.join("\n")], { type: "text/csv;charset=utf-8;" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `mib_${targetName}_${lastQueryName || nameOrOid.trim()}_${Date.now()}.csv`;
    a.click();
    URL.revokeObjectURL(url);
  };

  const handleCreatePolling = () => {
    if (selectedIndices.length !== 1 || !onAddPolling || isTable) return;
    const r = displayedResults[selectedIndices[0]];
    if (!r) return;
    onAddPolling({
      node_id: targetNodeId,
      name: `SNMP ${r.name || r.oid}`,
      type: "snmp",
      params: r.name || r.oid,
      state: "unknown",
    });
    show = false;
  };
</script>

{#if show}
  <div
    class="fixed inset-0 z-[60] flex items-center justify-center bg-black/70 p-2 sm:p-4 backdrop-blur-sm"
    role="dialog"
    aria-modal="true"
    aria-label={$_("mib.dialogTitle")}
    tabindex="-1"
    onkeydown={(e) => e.key === "Escape" && (show = false)}
  >
    <div class="flex h-[88vh] max-h-[92vh] w-[95vw] max-w-[95vw] flex-col overflow-hidden rounded-2xl border border-slate-700 bg-white text-slate-800 shadow-2xl dark:bg-[#0b1329] dark:text-slate-100">
      <header class="flex shrink-0 items-center justify-between border-b border-slate-200 px-5 py-3.5 dark:border-slate-800">
        <div class="flex items-center gap-3">
          <FolderTree class="h-5 w-5 text-teal-500" />
          <div>
            <h2 class="text-sm font-bold">{$_("mib.dialogTitle")} — {targetName}</h2>
            <p class="text-[11px] font-mono text-slate-500 dark:text-slate-400">{targetIP || $_("mib.noIp")}</p>
          </div>
        </div>
        <button
          type="button"
          aria-label={$_("common.close")}
          onclick={() => (show = false)}
          class="rounded-lg p-1.5 text-slate-500 hover:bg-slate-100 dark:hover:bg-slate-800"
        >
          <X class="h-4 w-4" />
        </button>
      </header>

      <!-- Search & Controls Toolbar -->
      <div class="flex shrink-0 flex-col gap-3 border-b border-slate-200 bg-slate-50 p-4 dark:border-slate-800 dark:bg-slate-900/40">
        <div class="flex flex-wrap items-center gap-2">
          <div class="relative flex-1 min-w-[200px]">
            <input
              type="text"
              bind:value={nameOrOid}
              placeholder={$_("mib.objectOrOid")}
              class="w-full rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-mono text-slate-800 focus:border-cyan-500 focus:outline-none dark:border-slate-700 dark:bg-slate-950 dark:text-slate-100"
            />
          </div>

          <button
            type="button"
            onclick={handleOpenMIBTree}
            class="flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-100 dark:border-slate-700 dark:bg-slate-950 dark:text-slate-200 dark:hover:bg-slate-800"
            title={$_("mib.selectFromTree")}
          >
            <FolderTree class="h-3.5 w-3.5 text-teal-500" />{$_("mib.tree")}
          </button>

          <button
            type="button"
            onclick={() => (showAISearch = !showAISearch)}
            class="flex items-center gap-1.5 rounded-lg border border-cyan-500/40 bg-cyan-500/10 px-3 py-1.5 text-xs font-semibold text-cyan-700 hover:bg-cyan-500/20 dark:border-cyan-500/40 dark:bg-cyan-950/60 dark:text-cyan-300 dark:hover:bg-cyan-900/60 transition-colors cursor-pointer"
            title={$_("mib.aiSearchTooltip") || "自然言語でMIB/OIDを検索"}
          >
            <Sparkles class="h-3.5 w-3.5 text-cyan-600 dark:text-cyan-400" />
            <span>{$_("mib.aiSearchBtn") || "AI MIB検索"}</span>
          </button>

          <select
            onchange={(e) => { const v = (e.target as HTMLSelectElement).value; if (v) nameOrOid = v; }}
            class="rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-950"
          >
            <option value="">{$_("mib.history")}</option>
            {#each history as h}
              <option value={h}>{h}</option>
            {/each}
          </select>

          <button
            type="button"
            disabled={isLoading || !nameOrOid.trim()}
            onclick={runQuery}
            class="flex items-center gap-1.5 rounded-lg bg-teal-600 px-4 py-1.5 text-xs font-semibold text-white shadow hover:bg-teal-500 disabled:opacity-50"
          >
            {#if isLoading}
              <RefreshCw class="h-3.5 w-3.5 animate-spin" />
            {:else}
              <Play class="h-3.5 w-3.5 fill-current" />
            {/if}
            {$_("mib.execute")}
          </button>
        </div>

        {#if showAISearch}
          <div class="rounded-xl border border-cyan-200 dark:border-cyan-900/70 bg-cyan-50/40 dark:bg-cyan-950/30 p-3.5 space-y-3">
            <div class="flex items-center justify-between">
              <span class="text-xs font-bold text-cyan-800 dark:text-cyan-300 flex items-center gap-1.5">
                <Sparkles class="h-3.5 w-3.5" />
                <span>{$_("mib.aiSearchTitle") || "AI自然言語MIB/OID検索"}</span>
              </span>
              <div class="inline-flex rounded-md border border-slate-200 dark:border-slate-700 p-0.5 text-[10px] bg-white dark:bg-slate-900">
                <button
                  type="button"
                  class="px-2 py-0.5 rounded {aiLang === 'ja' ? 'bg-cyan-100 dark:bg-cyan-900 text-cyan-800 dark:text-cyan-200 font-bold' : 'text-slate-500'}"
                  onclick={() => (aiLang = "ja")}
                >
                  日本語
                </button>
                <button
                  type="button"
                  class="px-2 py-0.5 rounded {aiLang === 'en' ? 'bg-cyan-100 dark:bg-cyan-900 text-cyan-800 dark:text-cyan-200 font-bold' : 'text-slate-500'}"
                  onclick={() => (aiLang = "en")}
                >
                  English
                </button>
              </div>
            </div>

            <div class="flex items-center gap-2">
              <input
                type="text"
                bind:value={aiSearchQuery}
                placeholder={aiLang === 'ja' ? '例: CPU使用率, ディスク空き容量, インターフェーストラフィック' : 'e.g. CPU utilization, disk space, interface traffic'}
                onkeydown={(e) => e.key === 'Enter' && handleAISearch()}
                class="flex-1 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs text-slate-800 dark:border-slate-700 dark:bg-slate-950 dark:text-slate-100 focus:outline-none focus:border-cyan-500"
              />
              <button
                type="button"
                disabled={aiSearchLoading || !aiSearchQuery.trim()}
                onclick={handleAISearch}
                class="flex items-center gap-1.5 rounded-lg bg-cyan-600 hover:bg-cyan-500 disabled:opacity-50 text-white px-3.5 py-1.5 text-xs font-semibold shadow-xs cursor-pointer"
              >
                {#if aiSearchLoading}
                  <RefreshCw class="h-3 w-3 animate-spin" />
                  <span>{$_("mib.searching") || "検索中..."}</span>
                {:else}
                  <Search class="h-3 w-3" />
                  <span>{$_("mib.searchBtn") || "検索"}</span>
                {/if}
              </button>
            </div>

            {#if aiSearchLoading}
              <div class="py-4 flex flex-col items-center justify-center">
                <AnimatedCatLogo mode="loading" size="sm" />
                <span class="text-[11px] text-cyan-600 dark:text-cyan-400 mt-2">{$_("mib.inferringMib") || "MIBデータベースを推論照合中..."}</span>
              </div>
            {/if}

            {#if aiSearchError}
              <p class="text-xs text-rose-500">{aiSearchError}</p>
            {/if}

            {#if aiSuggestions.length > 0}
              <div class="space-y-1.5 pt-1">
                <span class="text-[11px] font-bold text-slate-500 dark:text-slate-400">{$_("mib.candidatesPrompt") || "候補 (クリックで選択して取得):"}</span>
                <div class="max-h-48 overflow-y-auto space-y-1 rounded-lg border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-1.5">
                  {#each aiSuggestions as s}
                    <button
                      type="button"
                      onclick={() => handleSelectAISuggestion(s)}
                      class="w-full text-left p-2 rounded hover:bg-cyan-50 dark:hover:bg-cyan-950/40 border border-transparent hover:border-cyan-300 dark:hover:border-cyan-800 transition-colors cursor-pointer group"
                    >
                      <div class="flex items-center justify-between text-xs font-bold text-cyan-700 dark:text-cyan-300">
                        <span>{s.name}</span>
                        <span class="font-mono text-[10px] text-slate-400">{s.oid}</span>
                      </div>
                      {#if s.description}
                        <p class="text-[11px] text-slate-500 dark:text-slate-400 truncate mt-0.5">{s.description}</p>
                      {/if}
                    </button>
                  {/each}
                </div>
              </div>
            {/if}
          </div>
        {/if}

        <div class="flex flex-wrap items-center gap-2 text-xs">
          <span class="text-slate-500 dark:text-slate-400">{$_("mib.favorites")}</span>
          {#each [
            { name: "system", oid: "system" },
            { name: "ifTable", oid: "ifTable" },
            { name: "ifXTable", oid: "ifXTable" },
            { name: "hrStorageTable", oid: "hrStorageTable" },
          ] as item}
            <button
              type="button"
              onclick={() => (nameOrOid = item.oid)}
              class="rounded-md border border-slate-300 bg-white px-2 py-1 font-mono text-teal-700 hover:border-teal-400 hover:bg-teal-50 dark:border-slate-700 dark:bg-slate-950 dark:text-teal-300 dark:hover:bg-slate-800"
            >
              {item.name}
            </button>
          {/each}
        </div>

        <!-- Options row -->
        <div class="flex flex-wrap items-center justify-between gap-3 text-xs">
          <div class="flex items-center gap-4 flex-wrap">
            <label class="flex items-center gap-1.5 cursor-pointer text-slate-600 dark:text-slate-300">
              <input
                type="checkbox"
                bind:checked={scalarOnly}
                disabled={isTable}
                onchange={() => { currentPage = 1; selectedIndices = []; }}
                class="rounded text-teal-600 focus:ring-teal-500 disabled:opacity-40"
              />
              <span class={isTable ? "opacity-40" : ""}>{$_("mib.scalarOnly")}</span>
            </label>
            <label class="flex items-center gap-1.5 cursor-pointer text-slate-600 dark:text-slate-300">
              <input type="checkbox" bind:checked={rawData} class="rounded text-teal-600 focus:ring-teal-500" />
              {$_("mib.rawData")}
            </label>
            <span class="text-slate-400 font-mono">{$_("mib.resultCount", { values: { count: currentTotalCount } })}</span>
          </div>

          <div class="flex items-center gap-2 flex-wrap">
            {#if isTable}
              <div class="flex items-center gap-1.5 mr-2">
                <span class="text-xs text-slate-500 dark:text-slate-400">{$_("common.search", { default: "検索" })}:</span>
                <input
                  type="text"
                  bind:value={tableSearchQuery}
                  placeholder="..."
                  class="w-32 sm:w-44 rounded-md border border-slate-300 bg-white px-2 py-0.5 text-xs text-slate-800 focus:border-teal-500 focus:outline-none dark:border-slate-700 dark:bg-slate-950 dark:text-slate-100"
                />
              </div>
            {/if}

            {#if !isTable && selectedIndices.length === 1 && onAddPolling}
              <button
                type="button"
                onclick={handleCreatePolling}
                class="flex items-center gap-1 rounded-md bg-blue-600 px-2.5 py-1 text-xs font-medium text-white hover:bg-blue-500"
              >
                <Plus class="h-3 w-3" />{$_("mib.createPolling")}
              </button>
            {/if}
            <button
              type="button"
              disabled={currentTotalCount === 0}
              onclick={copySelected}
              class="flex items-center gap-1 rounded-md border border-slate-300 bg-white px-2.5 py-1 text-xs font-medium text-slate-700 hover:bg-slate-100 disabled:opacity-50 dark:border-slate-700 dark:bg-slate-950 dark:text-slate-200"
            >
              {#if copied}<Check class="h-3 w-3 text-emerald-500" />{:else}<Copy class="h-3 w-3" />{/if}
              {selectedIndices.length > 0
                ? $_("mib.copySelected", { values: { count: selectedIndices.length } })
                : $_("mib.copyAll")}
            </button>
            <button
              type="button"
              disabled={currentTotalCount === 0}
              onclick={exportCSV}
              class="flex items-center gap-1 rounded-md border border-slate-300 bg-white px-2.5 py-1 text-xs font-medium text-slate-700 hover:bg-slate-100 disabled:opacity-50 dark:border-slate-700 dark:bg-slate-950 dark:text-slate-200"
            >
              <FileSpreadsheet class="h-3 w-3 text-emerald-500" />CSV
            </button>

            {#if results.length > 0}
              <button
                type="button"
                onclick={() => {
                  showAIExplainModal = true;
                }}
                class="flex items-center gap-1.5 rounded-md border border-cyan-500/40 bg-cyan-500/10 px-2.5 py-1 text-xs font-bold text-cyan-700 hover:bg-cyan-500/20 dark:border-cyan-500/40 dark:bg-cyan-950/60 dark:text-cyan-300 dark:hover:bg-cyan-900/60 transition-colors cursor-pointer"
                title={$_("mib.aiExplainTooltip") || "取得結果をAIで分析・解説"}
              >
                <Sparkles class="h-3.5 w-3.5 text-cyan-600 dark:text-cyan-400" />
                <span>{$_("mib.aiExplainBtn") || "AI解説"}</span>
              </button>
            {/if}
          </div>
        </div>
      </div>

      <!-- Result Table Area -->
      <div class="flex min-h-0 flex-1 flex-col p-4">
        {#if errorMessage}
          <div class="mb-3 rounded-lg border border-rose-300 bg-rose-50 px-3 py-2 text-xs text-rose-700 dark:border-rose-900 dark:bg-rose-950/40 dark:text-rose-300">
            {errorMessage}
          </div>
        {/if}

        <div
          role="region"
          aria-label={$_("mib.dialogTitle")}
          class="min-h-0 flex-1 overflow-auto rounded-xl border border-slate-200 dark:border-slate-800"
        >
          {#if isTable}
            <!-- 2D Table Layout for Table MIBs -->
            <table class="w-full text-left text-xs border-collapse">
              <thead class="sticky top-0 z-10 bg-slate-100 dark:bg-slate-900 border-b border-slate-200 dark:border-slate-800">
                <tr>
                  {#each tableData.columns as col}
                    <th
                      onclick={() => handleSort(col)}
                      onmouseenter={(e) => handleMouseEnterCol(e, col)}
                      onmousemove={handleMouseMoveRow}
                      onmouseleave={handleMouseLeaveRow}
                      class="p-2 whitespace-nowrap font-semibold cursor-pointer select-none text-slate-700 hover:bg-slate-200 dark:text-slate-200 dark:hover:bg-slate-800 {col === 'Index' ? 'text-center w-14' : ''}"
                    >
                      <div class="flex items-center gap-1 {col === 'Index' ? 'justify-center' : ''}">
                        <span>{col}</span>
                        {#if sortColumn === col}
                          {#if sortAsc}
                            <ArrowUp class="h-3 w-3 text-teal-500" />
                          {:else}
                            <ArrowDown class="h-3 w-3 text-teal-500" />
                          {/if}
                        {:else}
                          <ArrowUpDown class="h-3 w-3 opacity-30" />
                        {/if}
                      </div>
                    </th>
                  {/each}
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-200 dark:divide-slate-800">
                {#each paginatedTableRows as row, pageIndex}
                  {@const idx = (currentPage - 1) * (pageSize === -1 ? displayedTableRows.length : pageSize) + pageIndex}
                  {@const isSelected = selectedIndices.includes(idx)}
                  <tr
                    onclick={() => toggleSelect(idx, false)}
                    class={`cursor-pointer transition-colors ${isSelected ? "bg-teal-50 dark:bg-teal-950/40" : "hover:bg-slate-50 dark:hover:bg-slate-900/60"}`}
                  >
                    {#each tableData.columns as col}
                      <td class="py-1.5 px-2 font-mono whitespace-nowrap {col === 'Index' ? 'text-center text-slate-400 text-[10px]' : 'text-slate-800 dark:text-slate-200'}">
                        {row[col] ?? ""}
                      </td>
                    {/each}
                  </tr>
                {:else}
                  <tr>
                    <td colspan={Math.max(1, tableData.columns.length)} class="p-6 text-center text-slate-500">
                      {#if isLoading}{$_("mib.loading")}{:else}{$_("mib.noResults")}{/if}
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          {:else}
            <!-- Standard List Layout for Non-Table MIBs -->
            <table class="w-full text-left text-xs">
              <thead class="sticky top-0 z-10 bg-slate-100 dark:bg-slate-900">
                <tr>
                  <th class="p-2 w-8 text-center whitespace-nowrap">#</th>
                  <th class="p-2 font-mono whitespace-nowrap">{$_("mib.objectNameOid")}</th>
                  <th class="p-2 whitespace-nowrap">{$_("mib.type")}</th>
                  <th class="p-2 whitespace-nowrap">{$_("mib.value")}</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-200 dark:divide-slate-800">
                {#each paginatedResults as r, pageIndex}
                  {@const idx = (currentPage - 1) * (pageSize === -1 ? displayedResults.length : pageSize) + pageIndex}
                  {@const isSelected = selectedIndices.includes(idx)}
                  <tr
                    onclick={() => toggleSelect(idx, false)}
                    class={`cursor-pointer transition-colors ${isSelected ? "bg-teal-50 dark:bg-teal-950/40" : "hover:bg-slate-50 dark:hover:bg-slate-900/60"}`}
                  >
                    <td class="py-1 px-2 text-center text-slate-400 font-mono text-[10px] whitespace-nowrap">{idx + 1}</td>
                    <td
                      class="py-1 px-2 font-mono text-slate-700 dark:text-slate-300 whitespace-nowrap"
                      onmouseenter={(e) => handleMouseEnterRow(e, r)}
                      onmousemove={handleMouseMoveRow}
                      onmouseleave={handleMouseLeaveRow}
                    >
                      <div class="font-medium text-slate-900 dark:text-slate-100 hover:text-teal-600 dark:hover:text-teal-400 transition-colors cursor-help inline-block">
                        {r.name || r.oid}
                      </div>
                    </td>
                    <td class="py-1 px-2 text-slate-500 whitespace-nowrap">{r.type}</td>
                    <td class="py-1 px-2 font-mono whitespace-nowrap font-medium">{r.value}</td>
                  </tr>
                {:else}
                  <tr>
                    <td colspan="4" class="p-6 text-center text-slate-500">
                      {#if isLoading}{$_("mib.loading")}{:else}{$_("mib.noResults")}{/if}
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          {/if}
        </div>

        <div class="flex shrink-0 flex-wrap items-center justify-between gap-3 border-t border-slate-200 px-1 pt-3 text-xs text-slate-600 dark:border-slate-800 dark:text-slate-400">
          <div class="flex items-center gap-3">
            <label class="flex items-center gap-2">
              <span>{$_("report.pageShowCount")}</span>
              <select
                bind:value={pageSize}
                onchange={() => (currentPage = 1)}
                class="rounded-lg border border-slate-300 bg-white px-2 py-1 text-xs text-slate-700 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-200"
              >
                <option value={25}>{$_("report.itemsPerPage", { values: { count: 25 } })}</option>
                <option value={50}>{$_("report.itemsPerPage", { values: { count: 50 } })}</option>
                <option value={100}>{$_("report.itemsPerPage", { values: { count: 100 } })}</option>
                <option value={-1}>{$_("report.showAll")}</option>
              </select>
            </label>
            <span class="font-mono text-[11px] text-slate-400">
              {#if currentTotalCount > 0}
                {$_("report.paginationRange", {
                  values: {
                    total: currentTotalCount.toLocaleString(),
                    from: (currentPage - 1) * (pageSize === -1 ? currentTotalCount : pageSize) + 1,
                    to: pageSize === -1 ? currentTotalCount : Math.min(currentPage * pageSize, currentTotalCount),
                  },
                })}
              {:else}
                {$_("report.totalZero")}
              {/if}
            </span>
          </div>

          {#if pageSize !== -1 && totalPages > 1}
            <div class="flex items-center gap-1">
              <button
                type="button"
                disabled={currentPage <= 1}
                onclick={() => (currentPage = 1)}
                class="rounded-lg p-1.5 text-slate-500 transition-colors hover:bg-slate-200 hover:text-slate-900 disabled:opacity-30 disabled:hover:bg-transparent dark:text-slate-400 dark:hover:bg-slate-800 dark:hover:text-white"
                title={$_("report.firstPage")}
                aria-label={$_("report.firstPage")}
              >
                <ChevronsLeft class="h-4 w-4" />
              </button>
              <button
                type="button"
                disabled={currentPage <= 1}
                onclick={() => currentPage--}
                class="rounded-lg p-1.5 text-slate-500 transition-colors hover:bg-slate-200 hover:text-slate-900 disabled:opacity-30 disabled:hover:bg-transparent dark:text-slate-400 dark:hover:bg-slate-800 dark:hover:text-white"
                title={$_("report.prevPage")}
                aria-label={$_("report.prevPage")}
              >
                <ChevronLeft class="h-4 w-4" />
              </button>
              <span class="px-2 font-mono text-xs text-slate-600 dark:text-slate-300">
                {currentPage} / {totalPages}
              </span>
              <button
                type="button"
                disabled={currentPage >= totalPages}
                onclick={() => currentPage++}
                class="rounded-lg p-1.5 text-slate-500 transition-colors hover:bg-slate-200 hover:text-slate-900 disabled:opacity-30 disabled:hover:bg-transparent dark:text-slate-400 dark:hover:bg-slate-800 dark:hover:text-white"
                title={$_("report.nextPage")}
                aria-label={$_("report.nextPage")}
              >
                <ChevronRight class="h-4 w-4" />
              </button>
              <button
                type="button"
                disabled={currentPage >= totalPages}
                onclick={() => (currentPage = totalPages)}
                class="rounded-lg p-1.5 text-slate-500 transition-colors hover:bg-slate-200 hover:text-slate-900 disabled:opacity-30 disabled:hover:bg-transparent dark:text-slate-400 dark:hover:bg-slate-800 dark:hover:text-white"
                title={$_("report.lastPage")}
                aria-label={$_("report.lastPage")}
              >
                <ChevronsRight class="h-4 w-4" />
              </button>
            </div>
          {/if}
        </div>
      </div>
    </div>
  </div>
{/if}

<!-- Hover Tooltip for MIB Object Info -->
{#if hoveredInfo}
  <div
    class="pointer-events-none fixed z-[9999] max-w-lg rounded-xl border border-slate-700 bg-slate-900/95 p-3 text-xs text-slate-100 shadow-2xl backdrop-blur-md"
    style="left: {Math.min(hoveredInfo.x + 16, (typeof window !== 'undefined' ? window.innerWidth - 420 : 500))}px; top: {Math.min(hoveredInfo.y + 16, (typeof window !== 'undefined' ? window.innerHeight - 260 : 500))}px;"
  >
    <div class="flex items-center gap-1.5 font-mono font-bold text-teal-400 pb-1 mb-1 border-b border-slate-700/80">
      <FolderTree class="h-3.5 w-3.5 text-teal-400" />
      <span>{hoveredInfo.name}</span>
      <span class="text-slate-400 font-normal">({hoveredInfo.oid}{hoveredInfo.type ? `:${hoveredInfo.type}` : ""})</span>
    </div>
    {#if hoveredInfo.tooltip}
      <pre class="font-sans whitespace-pre-wrap leading-relaxed text-slate-300 max-h-56 overflow-y-auto text-[11px] select-text">{hoveredInfo.tooltip}</pre>
    {/if}
  </div>
{/if}

<!-- Sub-Modal: MIB Tree Selector -->
{#if showMIBTreeModal}
  <div
    class="fixed inset-0 z-[70] flex items-center justify-center bg-black/80 p-4 backdrop-blur-sm"
    role="dialog"
    aria-modal="true"
    aria-label={$_("mib.treeStructure")}
    tabindex="-1"
    onkeydown={(e) => e.key === "Escape" && (showMIBTreeModal = false)}
  >
    <div class="flex h-[80vh] max-h-[85vh] w-full max-w-2xl flex-col overflow-hidden rounded-2xl border border-slate-700 bg-white text-slate-800 shadow-2xl dark:bg-[#0b1329] dark:text-slate-100">
      <header class="flex shrink-0 items-center justify-between border-b border-slate-200 px-5 py-3 dark:border-slate-800">
        <div class="flex items-center gap-2">
          <FolderTree class="h-4 w-4 text-teal-500" />
          <h3 class="text-xs font-bold">{$_("mib.treeTitle")}</h3>
        </div>
        <button
          type="button"
          onclick={() => (showMIBTreeModal = false)}
          class="rounded-lg p-1 text-slate-500 hover:bg-slate-100 dark:hover:bg-slate-800"
        >
          <X class="h-4 w-4" />
        </button>
      </header>
      <div class="flex min-h-0 flex-1 flex-col overflow-hidden p-4">
        <MIBTree
          treeData={mibTreeData}
          onselect={selectTreeName}
          heightClass="h-full"
        />
      </div>
    </div>
  </div>
{/if}

<!-- Sub-Modal: AI MIB Explanation -->
{#if showAIExplainModal}
  <div
    class="fixed inset-0 z-[70] flex items-center justify-center bg-black/75 p-4 backdrop-blur-sm animate-in fade-in duration-150"
    role="dialog"
    aria-modal="true"
    tabindex="-1"
    onkeydown={(e) => e.key === "Escape" && (showAIExplainModal = false)}
  >
    <div class="flex h-[85vh] max-h-[85vh] w-full max-w-4xl flex-col rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 shadow-2xl overflow-hidden text-slate-800 dark:text-slate-100">
      <div class="flex items-center justify-between px-6 py-4 border-b border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950">
        <div class="flex items-center gap-2.5 text-base font-bold text-cyan-600 dark:text-cyan-400">
          <Sparkles class="h-5 w-5" />
          <span>{$_("mib.aiExplainModalTitle") || "AI MIB解説・診断"}</span>
        </div>
        <div class="flex items-center gap-3">
          <div class="inline-flex rounded-lg border border-slate-200 dark:border-slate-700 p-0.5 text-xs bg-white dark:bg-slate-900">
            <button
              type="button"
              class="px-2.5 py-1 rounded-md font-medium transition-colors {aiLang === 'ja' ? 'bg-cyan-50 dark:bg-cyan-950/50 text-cyan-700 dark:text-cyan-400 font-bold' : 'text-slate-500'}"
              onclick={() => (aiLang = "ja")}
            >
              日本語
            </button>
            <button
              type="button"
              class="px-2.5 py-1 rounded-md font-medium transition-colors {aiLang === 'en' ? 'bg-cyan-50 dark:bg-cyan-950/50 text-cyan-700 dark:text-cyan-400 font-bold' : 'text-slate-500'}"
              onclick={() => (aiLang = "en")}
            >
              English
            </button>
          </div>
          <button
            type="button"
            onclick={() => (showAIExplainModal = false)}
            class="rounded-lg p-1.5 text-slate-400 hover:bg-slate-100 dark:hover:bg-slate-800"
          >
            <X class="h-5 w-5" />
          </button>
        </div>
      </div>

      <div class="flex-1 flex flex-col min-h-0 overflow-y-auto p-6 space-y-4">
        <div class="flex items-center justify-between bg-slate-50 dark:bg-slate-800/60 px-4 py-2.5 rounded-xl border border-slate-200 dark:border-slate-700 text-xs">
          <div>
            <span class="font-bold text-slate-700 dark:text-slate-300">{$_("mib.aiTargetLabel") || "対象:"} </span>
            <span class="font-semibold text-cyan-600 dark:text-cyan-400">{targetName} ({lastQueryName || nameOrOid})</span>
            <span class="text-slate-400 ml-2">({$_("mib.aiResultsCount", { values: { count: results.length } }) || `${results.length} 件取得済み`})</span>
          </div>
          <button
            type="button"
            disabled={aiExplainLoading}
            onclick={handleRunAIExplain}
            class="flex items-center gap-1.5 rounded-xl bg-cyan-600 hover:bg-cyan-500 disabled:opacity-50 text-white px-4 py-1.5 text-xs font-bold shadow-xs cursor-pointer"
          >
            {#if aiExplainLoading}
              <RefreshCw class="h-3.5 w-3.5 animate-spin" />
              <span>{$_("mib.aiInferring") || "AI推論中..."}</span>
            {:else}
              <Sparkles class="h-3.5 w-3.5" />
              <span>{aiExplainResult ? ($_("mib.aiReexplainBtn") || "再解説を実行") : ($_("mib.aiGenerateExplainBtn") || "AI解説を生成")}</span>
            {/if}
          </button>
        </div>

        {#if aiExplainLoading}
          <div class="flex flex-col items-center justify-center p-12 rounded-2xl border border-slate-200 dark:border-slate-800 bg-slate-50/50 dark:bg-slate-950/30">
            <AnimatedCatLogo mode="loading" size="lg" />
            <span class="text-xs font-semibold text-cyan-600 dark:text-cyan-400 mt-3 animate-pulse">
              {$_("mib.aiAnalyzingSnmp") || "SNMP取得データをマルチLLMで分析中..."}
            </span>
          </div>
        {/if}

        {#if aiExplainError}
          <div class="rounded-xl border border-rose-200 dark:border-rose-900 bg-rose-50/60 dark:bg-rose-950/30 p-4 text-rose-700 dark:text-rose-400 text-xs">
            {aiExplainError}
          </div>
        {/if}

        {#if !aiExplainResult && !aiExplainLoading && !aiExplainError}
          <div class="flex-1 flex flex-col items-center justify-center p-8 text-center text-slate-400">
            <Sparkles class="h-10 w-10 text-cyan-500/40 mb-3" />
            <p class="text-xs font-medium">{$_("mib.aiIdlePrompt") || "「AI解説を生成」ボタンをクリックすると、取得したMIBデータの意味や状態をAIがわかりやすく解説します。"}</p>
          </div>
        {/if}

        {#if aiExplainResult && !aiExplainLoading}
          <div class="space-y-4">
            <div class="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950 p-5 space-y-3">
              <div class="flex items-center justify-between pb-2 border-b border-slate-100 dark:border-slate-800">
                <span class="text-xs font-bold text-slate-700 dark:text-slate-300">{$_("mib.aiResultTitle") || "詳細解説 & 診断結果"}</span>
                <button
                  type="button"
                  onclick={handleCopyAIExplain}
                  class="flex items-center gap-1 rounded-lg border border-slate-200 dark:border-slate-700 px-2.5 py-1 text-[11px] text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800 cursor-pointer"
                >
                  {#if aiExplainCopied}
                    <Check class="h-3.5 w-3.5 text-emerald-500" />
                    <span class="text-emerald-600 font-semibold">{$_("common.copied") || "コピー完了"}</span>
                  {:else}
                    <Copy class="h-3.5 w-3.5" />
                    <span>{$_("mib.copyExplanation") || "解説をコピー"}</span>
                  {/if}
                </button>
              </div>
              <div class="text-xs leading-relaxed text-slate-800 dark:text-slate-200">
                <AIMarkdown content={aiExplainResult} />
              </div>
            </div>
          </div>
        {/if}
      </div>

      <div class="shrink-0 flex items-center justify-end border-t border-slate-200 dark:border-slate-800 px-6 py-3 bg-slate-50 dark:bg-slate-950">
        <button
          type="button"
          onclick={() => (showAIExplainModal = false)}
          class="rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800 px-4 py-2 text-xs font-semibold text-slate-700 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-700 transition-colors cursor-pointer"
        >
          {$_('common.close') || '閉じる'}
        </button>
      </div>
    </div>
  </div>
{/if}
