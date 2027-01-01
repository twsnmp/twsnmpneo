<script lang="ts">
  import {
    uploadBackImage,
    deleteBackImage,
    fetchTopologyNetJSON,
    fetchTopologyPlantUML,
    fetchTopologySnapshots,
    createTopologySnapshot,
    deleteTopologySnapshot,
    fetchTopologyDiff,
    fetchSystemInfo,
    clearMapElements,
    type TopologySnapshotEnt,
    type TopologyDiffResp,
    type UserEnt,
  } from "../../api";
  import {
    Sliders,
    Image,
    Link,
    Unlink,
    Maximize2,
    Upload,
    Trash2,
    FileUp,
    Download,
    Camera,
    GitCompare,
    RefreshCw,
    AlertTriangle,
    ChevronDown,
    ChevronRight,
    Loader2,
    X,
  } from "@lucide/svelte";
  import { onMount } from "svelte";
  import { _ } from "svelte-i18n";

  let {
    mapName = $bindable("TWSNMP NEO"),
    mapSize = $bindable(0),
    iconSize = $bindable(3),
    backImageX = $bindable(0),
    backImageY = $bindable(0),
    backImageW = $bindable(800),
    backImageH = $bindable(600),
    backImagePath = $bindable(""),
    imgNaturalW = $bindable(0),
    imgNaturalH = $bindable(0),
    lockRatio = $bindable(true),
    currentUser = null,
    onOpenImportMap,
    onError,
    onSuccess,
    onMapCleared,
  }: {
    mapName: string;
    mapSize: number;
    iconSize: number;
    backImageX: number;
    backImageY: number;
    backImageW: number;
    backImageH: number;
    backImagePath: string;
    imgNaturalW: number;
    imgNaturalH: number;
    lockRatio: boolean;
    currentUser?: UserEnt | null;
    onOpenImportMap?: () => void;
    onError?: (msg: string) => void;
    onSuccess?: (msg: string) => void;
    onMapCleared?: () => void;
  } = $props();

  const CLEAR_CONFIRM_PHRASE = "CLEAR MAP";
  let showDangerZone = $state(false);
  let showClearModal = $state(false);
  let clearLoadingCounts = $state(false);
  let clearSubmitting = $state(false);
  let clearPhrase = $state("");
  let clearAckChecked = $state(false);
  let clearPollingLogs = $state(true);
  let clearCounts = $state({
    nodes: 0,
    networks: 0,
    drawItems: 0,
    lines: 0,
    pollings: 0,
  });

  const isAdmin = $derived(currentUser?.role === "admin");
  const canExecuteClear = $derived(
    !clearSubmitting &&
      clearAckChecked &&
      clearPhrase.trim() === CLEAR_CONFIRM_PHRASE,
  );

  const openClearMapModal = async () => {
    clearPhrase = "";
    clearAckChecked = false;
    clearPollingLogs = true;
    showClearModal = true;
    clearLoadingCounts = true;
    try {
      const info = await fetchSystemInfo();
      clearCounts = {
        nodes: info.node_count ?? 0,
        networks: info.network_count ?? 0,
        drawItems: info.draw_item_count ?? 0,
        lines: info.line_count ?? 0,
        pollings: info.poll_count ?? 0,
      };
    } catch {
      // Keep default counts if fetch fails
    } finally {
      clearLoadingCounts = false;
    }
  };

  const handleExecuteClearMap = async () => {
    if (!canExecuteClear) return;
    clearSubmitting = true;
    try {
      const resp = await clearMapElements(clearPhrase.trim(), clearPollingLogs);
      showClearModal = false;
      clearPhrase = "";
      clearAckChecked = false;
      const d = resp.deleted;
      onSuccess?.(
        $_("config.clearMapSuccess", {
          values: {
            nodes: d.nodes,
            networks: d.networks,
            items: d.draw_items,
            lines: d.lines,
            pollings: d.pollings,
          },
        }),
      );
      onMapCleared?.();
    } catch (e: any) {
      onError?.(`${$_("config.clearMapFailed")}: ${e?.message || e}`);
    } finally {
      clearSubmitting = false;
    }
  };

  let backImageUploading = $state(false);
  let backImageFileInput: HTMLInputElement | null = $state(null);

  // NetJSON & Topology Snapshots / Diff state
  let snapshots = $state<TopologySnapshotEnt[]>([]);
  let snapshotLabel = $state("");
  let topologyBusy = $state(false);
  let topologyStatusMsg = $state("");
  let diffResult = $state<TopologyDiffResp | null>(null);

  const loadSnapshots = async () => {
    try {
      snapshots = await fetchTopologySnapshots();
    } catch (e: any) {
      onError?.(e?.message || String(e));
    }
  };

  onMount(() => {
    loadSnapshots();
  });

  const handleDownloadNetJSON = async () => {
    topologyBusy = true;
    topologyStatusMsg = "";
    try {
      const graph = await fetchTopologyNetJSON(true);
      const blob = new Blob([JSON.stringify(graph, null, 2)], { type: "application/json" });
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `twsnmp-topology-netjson-${new Date().toISOString().slice(0, 19).replace(/[:T]/g, "-")}.json`;
      document.body.appendChild(a);
      a.click();
      document.body.removeChild(a);
      URL.revokeObjectURL(url);
      topologyStatusMsg = $_("config.netjsonDownloaded");
    } catch (e: any) {
      onError?.(e?.message || String(e));
    } finally {
      topologyBusy = false;
    }
  };

  const handleDownloadPlantUML = async () => {
    topologyBusy = true;
    topologyStatusMsg = "";
    try {
      const puml = await fetchTopologyPlantUML();
      const blob = new Blob([puml], { type: "text/plain;charset=utf-8" });
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `twsnmp-topology-nwdiag-${new Date().toISOString().slice(0, 19).replace(/[:T]/g, "-")}.puml`;
      document.body.appendChild(a);
      a.click();
      document.body.removeChild(a);
      URL.revokeObjectURL(url);
      topologyStatusMsg = $_("config.plantumlDownloaded") || "PlantUML (nwdiag) をダウンロードしました。";
    } catch (e: any) {
      onError?.(e?.message || String(e));
    } finally {
      topologyBusy = false;
    }
  };

  const handleCreateSnapshot = async () => {
    topologyBusy = true;
    topologyStatusMsg = "";
    try {
      await createTopologySnapshot(snapshotLabel.trim());
      snapshotLabel = "";
      await loadSnapshots();
      topologyStatusMsg = $_("config.snapshotCreated");
    } catch (e: any) {
      onError?.(e?.message || String(e));
    } finally {
      topologyBusy = false;
    }
  };

  const handleDeleteSnapshot = async (id: string) => {
    topologyBusy = true;
    try {
      await deleteTopologySnapshot(id);
      if (diffResult?.from === id) {
        diffResult = null;
      }
      await loadSnapshots();
    } catch (e: any) {
      onError?.(e?.message || String(e));
    } finally {
      topologyBusy = false;
    }
  };

  const handleCompareDiff = async (fromId = "latest") => {
    topologyBusy = true;
    topologyStatusMsg = "";
    try {
      diffResult = await fetchTopologyDiff(fromId, "current");
    } catch (e: any) {
      onError?.(e?.message || String(e));
    } finally {
      topologyBusy = false;
    }
  };

  const formatSnapTime = (ns: number) => {
    if (!ns) return "-";
    return new Date(Math.floor(ns / 1_000_000)).toLocaleString();
  };

  let curMapW = $derived(
    mapSize === 1 ? 2894 : mapSize === 2 ? 4093 : (typeof window !== "undefined" && window.screen?.width > 4000 ? 5000 : 2500)
  );
  let curMapH = $derived(mapSize === 1 ? 4093 : mapSize === 2 ? 2894 : 5000);

  let previewScale = $derived(
    Math.min(
      340 / (curMapW || 2500),
      150 / (curMapH || 5000)
    )
  );
  let previewCanvasW = $derived(Math.max(40, Math.round((curMapW || 2500) * previewScale)));
  let previewCanvasH = $derived(Math.max(40, Math.round((curMapH || 5000) * previewScale)));

  function updateImageNaturalSize(src: string, forceResetSize: boolean = false) {
    if (!src) {
      imgNaturalW = 0;
      imgNaturalH = 0;
      return;
    }
    const img = new window.Image();
    img.onload = () => {
      imgNaturalW = img.naturalWidth;
      imgNaturalH = img.naturalHeight;
      if (forceResetSize || !backImageW || !backImageH || backImageW <= 0 || backImageH <= 0) {
        backImageW = img.naturalWidth;
        backImageH = img.naturalHeight;
      }
    };
    img.src = src;
  }

  function handleWidthChange(e: Event) {
    const val = parseInt((e.target as HTMLInputElement).value, 10) || 0;
    backImageW = val;
    if (lockRatio && imgNaturalW > 0 && imgNaturalH > 0 && val > 0) {
      backImageH = Math.round((val * imgNaturalH) / imgNaturalW);
    }
  }

  function handleHeightChange(e: Event) {
    const val = parseInt((e.target as HTMLInputElement).value, 10) || 0;
    backImageH = val;
    if (lockRatio && imgNaturalW > 0 && imgNaturalH > 0 && val > 0) {
      backImageW = Math.round((val * imgNaturalW) / imgNaturalH);
    }
  }

  function resetToOriginalSize() {
    if (imgNaturalW > 0 && imgNaturalH > 0) {
      backImageW = imgNaturalW;
      backImageH = imgNaturalH;
    }
  }

  function setScaleMultiplier(mult: number) {
    if (imgNaturalW > 0 && imgNaturalH > 0) {
      backImageW = Math.round(imgNaturalW * mult);
      backImageH = Math.round(imgNaturalH * mult);
    }
  }

  function fitToMapWidth() {
    if (curMapW > 0) {
      backImageW = curMapW;
      if (imgNaturalW > 0 && imgNaturalH > 0) {
        backImageH = Math.round((curMapW * imgNaturalH) / imgNaturalW);
      }
    }
  }

  function centerOnMap() {
    backImageX = Math.max(0, Math.round((curMapW - backImageW) / 2));
    backImageY = Math.max(0, Math.round((curMapH - backImageH) / 2));
  }

  function alignTopLeft() {
    backImageX = 0;
    backImageY = 0;
  }

  async function handleUploadBackImageFile(e: Event) {
    const target = e.target as HTMLInputElement;
    if (!target.files || target.files.length === 0) return;
    backImageUploading = true;
    try {
      const file = target.files[0];
      const localUrl = URL.createObjectURL(file);
      updateImageNaturalSize(localUrl, true);
      const res = await uploadBackImage(file);
      if (res?.path) {
        backImagePath = res.path;
      }
    } catch (err: any) {
      onError?.(`${$_('config.backImageUploadFailed')}: ${err.message || err}`);
    } finally {
      backImageUploading = false;
    }
  }

  async function handleClearBackImage() {
    backImagePath = "";
    imgNaturalW = 0;
    imgNaturalH = 0;
    backImageX = 0;
    backImageY = 0;
    backImageW = 0;
    backImageH = 0;
    await deleteBackImage().catch(console.error);
    if (typeof window !== "undefined") {
      window.dispatchEvent(new CustomEvent("twsnmp:reload-map"));
    }
  }
