<script lang="ts">
  import { onMount } from "svelte";
  import { Network, CalendarOff, Plus, Trash2 } from "@lucide/svelte";
  import { _ } from "svelte-i18n";
  import {
    type MaintenanceWindowEnt,
    fetchMaintenanceWindows,
    saveMaintenanceWindow,
    deleteMaintenanceWindow,
  } from "../../api";

  let {
    pollInt = $bindable(60),
    timeout = $bindable(1),
    retry = $bindable(1),
    snmpMode = $bindable("v2c"),
    community = $bindable("public"),
    snmpUser = $bindable(""),
    snmpPassword = $bindable(""),
  }: {
    pollInt: number;
    timeout: number;
    retry: number;
    snmpMode: string;
    community: string;
    snmpUser: string;
    snmpPassword: string;
  } = $props();

  let windows = $state<MaintenanceWindowEnt[]>([]);
  let mwName = $state("");
  let mwTargetType = $state<"all" | "group" | "node">("all");
  let mwTargetID = $state("");
  let mwDurationHours = $state(2);
  let mwBusy = $state(false);

  const loadWindows = async () => {
    try {
      windows = await fetchMaintenanceWindows();
    } catch {}
  };

  onMount(() => {
    loadWindows();
  });

  const handleAddWindow = async () => {
    if (!mwName.trim()) return;
    mwBusy = true;
    try {
      const nowMs = Date.now();
      const startNs = nowMs * 1_000_000;
      const endNs = (nowMs + Math.max(1, mwDurationHours) * 3600 * 1000) * 1_000_000;
      await saveMaintenanceWindow({
        name: mwName.trim(),
        target_type: mwTargetType,
        target_id: mwTargetType === "all" ? "" : mwTargetID.trim(),
        start_time: startNs,
        end_time: endNs,
        enabled: true,
      });
      mwName = "";
      mwTargetID = "";
      await loadWindows();
    } finally {
      mwBusy = false;
    }
  };

  const handleDeleteWindow = async (id: string) => {
    mwBusy = true;
    try {
      await deleteMaintenanceWindow(id);
      await loadWindows();
    } finally {
      mwBusy = false;
    }
  };
</script>

