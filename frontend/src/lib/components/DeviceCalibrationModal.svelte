<script lang="ts">
  import { untrack } from "svelte";
  import { _ } from "svelte-i18n";
  import {
    X,
    Save,
    Upload,
    Trash2,
    Plus,
    Grid3x3,
    Download,
    Crosshair,
    ChevronDown,
    ChevronRight,
    AlertTriangle,
    CheckCircle2,
  } from "@lucide/svelte";
  import {
    fetchDeviceImageDataURL,
    saveUserDeviceModel,
    type DeviceCatalogEnt,
  } from "../api";
  import { normalizePortName } from "../map/devicePanel";

  let {
    show = $bindable(false),
    deviceDef = undefined,
    networkPorts = [],
    onSaved,
    onClose,
  }: {
    show: boolean;
    deviceDef?: DeviceCatalogEnt | undefined;
    networkPorts?: any[];
    onSaved?: (id: string) => void;
    onClose?: () => void;
  } = $props();

  let isNew = $state(false);
  let draft = $state<any>(undefined);
  let imageUrl = $state("");
  let pendingImageData = $state("");
  let pendingImageFilename = $state("");
  let removeImage = $state(false);
  let fileInputEl = $state<HTMLInputElement | undefined>(undefined);

  let canvasEl = $state<HTMLDivElement | undefined>(undefined);
  let selectedIdx = $state(-1);
  let draggingIdx = $state(-1);

  // Two-point grid placement state
  let gridMode = $state(false);
  let gridStep = $state(0); // 0: waiting start, 1: waiting end
  let gridStartPt = $state<{ x: number; y: number } | null>(null);
  let gridFromIdx = $state(0);
  let gridToIdx = $state(0);
  let gridRows = $state(1);

  let aliasesText = $state("");
  let statusMsg = $state("");
  let errorMsg = $state("");
  let isSaving = $state(false);

  // Auto-detection match rule fields
  let showMatchRules = $state(false);
  let matchSysObjectIDsText = $state("");
  let matchSysDescrText = $state("");
  let matchEntModelText = $state("");
  let matchMinPorts = $state(0);
  let matchMaxPorts = $state(0);

  const splitCSV = (s: string): string[] =>
    s
      .split(",")
      .map((v) => v.trim())
      .filter((v) => v.length > 0);

  const clamp01 = (v: number) => Math.max(0, Math.min(1, Math.round(v * 1000) / 1000));

  const buildPortsFromNetwork = (srcPorts: any[]): any[] => {
    const seen = new Set<string>();
    const list: any[] = [];
    for (const np of srcPorts || []) {
      if (!np || np.IsLAG || np.is_lag) continue;
      const name = String(np.Name || np.name || np.ID || np.id || "").trim();
      const norm = normalizePortName(name);
      if (!norm || seen.has(norm)) continue;
      if (norm.startsWith("po") || norm.startsWith("vlan")) continue;
      if (norm.includes(".") && !norm.startsWith("port") && !norm.startsWith("lan")) continue;
      seen.add(norm);
      const aliases = [name];
      const pid = np.ID || np.id;
      if (pid && String(pid) !== name) {
        aliases.push(String(pid));
      }
      list.push({
        id: norm,
        label: name.length > 8 ? name.slice(-4) : name,
        aliases,
        type: "1000base-t",
        x: 0.2,
        y: 0.5,
        row: "bottom",
        coordinatesVerified: false,
      });
    }
    for (let i = 0; i < list.length; i++) {
      const f = list.length === 1 ? 0.5 : i / (list.length - 1);
      list[i].x = clamp01(0.2 + f * 0.65);
    }
    return list;
  };

  const syncAliasesFromSelected = () => {
    if (draft && selectedIdx >= 0 && selectedIdx < draft.ports.length) {
      const a = draft.ports[selectedIdx].aliases || [];
      aliasesText = a.join(", ");
    } else {
      aliasesText = "";
    }
  };

  const initDraft = async () => {
    statusMsg = "";
    errorMsg = "";
    isSaving = false;
    gridMode = false;
    gridStep = 0;
    gridStartPt = null;
    draggingIdx = -1;
    imageUrl = "";
    pendingImageData = "";
    pendingImageFilename = "";
    removeImage = false;

    if (!deviceDef) {
      isNew = true;
      const initialPorts = buildPortsFromNetwork(networkPorts);
      draft = {
        schemaVersion: 1,
        id: "",
        vendor: "",
        model: "",
        category: "switch",
        rackUnits: 1,
        aspectRatio: 8.5,
        style: {
          chassisColor: "#2b3038",
          bezelColor: "#1c2026",
          accentColor: "#0ea5e9",
          rackEars: true,
          labelText: "",
        },
        match: {
          snmp: {
            sysObjectIDs: [],
            entPhysicalModelName: [],
            sysDescr: [],
            minPorts: 0,
            maxPorts: 0,
          },
        },
        ports: initialPorts,
      };
    } else {
      isNew = false;
      draft = JSON.parse(JSON.stringify(deviceDef));
      if (!Array.isArray(draft.ports)) {
        draft.ports = [];
      }
      if (!draft.style) {
        draft.style = {
          chassisColor: "#2b3038",
          bezelColor: "#1c2026",
          accentColor: "#0ea5e9",
          rackEars: true,
          labelText: draft.model || "",
        };
      }
      if (!draft.match) draft.match = {};
      if (!draft.match.snmp) draft.match.snmp = {};
    }

    const snmp = draft.match?.snmp || {};
    matchSysObjectIDsText = (snmp.sysObjectIDs || []).join(", ");
    matchSysDescrText = (snmp.sysDescr || []).join(", ");
    matchEntModelText = (snmp.entPhysicalModelName || []).join(", ");
    matchMinPorts = Number(snmp.minPorts) || 0;
    matchMaxPorts = Number(snmp.maxPorts) || 0;
    showMatchRules = Boolean(
      matchSysObjectIDsText ||
        matchSysDescrText ||
        matchEntModelText ||
        matchMinPorts > 0 ||
        matchMaxPorts > 0
    );

    selectedIdx = draft.ports.length > 0 ? 0 : -1;
    gridFromIdx = 0;
    gridToIdx = Math.max(0, draft.ports.length - 1);
    syncAliasesFromSelected();

    if (!isNew && draft.id) {
      try {
        imageUrl = (await fetchDeviceImageDataURL(draft.id)) || "";
      } catch {
        imageUrl = "";
      }
    }
  };

  $effect(() => {
    if (show) {
      untrack(() => {
        initDraft();
      });
    }
  });

  const selectPort = (idx: number) => {
    selectedIdx = idx;
    syncAliasesFromSelected();
  };

  const onAliasesChange = () => {
    if (!draft || selectedIdx < 0 || selectedIdx >= draft.ports.length) return;
    draft.ports[selectedIdx].aliases = splitCSV(aliasesText);
  };

  const onFileSelected = (e: Event) => {
    errorMsg = "";
    statusMsg = "";
    const input = e.target as HTMLInputElement;
    const file = input.files?.[0];
    if (!file) return;
    if (file.size > 10 * 1024 * 1024) {
      errorMsg = $_("network.calibImageTooLarge");
      input.value = "";
      return;
    }
    const reader = new FileReader();
    reader.onload = () => {
      const dataURL = typeof reader.result === "string" ? reader.result : "";
      if (dataURL) {
        pendingImageData = dataURL;
        pendingImageFilename = file.name;
        imageUrl = dataURL;
        removeImage = false;
      }
    };
    reader.onerror = () => {
      errorMsg = $_("network.calibImageReadError");
    };
    reader.readAsDataURL(file);
    input.value = "";
  };

  const onClearImage = () => {
    pendingImageData = "";
    pendingImageFilename = "";
    imageUrl = "";
    removeImage = true;
    if (draft) {
      draft.aspectRatio = 8.5;
    }
  };

  const getNormalizedPoint = (e: MouseEvent): { x: number; y: number } | null => {
    if (!canvasEl) return null;
    const rect = canvasEl.getBoundingClientRect();
    if (rect.width <= 0 || rect.height <= 0) return null;
    return {
      x: clamp01((e.clientX - rect.left) / rect.width),
      y: clamp01((e.clientY - rect.top) / rect.height),
    };
  };

  const onCanvasMouseDown = (e: MouseEvent) => {
    if (!gridMode || !draft || draft.ports.length === 0) return;
    const pt = getNormalizedPoint(e);
    if (!pt) return;
    if (gridStep === 0) {
      gridStartPt = pt;
      gridStep = 1;
      statusMsg = $_("network.calibClickEnd");
    } else {
      applyTwoPointGrid(gridStartPt!, pt);
      gridStep = 0;
      gridStartPt = null;
      gridMode = false;
    }
  };

  const applyTwoPointGrid = (p1: { x: number; y: number }, p2: { x: number; y: number }) => {
    if (!draft) return;
    const from = Math.max(0, Math.min(draft.ports.length - 1, Number(gridFromIdx) || 0));
    const to = Math.max(from, Math.min(draft.ports.length - 1, Number(gridToIdx) || 0));
    const count = to - from + 1;
    if (count <= 0) return;

    if (gridRows === 2 && count >= 2) {
      const cols = Math.ceil(count / 2);
      for (let k = 0; k < count; k++) {
        const col = Math.floor(k / 2);
        const row = k % 2;
        const fx = cols === 1 ? 0 : col / (cols - 1);
        draft.ports[from + k].x = clamp01(p1.x + (p2.x - p1.x) * fx);
        draft.ports[from + k].y = clamp01(row === 0 ? p1.y : p2.y);
        draft.ports[from + k].row = row === 0 ? "top" : "bottom";
        draft.ports[from + k].coordinatesVerified = true;
      }
    } else {
      for (let k = 0; k < count; k++) {
        const f = count === 1 ? 0 : k / (count - 1);
        draft.ports[from + k].x = clamp01(p1.x + (p2.x - p1.x) * f);
        draft.ports[from + k].y = clamp01(p1.y + (p2.y - p1.y) * f);
        draft.ports[from + k].coordinatesVerified = true;
      }
    }
    statusMsg = $_("network.calibGridApplied", { values: { count } });
  };

  const onPinMouseDown = (e: MouseEvent, idx: number) => {
    if (gridMode) return;
    e.stopPropagation();
    selectPort(idx);
    draggingIdx = idx;
  };

  const onWindowMouseMove = (e: MouseEvent) => {
    if (draggingIdx < 0 || !draft) return;
    const pt = getNormalizedPoint(e);
    if (!pt) return;
    draft.ports[draggingIdx].x = pt.x;
    draft.ports[draggingIdx].y = pt.y;
    draft.ports[draggingIdx].coordinatesVerified = true;
  };

  const onWindowMouseUp = () => {
    draggingIdx = -1;
  };

  const onImageLoad = (e: Event) => {
    const img = e.target as HTMLImageElement;
    if (img && img.naturalWidth > 0 && img.naturalHeight > 0 && draft) {
      draft.aspectRatio = Math.round((img.naturalWidth / img.naturalHeight) * 100) / 100;
    }
  };

  const toggleGridMode = () => {
    gridMode = !gridMode;
    gridStep = 0;
    gridStartPt = null;
    statusMsg = gridMode ? $_("network.calibClickStart") : "";
  };

  const addPort = () => {
    if (!draft) return;
    const n = draft.ports.length + 1;
    draft.ports.push({
      id: `port${n}`,
      label: String(n),
      aliases: [],
      type: "1000base-t",
      x: 0.5,
      y: 0.5,
      row: "bottom",
      coordinatesVerified: false,
    });
    selectPort(draft.ports.length - 1);
    gridToIdx = draft.ports.length - 1;
  };

  const deleteSelectedPort = () => {
    if (!draft || selectedIdx < 0 || selectedIdx >= draft.ports.length) return;
    draft.ports.splice(selectedIdx, 1);
    if (draft.ports.length === 0) {
      selectedIdx = -1;
    } else if (selectedIdx >= draft.ports.length) {
      selectedIdx = draft.ports.length - 1;
    }
    gridToIdx = Math.max(0, draft.ports.length - 1);
    syncAliasesFromSelected();
  };

  const importPortsFromNetwork = () => {
    if (!draft || !networkPorts || networkPorts.length === 0) return;
    const existing = new Set<string>();
    for (const p of draft.ports) {
      existing.add(normalizePortName(p.id));
      for (const a of p.aliases || []) {
        existing.add(normalizePortName(a));
      }
    }
    const candidates = buildPortsFromNetwork(networkPorts).filter(
      (p) => !existing.has(normalizePortName(p.id))
    );
    if (candidates.length === 0) {
      statusMsg = $_("network.calibNoNewPorts");
      return;
    }
    const startIdx = draft.ports.length;
    draft.ports.push(...candidates);
    gridFromIdx = startIdx;
    gridToIdx = draft.ports.length - 1;
    selectPort(startIdx);
    statusMsg = $_("network.calibImportedPorts", { values: { count: candidates.length } });
  };

  const handleSave = async () => {
    if (!draft || isSaving) return;
    errorMsg = "";
    const modelName = String(draft.model || "").trim();
    if (!modelName) {
      errorMsg = $_("network.customModelNameRequired");
      return;
    }
    draft.model = modelName;
    draft.vendor = String(draft.vendor || "").trim();
    draft.aspectRatio = Number(draft.aspectRatio) || 8.0;
    if (draft.style && !draft.style.labelText) {
      draft.style.labelText = modelName;
    }
    if (!draft.match) draft.match = {};
    draft.match.snmp = {
      sysObjectIDs: splitCSV(matchSysObjectIDsText),
      entPhysicalModelName: splitCSV(matchEntModelText),
      sysDescr: splitCSV(matchSysDescrText),
      minPorts: Math.max(0, Number(matchMinPorts) || 0),
      maxPorts: Math.max(0, Number(matchMaxPorts) || 0),
    };

    isSaving = true;
    try {
      const res = await saveUserDeviceModel(
        draft,
        pendingImageData,
        pendingImageFilename,
        removeImage
      );
      if (res.error) {
        errorMsg = res.error;
        return;
      }
      onSaved?.(res.id || draft.id);
      show = false;
    } catch (e: any) {
      errorMsg = String(e?.message || e || "Save failed");
    } finally {
      isSaving = false;
    }
  };

  const handleClose = () => {
    show = false;
    onClose?.();
  };