</script>

<div class="space-y-6">
  <!-- Map Base Settings -->
  <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/80 p-5 shadow-sm dark:shadow-lg space-y-4">
    <h3 class="text-sm font-bold text-slate-900 dark:text-slate-100 flex items-center gap-2 border-b border-slate-200 dark:border-slate-800 pb-3">
      <Sliders class="w-4 h-4 text-cyan-500 dark:text-cyan-400" />
      {$_('config.tabMapTitle')}
    </h3>
    <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
      <div>
        <label for="map-name" class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">{$_('config.mapName')}</label>
        <input
          id="map-name"
          type="text"
          bind:value={mapName}
          class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs font-medium text-slate-800 dark:text-slate-200 focus:border-cyan-500 focus:outline-none"
        />
      </div>
      <div>
        <label for="map-size" class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">{$_('config.mapSize')}</label>
        <select
          id="map-size"
          bind:value={mapSize}
          class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs font-medium text-slate-800 dark:text-slate-200 focus:border-cyan-500 focus:outline-none"
        >
          <option value={0}>{$_('config.mapSizeAuto')}</option>
          <option value={1}>A4P (2894x4093)</option>
          <option value={2}>A4L (4093x2894)</option>
        </select>
      </div>
    </div>

    <div class="grid grid-cols-1 gap-4 pt-1">
      <div>
        <label for="icon-size" class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">
          {$_('config.iconSize')}: <span class="font-mono text-cyan-600 dark:text-cyan-400">{iconSize}</span> ({$_('config.iconSizeDesc')})
        </label>
        <input
          id="icon-size"
          type="range"
          min={1}
          max={5}
          bind:value={iconSize}
          class="w-full accent-cyan-500 cursor-pointer"
        />
      </div>
    </div>
  </div>

  <!-- Background Image Section -->
  <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/80 p-5 shadow-sm dark:shadow-lg space-y-4">
    <div class="flex items-center justify-between border-b border-slate-200 dark:border-slate-800 pb-3">
      <div class="flex items-center gap-2">
        <Image class="w-4 h-4 text-cyan-500 dark:text-cyan-400" />
        <h3 class="text-sm font-bold text-slate-900 dark:text-slate-100">
          {$_('config.backImageTitle')}
        </h3>
        {#if imgNaturalW > 0}
          <span class="text-[11px] text-slate-500 dark:text-slate-400 font-mono">
            ({$_('config.originalSize')}: {imgNaturalW} × {imgNaturalH} px)
          </span>
        {/if}
      </div>
      {#if backImagePath}
        <span class="inline-flex items-center gap-1.5 rounded-full border border-cyan-500/30 bg-cyan-500/10 px-2.5 py-0.5 text-[10px] font-semibold text-cyan-600 dark:text-cyan-400">
          {$_('config.backImageConfigured')}
        </span>
      {/if}
    </div>

    <!-- Dimension and Position Controls -->
    <div class="space-y-3">
      <div class="grid grid-cols-2 sm:grid-cols-4 gap-3">
        <div>
          <label for="bg-x" class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1">X (px)</label>
          <input
            id="bg-x"
            type="number"
            bind:value={backImageX}
            class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3 py-1.5 text-xs font-mono text-cyan-600 dark:text-cyan-400 focus:border-cyan-500 focus:outline-none"
          />
        </div>
        <div>
          <label for="bg-y" class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1">Y (px)</label>
          <input
            id="bg-y"
            type="number"
            bind:value={backImageY}
            class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3 py-1.5 text-xs font-mono text-cyan-600 dark:text-cyan-400 focus:border-cyan-500 focus:outline-none"
          />
        </div>
        <div>
          <div class="flex items-center justify-between mb-1">
            <label for="bg-w" class="text-xs font-semibold text-slate-600 dark:text-slate-400">{$_('drawItem.width')}</label>
            <button
              type="button"
              onclick={() => (lockRatio = !lockRatio)}
              title={lockRatio ? $_('config.unlockRatio') : $_('config.lockRatio')}
              class="text-[10px] p-0.5 rounded transition-colors {lockRatio ? 'text-cyan-600 dark:text-cyan-400 hover:text-cyan-500' : 'text-slate-400 hover:text-slate-600'}"
            >
              {#if lockRatio}
                <Link class="w-3.5 h-3.5" />
              {:else}
                <Unlink class="w-3.5 h-3.5" />
              {/if}
            </button>
          </div>
          <input
            id="bg-w"
            type="number"
            value={backImageW}
            oninput={handleWidthChange}
            class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3 py-1.5 text-xs font-mono text-cyan-600 dark:text-cyan-400 focus:border-cyan-500 focus:outline-none"
          />
        </div>
        <div>
          <label for="bg-h" class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1">{$_('drawItem.height')}</label>
          <input
            id="bg-h"
            type="number"
            value={backImageH}
            oninput={handleHeightChange}
            class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3 py-1.5 text-xs font-mono text-cyan-600 dark:text-cyan-400 focus:border-cyan-500 focus:outline-none"
          />
        </div>
      </div>

      <!-- Quick Presets -->
      {#if backImagePath}
        <div class="flex flex-wrap items-center gap-1.5 pt-1 text-[11px]">
          <span class="text-slate-500 font-medium">{$_('config.presets')}:</span>
          <button
            type="button"
            onclick={resetToOriginalSize}
            class="px-2 py-0.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 hover:bg-slate-100 dark:hover:bg-slate-800 text-slate-700 dark:text-slate-300 transition-colors"
          >
            100% ({$_('config.originalSize')})
          </button>
          <button
            type="button"
            onclick={() => setScaleMultiplier(0.5)}
            class="px-2 py-0.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 hover:bg-slate-100 dark:hover:bg-slate-800 text-slate-700 dark:text-slate-300 transition-colors"
          >
            50%
          </button>
          <button
            type="button"
            onclick={() => setScaleMultiplier(2.0)}
            class="px-2 py-0.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 hover:bg-slate-100 dark:hover:bg-slate-800 text-slate-700 dark:text-slate-300 transition-colors"
          >
            200%
          </button>
          <button
            type="button"
            onclick={fitToMapWidth}
            class="px-2 py-0.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 hover:bg-slate-100 dark:hover:bg-slate-800 text-slate-700 dark:text-slate-300 transition-colors"
          >
            {$_('config.fitMapWidth')}
          </button>
          <span class="text-slate-300 dark:text-slate-700">|</span>
          <button
            type="button"
            onclick={alignTopLeft}
            class="px-2 py-0.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 hover:bg-slate-100 dark:hover:bg-slate-800 text-slate-700 dark:text-slate-300 transition-colors"
          >
            (0, 0)
          </button>
          <button
            type="button"
            onclick={centerOnMap}
            class="px-2 py-0.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 hover:bg-slate-100 dark:hover:bg-slate-800 text-slate-700 dark:text-slate-300 transition-colors"
          >
            {$_('config.centerMap')}
          </button>
        </div>

        <!-- Mini Canvas Placement Visualizer -->
        <div class="rounded-xl border border-slate-200 dark:border-slate-800/80 bg-slate-50 dark:bg-slate-950 p-3 space-y-2">
          <div class="flex items-center justify-between text-[11px] text-slate-500 dark:text-slate-400">
            <span class="font-semibold flex items-center gap-1.5">
              <Maximize2 class="w-3.5 h-3.5 text-cyan-500" />
              {$_('config.placementPreview')}
            </span>
            <span class="font-mono text-[10px]">
              {$_('config.mapCanvas')} {curMapW} × {curMapH} px
            </span>
          </div>

          {#if backImageW <= 0 || backImageH <= 0}
            <div class="text-[11px] text-amber-500 dark:text-amber-400 bg-amber-500/10 border border-amber-500/20 rounded-lg p-2">
              {$_('config.backImageZeroWarning')}
            </div>
          {/if}

          <!-- Simulated miniature map canvas container -->
          <div class="relative w-full h-44 rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-100 dark:bg-slate-900/60 overflow-hidden flex items-center justify-center p-3">
            <!-- Canvas Boundary Visual -->
            <div
              class="relative bg-white dark:bg-slate-950 border-2 border-slate-400 dark:border-slate-600 rounded shadow-md overflow-hidden transition-all"
              style="width: {previewCanvasW}px; height: {previewCanvasH}px;"
            >
              <!-- Placed Image Visual Box -->
              <div
                class="absolute border-2 border-cyan-500 bg-cyan-500/20 overflow-hidden transition-all flex items-center justify-center"
                style="
                  left: {((Number(backImageX) || 0) / curMapW) * 100}%;
                  top: {((Number(backImageY) || 0) / curMapH) * 100}%;
                  width: {((Number(backImageW) || 0) / curMapW) * 100}%;
                  height: {((Number(backImageH) || 0) / curMapH) * 100}%;
                "
              >
                <img src={backImagePath} alt="BackImage" class="w-full h-full object-fill opacity-75 pointer-events-none" />
              </div>
            </div>
          </div>
        </div>
      {/if}
    </div>

    <div class="flex items-center gap-3 pt-2">
      <input
        type="file"
        accept="image/*"
        bind:this={backImageFileInput}
        onchange={handleUploadBackImageFile}
        class="hidden"
        id="backimage-file-input"
      />
      <label
        for="backimage-file-input"
        class="flex items-center gap-1.5 rounded-xl border border-cyan-500/30 bg-cyan-500/10 hover:bg-cyan-500/20 px-3.5 py-2 text-xs font-semibold text-cyan-600 dark:text-cyan-300 transition-colors cursor-pointer {backImageUploading ? 'opacity-50 pointer-events-none' : ''}"
      >
        <Upload class="w-3.5 h-3.5" />
        <span>{backImageUploading ? $_('common.loading') : $_('config.backImageSelect')}</span>
      </label>

      {#if backImagePath}
        <button
          type="button"
          onclick={handleClearBackImage}
          class="flex items-center gap-1.5 rounded-xl border border-rose-500/30 bg-rose-500/10 hover:bg-rose-500/20 px-3 py-2 text-xs font-semibold text-rose-600 dark:text-rose-300 transition-colors cursor-pointer"
        >
          <Trash2 class="w-3.5 h-3.5" />
          <span>{$_('config.backImageClear')}</span>
        </button>
      {/if}
    </div>
  </div>

  <!-- Map Import Section -->
  <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/80 p-5 shadow-sm dark:shadow-lg space-y-3">
    <div class="flex items-center justify-between border-b border-slate-200 dark:border-slate-800 pb-3">
      <h3 class="text-sm font-bold text-slate-900 dark:text-slate-100 flex items-center gap-2">
        <FileUp class="w-4 h-4 text-cyan-500 dark:text-cyan-400" />
        {$_('config.importMapTitle')}
      </h3>
    </div>
    <p class="text-[11px] text-slate-600 dark:text-slate-400 leading-relaxed">
      {$_('config.importMapDesc')}
    </p>
    <div class="pt-1">
      <button
        type="button"
        onclick={() => onOpenImportMap?.()}
        class="flex items-center gap-2 rounded-xl border border-cyan-500/40 bg-cyan-50 dark:bg-cyan-950/40 px-4 py-2 text-xs font-bold text-cyan-700 dark:text-cyan-300 hover:bg-cyan-100 dark:hover:bg-cyan-900/50 transition-colors cursor-pointer"
      >
        <FileUp class="w-4 h-4" />
        <span>{$_('config.importMapButton')}</span>
      </button>
    </div>
  </div>

  <!-- NetJSON Export / Topology Snapshots & Diff -->
  <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/80 p-5 shadow-sm dark:shadow-lg space-y-4">
    <div class="flex items-center justify-between border-b border-slate-200 dark:border-slate-800 pb-3">
      <h3 class="text-sm font-bold text-slate-900 dark:text-slate-100 flex items-center gap-2">
        <GitCompare class="w-4 h-4 text-emerald-500 dark:text-emerald-400" />
        {$_('config.netjsonSectionTitle')}
      </h3>
      <button
        type="button"
        onclick={loadSnapshots}
        disabled={topologyBusy}
        class="inline-flex items-center gap-1 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800 px-2.5 py-1 text-[11px] font-semibold text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-700 transition-colors cursor-pointer"
      >
        <RefreshCw class="w-3 h-3" />
        <span>{$_('common.reload')}</span>
      </button>
    </div>

    <p class="text-[11px] text-slate-600 dark:text-slate-400 leading-relaxed">
      {$_('config.netjsonSectionDesc')}
    </p>

    <!-- Action Bar -->
    <div class="flex flex-wrap items-center gap-2">
      <button
        type="button"
        onclick={handleDownloadNetJSON}
        disabled={topologyBusy}
        class="inline-flex items-center gap-1.5 rounded-xl border border-blue-300 dark:border-blue-800/60 bg-blue-50 dark:bg-blue-950/40 px-3.5 py-2 text-xs font-bold text-blue-800 dark:text-blue-300 hover:bg-blue-100 dark:hover:bg-blue-900/40 transition-colors cursor-pointer disabled:opacity-40"
      >
        <Download class="w-3.5 h-3.5" />
        <span>{$_('config.netjsonDownloadBtn')}</span>
      </button>

      <button
        type="button"
        onclick={handleDownloadPlantUML}
        disabled={topologyBusy}
        class="inline-flex items-center gap-1.5 rounded-xl border border-cyan-300 dark:border-cyan-800/60 bg-cyan-50 dark:bg-cyan-950/40 px-3.5 py-2 text-xs font-bold text-cyan-800 dark:text-cyan-300 hover:bg-cyan-100 dark:hover:bg-cyan-900/40 transition-colors cursor-pointer disabled:opacity-40"
      >
        <Download class="w-3.5 h-3.5" />
        <span>{$_('config.plantumlDownloadBtn') || 'PlantUML (nwdiag) をダウンロード'}</span>
      </button>

      <div class="flex items-center gap-1.5">
        <input
          type="text"
          bind:value={snapshotLabel}
          placeholder={$_('config.snapshotLabelPlaceholder')}
          class="rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-3 py-1.5 text-xs text-slate-900 dark:text-slate-100 w-44 focus:outline-none focus:ring-2 focus:ring-emerald-500/40"
        />
        <button
          type="button"
          onclick={handleCreateSnapshot}
          disabled={topologyBusy}
          class="inline-flex items-center gap-1.5 rounded-xl border border-emerald-300 dark:border-emerald-800/60 bg-emerald-50 dark:bg-emerald-950/40 px-3.5 py-2 text-xs font-bold text-emerald-800 dark:text-emerald-300 hover:bg-emerald-100 dark:hover:bg-emerald-900/40 transition-colors cursor-pointer disabled:opacity-40"
        >
          <Camera class="w-3.5 h-3.5" />
          <span>{$_('config.snapshotCreateBtn')}</span>
        </button>
      </div>

      <button
        type="button"
        onclick={() => handleCompareDiff('latest')}
        disabled={topologyBusy || snapshots.length === 0}
        class="inline-flex items-center gap-1.5 rounded-xl border border-indigo-300 dark:border-indigo-800/60 bg-indigo-50 dark:bg-indigo-950/40 px-3.5 py-2 text-xs font-bold text-indigo-800 dark:text-indigo-300 hover:bg-indigo-100 dark:hover:bg-indigo-900/40 transition-colors cursor-pointer disabled:opacity-40"
      >
        <GitCompare class="w-3.5 h-3.5" />
        <span>{$_('config.diffLatestBtn')}</span>
      </button>
    </div>

    {#if topologyStatusMsg}
      <div class="rounded-lg border border-emerald-200 dark:border-emerald-800/60 bg-emerald-50 dark:bg-emerald-950/40 px-3 py-1.5 text-xs text-emerald-700 dark:text-emerald-300">
        {topologyStatusMsg}
      </div>
    {/if}

    <!-- Snapshots Table -->
    {#if snapshots.length > 0}
      <div class="overflow-x-auto rounded-xl border border-slate-200 dark:border-slate-800">
        <table class="w-full text-left text-xs">
          <thead class="bg-slate-100 dark:bg-slate-800/80 text-slate-600 dark:text-slate-300">
            <tr>
              <th class="px-3 py-2 font-semibold">{$_('config.snapshotTime')}</th>
              <th class="px-3 py-2 font-semibold">{$_('config.snapshotLabel')}</th>
              <th class="px-3 py-2 font-semibold">{$_('config.snapshotCounts')}</th>
              <th class="px-3 py-2 font-semibold text-right">{$_('common.actions')}</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-200/80 dark:divide-slate-800/40">
            {#each snapshots as snap}
              <tr class="hover:bg-slate-50 dark:hover:bg-slate-800/40">
                <td class="px-3 py-2 font-mono text-[11px] text-slate-700 dark:text-slate-300 whitespace-nowrap">
                  {formatSnapTime(snap.time)}
                </td>
                <td class="px-3 py-2 text-slate-800 dark:text-slate-200 font-medium">{snap.label}</td>
                <td class="px-3 py-2 text-slate-600 dark:text-slate-400">
                  {snap.node_count} nodes / {snap.link_count} links
                </td>
                <td class="px-3 py-2 text-right whitespace-nowrap space-x-1.5">
                  <button
                    type="button"
                    onclick={() => handleCompareDiff(snap.id)}
                    disabled={topologyBusy}
                    class="inline-flex items-center gap-1 rounded-lg border border-indigo-300 dark:border-indigo-800/60 bg-indigo-50 dark:bg-indigo-950/40 px-2 py-1 text-[11px] font-semibold text-indigo-700 dark:text-indigo-300 hover:bg-indigo-100 dark:hover:bg-indigo-900/40 cursor-pointer"
                  >
                    <GitCompare class="w-3 h-3" />
                    <span>{$_('config.diffCompareBtn')}</span>
                  </button>
                  <button
                    type="button"
                    onclick={() => handleDeleteSnapshot(snap.id)}
                    disabled={topologyBusy}
                    class="inline-flex items-center gap-1 rounded-lg border border-rose-300 dark:border-rose-800/60 bg-rose-50 dark:bg-rose-950/40 px-2 py-1 text-[11px] font-semibold text-rose-700 dark:text-rose-300 hover:bg-rose-100 dark:hover:bg-rose-900/40 cursor-pointer"
                  >
                    <Trash2 class="w-3 h-3" />
                  </button>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {:else}
      <p class="text-xs text-slate-500 dark:text-slate-400 italic">{$_('config.noSnapshots')}</p>
    {/if}

    <!-- Diff Result Panel -->
    {#if diffResult}
      {@const s = diffResult.diff.summary}
      <div class="rounded-xl border border-indigo-200 dark:border-indigo-800/60 bg-slate-50 dark:bg-slate-950/60 p-3.5 space-y-2.5">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <span class="text-xs font-bold text-slate-800 dark:text-slate-200">
            {$_('config.diffResultTitle')} ({diffResult.from} → {diffResult.to})
          </span>
          <div class="flex flex-wrap gap-1.5 text-[10px] font-bold">
            <span class="rounded px-2 py-0.5 bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300">
              +Node: {s.added_nodes}
            </span>
            <span class="rounded px-2 py-0.5 bg-rose-100 text-rose-800 dark:bg-rose-950/60 dark:text-rose-300">
              -Node: {s.removed_nodes}
            </span>
            <span class="rounded px-2 py-0.5 bg-amber-100 text-amber-800 dark:bg-amber-950/60 dark:text-amber-300">
              ~Node: {s.changed_nodes}
            </span>
            <span class="rounded px-2 py-0.5 bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300">
              +Link: {s.added_links}
            </span>
            <span class="rounded px-2 py-0.5 bg-rose-100 text-rose-800 dark:bg-rose-950/60 dark:text-rose-300">
              -Link: {s.removed_links}
            </span>
            <span class="rounded px-2 py-0.5 bg-amber-100 text-amber-800 dark:bg-amber-950/60 dark:text-amber-300">
              ~Link: {s.changed_links}
            </span>
          </div>
        </div>

        {#if s.added_nodes === 0 && s.removed_nodes === 0 && s.changed_nodes === 0 && s.added_links === 0 && s.removed_links === 0 && s.changed_links === 0}
          <p class="text-xs text-slate-600 dark:text-slate-400">{$_('config.diffNoChanges')}</p>
        {:else}
          <div class="max-h-48 overflow-y-auto space-y-1 text-[11px] font-mono">
            {#each diffResult.diff.added_nodes as n}
              <div class="text-emerald-700 dark:text-emerald-300">+ [Node] {n.label || n.id}</div>
            {/each}
            {#each diffResult.diff.removed_nodes as n}
              <div class="text-rose-700 dark:text-rose-300">- [Node] {n.label || n.id}</div>
            {/each}
            {#each diffResult.diff.changed_nodes as n}
              <div class="text-amber-700 dark:text-amber-300">~ [Node] {n.label || n.id}: {n.old_state} → {n.new_state}</div>
            {/each}
            {#each diffResult.diff.added_links as l}
              <div class="text-emerald-700 dark:text-emerald-300">+ [Link] {l.source} → {l.target}</div>
            {/each}
            {#each diffResult.diff.removed_links as l}
              <div class="text-rose-700 dark:text-rose-300">- [Link] {l.source} → {l.target}</div>
            {/each}
            {#each diffResult.diff.changed_links as l}
              <div class="text-amber-700 dark:text-amber-300">~ [Link] {l.source} → {l.target}: {l.old_state} → {l.new_state}</div>
            {/each}
          </div>
        {/if}
      </div>
    {/if}
  </div>

  <!-- Collapsible Advanced / Testing Danger Zone (Admin Only, tucked at the bottom edge of Map Settings) -->
  {#if isAdmin}
    <div class="pt-2 border-t border-slate-200/70 dark:border-slate-800/70">
      <button
        type="button"
        onclick={() => (showDangerZone = !showDangerZone)}
        class="inline-flex items-center gap-1.5 text-[11px] font-medium text-slate-500 dark:text-slate-400 hover:text-rose-600 dark:hover:text-rose-400 transition-colors cursor-pointer"
      >
        {#if showDangerZone}
          <ChevronDown class="w-3.5 h-3.5" />
        {:else}
          <ChevronRight class="w-3.5 h-3.5" />
        {/if}
        <AlertTriangle class="w-3.5 h-3.5" />
        <span>{$_('config.clearMapDangerToggle')}</span>
      </button>

      {#if showDangerZone}
        <div class="mt-3 rounded-2xl border border-rose-300/80 dark:border-rose-900/70 bg-rose-50/50 dark:bg-rose-950/20 p-4 space-y-3">
          <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
            <div class="space-y-1">
              <h4 class="text-xs font-bold text-rose-800 dark:text-rose-300 flex items-center gap-1.5">
                <AlertTriangle class="w-4 h-4 shrink-0" />
                <span>{$_('config.clearMapTitle')}</span>
              </h4>
              <p class="text-[11px] text-slate-600 dark:text-slate-400 leading-relaxed">
                {$_('config.clearMapDesc')}
              </p>
            </div>
            <button
              type="button"
              onclick={openClearMapModal}
              class="inline-flex items-center justify-center gap-1.5 shrink-0 rounded-xl border border-rose-300 dark:border-rose-800/60 bg-rose-50 dark:bg-rose-950/40 px-3.5 py-2 text-xs font-bold text-rose-800 dark:text-rose-300 hover:bg-rose-100 dark:hover:bg-rose-900/40 transition-colors cursor-pointer"
            >
              <Trash2 class="w-3.5 h-3.5" />
              <span>{$_('config.clearMapOpenBtn')}</span>
            </button>
          </div>
        </div>
      {/if}
    </div>
  {/if}
</div>

<!-- Strict Confirmation Modal for Bulk Map Clear -->
{#if showClearModal}
  <div
    class="fixed inset-0 z-[120] flex items-center justify-center bg-slate-950/70 backdrop-blur-xs p-4"
    role="dialog"
    aria-modal="true"
  >
    <div class="w-full max-w-lg rounded-2xl border border-rose-300 dark:border-rose-800/80 bg-white dark:bg-slate-900 shadow-2xl overflow-hidden">
      <div class="flex items-center justify-between px-5 py-4 border-b border-rose-200 dark:border-rose-900/60 bg-rose-50/80 dark:bg-rose-950/40">
        <div class="flex items-center gap-2 text-rose-800 dark:text-rose-300 font-bold text-sm">
          <AlertTriangle class="w-4 h-4 shrink-0" />
          <span>{$_('config.clearMapModalTitle')}</span>
        </div>
        <button
          type="button"
          onclick={() => (showClearModal = false)}
          disabled={clearSubmitting}
          class="rounded-lg p-1 text-slate-500 hover:text-slate-800 dark:text-slate-400 dark:hover:text-slate-100 cursor-pointer disabled:opacity-40"
        >
          <X class="w-4 h-4" />
        </button>
      </div>

      <div class="p-5 space-y-4 text-xs">
        <p class="text-rose-700 dark:text-rose-300 font-medium leading-relaxed">
          {$_('config.clearMapModalWarn')}
        </p>

        <!-- Current Map Element Counts -->
        <div class="grid grid-cols-5 gap-2 rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950/60 p-3 text-center">
          <div>
            <div class="text-[10px] text-slate-500 dark:text-slate-400">{$_('config.clearMapCountNodes')}</div>
            <div class="text-sm font-bold font-mono text-slate-900 dark:text-slate-100 mt-0.5">
              {clearLoadingCounts ? "..." : clearCounts.nodes}
            </div>
          </div>
          <div>
            <div class="text-[10px] text-slate-500 dark:text-slate-400">{$_('config.clearMapCountNetworks')}</div>
            <div class="text-sm font-bold font-mono text-slate-900 dark:text-slate-100 mt-0.5">
              {clearLoadingCounts ? "..." : clearCounts.networks}
            </div>
          </div>
          <div>
            <div class="text-[10px] text-slate-500 dark:text-slate-400">{$_('config.clearMapCountItems')}</div>
            <div class="text-sm font-bold font-mono text-slate-900 dark:text-slate-100 mt-0.5">
              {clearLoadingCounts ? "..." : clearCounts.drawItems}
            </div>
          </div>
          <div>
            <div class="text-[10px] text-slate-500 dark:text-slate-400">{$_('config.clearMapCountLines')}</div>
            <div class="text-sm font-bold font-mono text-slate-900 dark:text-slate-100 mt-0.5">
              {clearLoadingCounts ? "..." : clearCounts.lines}
            </div>
          </div>
          <div>
            <div class="text-[10px] text-slate-500 dark:text-slate-400">{$_('config.clearMapCountPollings')}</div>
            <div class="text-sm font-bold font-mono text-slate-900 dark:text-slate-100 mt-0.5">
              {clearLoadingCounts ? "..." : clearCounts.pollings}
            </div>
          </div>
        </div>

        <p class="text-[11px] text-slate-500 dark:text-slate-400">
          {$_('config.clearMapKeepNote')}
        </p>

        <!-- Option: also delete polling Parquet logs -->
        <label class="flex items-start gap-2.5 cursor-pointer select-none">
          <input
            type="checkbox"
            bind:checked={clearPollingLogs}
            class="mt-0.5 rounded border-slate-300 dark:border-slate-700"
          />
          <span class="text-slate-700 dark:text-slate-300">
            {$_('config.clearMapPollingLogsOpt')}
          </span>
        </label>

        <!-- Required Acknowledgment Checkbox -->
        <label class="flex items-start gap-2.5 rounded-xl border border-rose-200 dark:border-rose-900/60 bg-rose-50/60 dark:bg-rose-950/30 p-3 cursor-pointer select-none">
          <input
            type="checkbox"
            bind:checked={clearAckChecked}
            class="mt-0.5 rounded border-rose-400 dark:border-rose-700"
          />
          <span class="text-rose-800 dark:text-rose-200 font-semibold leading-snug">
            {$_('config.clearMapAckCheckbox')}
          </span>
        </label>

        <!-- Required Phrase Input -->
        <div class="space-y-1.5">
          <label for="clear-map-phrase" class="block text-xs font-semibold text-slate-700 dark:text-slate-300">
            {$_('config.clearMapPhraseLabel')}
            <code class="ml-1 rounded bg-slate-100 dark:bg-slate-800 px-1.5 py-0.5 font-mono text-rose-700 dark:text-rose-300">{CLEAR_CONFIRM_PHRASE}</code>
          </label>
          <input
            id="clear-map-phrase"
            type="text"
            autocomplete="off"
            spellcheck="false"
            bind:value={clearPhrase}
            placeholder={$_('config.clearMapPhrasePlaceholder')}
            class="w-full rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs font-mono text-slate-900 dark:text-slate-100 focus:border-rose-500 focus:outline-none"
          />
        </div>
      </div>

      <div class="flex items-center justify-end gap-2 px-5 py-3.5 border-t border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-900/80">
        <button
          type="button"
          onclick={() => (showClearModal = false)}
          disabled={clearSubmitting}
          class="rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800 px-4 py-2 text-xs font-semibold text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-700 transition-colors cursor-pointer disabled:opacity-40"
        >
          {$_('common.cancel')}
        </button>
        <button
          type="button"
          onclick={handleExecuteClearMap}
          disabled={!canExecuteClear}
          class="inline-flex items-center gap-1.5 rounded-xl border border-rose-300 dark:border-rose-800/60 bg-rose-50 dark:bg-rose-950/40 px-4 py-2 text-xs font-bold text-rose-800 dark:text-rose-300 hover:bg-rose-100 dark:hover:bg-rose-900/40 transition-colors cursor-pointer disabled:opacity-40 disabled:cursor-not-allowed"
        >
          {#if clearSubmitting}
            <Loader2 class="w-3.5 h-3.5 animate-spin" />
          {:else}
            <Trash2 class="w-3.5 h-3.5" />
          {/if}
          <span>{$_('config.clearMapExecuteBtn')}</span>
        </button>
      </div>
    </div>
  </div>
{/if}
