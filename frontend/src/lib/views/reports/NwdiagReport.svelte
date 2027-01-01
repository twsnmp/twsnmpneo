<script lang="ts">
  import { onMount } from "svelte";
  import { _ } from "svelte-i18n";
  import {
    Network,
    Code2,
    SlidersHorizontal,
    RefreshCw,
    Copy,
    Check,
    FileCode2,
    Image as ImageIcon,
    FileImage,
    ZoomIn,
    ZoomOut,
    Maximize2,
    ArrowUp,
    ArrowDown,
    X,
    Unplug,
    Download,
    Loader2,
  } from "@lucide/svelte";
  import {
    fetchNwdiagModel,
    renderNwdiagPlantUML,
    type NwdiagModel,
    type NwdiagNode,
    type NwdiagSubnet,
  } from "../../api";
  import {
    computeNwdiagLayout,
    stateDotColor,
    truncateLabel,
    type NwdiagLayoutResult,
    type PositionedNode,
  } from "./nwdiagLayout";

  let {
    searchQuery = "",
  }: {
    searchQuery?: string;
  } = $props();

  type ViewTab = "diagram" | "plantuml" | "subnets";

  let activeTab = $state<ViewTab>("diagram");
  let loading = $state(false);
  let errorMsg = $state("");
  let statusMsg = $state("");
  let copied = $state(false);

  // Query options
  let prefixLen = $state<number>(24);
  let groupByVLAN = $state<boolean>(false);
  let includeARP = $state<boolean>(false);
  let includeLineBridges = $state<boolean>(true);
  let collapseLeafRanges = $state<boolean>(true);
  let shortIP = $state<boolean>(true);
  let showState = $state<boolean>(true);

  // Diagram state
  let model = $state<NwdiagModel | null>(null);
  let plantUML = $state<string>("");
  let dark = $state<boolean>(false);
  let zoom = $state<number>(1);
  let selectedNode = $state<NwdiagNode | null>(null);
  let hoveredNodeID = $state<string>("");
  let svgEl = $state<SVGSVGElement | null>(null);

  // Panning state
  let isPanning = $state(false);
  let panStartX = 0;
  let panStartY = 0;
  let panOffsetX = $state(0);
  let panOffsetY = $state(0);

  const colorPresets = [
    { fill: "#dbeafe", border: "#2563eb", label: "Blue" },
    { fill: "#ccfbf1", border: "#0d9488", label: "Teal" },
    { fill: "#e2e8f0", border: "#475569", label: "Slate" },
    { fill: "#fef3c7", border: "#d97706", label: "Amber" },
    { fill: "#ede9fe", border: "#7c3aed", label: "Violet" },
    { fill: "#fce7f3", border: "#db2777", label: "Pink" },
    { fill: "#dcfce7", border: "#16a34a", label: "Green" },
    { fill: "#ffedd5", border: "#ea580c", label: "Orange" },
  ];

  const layout = $derived<NwdiagLayoutResult>(
    computeNwdiagLayout(model, { shortIP, showState })
  );

  const normalizedQuery = $derived(searchQuery.trim().toLowerCase());

  const matchesSearch = (node: NwdiagNode): boolean => {
    if (!normalizedQuery) return false;
    return (
      (node.Name || "").toLowerCase().includes(normalizedQuery) ||
      (node.PrimaryIP || "").toLowerCase().includes(normalizedQuery) ||
      (node.MAC || "").toLowerCase().includes(normalizedQuery) ||
      (node.Role || "").toLowerCase().includes(normalizedQuery) ||
      (node.Descr || "").toLowerCase().includes(normalizedQuery)
    );
  };

  const checkDarkMode = () =>
    typeof document !== "undefined" &&
    document.documentElement.classList.contains("dark");

  const makeTimestamp = () =>
    new Date().toISOString().slice(0, 19).replace(/[:T-]/g, "");

  const triggerDownload = (blob: Blob, filename: string) => {
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  };

  const loadData = async () => {
    loading = true;
    errorMsg = "";
    statusMsg = "";
    try {
      dark = checkDarkMode();
      const res = await fetchNwdiagModel({
        PrefixLen: Number(prefixLen),
        GroupByVLAN: groupByVLAN,
        IncludeARP: includeARP,
        IncludeLineBridges: includeLineBridges,
        CollapseLeafRanges: collapseLeafRanges,
        CollapseThreshold: 5,
        ShortIP: shortIP,
      });
      model = res;
      plantUML = res?.PlantUML || "";
      selectedNode = null;
      resetView();
    } catch (e: any) {
      errorMsg = String(e?.message || e);
    } finally {
      loading = false;
    }
  };

  export function refresh() {
    return loadData();
  }

  const syncPlantUML = async () => {
    if (!model) return;
    try {
      const updated = await renderNwdiagPlantUML(model);
      plantUML = updated;
      model = { ...model, PlantUML: updated };
    } catch (e: any) {
      errorMsg = String(e?.message || e);
    }
  };

  const resetView = () => {
    zoom = 1;
    panOffsetX = 0;
    panOffsetY = 0;
  };

  const zoomIn = () => {
    zoom = Math.min(2.5, Math.round((zoom + 0.15) * 100) / 100);
  };

  const zoomOut = () => {
    zoom = Math.max(0.35, Math.round((zoom - 0.15) * 100) / 100);
  };

  const onPointerDown = (e: MouseEvent) => {
    if (e.button !== 0) return;
    if ((e.target as HTMLElement)?.closest?.("[data-nwdiag-node]")) return;
    isPanning = true;
    panStartX = e.clientX - panOffsetX;
    panStartY = e.clientY - panOffsetY;
  };

  const onPointerMove = (e: MouseEvent) => {
    if (!isPanning) return;
    panOffsetX = e.clientX - panStartX;
    panOffsetY = e.clientY - panStartY;
  };

  const onPointerUp = () => {
    isPanning = false;
  };

  const onWheel = (e: WheelEvent) => {
    if (!e.ctrlKey && !e.metaKey) return;
    e.preventDefault();
    if (e.deltaY < 0) zoomIn();
    else zoomOut();
  };

  const moveSubnet = async (index: number, delta: number) => {
    if (!model || !model.Subnets) return;
    const target = index + delta;
    if (target < 0 || target >= model.Subnets.length) return;
    const list = [...model.Subnets];
    const tmp = list[index];
    list[index] = list[target];
    list[target] = tmp;
    model = { ...model, Subnets: list };
    await syncPlantUML();
  };

  const updateSubnetField = async (
    index: number,
    patch: Partial<NwdiagSubnet>
  ) => {
    if (!model || !model.Subnets) return;
    const list = model.Subnets.map((s, i) => (i === index ? { ...s, ...patch } : s));
    model = { ...model, Subnets: list };
    await syncPlantUML();
  };

  const copyPlantUML = async () => {
    if (!plantUML) return;
    errorMsg = "";
    try {
      await navigator.clipboard.writeText(plantUML);
      copied = true;
      setTimeout(() => {
        copied = false;
      }, 2000);
    } catch (e: any) {
      errorMsg = String(e?.message || e);
    }
  };

  const handleExportPlantUML = () => {
    if (!plantUML) return;
    errorMsg = "";
    const filename = `TWSNMPNEO_NWDIAG_${makeTimestamp()}.puml`;
    triggerDownload(new Blob([plantUML], { type: "text/plain;charset=utf-8" }), filename);
    statusMsg = `${$_("Nwdiag.ExportSuccess") || "保存しました"}: ${filename}`;
  };

  const serializeSVG = (): string => {
    if (!svgEl) return "";
    const clone = svgEl.cloneNode(true) as SVGSVGElement;
    clone.setAttribute("xmlns", "http://www.w3.org/2000/svg");
    clone.setAttribute("width", String(layout.width));
    clone.setAttribute("height", String(layout.height));
    clone.removeAttribute("style");
    return `<?xml version="1.0" encoding="UTF-8"?>\n` + new XMLSerializer().serializeToString(clone);
  };

  const handleExportSVG = () => {
    const svgText = serializeSVG();
    if (!svgText) return;
    errorMsg = "";
    const filename = `TWSNMPNEO_NWDIAG_${makeTimestamp()}.svg`;
    triggerDownload(new Blob([svgText], { type: "image/svg+xml;charset=utf-8" }), filename);
    statusMsg = `${$_("Nwdiag.ExportSuccess") || "保存しました"}: ${filename}`;
  };

  const handleExportPNG = async () => {
    const svgText = serializeSVG();
    if (!svgText) return;
    errorMsg = "";
    statusMsg = "";
    try {
      const scale = 2;
      const canvas = document.createElement("canvas");
      canvas.width = Math.max(1, Math.round(layout.width * scale));
      canvas.height = Math.max(1, Math.round(layout.height * scale));
      const ctx = canvas.getContext("2d");
      if (!ctx) return;

      const svgBlob = new Blob([svgText], { type: "image/svg+xml;charset=utf-8" });
      const url = URL.createObjectURL(svgBlob);
      const img = new Image();
      await new Promise<void>((resolve, reject) => {
        img.onload = () => resolve();
        img.onerror = (err) => reject(err);
        img.src = url;
      });
      ctx.fillStyle = dark ? "#0f172a" : "#ffffff";
      ctx.fillRect(0, 0, canvas.width, canvas.height);
      ctx.drawImage(img, 0, 0, canvas.width, canvas.height);
      URL.revokeObjectURL(url);

      const pngBlob = await new Promise<Blob | null>((resolve) =>
        canvas.toBlob((b) => resolve(b), "image/png")
      );
      if (!pngBlob) {
        throw new Error("Failed to encode PNG");
      }
      const filename = `TWSNMPNEO_NWDIAG_${makeTimestamp()}.png`;
      triggerDownload(pngBlob, filename);
      statusMsg = `${$_("Nwdiag.ExportSuccess") || "保存しました"}: ${filename}`;
    } catch (e: any) {
      errorMsg = String(e?.message || e);
    }
  };

  const selectNode = (pn: PositionedNode) => {
    selectedNode = pn.node;
  };

  onMount(() => {
    dark = checkDarkMode();
    void loadData();
    const obs = new MutationObserver(() => {
      dark = checkDarkMode();
    });
    obs.observe(document.documentElement, { attributes: true, attributeFilter: ["class"] });
    return () => obs.disconnect();
  });
