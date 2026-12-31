<script lang="ts">
  import { _ } from "svelte-i18n";
  import { Plus, Pencil, Trash2, Check, Minus, RefreshCw } from "@lucide/svelte";
  import {
    fetchDeviceCatalog,
    deleteUserDeviceModel,
    type DeviceCatalogEnt,
  } from "../../api";
  import { refreshDeviceCatalog } from "../../map/map";
  import DeviceCalibrationModal from "../DeviceCalibrationModal.svelte";

  let {
    onSuccess,
    onError,
  }: {
    onSuccess?: (msg: string) => void;
    onError?: (err: string) => void;
  } = $props();

  let deviceModels = $state<DeviceCatalogEnt[]>([]);
  let loading = $state(false);
  let showDeviceEditor = $state(false);
  let editingDeviceModel = $state<DeviceCatalogEnt | undefined>(undefined);
  let confirmDeleteId = $state("");

  $effect(() => {
    loadDeviceModels();
  });

  export const loadDeviceModels = async () => {
    loading = true;
    confirmDeleteId = "";
    try {
      deviceModels = (await fetchDeviceCatalog()) || [];
    } catch (e: any) {
      onError?.(String(e?.message || e || "Failed to load device catalog"));
    } finally {
      loading = false;
    }
  };

  const onAddCustomModel = () => {
    editingDeviceModel = undefined;
    showDeviceEditor = true;
  };

  const onEditCustomModel = (m: DeviceCatalogEnt) => {
    if (!m || m.source !== "user") return;
    editingDeviceModel = m;
    showDeviceEditor = true;
  };

  const onDeleteCustomModel = async (id: string) => {
    confirmDeleteId = "";
    const err = await deleteUserDeviceModel(id);
    if (err) {
      onError?.(err);
      return;
    }
    await loadDeviceModels();
    await refreshDeviceCatalog(id);
    onSuccess?.($_("config.deviceModelDeleted"));
  };

  const onDeviceModelSaved = async (id: string) => {
    await loadDeviceModels();
    await refreshDeviceCatalog(id || undefined);
    onSuccess?.($_("config.deviceModelSaved"));
  };
</script>

<div class="space-y-4">
  <div class="flex flex-wrap items-center justify-between gap-2">
    <div>
      <h4 class="text-sm font-bold text-slate-900 dark:text-white">
        {$_("config.devicePanel")}
      </h4>
      <p class="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
        {$_("config.devicePanelDesc")}
      </p>
    </div>
    <div class="flex items-center gap-2">
      <button
        type="button"
        onclick={loadDeviceModels}
        disabled={loading}
        class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 text-xs font-semibold text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800 transition-colors cursor-pointer disabled:opacity-50"
      >
        <RefreshCw class="w-3.5 h-3.5 {loading ? 'animate-spin' : ''}" />
        {$_("common.reload")}
      </button>
      <button
        type="button"
        onclick={onAddCustomModel}
        class="inline-flex items-center gap-1.5 px-3.5 py-1.5 rounded-xl bg-gradient-to-r from-cyan-600 to-cyan-500 hover:from-cyan-500 hover:to-cyan-400 text-xs font-semibold text-white shadow-md shadow-cyan-600/20 transition-all cursor-pointer"
      >
        <Plus class="w-3.5 h-3.5" />
        {$_("network.customModelNew")}
      </button>
    </div>
  </div>

  <div class="overflow-x-auto rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/60">
    <table class="w-full text-left text-xs text-slate-700 dark:text-slate-200">
      <thead class="bg-slate-100 dark:bg-slate-900 text-[11px] uppercase text-slate-600 dark:text-slate-400 border-b border-slate-200 dark:border-slate-800">
        <tr>
          <th class="px-3 py-2.5">{$_("config.deviceType")}</th>
          <th class="px-3 py-2.5">{$_("network.customModelVendor")}</th>
          <th class="px-3 py-2.5">{$_("network.customModelName")}</th>
          <th class="px-3 py-2.5 text-right">{$_("config.devicePorts")}</th>
          <th class="px-3 py-2.5 text-center">{$_("config.deviceImage")}</th>
          <th class="px-3 py-2.5 text-right">{$_("config.deviceActions")}</th>
        </tr>
      </thead>
      <tbody class="divide-y divide-slate-200 dark:divide-slate-800">
        {#each deviceModels as m (m.id)}
          <tr class="hover:bg-slate-50 dark:hover:bg-slate-900/60">
            <td class="px-3 py-2">
              {#if m.source === "user"}
                <span class="inline-flex items-center px-2 py-0.5 rounded-full text-[10px] font-semibold bg-indigo-500/15 text-indigo-600 dark:text-indigo-300 border border-indigo-500/30">
                  {$_("network.customTag")}
                </span>
              {:else}
                <span class="inline-flex items-center px-2 py-0.5 rounded-full text-[10px] font-semibold bg-slate-500/15 text-slate-600 dark:text-slate-400 border border-slate-500/20">
                  {$_("config.builtinTag")}
                </span>
              {/if}
            </td>
            <td class="px-3 py-2">{m.vendor || "-"}</td>
            <td class="px-3 py-2 font-semibold text-slate-900 dark:text-white">{m.model}</td>
            <td class="px-3 py-2 text-right font-mono">{m.ports ? m.ports.length : 0}</td>
            <td class="px-3 py-2 text-center">
              {#if m.hasImage}
                <Check class="w-4 h-4 text-emerald-500 inline-block" />
              {:else}
                <Minus class="w-4 h-4 text-slate-400 inline-block" />
              {/if}
            </td>
            <td class="px-3 py-2 text-right">
              {#if m.source === "user"}
                {#if confirmDeleteId === m.id}
                  <div class="inline-flex items-center gap-1.5">
                    <button
                      type="button"
                      onclick={() => onDeleteCustomModel(m.id)}
                      class="px-2 py-1 rounded-lg bg-rose-600 hover:bg-rose-500 text-white text-[11px] font-semibold cursor-pointer"
                    >
                      {$_("common.delete")}
                    </button>
                    <button
                      type="button"
                      onclick={() => (confirmDeleteId = "")}
                      class="px-2 py-1 rounded-lg border border-slate-300 dark:border-slate-700 text-[11px] cursor-pointer"
                    >
                      {$_("common.cancel")}
                    </button>
                  </div>
                {:else}
                  <div class="inline-flex items-center gap-1">
                    <button
                      type="button"
                      onclick={() => onEditCustomModel(m)}
                      class="p-1.5 rounded-lg text-cyan-600 dark:text-cyan-400 hover:bg-cyan-50 dark:hover:bg-cyan-950/50 cursor-pointer"
                      title={$_("common.edit")}
                    >
                      <Pencil class="w-3.5 h-3.5" />
                    </button>
                    <button
                      type="button"
                      onclick={() => (confirmDeleteId = m.id)}
                      class="p-1.5 rounded-lg text-rose-600 dark:text-rose-400 hover:bg-rose-50 dark:hover:bg-rose-950/50 cursor-pointer"
                      title={$_("common.delete")}
                    >
                      <Trash2 class="w-3.5 h-3.5" />
                    </button>
                  </div>
                {/if}
              {:else}
                <span class="text-[11px] text-slate-400">-</span>
              {/if}
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
</div>

<DeviceCalibrationModal
  bind:show={showDeviceEditor}
  deviceDef={editingDeviceModel}
  onSaved={onDeviceModelSaved}
/>
