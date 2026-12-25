<script lang="ts">
  import { untrack } from "svelte";
  import { saveLine, deleteLine, type LineEnt, type NodeEnt, type NetworkEnt, type PollingEnt } from "../api";
  import { showConfirm } from "../stores/modalStore";
  import { _ } from "svelte-i18n";
  import { X, Save, GitCommitHorizontal, Trash2, Network, Link, Unlink, Server, Laptop, Activity, Search } from "@lucide/svelte";

  let {
    show = $bindable(false),
    line = $bindable<LineEnt | null>(null),
    nodes = [],
    networks = [],
    pollings = [],
    lines = [],
    onSave = () => {},
    onDelete = () => {}
  } = $props<{
    show: boolean;
    line: LineEnt | null;
    nodes?: NodeEnt[];
    networks?: NetworkEnt[];
    pollings?: PollingEnt[];
    lines?: LineEnt[];
    onSave?: (saved: LineEnt) => void;
    onDelete?: (id: string) => void;
  }>();

  let nodeId1 = $state("");
  let nodeId2 = $state("");
  let pollingId1 = $state("");
  let pollingId2 = $state("");
  let pollingId = $state("");
  let infoPollingFilter = $state("");
  let info = $state("");
  let port = $state("");
  let width = $state(2);
  let lineState = $state("normal");
  let saveError = $state("");
  let isSubmitting = $state(false);

  // Target object helpers
  let isNet1 = $derived(nodeId1.startsWith("NET:"));
  let isNet2 = $derived(nodeId2.startsWith("NET:"));
  let isEditing = $derived(Boolean(line?.id || (line as any)?.ID));
  let currentLineId = $derived(line?.id || (line as any)?.ID || "");

  const getEndpointLabel = (id: string): string => {
    if (!id) return "";
    if (id.startsWith("NET:")) {
      const nid = id.replace("NET:", "");
      const nw = networks.find((n: NetworkEnt) => (n.id || (n as any).ID) === nid);
      return nw?.name || (nw as any)?.Name || nid;
    }
    const nd = nodes.find((n: NodeEnt) => (n.id || (n as any).ID) === id);
    return nd?.name || (nd as any)?.Name || id;
  };

  const getPortUsageMap = (netEndpointId: string): Map<string, string[]> => {
    const usage = new Map<string, string[]>();
    if (!netEndpointId || !lines.length) return usage;
    for (const l of lines) {
      const lid = l.id || (l as any).ID || "";
      if (currentLineId && lid === currentLineId) continue;
      const n1 = l.node_id1 || (l as any).NodeID1 || "";
      const n2 = l.node_id2 || (l as any).NodeID2 || "";
      const p1 = l.polling_id1 || (l as any).PollingID1 || (l as any).port || "";
      const p2 = l.polling_id2 || (l as any).PollingID2 || "";
      if (n1 === netEndpointId && p1) {
        const list = usage.get(p1) || [];
        list.push(getEndpointLabel(n2));
        usage.set(p1, list);
      }
      if (n2 === netEndpointId && p2) {
        const list = usage.get(p2) || [];
        list.push(getEndpointLabel(n1));
        usage.set(p2, list);
      }
    }
    return usage;
  };

  let portUsage1 = $derived(isNet1 ? getPortUsageMap(nodeId1) : new Map<string, string[]>());
  let portUsage2 = $derived(isNet2 ? getPortUsageMap(nodeId2) : new Map<string, string[]>());
  let selectedPort1UsedBy = $derived(isNet1 && pollingId1 ? (portUsage1.get(pollingId1) || []) : []);
  let selectedPort2UsedBy = $derived(isNet2 && pollingId2 ? (portUsage2.get(pollingId2) || []) : []);

  let target1 = $derived(
    isNet1
      ? networks.find((n: NetworkEnt) => (n.id || (n as any).ID) === nodeId1.replace("NET:", ""))
      : nodes.find((n: NodeEnt) => (n.id || (n as any).ID) === nodeId1)
  );

  let target2 = $derived(
    isNet2
      ? networks.find((n: NetworkEnt) => (n.id || (n as any).ID) === nodeId2.replace("NET:", ""))
      : nodes.find((n: NodeEnt) => (n.id || (n as any).ID) === nodeId2)
  );

  let target1Name = $derived(target1?.name || (target1 as any)?.Name || nodeId1 || "-");
  let target2Name = $derived(target2?.name || (target2 as any)?.Name || nodeId2 || "-");

  // Endpoint selector options for new lines
  let nodeEndpointOptions = $derived(
    nodes.map((n: NodeEnt) => ({
      id: n.id || (n as any).ID,
      label: n.ip || (n as any).IP ? `${n.name || (n as any).Name} (${n.ip || (n as any).IP})` : (n.name || (n as any).Name),
    }))
  );
  let networkEndpointOptions = $derived(
    networks.map((n: NetworkEnt) => ({
      id: `NET:${n.id || (n as any).ID}`,
      label: n.name || (n as any).Name,
    }))
  );

  const compareByName = (a: string, b: string) =>
    a.localeCompare(b, undefined, { numeric: true, sensitivity: "base" });

  const sortPollings = (list: PollingEnt[]) =>
    [...list].sort((a, b) => {
      const nameCmp = compareByName(a.name || (a as any).Name || "", b.name || (b as any).Name || "");
      if (nameCmp !== 0) return nameCmp;
      return compareByName(a.type || (a as any).Type || "", b.type || (b as any).Type || "");
    });

  // Available ports or pollings for target 1
  let options1 = $derived.by(() => {
    if (isNet1 && target1) {
      const net = target1 as NetworkEnt;
      return [...(net.ports || [])]
        .sort((a, b) => compareByName(a.name || (a as any).Name || "", b.name || (b as any).Name || ""))
        .map((p) => {
          const pid = p.id || (p as any).ID;
          const usedBy = portUsage1.get(pid);
          const usedSuffix = usedBy && usedBy.length > 0
            ? ` [${$_('line.portInUse', { values: { target: usedBy.join(', ') } })}]`
            : "";
          return {
            id: pid,
            label: `${$_('line.connectPort')}: ${p.name || (p as any).Name}${usedSuffix}`,
          };
        });
    }
    return sortPollings(
      pollings.filter((p: PollingEnt) => (p.node_id || (p as any).NodeID) === nodeId1)
    ).map((p: PollingEnt) => ({
      id: p.id || (p as any).ID,
      label: `${p.name || (p as any).Name} (${p.type || (p as any).Type})`,
    }));
  });

  // Available ports or pollings for target 2
  let options2 = $derived.by(() => {
    if (isNet2 && target2) {
      const net = target2 as NetworkEnt;
      return [...(net.ports || [])]
        .sort((a, b) => compareByName(a.name || (a as any).Name || "", b.name || (b as any).Name || ""))
        .map((p) => {
          const pid = p.id || (p as any).ID;
          const usedBy = portUsage2.get(pid);
          const usedSuffix = usedBy && usedBy.length > 0
            ? ` [${$_('line.portInUse', { values: { target: usedBy.join(', ') } })}]`
            : "";
          return {
            id: pid,
            label: `${$_('line.connectPort')}: ${p.name || (p as any).Name}${usedSuffix}`,
          };
        });
    }
    return sortPollings(
      pollings.filter((p: PollingEnt) => (p.node_id || (p as any).NodeID) === nodeId2)
    ).map((p: PollingEnt) => ({
      id: p.id || (p as any).ID,
      label: `${p.name || (p as any).Name} (${p.type || (p as any).Type})`,
    }));
  });

  // Pollings available for general Info Polling, sorted by name and grouped by endpoint
  let infoPollingGroups = $derived.by(() => {
    const groups: { groupLabel: string; shortName: string; options: { id: string; label: string }[] }[] = [];
    const query = infoPollingFilter.trim().toLowerCase();

    const buildOptions = (targetNodeId: string, targetName: string) =>
      sortPollings(
        pollings.filter((p: PollingEnt) => (p.node_id || (p as any).NodeID) === targetNodeId)
      )
        .map((p: PollingEnt) => {
          const id = p.id || (p as any).ID;
          const label = `[${targetName}] ${p.name || (p as any).Name} (${p.type || (p as any).Type})`;
          return { id, label };
        })
        .filter((opt) => !query || opt.id === pollingId || opt.label.toLowerCase().includes(query));

    if (nodeId1 && !isNet1) {
      const opts = buildOptions(nodeId1, target1Name);
      if (opts.length > 0) {
        groups.push({ groupLabel: `${$_('line.node1')}: ${target1Name}`, shortName: target1Name, options: opts });
      }
    }
    if (nodeId2 && !isNet2 && nodeId2 !== nodeId1) {
      const opts = buildOptions(nodeId2, target2Name);
      if (opts.length > 0) {
        groups.push({ groupLabel: `${$_('line.node2')}: ${target2Name}`, shortName: target2Name, options: opts });
      }
    }
    return groups;
  });

  let infoPollingMatchCount = $derived(
    infoPollingGroups.reduce((sum, g) => sum + g.options.length, 0)
  );

  let previewText = $derived.by(() => {
    const savedPollingId = line?.polling_id || (line as any)?.PollingID || "";
    const pInfo = pollingId && pollingId === savedPollingId ? (line?.polling_info || (line as any)?.PollingInfo || "") : "";
    if (pInfo && info) return `${pInfo} (${info})`;
    return pInfo || info;
  });

  const handleEndpoint1Change = () => {
    pollingId1 = "";
    const validInfo = infoPollingGroups.some((g) => g.options.some((o) => o.id === pollingId));
    if (!validInfo) pollingId = "";
  };

  const handleEndpoint2Change = () => {
    pollingId2 = "";
    const validInfo = infoPollingGroups.some((g) => g.options.some((o) => o.id === pollingId));
    if (!validInfo) pollingId = "";
  };

  $effect(() => {
    if (show) {
      untrack(() => {
        saveError = "";
        isSubmitting = false;
        infoPollingFilter = "";
        if (line) {
          nodeId1 = line.node_id1 || (line as any).NodeID1 || "";
          nodeId2 = line.node_id2 || (line as any).NodeID2 || "";
          pollingId1 = line.polling_id1 || (line as any).PollingID1 || "";
          pollingId2 = line.polling_id2 || (line as any).PollingID2 || "";
          pollingId = line.polling_id || (line as any).PollingID || "";
          info = line.info || (line as any).Info || "";
          port = line.port || (line as any).Port || "";
          width = line.width || (line as any).Width || 2;
          lineState = line.state || (line as any).State || "normal";
        } else {
          nodeId1 = nodes[0]?.id || "";
          nodeId2 = nodes[1]?.id || "";
          pollingId1 = "";
          pollingId2 = "";
          pollingId = "";
          info = "";
          port = "";
          width = 2;
          lineState = "normal";
        }
      });
    }
  });

  const handleConnectOrUpdate = async () => {
    if (isSubmitting) return;
    if (!nodeId1 || !nodeId2) {
      saveError = $_('line.errEndpointsRequired');
      return;
    }
    if (nodeId1 === nodeId2) {
      saveError = $_('line.errDifferentEndpoints');
      return;
    }

    const payload: LineEnt = {
      ...(line || { id: "" }),
      node_id1: nodeId1,
      NodeID1: nodeId1,
      node_id2: nodeId2,
      NodeID2: nodeId2,
      polling_id1: pollingId1,
      PollingID1: pollingId1,
      polling_id2: pollingId2,
      PollingID2: pollingId2,
      polling_id: pollingId,
      PollingID: pollingId,
      info,
      Info: info,
      port,
      Port: port,
      width: Number(width) || 2,
      Width: Number(width) || 2,
      state: lineState,
      State: lineState,
    };

    isSubmitting = true;
    saveError = "";
    try {
      const saved = await saveLine(payload);
      onSave(saved);
      show = false;
    } catch (e: any) {
      saveError = $_('line.saveError') + ": " + (e.message || e);
    } finally {
      isSubmitting = false;
    }
  };

  const handleDisconnect = async () => {
    if (line?.id) {
      const ok = await showConfirm({
        title: $_('common.confirmDelete') || 'ライン切断の確認',
        message: $_('line.disconnectConfirm'),
        type: 'danger',
        confirmText: $_('line.disconnect') || '切断',
      });
      if (ok) {
        try {
          await deleteLine(line.id);
          onDelete(line.id);
          show = false;
        } catch (e: any) {
          saveError = $_('line.disconnectError') + ": " + (e.message || e);
        }
      }
    }
  };