</script>

<svelte:window onmousemove={onWindowMouseMove} onmouseup={onWindowMouseUp} />

{#if show && draft}
  <div
    class="fixed inset-0 z-[70] flex items-center justify-center bg-slate-950/70 backdrop-blur-sm p-4"
    role="dialog"
    aria-modal="true"
  >
    <div class="w-full max-w-5xl max-h-[92vh] flex flex-col rounded-2xl border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900 shadow-2xl overflow-hidden">
      <!-- Header -->
      <div class="flex items-center justify-between px-5 py-3.5 border-b border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950/60">
        <div class="flex items-center gap-2">
          <Crosshair class="w-4 h-4 text-cyan-500" />
          <h3 class="text-sm font-bold text-slate-900 dark:text-white">
            {isNew ? $_("network.customModelCreateTitle") : $_("network.customModelEditTitle")}
          </h3>
        </div>
        <button
          type="button"
          onclick={handleClose}
          class="p-1.5 rounded-lg text-slate-400 hover:text-slate-700 dark:hover:text-white hover:bg-slate-200/70 dark:hover:bg-slate-800 transition-colors cursor-pointer"
          aria-label="Close"
        >
          <X class="w-4 h-4" />
        </button>
      </div>

      <!-- Body -->
      <div class="flex-1 overflow-y-auto p-5 space-y-4 text-xs">
        {#if errorMsg}
          <div class="flex items-center gap-2 rounded-xl border border-rose-500/30 bg-rose-500/10 px-3.5 py-2.5 text-rose-600 dark:text-rose-300">
            <AlertTriangle class="w-4 h-4 shrink-0" />
            <span>{errorMsg}</span>
          </div>
        {/if}
        {#if statusMsg}
          <div class="flex items-center gap-2 rounded-xl border border-cyan-500/30 bg-cyan-500/10 px-3.5 py-2.5 text-cyan-700 dark:text-cyan-300">
            <CheckCircle2 class="w-4 h-4 shrink-0" />
            <span>{statusMsg}</span>
          </div>
        {/if}

        <!-- Basic Model Metadata -->
        <div class="grid grid-cols-1 sm:grid-cols-2 md:grid-cols-4 gap-3">
          <div>
            <label for="calib-vendor" class="block text-[11px] font-semibold text-slate-600 dark:text-slate-300 mb-1">
              {$_("network.customModelVendor")}
            </label>
            <input
              id="calib-vendor"
              type="text"
              bind:value={draft.vendor}
              placeholder="Yamaha / Cisco / ..."
              class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 px-2.5 py-1.5 text-xs text-slate-900 dark:text-slate-100"
            />
          </div>
          <div>
            <label for="calib-model" class="block text-[11px] font-semibold text-slate-600 dark:text-slate-300 mb-1">
              {$_("network.customModelName")} *
            </label>
            <input
              id="calib-model"
              type="text"
              bind:value={draft.model}
              placeholder="SWX2210-24G"
              class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 px-2.5 py-1.5 text-xs text-slate-900 dark:text-slate-100"
            />
          </div>
          <div>
            <label for="calib-category" class="block text-[11px] font-semibold text-slate-600 dark:text-slate-300 mb-1">
              {$_("network.customModelCategory")}
            </label>
            <select
              id="calib-category"
              bind:value={draft.category}
              class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 px-2.5 py-1.5 text-xs text-slate-900 dark:text-slate-100"
            >
              <option value="switch">Switch</option>
              <option value="router">Router</option>
              <option value="firewall">Firewall</option>
            </select>
          </div>
          <div>
            <label for="calib-aspect" class="block text-[11px] font-semibold text-slate-600 dark:text-slate-300 mb-1">
              {$_("network.customModelAspect")}
            </label>
            <input
              id="calib-aspect"
              type="number"
              step="0.1"
              min="1"
              max="25"
              bind:value={draft.aspectRatio}
              class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 px-2.5 py-1.5 text-xs text-slate-900 dark:text-slate-100"
            />
          </div>
        </div>

        <!-- Image & Toolbar -->
        <div class="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950/60 p-3">
          <div class="flex flex-wrap items-center gap-2">
            <input
              bind:this={fileInputEl}
              type="file"
              accept=".png,.jpg,.jpeg,.webp,.svg"
              onchange={onFileSelected}
              class="hidden"
            />
            <button
              type="button"
              onclick={() => fileInputEl?.click()}
              class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-cyan-600 hover:bg-cyan-500 text-white font-semibold transition-colors cursor-pointer"
            >
              <Upload class="w-3.5 h-3.5" />
              {$_("network.calibSelectImage")}
            </button>
            {#if imageUrl}
              <button
                type="button"
                onclick={onClearImage}
                class="inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg border border-rose-300 dark:border-rose-800 text-rose-600 dark:text-rose-400 hover:bg-rose-50 dark:hover:bg-rose-950/40 font-medium transition-colors cursor-pointer"
              >
                <Trash2 class="w-3.5 h-3.5" />
                {$_("network.calibClearImage")}
              </button>
            {/if}
            <button
              type="button"
              onclick={addPort}
              class="inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800 font-medium transition-colors cursor-pointer"
            >
              <Plus class="w-3.5 h-3.5" />
              {$_("network.calibAddPort")}
            </button>
            {#if networkPorts && networkPorts.length > 0}
              <button
                type="button"
                onclick={importPortsFromNetwork}
                class="inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg border border-indigo-300 dark:border-indigo-700 bg-indigo-50 dark:bg-indigo-950/40 text-indigo-700 dark:text-indigo-300 hover:bg-indigo-100 dark:hover:bg-indigo-900/50 font-medium transition-colors cursor-pointer"
              >
                <Download class="w-3.5 h-3.5" />
                {$_("network.calibImportPorts")}
              </button>
            {/if}
          </div>

          <!-- Two-point grid controls -->
          <div class="flex flex-wrap items-center gap-2">
            <span class="text-[11px] text-slate-500 dark:text-slate-400">{$_("network.calibGridRange")}:</span>
            <input
              type="number"
              min="0"
              max={Math.max(0, draft.ports.length - 1)}
              bind:value={gridFromIdx}
              class="w-14 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 px-2 py-1 text-xs"
            />
            <span>-</span>
            <input
              type="number"
              min="0"
              max={Math.max(0, draft.ports.length - 1)}
              bind:value={gridToIdx}
              class="w-14 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 px-2 py-1 text-xs"
            />
            <select
              bind:value={gridRows}
              class="rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 px-2 py-1 text-xs"
            >
              <option value={1}>1 {$_("network.calibGridRows")}</option>
              <option value={2}>2 {$_("network.calibGridRows")}</option>
            </select>
            <button
              type="button"
              onclick={toggleGridMode}
              class="inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg font-semibold transition-colors cursor-pointer {gridMode ? 'bg-amber-500 text-slate-950' : 'border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800'}"
            >
              <Grid3x3 class="w-3.5 h-3.5" />
              {gridMode ? $_("network.calibGridCancel") : $_("network.calibGridStart")}
            </button>
          </div>
        </div>

        <!-- Interactive Calibration Canvas -->
        <div class="rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-900 p-4">
          <div class="text-[11px] text-slate-400 mb-2">
            {$_("network.calibCanvasHint")}
          </div>
          <!-- svelte-ignore a11y_no_static_element_interactions -->
          <div
            bind:this={canvasEl}
            onmousedown={onCanvasMouseDown}
            class="relative w-full mx-auto select-none rounded-lg overflow-hidden border border-slate-600 {gridMode ? 'cursor-crosshair' : 'cursor-default'}"
            style="aspect-ratio: {draft.aspectRatio || 8.5}; max-height: 280px; background: {draft.style?.chassisColor || '#2b3038'};"
          >
            {#if imageUrl}
              <img
                src={imageUrl}
                alt={draft.model || "device panel"}
                onload={onImageLoad}
                draggable="false"
                class="w-full h-full object-fill pointer-events-none select-none"
              />
            {:else}
              <div class="absolute inset-0 flex items-center justify-between px-4 pointer-events-none">
                <div class="text-[11px] font-mono text-slate-300/70">
                  {draft.vendor} {draft.model || "Parametric Panel"}
                </div>
                <div class="text-[10px] text-slate-400/60">
                  Aspect {draft.aspectRatio || 8.5}:1
                </div>
              </div>
            {/if}

            {#if gridMode && gridStartPt}
              <div
                class="absolute w-3 h-3 -translate-x-1/2 -translate-y-1/2 rounded-full bg-amber-400 border-2 border-white pointer-events-none shadow"
                style="left: {gridStartPt.x * 100}%; top: {gridStartPt.y * 100}%;"
              ></div>
            {/if}

            {#each draft.ports as p, idx}
              <!-- svelte-ignore a11y_no_static_element_interactions -->
              <div
                onmousedown={(e) => onPinMouseDown(e, idx)}
                title={`${p.id} (${p.label}) [${p.x}, ${p.y}]`}
                class="absolute -translate-x-1/2 -translate-y-1/2 flex items-center justify-center rounded-full text-[9px] font-bold transition-transform cursor-grab active:cursor-grabbing select-none shadow {selectedIdx === idx
                  ? 'w-6 h-6 bg-cyan-400 text-slate-950 ring-2 ring-white z-20 scale-110'
                  : p.coordinatesVerified
                    ? 'w-5 h-5 bg-emerald-500/90 text-white border border-white/80 z-10'
                    : 'w-5 h-5 bg-amber-500/90 text-slate-950 border border-white/80 z-10'}"
                style="left: {(p.x ?? 0.5) * 100}%; top: {(p.y ?? 0.5) * 100}%;"
              >
                {p.label || idx + 1}
              </div>
            {/each}
          </div>
        </div>

        <!-- Port List & Selected Port Editor -->
        <div class="grid grid-cols-1 md:grid-cols-12 gap-4">
          <div class="md:col-span-5 rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950/50 p-3">
            <div class="flex items-center justify-between mb-2">
              <span class="font-semibold text-slate-700 dark:text-slate-200">
                {$_("network.portsTitle")} ({draft.ports.length})
              </span>
              {#if selectedIdx >= 0}
                <button
                  type="button"
                  onclick={deleteSelectedPort}
                  class="inline-flex items-center gap-1 px-2 py-0.5 rounded text-[11px] text-rose-600 dark:text-rose-400 hover:bg-rose-50 dark:hover:bg-rose-950/40 cursor-pointer"
                >
                  <Trash2 class="w-3 h-3" />
                  {$_("common.delete")}
                </button>
              {/if}
            </div>
            <div class="max-h-48 overflow-y-auto space-y-1">
              {#each draft.ports as p, idx}
                <button
                  type="button"
                  onclick={() => selectPort(idx)}
                  class="w-full flex items-center justify-between px-2.5 py-1.5 rounded-lg text-left transition-colors cursor-pointer {selectedIdx === idx
                    ? 'bg-cyan-600 text-white'
                    : 'bg-white dark:bg-slate-900 hover:bg-slate-100 dark:hover:bg-slate-800 text-slate-700 dark:text-slate-200'}"
                >
                  <span class="font-mono text-[11px] truncate">#{idx} {p.id} ({p.label})</span>
                  <span class="text-[10px] opacity-75 font-mono">{p.x}, {p.y}</span>
                </button>
              {/each}
            </div>
          </div>

          <div class="md:col-span-7 rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/50 p-3">
            {#if selectedIdx >= 0 && draft.ports[selectedIdx]}
              {@const sp = draft.ports[selectedIdx]}
              <div class="grid grid-cols-2 sm:grid-cols-3 gap-2.5">
                <div>
                  <label for="port-id" class="block text-[11px] text-slate-500 mb-0.5">Port ID</label>
                  <input
                    id="port-id"
                    type="text"
                    bind:value={sp.id}
                    class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 px-2 py-1 text-xs font-mono"
                  />
                </div>
                <div>
                  <label for="port-label" class="block text-[11px] text-slate-500 mb-0.5">Label</label>
                  <input
                    id="port-label"
                    type="text"
                    bind:value={sp.label}
                    class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 px-2 py-1 text-xs"
                  />
                </div>
                <div>
                  <label for="port-type" class="block text-[11px] text-slate-500 mb-0.5">Type</label>
                  <select
                    id="port-type"
                    bind:value={sp.type}
                    class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 px-2 py-1 text-xs"
                  >
                    <option value="1000base-t">1000BASE-T (RJ45)</option>
                    <option value="1000base-x-sfp">1000BASE-X (SFP)</option>
                    <option value="10gbase-x-sfpp">10GBASE-X (SFP+)</option>
                    <option value="25gbase-x-sfp28">25GBASE-X (SFP28)</option>
                    <option value="console">Console</option>
                  </select>
                </div>
                <div>
                  <label for="port-x" class="block text-[11px] text-slate-500 mb-0.5">X (0.0 - 1.0)</label>
                  <input
                    id="port-x"
                    type="number"
                    step="0.005"
                    min="0"
                    max="1"
                    bind:value={sp.x}
                    class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 px-2 py-1 text-xs font-mono"
                  />
                </div>
                <div>
                  <label for="port-y" class="block text-[11px] text-slate-500 mb-0.5">Y (0.0 - 1.0)</label>
                  <input
                    id="port-y"
                    type="number"
                    step="0.005"
                    min="0"
                    max="1"
                    bind:value={sp.y}
                    class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 px-2 py-1 text-xs font-mono"
                  />
                </div>
                <div>
                  <label for="port-row" class="block text-[11px] text-slate-500 mb-0.5">Row</label>
                  <select
                    id="port-row"
                    bind:value={sp.row}
                    class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 px-2 py-1 text-xs"
                  >
                    <option value="bottom">bottom</option>
                    <option value="top">top</option>
                  </select>
                </div>
                <div class="col-span-2 sm:col-span-3">
                  <label for="port-aliases" class="block text-[11px] text-slate-500 mb-0.5">
                    {$_("network.calibAliases")}
                  </label>
                  <input
                    id="port-aliases"
                    type="text"
                    bind:value={aliasesText}
                    onchange={onAliasesChange}
                    placeholder="GigabitEthernet0/1, Gi0/1, port1.1"
                    class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 px-2 py-1 text-xs font-mono"
                  />
                </div>
              </div>
            {:else}
              <div class="py-10 text-center text-slate-400">
                {$_("network.calibSelectPortHint")}
              </div>
            {/if}
          </div>
        </div>

        <!-- Auto-detect SNMP Match Rules (Collapsible) -->
        <div class="rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950/50">
          <button
            type="button"
            onclick={() => (showMatchRules = !showMatchRules)}
            class="w-full flex items-center justify-between px-3.5 py-2.5 font-semibold text-slate-700 dark:text-slate-200 cursor-pointer"
          >
            <span>{$_("network.calibMatchRulesTitle")}</span>
            {#if showMatchRules}
              <ChevronDown class="w-4 h-4" />
            {:else}
              <ChevronRight class="w-4 h-4" />
            {/if}
          </button>
          {#if showMatchRules}
            <div class="px-3.5 pb-3.5 pt-1 grid grid-cols-1 sm:grid-cols-2 gap-3 border-t border-slate-200 dark:border-slate-800">
              <div>
                <label for="match-oid" class="block text-[11px] text-slate-500 mb-0.5">sysObjectIDs (CSV)</label>
                <input
                  id="match-oid"
                  type="text"
                  bind:value={matchSysObjectIDsText}
                  placeholder=".1.3.6.1.4.1.1182.1.25"
                  class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 px-2 py-1 text-xs font-mono"
                />
              </div>
              <div>
                <label for="match-descr" class="block text-[11px] text-slate-500 mb-0.5">sysDescr Regex (CSV)</label>
                <input
                  id="match-descr"
                  type="text"
                  bind:value={matchSysDescrText}
                  placeholder="(?i)RTX1220"
                  class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 px-2 py-1 text-xs font-mono"
                />
              </div>
              <div>
                <label for="match-ent" class="block text-[11px] text-slate-500 mb-0.5">entPhysicalModelName Regex (CSV)</label>
                <input
                  id="match-ent"
                  type="text"
                  bind:value={matchEntModelText}
                  placeholder="(?i)C9200L-24P"
                  class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 px-2 py-1 text-xs font-mono"
                />
              </div>
              <div class="grid grid-cols-2 gap-2">
                <div>
                  <label for="match-min" class="block text-[11px] text-slate-500 mb-0.5">Min Ports</label>
                  <input
                    id="match-min"
                    type="number"
                    min="0"
                    bind:value={matchMinPorts}
                    class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 px-2 py-1 text-xs"
                  />
                </div>
                <div>
                  <label for="match-max" class="block text-[11px] text-slate-500 mb-0.5">Max Ports</label>
                  <input
                    id="match-max"
                    type="number"
                    min="0"
                    bind:value={matchMaxPorts}
                    class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 px-2 py-1 text-xs"
                  />
                </div>
              </div>
            </div>
          {/if}
        </div>
      </div>

      <!-- Footer -->
      <div class="flex items-center justify-end gap-2 px-5 py-3 border-t border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950/60">
        <button
          type="button"
          onclick={handleClose}
          class="px-4 py-1.5 rounded-xl border border-slate-300 dark:border-slate-700 text-xs font-semibold text-slate-700 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800 transition-colors cursor-pointer"
        >
          {$_("common.cancel")}
        </button>
        <button
          type="button"
          onclick={handleSave}
          disabled={isSaving}
          class="inline-flex items-center gap-1.5 px-4 py-1.5 rounded-xl bg-gradient-to-r from-cyan-600 to-cyan-500 hover:from-cyan-500 hover:to-cyan-400 text-xs font-semibold text-white shadow-md shadow-cyan-600/20 disabled:opacity-50 transition-all cursor-pointer"
        >
          <Save class="w-3.5 h-3.5" />
          {$_("common.save")}
        </button>
      </div>
    </div>
  </div>
{/if}
