<script lang="ts">
  import { tick, untrack } from "svelte";
  import { deleteLine, type LineEnt, type NodeEnt, type NetworkEnt, type PollingEnt } from "../api";
  import { modalStore, showConfirm, showAlert } from "../stores/modalStore";
  import { getStateColor, getStateLabel, getStateName, getStatusBadgeClass } from "../common";
  import { _ } from "svelte-i18n";
  import {
    X,
    Network,
    Edit3,
    Trash2,
    Link,
    Server,
    Laptop,
    Search,
    ArrowUp,
    ArrowDown,
    ArrowUpDown,
  } from "@lucide/svelte";

  type SortColumn = "localPort" | "remoteDevice" | "remotePolling" | "state";
  type SortDirection = "asc" | "desc";

  interface EnrichedNetworkLine {
    key: string;
    line: LineEnt;
    localPortName: string;
    remoteId: string;
    remoteName: string;
    remoteType: "node" | "net";
    remotePollingName: string;
    state: string;
    stateLabel: string;
    stateRank: number;
    searchText: string;
  }

  let {
    show = $bindable(false),
    network = $bindable<NetworkEnt | null>(null),
    lines = [],
    nodes = [],
    networks = [],
    pollings = [],
    onEditLine = () => {},
    onDeleteLine = () => {},
  }: {
    show: boolean;
    network: NetworkEnt | null;
    lines?: LineEnt[];
    nodes?: NodeEnt[];
    networks?: NetworkEnt[];
    pollings?: PollingEnt[];
    onEditLine?: (line: LineEnt) => void;
    onDeleteLine?: (id: string) => void;
  } = $props();

  const uid = $props.id();
  const dialogTitleId = `${uid}-title`;
  const tableCaptionId = `${uid}-caption`;
  const searchInputId = `${uid}-search`;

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
  };

  let searchQuery = $state("");
  let sortColumn = $state<SortColumn>("localPort");
  let sortDirection = $state<SortDirection>("asc");
  let liveStatus = $state("");

  let searchInputEl = $state<HTMLInputElement | null>(null);
  let closeBtnEl = $state<HTMLButtonElement | null>(null);
  let previousFocusedEl: HTMLElement | null = null;
  let restoreFocusOnClose = true;
  let wasOpen = false;
  let lastNetId = "";
  let filterAnnounceTimer: ReturnType<typeof setTimeout> | null = null;

  let netId = $derived(network ? (network.id || (network as any).ID || "") : "");
  let netPrefix = $derived("NET:" + netId);

  // Filter lines connected to this network
  let hubLines = $derived.by((): LineEnt[] => {
    if (!netId) return [];
    return lines.filter((l: LineEnt) => {
      const n1 = l.node_id1 || (l as any).NodeID1 || "";
      const n2 = l.node_id2 || (l as any).NodeID2 || "";
      return n1 === netPrefix || n2 === netPrefix;
    });
  });

  const getTargetInfo = (l: LineEnt) => {
    const n1 = l.node_id1 || (l as any).NodeID1 || "";
    const n2 = l.node_id2 || (l as any).NodeID2 || "";
    const isFirst = n1 === netPrefix;
    const localPortId = isFirst ? (l.polling_id1 || (l as any).PollingID1 || "") : (l.polling_id2 || (l as any).PollingID2 || "");
    const remoteId = isFirst ? n2 : n1;
    const remotePollingId = isFirst ? (l.polling_id2 || (l as any).PollingID2 || "") : (l.polling_id1 || (l as any).PollingID1 || "");

    // Local port name
    let localPortName = "-";
    if (network && network.ports) {
      const p = network.ports.find((port: any) => (port.id || port.ID) === localPortId);
      if (p) localPortName = p.name || (p as any).Name || localPortId;
    }

    // Remote target
    let remoteName = remoteId;
    let remoteType: "node" | "net" = "node";
    let remoteNet: NetworkEnt | undefined;
    if (remoteId.startsWith("NET:")) {
      remoteType = "net";
      remoteNet = networks.find((net: NetworkEnt) => (net.id || (net as any).ID) === remoteId.replace("NET:", ""));
      if (remoteNet) remoteName = remoteNet.name || (remoteNet as any).Name || remoteId;
    } else {
      const rn = nodes.find((node: NodeEnt) => (node.id || (node as any).ID) === remoteId);
      if (rn) {
        const name = rn.name || (rn as any).Name || remoteId;
        const ip = rn.ip || (rn as any).IP || "";
        remoteName = ip ? `${name} (${ip})` : name;
      }
    }

    // Remote port/polling
    let remotePollingName = "-";
    if (remotePollingId) {
      if (remoteType === "net" && remoteNet?.ports) {
        const rp = remoteNet.ports.find((port: any) => (port.id || port.ID) === remotePollingId);
        remotePollingName = rp ? (rp.name || (rp as any).Name || remotePollingId) : remotePollingId;
      } else {
        const poll = pollings.find((p: PollingEnt) => (p.id || (p as any).ID) === remotePollingId);
        remotePollingName = poll ? (poll.name || (poll as any).Name || remotePollingId) : remotePollingId;
      }
    }

    return {
      localPortName,
      remoteId,
      remoteName,
      remoteType,
      remotePollingName,
    };
  };

  let enrichedLines = $derived.by((): EnrichedNetworkLine[] => {
    return hubLines.map((l: LineEnt, index: number) => {
      const info = getTargetInfo(l);
      const rawState = l.state || (l as any).State || "normal";
      const stateLabel = getStateLabel(rawState);
      const stateName = getStateName(rawState, $_);
      const lineId = l.id || (l as any).ID;
      const key = lineId || `${info.localPortName}-${info.remoteId}-${index}`;
      const searchText = [
        info.localPortName,
        info.remoteName,
        info.remotePollingName,
        rawState,
        stateLabel,
        stateName,
      ]
        .join(" ")
        .toLowerCase();

      return {
        key,
        line: l,
        ...info,
        state: rawState,
        stateLabel,
        stateRank: stateSeverityRank[rawState.toLowerCase()] ?? 99,
        searchText,
      };
    });
  });

  let filteredLines = $derived.by((): EnrichedNetworkLine[] => {
    const q = searchQuery.trim().toLowerCase();
    if (!q) return enrichedLines;
    return enrichedLines.filter((item) => item.searchText.includes(q));
  });

  let sortedLines = $derived.by((): EnrichedNetworkLine[] => {
    const dir = sortDirection === "asc" ? 1 : -1;
    return [...filteredLines].sort((a, b) => {
      let cmp = 0;
      switch (sortColumn) {
        case "localPort":
          cmp = collator.compare(a.localPortName, b.localPortName);
          break;
        case "remoteDevice":
          cmp = collator.compare(a.remoteName, b.remoteName);
          break;
        case "remotePolling":
          cmp = collator.compare(a.remotePollingName, b.remotePollingName);
          break;
        case "state":
          cmp = a.stateRank - b.stateRank;
          if (cmp === 0) cmp = collator.compare(a.stateLabel, b.stateLabel);
          break;
      }
      if (cmp !== 0) return dir * cmp;
      const portTie = collator.compare(a.localPortName, b.localPortName);
      if (portTie !== 0) return portTie;
      return collator.compare(a.remoteName, b.remoteName);
    });
  });

  $effect(() => {
    const isOpen = Boolean(show && network);
    const currentNetId = netId;

    if (isOpen && (!wasOpen || lastNetId !== currentNetId)) {
      const newlyOpened = !wasOpen;
      wasOpen = true;
      lastNetId = currentNetId;
      untrack(() => {
        if (newlyOpened) {
          previousFocusedEl = document.activeElement instanceof HTMLElement ? document.activeElement : null;
          restoreFocusOnClose = true;
        }
        searchQuery = "";
        sortColumn = "localPort";
        sortDirection = "asc";
        liveStatus = "";
        tick().then(() => {
          if (!show || !network) return;
          if (hubLines.length > 0 && searchInputEl) {
            searchInputEl.focus();
          } else if (closeBtnEl) {
            closeBtnEl.focus();
          }
        });
      });
    } else if (!isOpen && wasOpen) {
      wasOpen = false;
      lastNetId = "";
      if (filterAnnounceTimer) {
        clearTimeout(filterAnnounceTimer);
        filterAnnounceTimer = null;
      }
      untrack(() => {
        const target = restoreFocusOnClose ? previousFocusedEl : null;
        previousFocusedEl = null;
        restoreFocusOnClose = true;
        if (target && target.isConnected) {
          target.focus();
        }
      });
    }
  });

  const getColumnLabel = (column: SortColumn): string => {
    switch (column) {
      case "localPort":
        return $_('networkLines.colLocalPort');
      case "remoteDevice":
        return $_('networkLines.colRemoteDevice');
      case "remotePolling":
        return $_('networkLines.colRemotePolling');
      case "state":
        return $_('networkLines.colState');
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
        ? $_('networkLines.sortAscending')
        : $_('networkLines.sortDescending');
    liveStatus = $_('networkLines.sortStatus', {
      values: {
        column: getColumnLabel(column),
        direction: directionLabel,
        count: sortedLines.length,
      },
    });
  };

  const scheduleFilterAnnouncement = () => {
    if (filterAnnounceTimer) {
      clearTimeout(filterAnnounceTimer);
    }
    filterAnnounceTimer = setTimeout(() => {
      liveStatus = $_('networkLines.filterStatus', {
        values: { shown: filteredLines.length },
      });
      filterAnnounceTimer = null;
    }, 300);
  };

  const handleClearSearch = () => {
    searchQuery = "";
    if (filterAnnounceTimer) {
      clearTimeout(filterAnnounceTimer);
      filterAnnounceTimer = null;
    }
    liveStatus = $_('networkLines.filterStatus', {
      values: { shown: enrichedLines.length },
    });
    searchInputEl?.focus();
  };

  const handleClose = () => {
    show = false;
  };

  const handleWindowKeydown = (e: KeyboardEvent) => {
    if (!show || !network) return;
    if (e.key === "Escape" && !modalStore.confirmState.show && !modalStore.alertState.show) {
      e.preventDefault();
      handleClose();
    }
  };

  const handleEdit = (line: LineEnt) => {
    restoreFocusOnClose = false;
    show = false;
    onEditLine(line);
  };

  const handleDelete = async (line: LineEnt) => {
    const lineId = line.id || (line as any).ID;
    if (!lineId) return;
    const ok = await showConfirm({
      title: $_('common.confirmDelete') || 'ライン削除の確認',
      message: $_('networkLines.deleteConfirm'),
      type: 'danger',
      confirmText: $_('common.delete') || '削除',
    });
    if (ok) {
      try {
        await deleteLine(lineId);
        onDeleteLine(lineId);
      } catch (e: any) {
        showAlert({
          title: $_('common.error') || 'エラー',
          message: e?.message || e,
          type: 'danger',
        });
      }
    }
  };
</script>

<svelte:window onkeydown={handleWindowKeydown} />

{#snippet sortableHeader(column: SortColumn, label: string, thClass = "")}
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
      {...({ "aria-description": $_('networkLines.sortable') } as Record<string, string>)}
      onclick={() => handleSort(column)}
      class="flex w-full min-h-8 items-center gap-1.5 px-3 py-2 text-left cursor-pointer select-none hover:text-slate-900 dark:hover:text-slate-100 hover:bg-slate-200/50 dark:hover:bg-slate-800/60 transition-colors focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-cyan-500"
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

{#if show && network}
  <div
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/75 p-4 backdrop-blur-md"
    role="dialog"
    aria-modal="true"
    aria-labelledby={dialogTitleId}
    data-testid="network-lines-dialog"
  >
    <div class="flex h-auto max-h-[88vh] w-full max-w-6xl flex-col rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-[#0b1329] shadow-2xl overflow-hidden text-slate-800 dark:text-slate-200">
      <!-- Header -->
      <div class="flex items-center justify-between border-b border-slate-200 dark:border-slate-800/80 bg-slate-50 dark:bg-slate-900/60 px-6 py-4 shrink-0">
        <div class="flex items-center gap-3 min-w-0">
          <div class="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-gradient-to-br from-cyan-500/20 to-blue-500/10 border border-cyan-500/30 text-cyan-600 dark:text-cyan-400">
            <Network class="h-5 w-5" aria-hidden="true" />
          </div>
          <div class="min-w-0">
            <h2 id={dialogTitleId} class="text-base font-bold text-slate-900 dark:text-slate-100 text-balance">
              {network.name || (network as any).Name || $_('network.defaultName')} - {$_('networkLines.titleSuffix')}
            </h2>
            <p class="text-[11px] text-slate-500 dark:text-slate-400">{$_('networkLines.subtitle')}</p>
          </div>
        </div>
        <button
          bind:this={closeBtnEl}
          type="button"
          aria-label={$_('common.close')}
          onclick={handleClose}
          class="rounded-xl p-1.5 text-slate-400 hover:text-slate-600 dark:hover:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800 transition-colors cursor-pointer focus-visible:outline-2 focus-visible:outline-cyan-500"
        >
          <X class="h-5 w-5" aria-hidden="true" />
        </button>
      </div>

      <!-- Table Content -->
      <div class="flex-1 min-h-0 flex flex-col gap-3.5 p-6 bg-slate-50/60 dark:bg-slate-900/30 text-xs overflow-hidden">
        {#if hubLines.length === 0}
          <div class="flex flex-col items-center justify-center py-12 text-slate-400 dark:text-slate-500">
            <Link class="h-10 w-10 mb-3 opacity-30" aria-hidden="true" />
            <p class="text-sm font-semibold">{$_('networkLines.noLines')}</p>
            <p class="text-xs text-slate-500 mt-1">{$_('networkLines.noLinesDesc')}</p>
          </div>
        {:else}
          <!-- Search & Summary Bar -->
          <div class="flex flex-wrap items-center justify-between gap-3 shrink-0">
            <div class="relative flex-1 min-w-[220px] max-w-md">
              <label for={searchInputId} class="sr-only">{$_('networkLines.searchLabel')}</label>
              <Search
                class="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-slate-400"
                aria-hidden="true"
              />
              <input
                bind:this={searchInputEl}
                id={searchInputId}
                data-testid="network-lines-search"
                type="text"
                bind:value={searchQuery}
                oninput={scheduleFilterAnnouncement}
                placeholder={$_('networkLines.searchPlaceholder')}
                class="w-full rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 py-1.5 pl-9 pr-8 text-xs text-slate-900 dark:text-slate-100 placeholder-slate-400 dark:placeholder-slate-500 focus:border-cyan-500 focus:outline-none"
              />
              {#if searchQuery}
                <button
                  type="button"
                  data-testid="network-lines-clear-search"
                  onclick={handleClearSearch}
                  aria-label={$_('networkLines.clearSearch')}
                  title={$_('networkLines.clearSearch')}
                  class="absolute right-2 top-1/2 -translate-y-1/2 rounded-md p-0.5 text-slate-400 hover:text-slate-600 dark:hover:text-slate-200 transition-colors cursor-pointer focus-visible:outline-2 focus-visible:outline-cyan-500"
                >
                  <X class="h-3.5 w-3.5" aria-hidden="true" />
                </button>
              {/if}
            </div>

            <div class="text-[11px] font-mono text-slate-500 dark:text-slate-400">
              {#if searchQuery.trim()}
                {$_('networkLines.countSummary', { values: { shown: sortedLines.length, total: hubLines.length } })}
              {:else}
                {$_('networkLines.countTotal', { values: { total: hubLines.length } })}
              {/if}
            </div>
          </div>

          <p role="status" class="sr-only">{liveStatus}</p>

          <!-- Scrollable Table Container -->
          <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
          <div
            tabindex="0"
            role="region"
            aria-labelledby={tableCaptionId}
            class="flex-1 min-h-[200px] overflow-auto rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/60 shadow-xs focus-visible:outline-2 focus-visible:outline-cyan-500"
          >
            <table data-testid="network-lines-table" class="w-full min-w-[700px] border-collapse text-left text-xs text-slate-700 dark:text-slate-300">
              <caption id={tableCaptionId} class="sr-only">
                {network.name || (network as any).Name || $_('network.defaultName')} - {$_('networkLines.titleSuffix')}
              </caption>
              <thead class="sticky top-0 z-10 bg-slate-100/95 dark:bg-slate-950/95 backdrop-blur-xs uppercase font-mono text-[11px] text-slate-600 dark:text-slate-400 border-b border-slate-200 dark:border-slate-800">
                <tr>
                  {@render sortableHeader("localPort", $_('networkLines.colLocalPort'))}
                  {@render sortableHeader("remoteDevice", $_('networkLines.colRemoteDevice'))}
                  {@render sortableHeader("remotePolling", $_('networkLines.colRemotePolling'))}
                  {@render sortableHeader("state", $_('networkLines.colState'), "w-32")}
                  <th scope="col" class="px-3 py-2 text-right whitespace-nowrap w-20">
                    {$_('networkLines.colAction')}
                  </th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-200/80 dark:divide-slate-800/60">
                {#each sortedLines as item (item.key)}
                  <tr class="hover:bg-slate-50 dark:hover:bg-slate-800/40 transition-colors">
                    <td class="py-1.5 px-3 whitespace-nowrap font-semibold text-cyan-700 dark:text-cyan-300">
                      {item.localPortName}
                    </td>
                    <td class="py-1.5 px-3 font-medium text-slate-800 dark:text-slate-100">
                      <div class="flex items-center gap-2 min-w-0">
                        {#if item.remoteType === 'net'}
                          <Server class="w-3.5 h-3.5 text-cyan-600 dark:text-cyan-400 shrink-0" aria-hidden="true" />
                        {:else}
                          <Laptop class="w-3.5 h-3.5 text-emerald-600 dark:text-emerald-400 shrink-0" aria-hidden="true" />
                        {/if}
                        <span class="break-words">{item.remoteName}</span>
                      </div>
                    </td>
                    <td class="py-1.5 px-3 text-slate-500 dark:text-slate-400 whitespace-nowrap">
                      {item.remotePollingName}
                    </td>
                    <td class="py-1.5 px-3 whitespace-nowrap">
                      <span class="inline-flex items-center gap-1.5 rounded-md px-2 py-0.5 text-[10px] font-bold uppercase border {getStatusBadgeClass(item.state)}">
                        <span class="h-1.5 w-1.5 rounded-full shrink-0" style="background-color: {getStateColor(item.state)}" aria-hidden="true"></span>
                        {item.stateLabel}
                      </span>
                    </td>
                    <td class="py-1 px-2 text-right whitespace-nowrap">
                      <div class="inline-flex items-center justify-end gap-1">
                        <button
                          type="button"
                          onclick={() => handleEdit(item.line)}
                          title={$_('common.edit')}
                          aria-label={`${$_('common.edit')}: ${item.localPortName} - ${item.remoteName}`}
                          class="action-icon-btn inline-flex min-h-6 min-w-6 items-center justify-center rounded-md p-1 text-cyan-600 dark:text-cyan-400 hover:bg-cyan-50 dark:hover:bg-cyan-950/50 hover:text-cyan-700 dark:hover:text-cyan-300 transition-colors cursor-pointer focus-visible:outline-2 focus-visible:outline-cyan-500"
                        >
                          <Edit3 class="h-3.5 w-3.5" aria-hidden="true" />
                        </button>
                        <button
                          type="button"
                          onclick={() => handleDelete(item.line)}
                          title={$_('line.disconnect')}
                          aria-label={`${$_('line.disconnect')}: ${item.localPortName} - ${item.remoteName}`}
                          class="action-icon-btn inline-flex min-h-6 min-w-6 items-center justify-center rounded-md p-1 text-rose-600 dark:text-rose-400 hover:bg-rose-50 dark:hover:bg-rose-950/50 hover:text-rose-700 dark:hover:text-rose-300 transition-colors cursor-pointer focus-visible:outline-2 focus-visible:outline-rose-500"
                        >
                          <Trash2 class="h-3.5 w-3.5" aria-hidden="true" />
                        </button>
                      </div>
                    </td>
                  </tr>
                {:else}
                  <tr>
                    <td colspan="5" class="py-8 px-4 text-center text-slate-400 dark:text-slate-500">
                      <p class="text-sm font-semibold">{$_('networkLines.noMatch')}</p>
                      <p class="text-xs text-slate-500 mt-1">{$_('networkLines.noMatchDesc')}</p>
                      {#if searchQuery}
                        <button
                          type="button"
                          onclick={handleClearSearch}
                          class="mt-3 inline-flex items-center gap-1 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800 px-3 py-1 text-xs font-medium text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-700 transition-colors cursor-pointer"
                        >
                          {$_('networkLines.clearSearch')}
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
      <div class="flex items-center justify-end border-t border-slate-200 dark:border-slate-800/80 bg-slate-50 dark:bg-slate-900/60 px-6 py-3.5 shrink-0">
        <button
          type="button"
          onclick={handleClose}
          class="px-5 py-2 bg-white dark:bg-slate-800 hover:bg-slate-100 dark:hover:bg-slate-700 border border-slate-300 dark:border-slate-700 rounded-xl text-xs font-semibold text-slate-700 dark:text-slate-200 transition-colors cursor-pointer focus-visible:outline-2 focus-visible:outline-cyan-500"
        >
          {$_('common.close')}
        </button>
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

  @media (pointer: coarse) {
    .action-icon-btn {
      min-block-size: 44px;
      min-inline-size: 44px;
    }
  }
</style>