<div class="space-y-6">
  <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/80 p-5 shadow-sm dark:shadow-lg space-y-4">
    <h3 class="text-sm font-bold text-slate-900 dark:text-slate-100 flex items-center gap-2 border-b border-slate-200 dark:border-slate-800 pb-3">
      <Network class="w-4 h-4 text-cyan-500 dark:text-cyan-400" />
      {$_('config.pollingSnmpTitle')}
    </h3>
    <div class="grid grid-cols-1 md:grid-cols-3 gap-4">
      <div>
        <label for="poll-int" class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">{$_('config.pollInt')}</label>
        <input
          id="poll-int"
          type="number"
          min={5}
          bind:value={pollInt}
          class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs font-mono text-cyan-600 dark:text-cyan-400 focus:border-cyan-500 focus:outline-none"
        />
      </div>
      <div>
        <label for="poll-timeout" class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">{$_('config.timeout')}</label>
        <input
          id="poll-timeout"
          type="number"
          min={1}
          bind:value={timeout}
          class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs font-mono text-cyan-600 dark:text-cyan-400 focus:border-cyan-500 focus:outline-none"
        />
      </div>
      <div>
        <label for="poll-retry" class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">{$_('config.retry')}</label>
        <input
          id="poll-retry"
          type="number"
          min={0}
          bind:value={retry}
          class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs font-mono text-cyan-600 dark:text-cyan-400 focus:border-cyan-500 focus:outline-none"
        />
      </div>
    </div>

    <div class="grid grid-cols-1 md:grid-cols-2 gap-4 pt-2">
      <div>
        <label for="snmp-mode" class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">{$_('config.snmpMode')}</label>
        <select
          id="snmp-mode"
          bind:value={snmpMode}
          class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs font-medium text-slate-800 dark:text-slate-200 focus:border-cyan-500 focus:outline-none"
        >
          <option value="v2c">SNMP v2c</option>
          <option value="v3">SNMP v3</option>
          <option value="v1">SNMP v1</option>
        </select>
      </div>
      {#if snmpMode !== "v3"}
        <div>
          <label for="snmp-comm" class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">{$_('config.community')}</label>
          <input
            id="snmp-comm"
            type="text"
            bind:value={community}
            class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs font-medium text-slate-800 dark:text-slate-200 focus:border-cyan-500 focus:outline-none"
          />
        </div>
      {/if}
    </div>

    {#if snmpMode === "v3"}
      <div class="grid grid-cols-1 md:grid-cols-2 gap-4 pt-2 border-t border-slate-200 dark:border-slate-800/60">
        <div>
          <label for="snmp-user" class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">{$_('node.snmpUser')}</label>
          <input
            id="snmp-user"
            type="text"
            bind:value={snmpUser}
            class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs font-medium text-slate-800 dark:text-slate-200 focus:border-cyan-500 focus:outline-none"
          />
        </div>
        <div>
          <label for="snmp-pwd" class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">{$_('node.snmpPassword')}</label>
          <input
            id="snmp-pwd"
            name="snmp-v3-password"
            type="password"
            autocomplete="new-password"
            bind:value={snmpPassword}
            class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs font-medium text-slate-800 dark:text-slate-200 focus:border-cyan-500 focus:outline-none"
          />
        </div>
      </div>
    {/if}
  </div>

  <!-- Maintenance Windows (Alert Suppression) -->
  <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/80 p-5 shadow-sm dark:shadow-lg space-y-4">
    <h3 class="text-sm font-bold text-slate-900 dark:text-slate-100 flex items-center gap-2 border-b border-slate-200 dark:border-slate-800 pb-3">
      <CalendarOff class="w-4 h-4 text-amber-500" />
      {$_('config.maintenanceTitle')}
    </h3>
    <p class="text-[11px] text-slate-600 dark:text-slate-400">{$_('config.maintenanceDesc')}</p>

    <div class="grid gap-3 sm:grid-cols-[2fr_1fr_2fr_1fr_auto] items-end rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950/50 p-3">
      <div class="space-y-1">
        <label for="mw-name" class="block text-[11px] font-semibold text-slate-600 dark:text-slate-400">{$_('config.mwName')}</label>
        <input id="mw-name" type="text" bind:value={mwName} placeholder="Switch Upgrade" class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-2.5 py-1.5 text-xs text-slate-900 dark:text-slate-100" />
      </div>
      <div class="space-y-1">
        <label for="mw-type" class="block text-[11px] font-semibold text-slate-600 dark:text-slate-400">{$_('config.mwTargetType')}</label>
        <select id="mw-type" bind:value={mwTargetType} class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-2.5 py-1.5 text-xs text-slate-900 dark:text-slate-100">
          <option value="all">ALL</option>
          <option value="group">Group</option>
          <option value="node">Node</option>
        </select>
      </div>
      <div class="space-y-1">
        <label for="mw-target" class="block text-[11px] font-semibold text-slate-600 dark:text-slate-400">{$_('config.mwTargetID')}</label>
        <input id="mw-target" type="text" bind:value={mwTargetID} disabled={mwTargetType === 'all'} placeholder={mwTargetType === 'group' ? 'core' : 'node-name'} class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-2.5 py-1.5 text-xs text-slate-900 dark:text-slate-100 disabled:opacity-40" />
      </div>
      <div class="space-y-1">
        <label for="mw-hours" class="block text-[11px] font-semibold text-slate-600 dark:text-slate-400">{$_('config.mwHours')}</label>
        <input id="mw-hours" type="number" min="1" max="168" bind:value={mwDurationHours} class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-2.5 py-1.5 text-xs text-slate-900 dark:text-slate-100" />
      </div>
      <button
        type="button"
        onclick={handleAddWindow}
        disabled={mwBusy || !mwName.trim()}
        class="inline-flex items-center justify-center gap-1.5 rounded-lg border border-amber-300 dark:border-amber-800/60 bg-amber-50 dark:bg-amber-950/40 px-3 py-1.5 text-xs font-bold text-amber-800 dark:text-amber-300 hover:bg-amber-100 cursor-pointer disabled:opacity-40"
      >
        <Plus class="w-3.5 h-3.5" />
        <span>{$_('config.mwAddBtn')}</span>
      </button>
    </div>

    {#if windows.length > 0}
      <div class="overflow-x-auto rounded-xl border border-slate-200 dark:border-slate-800">
        <table class="w-full text-left text-xs">
          <thead class="bg-slate-100 dark:bg-slate-800/80 text-slate-600 dark:text-slate-300">
            <tr>
              <th class="px-3 py-2 font-semibold">{$_('config.mwName')}</th>
              <th class="px-3 py-2 font-semibold">Target</th>
              <th class="px-3 py-2 font-semibold">Until</th>
              <th class="px-3 py-2 font-semibold text-right">{$_('common.actions')}</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-200/80 dark:divide-slate-800/40">
            {#each windows as w}
              <tr>
                <td class="px-3 py-2 font-semibold text-slate-800 dark:text-slate-200">{w.name}</td>
                <td class="px-3 py-2 font-mono text-[11px]">{w.target_type}{w.target_id ? `:${w.target_id}` : ''}</td>
                <td class="px-3 py-2 font-mono text-[11px]">{new Date(Math.floor(w.end_time / 1_000_000)).toLocaleString()}</td>
                <td class="px-3 py-2 text-right">
                  <button type="button" onclick={() => handleDeleteWindow(w.id)} class="rounded p-1 text-rose-600 hover:bg-rose-100 dark:hover:bg-rose-950/40 cursor-pointer">
                    <Trash2 class="w-3.5 h-3.5" />
                  </button>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  </div>
</div>