</script>

<div class="flex flex-col gap-3">
  <!-- Header & Action Toolbar -->
  <div class="flex flex-wrap items-center justify-between gap-2.5 p-3 bg-white dark:bg-slate-900 rounded-2xl border border-slate-200 dark:border-slate-800 shadow-xs">
    <div class="flex flex-wrap items-center gap-2.5">
      <div class="inline-flex rounded-xl border border-slate-200 dark:border-slate-700 bg-slate-100 dark:bg-slate-950 p-0.5">
        <button
          type="button"
          onclick={() => (activeTab = "diagram")}
          class="inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-semibold transition-all cursor-pointer {activeTab === 'diagram'
            ? 'bg-cyan-600 text-white shadow-xs'
            : 'text-slate-600 dark:text-slate-300 hover:text-slate-900 dark:hover:text-white'}"
        >
          <Network class="w-3.5 h-3.5" />
          <span>{$_("Nwdiag.TabDiagram") || "構成図"}</span>
        </button>
        <button
          type="button"
          onclick={() => (activeTab = "plantuml")}
          class="inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-semibold transition-all cursor-pointer {activeTab === 'plantuml'
            ? 'bg-cyan-600 text-white shadow-xs'
            : 'text-slate-600 dark:text-slate-300 hover:text-slate-900 dark:hover:text-white'}"
        >
          <Code2 class="w-3.5 h-3.5" />
          <span>{$_("Nwdiag.TabPlantUML") || "PlantUML"}</span>
        </button>
        <button
          type="button"
          onclick={() => (activeTab = "subnets")}
          class="inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-semibold transition-all cursor-pointer {activeTab === 'subnets'
            ? 'bg-cyan-600 text-white shadow-xs'
            : 'text-slate-600 dark:text-slate-300 hover:text-slate-900 dark:hover:text-white'}"
        >
          <SlidersHorizontal class="w-3.5 h-3.5" />
          <span>{$_("Nwdiag.TabSubnets") || "サブネット設定"}</span>
        </button>
      </div>

      {#if model}
        <div class="flex flex-wrap items-center gap-1.5 text-[11px] font-semibold">
          <span class="rounded-full bg-blue-100 dark:bg-blue-950/70 text-blue-700 dark:text-blue-300 border border-blue-200 dark:border-blue-800/60 px-2.5 py-0.5">
            {$_("Nwdiag.Subnets") || "サブネット"}: {model.TotalSubnets}
          </span>
          <span class="rounded-full bg-emerald-100 dark:bg-emerald-950/70 text-emerald-700 dark:text-emerald-300 border border-emerald-200 dark:border-emerald-800/60 px-2.5 py-0.5">
            {$_("Nwdiag.Nodes") || "ノード"}: {model.TotalNodes}
          </span>
          <span class="rounded-full bg-purple-100 dark:bg-purple-950/70 text-purple-700 dark:text-purple-300 border border-purple-200 dark:border-purple-800/60 px-2.5 py-0.5">
            {$_("Nwdiag.Bridges") || "ブリッジ"}: {model.TotalBridges}
          </span>
        </div>
      {/if}
    </div>

    <div class="flex flex-wrap items-center gap-1.5">
      <button
        type="button"
        onclick={loadData}
        disabled={loading}
        class="inline-flex items-center gap-1.5 rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-800 hover:bg-slate-100 dark:hover:bg-slate-700 px-2.5 py-1.5 text-xs font-semibold text-slate-700 dark:text-slate-200 transition-colors cursor-pointer disabled:opacity-40"
      >
        <RefreshCw class="w-3.5 h-3.5 {loading ? 'animate-spin' : ''}" />
        <span>{$_("Nwdiag.Refresh") || "再読込"}</span>
      </button>
      <button
        type="button"
        onclick={copyPlantUML}
        disabled={!plantUML}
        class="inline-flex items-center gap-1.5 rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-800 hover:bg-slate-100 dark:hover:bg-slate-700 px-2.5 py-1.5 text-xs font-semibold text-slate-700 dark:text-slate-200 transition-colors cursor-pointer disabled:opacity-40"
      >
        {#if copied}
          <Check class="w-3.5 h-3.5 text-emerald-500" />
        {:else}
          <Copy class="w-3.5 h-3.5" />
        {/if}
        <span>{copied ? ($_("Nwdiag.Copied") || "コピー済") : ($_("Nwdiag.CopyPUML") || "PUMLコピー")}</span>
      </button>
      <button
        type="button"
        onclick={handleExportPlantUML}
        disabled={!plantUML}
        class="inline-flex items-center gap-1.5 rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-800 hover:bg-slate-100 dark:hover:bg-slate-700 px-2.5 py-1.5 text-xs font-semibold text-slate-700 dark:text-slate-200 transition-colors cursor-pointer disabled:opacity-40"
      >
        <FileCode2 class="w-3.5 h-3.5" />
        <span>PlantUML (.puml)</span>
      </button>
      {#if activeTab === "diagram"}
        <button
          type="button"
          onclick={handleExportSVG}
          disabled={!model || layout.subnets.length === 0}
          class="inline-flex items-center gap-1.5 rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-800 hover:bg-slate-100 dark:hover:bg-slate-700 px-2.5 py-1.5 text-xs font-semibold text-slate-700 dark:text-slate-200 transition-colors cursor-pointer disabled:opacity-40"
        >
          <ImageIcon class="w-3.5 h-3.5" />
          <span>SVG</span>
        </button>
        <button
          type="button"
          onclick={handleExportPNG}
          disabled={!model || layout.subnets.length === 0}
          class="inline-flex items-center gap-1.5 rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-800 hover:bg-slate-100 dark:hover:bg-slate-700 px-2.5 py-1.5 text-xs font-semibold text-slate-700 dark:text-slate-200 transition-colors cursor-pointer disabled:opacity-40"
        >
          <FileImage class="w-3.5 h-3.5" />
          <span>PNG</span>
        </button>
      {/if}
    </div>
  </div>

  <!-- Filter & Options Bar -->
  <div class="flex flex-wrap items-center gap-x-4 gap-y-2 px-3.5 py-2.5 bg-white/80 dark:bg-slate-900/70 rounded-2xl border border-slate-200 dark:border-slate-800 text-xs">
    <div class="flex items-center gap-1.5">
      <span class="font-semibold text-slate-600 dark:text-slate-300">{$_("Nwdiag.Prefix") || "集約プレフィックス"}:</span>
      <select
        bind:value={prefixLen}
        onchange={loadData}
        class="rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-2 py-1 text-xs text-slate-800 dark:text-slate-100 focus:border-cyan-500 focus:outline-none"
      >
        <option value={24}>/24 (Class C)</option>
        <option value={16}>/16 (Class B)</option>
      </select>
    </div>

    <label class="flex items-center gap-1.5 cursor-pointer text-slate-700 dark:text-slate-200">
      <input type="checkbox" bind:checked={groupByVLAN} onchange={loadData} class="rounded border-slate-300 dark:border-slate-600 text-cyan-600 focus:ring-cyan-500" />
      <span>{$_("Nwdiag.GroupByVLAN") || "VLAN別に分割"}</span>
    </label>

    <label class="flex items-center gap-1.5 cursor-pointer text-slate-700 dark:text-slate-200">
      <input type="checkbox" bind:checked={includeLineBridges} onchange={loadData} class="rounded border-slate-300 dark:border-slate-600 text-cyan-600 focus:ring-cyan-500" />
      <span>{$_("Nwdiag.IncludeLineBridges") || "ラインからブリッジ推定"}</span>
    </label>

    <label class="flex items-center gap-1.5 cursor-pointer text-slate-700 dark:text-slate-200">
      <input type="checkbox" bind:checked={includeARP} onchange={loadData} class="rounded border-slate-300 dark:border-slate-600 text-cyan-600 focus:ring-cyan-500" />
      <span>{$_("Nwdiag.IncludeARP") || "ARPホストを含める"}</span>
    </label>

    <label class="flex items-center gap-1.5 cursor-pointer text-slate-700 dark:text-slate-200">
      <input type="checkbox" bind:checked={collapseLeafRanges} onchange={loadData} class="rounded border-slate-300 dark:border-slate-600 text-cyan-600 focus:ring-cyan-500" />
      <span>{$_("Nwdiag.CollapseLeafRanges") || "クライアント/ARPをレンジ集約"}</span>
    </label>

    <label class="flex items-center gap-1.5 cursor-pointer text-slate-700 dark:text-slate-200">
      <input type="checkbox" bind:checked={shortIP} class="rounded border-slate-300 dark:border-slate-600 text-cyan-600 focus:ring-cyan-500" />
      <span>{$_("Nwdiag.ShortIP") || "短縮IP表記 (.x)"}</span>
    </label>

    <label class="flex items-center gap-1.5 cursor-pointer text-slate-700 dark:text-slate-200">
      <input type="checkbox" bind:checked={showState} class="rounded border-slate-300 dark:border-slate-600 text-cyan-600 focus:ring-cyan-500" />
      <span>{$_("Nwdiag.ShowState") || "ステート表示"}</span>
    </label>
  </div>

  {#if errorMsg}
    <div class="px-3.5 py-2 text-xs text-rose-700 bg-rose-50 dark:bg-rose-950/40 dark:text-rose-300 rounded-xl border border-rose-200 dark:border-rose-800/60 flex items-center justify-between gap-2">
      <span class="break-all">{errorMsg}</span>
      <button type="button" class="text-xs underline shrink-0 cursor-pointer" onclick={() => (errorMsg = "")}>OK</button>
    </div>
  {/if}
  {#if statusMsg}
    <div class="px-3.5 py-2 text-xs text-emerald-700 bg-emerald-50 dark:bg-emerald-950/40 dark:text-emerald-300 rounded-xl border border-emerald-200 dark:border-emerald-800/60 flex items-center justify-between">
      <span>{statusMsg}</span>
      <button type="button" class="text-xs underline ml-2 cursor-pointer" onclick={() => (statusMsg = "")}>OK</button>
    </div>
  {/if}

  {#if loading}
    <div class="flex items-center justify-center py-20 text-slate-500 dark:text-slate-400">
      <Loader2 class="w-5 h-5 mr-2 animate-spin text-cyan-500" />
      <span class="text-sm">{$_("Nwdiag.Loading") || "構成図を生成中..."}</span>
    </div>
  {:else if !model || model.Subnets.length === 0}
    <div class="flex flex-col items-center justify-center py-20 text-slate-500 dark:text-slate-400 bg-white dark:bg-slate-900 rounded-2xl border border-slate-200 dark:border-slate-800">
      <Unplug class="w-10 h-10 mb-2 opacity-60" />
      <p class="text-sm">{$_("Nwdiag.NoData") || "表示可能なIPv4サブネットデータがありません。"}</p>
    </div>
  {:else if activeTab === "diagram"}
    <!-- Diagram Canvas + Optional Inspector -->
    <div class="relative bg-white dark:bg-slate-900 rounded-2xl border border-slate-200 dark:border-slate-800 overflow-hidden shadow-xs">
      <!-- Floating Zoom Controls -->
      <div class="absolute top-3 right-3 z-10 flex items-center gap-1 bg-white/90 dark:bg-slate-800/90 backdrop-blur px-1.5 py-1 rounded-xl border border-slate-200 dark:border-slate-700 shadow-xs">
        <button
          type="button"
          class="p-1 rounded-lg hover:bg-slate-100 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-200 cursor-pointer"
          onclick={zoomOut}
          title="Zoom Out"
        >
          <ZoomOut class="w-3.5 h-3.5" />
        </button>
        <span class="text-[11px] font-mono w-10 text-center text-slate-700 dark:text-slate-200">
          {Math.round(zoom * 100)}%
        </span>
        <button
          type="button"
          class="p-1 rounded-lg hover:bg-slate-100 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-200 cursor-pointer"
          onclick={zoomIn}
          title="Zoom In"
        >
          <ZoomIn class="w-3.5 h-3.5" />
        </button>
        <button
          type="button"
          class="p-1 rounded-lg hover:bg-slate-100 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-200 cursor-pointer"
          onclick={resetView}
          title="Reset View"
        >
          <Maximize2 class="w-3.5 h-3.5" />
        </button>
      </div>

      <!-- Interactive SVG Viewport -->
      <!-- svelte-ignore a11y_no_static_element_interactions -->
      <div
        class="w-full overflow-auto select-none"
        style="height: calc(100vh - 20rem); min-height: 420px; cursor: {isPanning ? 'grabbing' : 'grab'};"
        onmousedown={onPointerDown}
        onmousemove={onPointerMove}
        onmouseup={onPointerUp}
        onmouseleave={onPointerUp}
        onwheel={onWheel}
      >
        <div
          class="inline-block origin-top-left transition-transform duration-75"
          style="transform: translate({panOffsetX}px, {panOffsetY}px) scale({zoom});"
        >
          <svg
            bind:this={svgEl}
            viewBox="0 0 {layout.width} {layout.height}"
            width={layout.width}
            height={layout.height}
            style="background-color: {dark ? '#0f172a' : '#ffffff'}; font-family: ui-sans-serif, system-ui, -apple-system, sans-serif;"
          >
            <!-- Title -->
            <text
              x={36}
              y={28}
              fill={dark ? "#f1f5f9" : "#0f172a"}
              font-size="16"
              font-weight="700"
            >
              {layout.title}
            </text>

            <!-- Connectors -->
            {#each layout.connectors as conn (conn.id)}
              {@const isHighlighted = hoveredNodeID === conn.nodeID || selectedNode?.ID === conn.nodeID}
              <line
                x1={conn.x1}
                y1={conn.y1}
                x2={conn.x2}
                y2={conn.y2}
                stroke={isHighlighted ? "#0891b2" : dark ? "#64748b" : "#334155"}
                stroke-width={isHighlighted ? 2.4 : 1.6}
                stroke-dasharray={conn.dashed ? "5,4" : undefined}
              />
              {#if conn.label}
                <text
                  x={conn.labelX}
                  y={conn.labelY}
                  fill={isHighlighted ? (dark ? "#67e8f9" : "#0e7490") : dark ? "#94a3b8" : "#475569"}
                  font-size="12"
                  font-family="ui-monospace, SFMono-Regular, Menlo, monospace"
                >
                  {conn.label}
                </text>
              {/if}
            {/each}

            <!-- Horizontal Subnet Buses -->
            {#each layout.subnets as sub (sub.subnet.ID)}
              <g>
                <text
                  x={sub.labelX}
                  y={sub.labelY + 2}
                  fill={dark ? sub.subnet.Color : sub.subnet.BorderColor}
                  font-size="14"
                  font-weight="700"
                  font-family="ui-monospace, SFMono-Regular, Menlo, monospace"
                >
                  {truncateLabel(sub.subnet.Name, 20)}
                </text>
                <text
                  x={sub.labelX}
                  y={sub.labelY + 20}
                  fill={dark ? "#94a3b8" : "#475569"}
                  font-size="12"
                  font-family="ui-monospace, SFMono-Regular, Menlo, monospace"
                >
                  {sub.subnet.CIDR}
                </text>

                <rect
                  x={sub.busX}
                  y={sub.busY}
                  width={sub.busW}
                  height={sub.busH}
                  rx="4"
                  ry="4"
                  fill={dark ? sub.subnet.BorderColor : sub.subnet.Color}
                  fill-opacity={dark ? "0.35" : "1"}
                  stroke={sub.subnet.BorderColor}
                  stroke-width="1.8"
                />
              </g>
            {/each}

            <!-- Collapsed Leaf / ARP Groups -->
            {#each layout.collapsed as col (col.group.ID)}
              <g>
                <line
                  x1={col.stubX}
                  y1={col.stubY1}
                  x2={col.stubX}
                  y2={col.stubY2}
                  stroke={dark ? "#64748b" : "#334155"}
                  stroke-width="1.6"
                />
                <text
                  x={col.labelX}
                  y={col.labelY}
                  text-anchor="middle"
                  fill={dark ? "#cbd5e1" : "#1e293b"}
                  font-size="13"
                  font-family="ui-monospace, SFMono-Regular, Menlo, monospace"
                >
                  {col.group.Label}
                </text>
                <title>{col.group.IPs?.join(", ")}</title>
              </g>
            {/each}

            <!-- Node Boxes -->
            {#each layout.nodes as pn (pn.node.ID)}
              {@const isSelected = selectedNode?.ID === pn.node.ID}
              {@const isHovered = hoveredNodeID === pn.node.ID}
              {@const isMatch = matchesSearch(pn.node)}
              <!-- svelte-ignore a11y_click_events_have_key_events -->
              <!-- svelte-ignore a11y_no_static_element_interactions -->
              <g
                data-nwdiag-node="true"
                style="cursor: pointer;"
                opacity={normalizedQuery && !isMatch ? 0.35 : 1}
                onmouseenter={() => (hoveredNodeID = pn.node.ID)}
                onmouseleave={() => (hoveredNodeID = "")}
                onclick={() => selectNode(pn)}
              >
                <rect
                  x={pn.x}
                  y={pn.y}
                  width={pn.w}
                  height={pn.h}
                  rx="7"
                  ry="7"
                  fill={isMatch ? (dark ? "#164e63" : "#ecfeff") : dark ? "#1e293b" : "#ffffff"}
                  stroke={isSelected || isMatch ? "#0891b2" : isHovered ? "#06b6d4" : dark ? "#94a3b8" : "#0f172a"}
                  stroke-width={isSelected || isMatch ? 2.4 : 1.7}
                />
                {#if showState && pn.node.State}
                  <circle
                    cx={pn.x + pn.w - 11}
                    cy={pn.y + 11}
                    r="4"
                    fill={stateDotColor(pn.node.State)}
                  />
                {/if}
                <text
                  x={pn.cx}
                  y={pn.y + pn.h / 2 + 5}
                  text-anchor="middle"
                  fill={dark ? "#f8fafc" : "#0f172a"}
                  font-size="13.5"
                  font-weight={pn.isBold ? "700" : "400"}
                  font-family="ui-monospace, SFMono-Regular, Menlo, monospace"
                >
                  {truncateLabel(pn.node.Name, 16)}
                </text>
                <title>
                  {pn.node.Name} ({pn.node.PrimaryIP}){pn.node.Role ? ` [${pn.node.Role}]` : ""}{pn.node.Descr ? `\n${pn.node.Descr}` : ""}
                </title>
              </g>
            {/each}
          </svg>
        </div>
      </div>

      <!-- Selected Node Detail Bar -->
      {#if selectedNode}
        <div class="border-t border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950/70 px-3.5 py-2.5 flex flex-wrap items-center justify-between gap-2 text-xs">
          <div class="flex flex-wrap items-center gap-3">
            <span class="font-bold text-slate-900 dark:text-white flex items-center gap-1.5">
              <span
                class="inline-block w-2.5 h-2.5 rounded-full"
                style="background-color: {stateDotColor(selectedNode.State)};"
              ></span>
              {selectedNode.Name}
            </span>
            <span class="font-mono text-slate-600 dark:text-slate-300">IP: {selectedNode.PrimaryIP}</span>
            {#if selectedNode.MAC}
              <span class="font-mono text-slate-600 dark:text-slate-300">MAC: {selectedNode.MAC}</span>
            {/if}
            {#if selectedNode.Role}
              <span class="rounded-full bg-indigo-100 dark:bg-indigo-950/70 text-indigo-700 dark:text-indigo-300 px-2 py-0.5 text-[11px] font-semibold">
                {selectedNode.Role}
              </span>
            {/if}
            {#if selectedNode.VLAN > 0}
              <span class="rounded-full bg-teal-100 dark:bg-teal-950/70 text-teal-700 dark:text-teal-300 px-2 py-0.5 text-[11px] font-semibold">
                VLAN {selectedNode.VLAN}
              </span>
            {/if}
            {#if selectedNode.IsBridge}
              <span class="rounded-full bg-purple-100 dark:bg-purple-950/70 text-purple-700 dark:text-purple-300 px-2 py-0.5 text-[11px] font-semibold">
                {$_("Nwdiag.BridgeDevice") || "ブリッジ機器"}
              </span>
            {/if}
            {#if selectedNode.Descr}
              <span class="text-slate-500 dark:text-slate-400 truncate max-w-md">{selectedNode.Descr}</span>
            {/if}
          </div>
          <button
            type="button"
            class="p-1 rounded-lg hover:bg-slate-200 dark:hover:bg-slate-800 text-slate-500 dark:text-slate-400 cursor-pointer"
            onclick={() => (selectedNode = null)}
          >
            <X class="w-3.5 h-3.5" />
          </button>
        </div>
      {/if}
    </div>
  {:else if activeTab === "plantuml"}
    <!-- PlantUML Source View -->
    <div class="bg-white dark:bg-slate-900 rounded-2xl border border-slate-200 dark:border-slate-800 p-4 shadow-xs">
      <div class="flex items-center justify-between mb-3">
        <span class="text-xs font-bold text-slate-700 dark:text-slate-200">
          PlantUML (`nwdiag`) Source
        </span>
        <div class="flex items-center gap-1.5">
          <button
            type="button"
            onclick={copyPlantUML}
            class="inline-flex items-center gap-1.5 rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-800 hover:bg-slate-100 dark:hover:bg-slate-700 px-2.5 py-1 text-xs font-semibold text-slate-700 dark:text-slate-200 cursor-pointer"
          >
            {#if copied}
              <Check class="w-3.5 h-3.5 text-emerald-500" />
            {:else}
              <Copy class="w-3.5 h-3.5" />
            {/if}
            <span>{copied ? ($_("Nwdiag.Copied") || "コピー済") : ($_("Nwdiag.CopyPUML") || "コピー")}</span>
          </button>
          <button
            type="button"
            onclick={handleExportPlantUML}
            class="inline-flex items-center gap-1.5 rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-800 hover:bg-slate-100 dark:hover:bg-slate-700 px-2.5 py-1 text-xs font-semibold text-slate-700 dark:text-slate-200 cursor-pointer"
          >
            <Download class="w-3.5 h-3.5" />
            <span>{$_("Nwdiag.DownloadPUML") || ".puml 保存"}</span>
          </button>
        </div>
      </div>
      <pre class="w-full overflow-auto p-3.5 rounded-xl bg-slate-950 text-slate-100 text-xs font-mono leading-relaxed" style="max-height: calc(100vh - 21rem);">{plantUML}</pre>
    </div>
  {:else if activeTab === "subnets"}
    <!-- Subnet Customization Table -->
    <div class="bg-white dark:bg-slate-900 rounded-2xl border border-slate-200 dark:border-slate-800 p-4 shadow-xs">
      <p class="text-xs text-slate-500 dark:text-slate-400 mb-3">
        {$_("Nwdiag.SubnetSettingsDesc") || "サブネット名・カラー・表示順を編集すると、構成図および PlantUML 出力に即時反映されます。"}
      </p>
      <div class="overflow-x-auto rounded-xl border border-slate-200 dark:border-slate-800">
        <table class="w-full text-xs text-left text-slate-700 dark:text-slate-200">
          <thead class="text-[11px] uppercase bg-slate-100 dark:bg-slate-800/80 text-slate-600 dark:text-slate-300">
            <tr>
              <th class="px-3 py-2.5">{$_("Nwdiag.ColVisible") || "表示"}</th>
              <th class="px-3 py-2.5">{$_("Nwdiag.ColOrder") || "順序"}</th>
              <th class="px-3 py-2.5">{$_("Nwdiag.ColSubnetName") || "サブネット名"}</th>
              <th class="px-3 py-2.5">CIDR</th>
              <th class="px-3 py-2.5">{$_("Nwdiag.ColColor") || "バス色"}</th>
              <th class="px-3 py-2.5">{$_("Nwdiag.ColMembers") || "機器数"}</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-200 dark:divide-slate-800">
            {#each model.Subnets as sub, idx (sub.ID)}
              <tr class="hover:bg-slate-50 dark:hover:bg-slate-800/40">
                <td class="px-3 py-2">
                  <input
                    type="checkbox"
                    checked={!sub.Hidden}
                    onchange={(e: Event) =>
                      updateSubnetField(idx, { Hidden: !(e.target as HTMLInputElement).checked })}
                    class="rounded border-slate-300 dark:border-slate-600 text-cyan-600 focus:ring-cyan-500 cursor-pointer"
                  />
                </td>
                <td class="px-3 py-2 whitespace-nowrap">
                  <div class="flex items-center gap-1">
                    <button
                      type="button"
                      class="p-1 rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-800 hover:bg-slate-100 dark:hover:bg-slate-700 disabled:opacity-35 cursor-pointer"
                      disabled={idx === 0}
                      onclick={() => moveSubnet(idx, -1)}
                    >
                      <ArrowUp class="w-3.5 h-3.5" />
                    </button>
                    <button
                      type="button"
                      class="p-1 rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-800 hover:bg-slate-100 dark:hover:bg-slate-700 disabled:opacity-35 cursor-pointer"
                      disabled={idx === model.Subnets.length - 1}
                      onclick={() => moveSubnet(idx, 1)}
                    >
                      <ArrowDown class="w-3.5 h-3.5" />
                    </button>
                  </div>
                </td>
                <td class="px-3 py-2">
                  <input
                    type="text"
                    value={sub.Name}
                    onchange={(e: Event) =>
                      updateSubnetField(idx, { Name: (e.target as HTMLInputElement).value })}
                    class="rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-2.5 py-1 text-xs w-48 text-slate-800 dark:text-slate-100 focus:border-cyan-500 focus:outline-none"
                  />
                </td>
                <td class="px-3 py-2 font-mono">{sub.CIDR}</td>
                <td class="px-3 py-2">
                  <div class="flex items-center gap-1.5">
                    {#each colorPresets as preset}
                      <button
                        type="button"
                        class="w-5 h-5 rounded border-2 transition-transform hover:scale-110 cursor-pointer"
                        style="background-color: {preset.fill}; border-color: {preset.border}; outline: {sub.BorderColor === preset.border ? '2px solid #0891b2' : 'none'}; outline-offset: 1px;"
                        title={preset.label}
                        onclick={() =>
                          updateSubnetField(idx, { Color: preset.fill, BorderColor: preset.border })}
                      ></button>
                    {/each}
                  </div>
                </td>
                <td class="px-3 py-2 font-mono">
                  {(sub.Members?.length || 0) +
                    (sub.Collapsed || []).reduce((acc, g) => acc + (g.Count || 0), 0)}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </div>
  {/if}
</div>