</script>

{#if show}
  <div
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/75 p-4 backdrop-blur-md"
    role="dialog"
    aria-modal="true"
    tabindex="-1"
    onkeydown={(e) => { if (e.key === "Escape" && !isSubmitting) show = false; }}
  >
    <div class="flex h-auto max-h-[90vh] w-full max-w-xl flex-col rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-[#0b1329] shadow-2xl overflow-hidden text-slate-800 dark:text-slate-200">
      <!-- Modal Header (twnoaa style) -->
      <div class="flex items-center justify-between border-b border-slate-200 dark:border-slate-800/80 bg-slate-50 dark:bg-slate-900/60 px-6 py-4 shrink-0">
        <div class="flex items-center gap-3">
          <div class="flex h-9 w-9 items-center justify-center rounded-xl bg-gradient-to-br from-cyan-500/20 to-blue-500/10 border border-cyan-500/30 text-cyan-600 dark:text-cyan-400">
            <GitCommitHorizontal class="h-5 w-5" />
          </div>
          <div>
            <h2 class="text-base font-bold text-slate-900 dark:text-slate-100">{line?.id ? $_('line.editTitle') : $_('line.createTitle')}</h2>
            <p class="text-[11px] text-slate-500 dark:text-slate-400">{$_('line.subtitle')}</p>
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

      <!-- Modal Body -->
      <div class="flex-1 overflow-y-auto p-6 space-y-4 bg-slate-50/60 dark:bg-slate-900/40 text-xs">
        {#if saveError}
          <div class="flex items-center gap-2 rounded-xl border border-rose-200 dark:border-rose-800/40 bg-rose-50 dark:bg-rose-950/40 p-3.5 text-xs font-medium text-rose-700 dark:text-rose-300 shadow-sm">
            <X class="h-4 w-4 text-rose-500 shrink-0" />
            <span>{saveError}</span>
          </div>
        {/if}

        <!-- Connection Endpoints Grid matching twsnmpfk -->
        <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
          <!-- Endpoint 1 -->
          <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/80 p-4 shadow-sm dark:shadow-lg space-y-3">
            <div class="flex items-center gap-2 text-xs font-bold text-slate-800 dark:text-slate-200 border-b border-slate-200 dark:border-slate-800/60 pb-2">
              {#if isNet1}
                <Network class="w-4 h-4 text-cyan-600 dark:text-cyan-400" />
                <span>{$_('line.net1')}</span>
              {:else}
                <Laptop class="w-4 h-4 text-emerald-600 dark:text-emerald-400" />
                <span>{$_('line.node1')}</span>
              {/if}
            </div>
            <div>
              <label for="endpoint-1-name" class="block text-[11px] font-semibold text-slate-600 dark:text-slate-400 mb-1">{$_('line.deviceName')}</label>
              {#if isEditing}
                <div id="endpoint-1-name" class="w-full rounded-xl border border-slate-200 dark:border-slate-800/80 bg-slate-50 dark:bg-slate-950/80 px-3 py-2 text-xs font-semibold text-slate-800 dark:text-slate-100 truncate">
                  {target1Name}
                </div>
              {:else}
                <select
                  id="endpoint-1-name"
                  bind:value={nodeId1}
                  onchange={handleEndpoint1Change}
                  class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-white dark:bg-slate-950 px-3 py-2 text-xs font-semibold text-slate-800 dark:text-slate-100 focus:border-cyan-500 focus:outline-none transition-colors"
                >
                  {#if nodeEndpointOptions.length > 0}
                    <optgroup label={$_('line.nodesGroup')}>
                      {#each nodeEndpointOptions as opt}
                        <option value={opt.id}>{opt.label}</option>
                      {/each}
                    </optgroup>
                  {/if}
                  {#if networkEndpointOptions.length > 0}
                    <optgroup label={$_('line.networksGroup')}>
                      {#each networkEndpointOptions as opt}
                        <option value={opt.id}>{opt.label}</option>
                      {/each}
                    </optgroup>
                  {/if}
                </select>
              {/if}
            </div>
            <div>
              <label for="endpoint-1-polling" class="block text-[11px] font-semibold text-slate-600 dark:text-slate-400 mb-1">
                {isNet1 ? $_('line.connectPort') : $_('line.statusLinkedPolling')}
              </label>
              <select
                id="endpoint-1-polling"
                bind:value={pollingId1}
                class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-white dark:bg-slate-950 px-3 py-2 text-xs font-medium text-slate-800 dark:text-slate-200 focus:border-cyan-500 focus:outline-none transition-colors"
              >
                <option value="">{$_('line.unspecified')}</option>
                {#each options1 as opt}
                  <option value={opt.id}>{opt.label}</option>
                {/each}
              </select>
              {#if selectedPort1UsedBy.length > 0}
                <p class="mt-1.5 text-[11px] font-medium text-amber-600 dark:text-amber-400">
                  {$_('line.portAlreadyConnected', { values: { target: selectedPort1UsedBy.join(', ') } })}
                </p>
              {/if}
            </div>
          </div>

          <!-- Endpoint 2 -->
          <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/80 p-4 shadow-sm dark:shadow-lg space-y-3">
            <div class="flex items-center gap-2 text-xs font-bold text-slate-800 dark:text-slate-200 border-b border-slate-200 dark:border-slate-800/60 pb-2">
              {#if isNet2}
                <Network class="w-4 h-4 text-cyan-600 dark:text-cyan-400" />
                <span>{$_('line.net2')}</span>
              {:else}
                <Laptop class="w-4 h-4 text-emerald-600 dark:text-emerald-400" />
                <span>{$_('line.node2')}</span>
              {/if}
            </div>
            <div>
              <label for="endpoint-2-name" class="block text-[11px] font-semibold text-slate-600 dark:text-slate-400 mb-1">{$_('line.deviceName')}</label>
              {#if isEditing}
                <div id="endpoint-2-name" class="w-full rounded-xl border border-slate-200 dark:border-slate-800/80 bg-slate-50 dark:bg-slate-950/80 px-3 py-2 text-xs font-semibold text-slate-800 dark:text-slate-100 truncate">
                  {target2Name}
                </div>
              {:else}
                <select
                  id="endpoint-2-name"
                  bind:value={nodeId2}
                  onchange={handleEndpoint2Change}
                  class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-white dark:bg-slate-950 px-3 py-2 text-xs font-semibold text-slate-800 dark:text-slate-100 focus:border-cyan-500 focus:outline-none transition-colors"
                >
                  {#if nodeEndpointOptions.length > 0}
                    <optgroup label={$_('line.nodesGroup')}>
                      {#each nodeEndpointOptions as opt}
                        <option value={opt.id}>{opt.label}</option>
                      {/each}
                    </optgroup>
                  {/if}
                  {#if networkEndpointOptions.length > 0}
                    <optgroup label={$_('line.networksGroup')}>
                      {#each networkEndpointOptions as opt}
                        <option value={opt.id}>{opt.label}</option>
                      {/each}
                    </optgroup>
                  {/if}
                </select>
              {/if}
            </div>
            <div>
              <label for="endpoint-2-polling" class="block text-[11px] font-semibold text-slate-600 dark:text-slate-400 mb-1">
                {isNet2 ? $_('line.connectPort') : $_('line.statusLinkedPolling')}
              </label>
              <select
                id="endpoint-2-polling"
                bind:value={pollingId2}
                class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-white dark:bg-slate-950 px-3 py-2 text-xs font-medium text-slate-800 dark:text-slate-200 focus:border-cyan-500 focus:outline-none transition-colors"
              >
                <option value="">{$_('line.unspecified')}</option>
                {#each options2 as opt}
                  <option value={opt.id}>{opt.label}</option>
                {/each}
              </select>
              {#if selectedPort2UsedBy.length > 0}
                <p class="mt-1.5 text-[11px] font-medium text-amber-600 dark:text-amber-400">
                  {$_('line.portAlreadyConnected', { values: { target: selectedPort2UsedBy.join(', ') } })}
                </p>
              {/if}
            </div>
          </div>
        </div>

        <!-- Line Parameters matching twsnmpfk -->
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/80 p-4 shadow-sm dark:shadow-lg space-y-3.5">
          <div class="flex items-center gap-2 text-xs font-bold text-slate-800 dark:text-slate-200 border-b border-slate-200 dark:border-slate-800/60 pb-2">
            <Activity class="w-4 h-4 text-cyan-600 dark:text-cyan-400" />
            <span>{$_('line.attrTitle')}</span>
          </div>

          <div class="grid grid-cols-1 md:grid-cols-2 gap-3.5">
            <div>
              <label for="line-info-polling" class="block text-[11px] font-semibold text-slate-600 dark:text-slate-400 mb-1">{$_('line.infoPolling')}</label>
              <div class="relative mb-1.5">
                <Search class="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-slate-400" />
                <input
                  id="line-info-polling-filter"
                  type="text"
                  bind:value={infoPollingFilter}
                  placeholder={$_('line.infoPollingSearchPlaceholder')}
                  class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-white dark:bg-slate-950 pl-8 pr-7 py-1.5 text-[11px] text-slate-800 dark:text-slate-200 focus:border-cyan-500 focus:outline-none transition-colors"
                />
                {#if infoPollingFilter}
                  <button
                    type="button"
                    aria-label={$_('common.clear')}
                    onclick={() => (infoPollingFilter = "")}
                    class="absolute right-2 top-1/2 -translate-y-1/2 rounded p-0.5 text-slate-400 hover:text-slate-600 dark:hover:text-slate-200 cursor-pointer"
                  >
                    <X class="h-3 w-3" />
                  </button>
                {/if}
              </div>
              <select
                id="line-info-polling"
                bind:value={pollingId}
                class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-white dark:bg-slate-950 px-3 py-2 text-xs font-medium text-slate-800 dark:text-slate-200 focus:border-cyan-500 focus:outline-none transition-colors"
              >
                <option value="">{$_('line.unspecified')}</option>
                {#if infoPollingFilter.trim() && infoPollingMatchCount === 0}
                  <option value="" disabled>{$_('line.infoPollingNoMatch')}</option>
                {/if}
                {#each infoPollingGroups as grp}
                  <optgroup label={grp.groupLabel}>
                    {#each grp.options as opt}
                      <option value={opt.id}>{opt.label}</option>
                    {/each}
                  </optgroup>
                {/each}
              </select>
            </div>

            <div>
              <label for="line-info-text" class="block text-[11px] font-semibold text-slate-600 dark:text-slate-400 mb-1">{$_('line.info')}</label>
              <input
                id="line-info-text"
                type="text"
                placeholder={$_('line.infoPlaceholder')}
                bind:value={info}
                class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-white dark:bg-slate-950 px-3 py-2 text-xs text-slate-800 dark:text-slate-200 focus:border-cyan-500 focus:outline-none transition-colors"
              />
            </div>
          </div>

          <div class="grid grid-cols-1 md:grid-cols-2 gap-3.5 pt-1 items-end">
            <div>
              <label for="line-width" class="block text-[11px] font-semibold text-slate-600 dark:text-slate-400 mb-1">{$_('line.width')}</label>
              <input
                id="line-width"
                type="number"
                min={1}
                max={5}
                bind:value={width}
                class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-white dark:bg-slate-950 px-3 py-2 text-xs font-mono text-cyan-600 dark:text-cyan-400 focus:border-cyan-500 focus:outline-none transition-colors"
              />
            </div>

            {#if previewText}
              <div class="rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950/60 px-3 py-2 text-[11px]">
                <span class="font-semibold text-slate-500 dark:text-slate-400">{$_('line.previewLabel')}: </span>
                <span class="font-mono font-semibold text-cyan-700 dark:text-cyan-300">{previewText}</span>
              </div>
            {/if}
          </div>
        </div>
      </div>

      <!-- Modal Footer -->
      <div class="flex items-center justify-between border-t border-slate-200 dark:border-slate-800/80 bg-slate-50 dark:bg-slate-900/60 px-6 py-3.5 shrink-0">
        {#if line?.id}
          <button
            type="button"
            onclick={handleDisconnect}
            class="flex items-center gap-1.5 rounded-xl border border-rose-200 dark:border-rose-800/50 bg-rose-50 dark:bg-rose-950/40 px-4 py-2 text-xs font-bold text-rose-700 dark:text-rose-300 hover:bg-rose-100 dark:hover:bg-rose-900/60 transition-all cursor-pointer shadow-sm"
          >
            <Unlink class="h-4 w-4" />
            {$_('line.disconnect')}
          </button>
        {:else}
          <div></div>
        {/if}

        <div class="flex items-center gap-3">
          <button
            type="button"
            disabled={isSubmitting}
            onclick={() => (show = false)}
            class="px-4 py-2 bg-white dark:bg-slate-800 hover:bg-slate-100 dark:hover:bg-slate-700 border border-slate-300 dark:border-slate-700 rounded-xl text-xs font-medium text-slate-700 dark:text-slate-300 disabled:opacity-50 disabled:cursor-not-allowed transition-colors cursor-pointer"
          >
            {$_('common.cancel')}
          </button>
          <button
            type="button"
            disabled={isSubmitting}
            onclick={handleConnectOrUpdate}
            class="px-5 py-2.5 bg-gradient-to-r from-cyan-600 to-blue-600 hover:from-cyan-500 hover:to-blue-500 text-white rounded-xl text-xs font-bold shadow-lg shadow-cyan-600/30 flex items-center gap-2 transition-all cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed"
          >
            {#if isSubmitting}
              <Save class="w-4 h-4" />
              <span>{$_('common.saving')}</span>
            {:else if line?.id}
              <Save class="w-4 h-4" />
              {$_('line.update')}
            {:else}
              <Link class="w-4 h-4" />
              {$_('line.connect')}
            {/if}
          </button>
        </div>
      </div>
    </div>
  </div>
{/if}
