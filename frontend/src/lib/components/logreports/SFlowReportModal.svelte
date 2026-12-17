<script lang="ts">
  import "maplibre-gl/dist/maplibre-gl.css";
  import type { Map as MapGl } from "maplibre-gl";
  import { tick } from "svelte";
  import { Activity, Box, Calendar, Globe, ListOrdered, Network, Sparkles, TrendingUp } from "@lucide/svelte";
  import { _ } from "svelte-i18n";
  import { fetchLocConf, type LocConfEnt } from "../../api";
  import { renderBytes } from "../../common";
  import { showLogHeatmap } from "../../charts/eventlog";
  import { renderFlowGeoMap } from "../../charts/flowMap";
  import type { FlowFFTEntry, NetFlowEdgeItem } from "../../charts/netflow";
  import {
    getSFlowFFTMap,
    getSFlowFlowList,
    getSFlowTopList,
    showSFlowFFT3DChart,
    showSFlowFFTChart,
    showSFlowGraphChart,
    showSFlowTop3DChart,
    showSFlowTopChart,
    showSFlowTrafficChart,
    type SFlowAggItem,
  } from "../../charts/sflow";
  import LogReportShell, { type ReportTabDef } from "./LogReportShell.svelte";
  import LogReportAITab from "./LogReportAITab.svelte";

  let {
    show = $bindable(false),
    logs = [],
  }: {
    show: boolean;
    logs: any[];
  } = $props();

  let activeTab = $state("heatmap");
  let topListType = $state("sender");
  let flowMode = $state("force");
  let flowType = $state("bytes");
  let flowMac = $state(false);
  let fftSrc = $state("Total");
  let fftDispType = $state("freq");
  let topSearch = $state("");
  let flowSearch = $state("");
  let locConf = $state<LocConfEnt | null>(null);
  let mapInstance: MapGl | null = null;

  $effect(() => {
    if (show) {
      fetchLocConf().then((c) => (locConf = c)).catch(() => {});
    } else if (mapInstance) {
      mapInstance.remove();
      mapInstance = null;
    }
  });

  const tabs: ReportTabDef[] = $derived([
    { id: "heatmap", label: $_("logReport.tabHeatmap"), icon: Calendar },
    { id: "traffic", label: $_("logReport.flow.tabTraffic"), icon: TrendingUp },
    { id: "topList", label: $_("logReport.flow.tabTopList"), icon: ListOrdered },
    { id: "topList3D", label: $_("logReport.flow.tabTopList3D"), icon: Box },
    { id: "flow", label: $_("logReport.flow.tabFlowGraph"), icon: Network },
    { id: "fft", label: $_("logReport.flow.tabFFT"), icon: Activity },
    { id: "fft3d", label: $_("logReport.flow.tabFFT3D"), icon: Box },
    { id: "map", label: $_("logReport.flow.tabMap"), icon: Globe },
    { id: "ai", label: $_("logReport.tabAi"), icon: Sparkles, isAi: true },
  ]);

  const stats = $derived.by(() => {
    let totalBytes = 0;
    let reasonCount = 0;
    const srcSet = new Set<string>();
    const dstSet = new Set<string>();
    const protoMap = new Map<string, { proto: string; samples: number; bytes: number; reasons: number }>();

    for (const l of logs || []) {
      const b = Number(l.bytes ?? 0);
      const r = Number(l.reason ?? 0);
      totalBytes += b;
      if (r !== 0) reasonCount++;
      if (l.srcAddr) srcSet.add(l.srcAddr);
      if (l.dstAddr) dstSet.add(l.dstAddr);

      const pr = String(l.protocol || "-");
      let pe = protoMap.get(pr);
      if (!pe) {
        pe = { proto: pr, samples: 0, bytes: 0, reasons: 0 };
        protoMap.set(pr, pe);
      }
      pe.samples++;
      pe.bytes += b;
      if (r !== 0) pe.reasons++;
    }

    const totalSamples = (logs || []).length;
    const protoRows = Array.from(protoMap.values())
      .map((e) => ({
        ...e,
        ratio: totalSamples > 0 ? ((e.samples / totalSamples) * 100).toFixed(1) + "%" : "0.0%",
      }))
      .sort((a, b) => b.bytes - a.bytes);

    return {
      totalSamples,
      totalBytes,
      reasonCount,
      uniqueSrcIPs: srcSet.size,
      uniqueDstIPs: dstSet.size,
      protoRows,
    };
  });

  const topList = $derived<SFlowAggItem[]>(getSFlowTopList(logs || [], topListType));
  const filteredTopList = $derived(
    topSearch.trim()
      ? topList.filter((r) => r.Name.toLowerCase().includes(topSearch.toLowerCase()))
      : topList
  );

  const flowList = $derived<NetFlowEdgeItem[]>(getSFlowFlowList(logs || [], flowMac));
  const filteredFlowList = $derived(
    flowSearch.trim()
      ? flowList.filter(
          (r) =>
            r.source.toLowerCase().includes(flowSearch.toLowerCase()) ||
            r.target.toLowerCase().includes(flowSearch.toLowerCase())
        )
      : flowList
  );

  const fftMap = $derived<Map<string, FlowFFTEntry>>(getSFlowFFTMap(logs || []));
  const fftSrcOptions = $derived(Array.from(fftMap.keys()));

  const renderMap = () => {
    mapInstance = renderFlowGeoMap("sfMapContainer", locConf, logs, mapInstance);
  };

  const renderChart = async () => {
    await tick();
    if (!show) return;
    if (activeTab === "heatmap") showLogHeatmap("sfHeatmapChart", logs);
    else if (activeTab === "traffic") showSFlowTrafficChart("sfTrafficChart", logs);
    else if (activeTab === "topList") showSFlowTopChart("sfTopChart", topList);
    else if (activeTab === "topList3D") showSFlowTop3DChart("sfTop3DChart", logs, topListType);
    else if (activeTab === "flow") showSFlowGraphChart("sfFlowChart", flowList, flowMode, flowType);
    else if (activeTab === "fft") showSFlowFFTChart("sfFFTChart", fftMap, fftSrc, fftDispType);
    else if (activeTab === "fft3d") showSFlowFFT3DChart("sfFFT3DChart", fftMap, fftDispType);
    else if (activeTab === "map") renderMap();
  };

  $effect(() => {
    if (show) {
      activeTab;
      topListType;
      flowMode;
      flowType;
      flowMac;
      fftSrc;
      fftDispType;
      logs;
      renderChart();
    }
  });

  const exportCsv = () => {
    let csv = "\uFEFFName,Count,Bytes\n";
    csv += topList.map((r) => `"${r.Name}",${r.Count},${r.Bytes}`).join("\n");
    const blob = new Blob([csv], { type: "text/csv;charset=utf-8;" });
    const link = document.createElement("a");
    link.href = URL.createObjectURL(blob);
    link.download = `twsnmp_sflow_report_${Date.now()}.csv`;
    link.click();
  };

  const buildPrompt = (lang: "ja" | "en") => {
    const topSenders = getSFlowTopList(logs, "sender").slice(0, 5).map((r) => `${r.Name}(${r.Count}, ${renderBytes(r.Bytes)})`).join(", ");
    if (lang === "ja") {
      return {
        system: "あなたはネットワークトラフィック解析のシニアインフラエンジニアです。日本語で簡潔にマークダウン形式で回答してください。",
        prompt:
          `以下の sFlow 集計データを解析し、トラフィック傾向・ドロップ理由(Reason)・推奨対応をレポートしてください。\n\n` +
          `- 総サンプル数: ${stats.totalSamples}\n- 総データ量: ${renderBytes(stats.totalBytes)}\n- Reason != 0: ${stats.reasonCount}\n` +
          `- ユニークIP (Src/Dst): ${stats.uniqueSrcIPs} / ${stats.uniqueDstIPs}\n- 上位送信元: ${topSenders || "なし"}`,
      };
    }
    return {
      system: "You are a senior network traffic analyst. Reply concisely in English markdown format.",
      prompt:
        `Analyze the following sFlow summary data and report traffic trends, drop reasons, and recommended actions.\n\n` +
        `- Total Samples: ${stats.totalSamples}\n- Total Bytes: ${renderBytes(stats.totalBytes)}\n- Reason != 0: ${stats.reasonCount}\n` +
        `- Unique IPs (Src/Dst): ${stats.uniqueSrcIPs} / ${stats.uniqueDstIPs}\n- Top Senders: ${topSenders || "None"}`,
    };
  };
</script>

<LogReportShell
  bind:show
  title={$_("logReport.title", { values: { type: "SFLOW" } })}
  subtitle={$_("logReport.subtitle", { values: { count: stats.totalSamples.toLocaleString() } })}
  {tabs}
  {activeTab}
  onTabChange={(id) => (activeTab = id)}
  onExportCsv={exportCsv}
>
  {#if activeTab === "heatmap"}
    <div class="space-y-5">
      <div class="grid grid-cols-2 sm:grid-cols-4 gap-3.5">
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <span class="text-[11px] font-medium text-slate-500 dark:text-slate-400 block mb-1">{$_("logReport.sflow.totalSamples")}</span>
          <div class="text-xl font-mono font-black">{stats.totalSamples.toLocaleString()}</div>
        </div>
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <span class="text-[11px] font-medium text-slate-500 dark:text-slate-400 block mb-1">{$_("logReport.flow.totalBytes")}</span>
          <div class="text-xl font-mono font-black text-cyan-600 dark:text-cyan-400">{renderBytes(stats.totalBytes)}</div>
        </div>
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <span class="text-[11px] font-medium text-slate-500 dark:text-slate-400 block mb-1">{$_("logReport.sflow.reasonCount")}</span>
          <div class="text-xl font-mono font-black {stats.reasonCount > 0 ? 'text-rose-600 dark:text-rose-400' : 'text-emerald-600 dark:text-emerald-400'}">
            {stats.reasonCount.toLocaleString()}
          </div>
        </div>
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <span class="text-[11px] font-medium text-slate-500 dark:text-slate-400 block mb-1">{$_("logReport.flow.uniqueIps")}</span>
          <div class="text-xl font-mono font-black">{stats.uniqueSrcIPs.toLocaleString()} <span class="text-xs font-normal text-slate-400">/ {stats.uniqueDstIPs.toLocaleString()}</span></div>
        </div>
      </div>

      <div class="space-y-4">
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <div id="sfHeatmapChart" class="h-64 w-full"></div>
        </div>
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 overflow-hidden shadow-sm">
          <div class="max-h-72 overflow-y-auto">
            <table class="w-full text-left text-xs">
              <thead class="sticky top-0 bg-slate-100 dark:bg-slate-900 border-b border-slate-200 dark:border-slate-800 text-[10px] uppercase text-slate-600 dark:text-slate-400">
                <tr>
                  <th class="py-2 px-3">{$_("log.col.protocol")}</th>
                  <th class="py-2 px-3 text-right">{$_("logReport.sflow.samples")}</th>
                  <th class="py-2 px-3 text-right">{$_("log.col.bytes")}</th>
                  <th class="py-2 px-3 text-right">Reason != 0</th>
                  <th class="py-2 px-3 text-right">{$_("logReport.common.ratio")}</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-200/80 dark:divide-slate-800/60 font-mono">
                {#each stats.protoRows as row}
                  <tr class="hover:bg-slate-50 dark:hover:bg-slate-800/40">
                    <td class="py-2 px-3 font-semibold">{row.proto}</td>
                    <td class="py-2 px-3 text-right">{row.samples.toLocaleString()}</td>
                    <td class="py-2 px-3 text-right">{renderBytes(row.bytes)}</td>
                    <td class="py-2 px-3 text-right {row.reasons > 0 ? 'text-rose-500 font-bold' : ''}">{row.reasons}</td>
                    <td class="py-2 px-3 text-right">{row.ratio}</td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        </div>
      </div>
    </div>
  {:else if activeTab === "traffic"}
    <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
      <div id="sfTrafficChart" class="h-[calc(90vh-13.5rem)] min-h-[400px] w-full"></div>
    </div>
  {:else if activeTab === "topList"}
    <div class="space-y-3">
      <div class="flex justify-end">
        <select bind:value={topListType} class="rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-3 py-1.5 text-xs">
          <option value="sender">{$_("logReport.flow.sumSender")}</option>
          <option value="sender_mac">{$_("logReport.flow.sumSenderMac")}</option>
          <option value="service">{$_("logReport.flow.sumService")}</option>
          <option value="flow">{$_("logReport.flow.sumFlow")}</option>
          <option value="flow_mac">{$_("logReport.flow.sumFlowMac")}</option>
          <option value="reason">{$_("log.col.reason")}</option>
        </select>
      </div>
      <div class="space-y-4">
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <div id="sfTopChart" class="h-72 w-full"></div>
        </div>
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 overflow-hidden shadow-sm">
          <div class="p-3 border-b border-slate-200 dark:border-slate-800">
            <input type="text" bind:value={topSearch} placeholder={$_("logReport.common.searchPlaceholder")} class="w-full rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-900 px-3 py-1.5 text-xs" />
          </div>
          <div class="max-h-72 overflow-y-auto">
            <table class="w-full text-left text-xs">
              <thead class="sticky top-0 bg-slate-100 dark:bg-slate-900 border-b border-slate-200 dark:border-slate-800 text-[10px] uppercase text-slate-600 dark:text-slate-400">
                <tr>
                  <th class="py-2 px-3">Name</th>
                  <th class="py-2 px-3 text-right">{$_("logReport.common.count")}</th>
                  <th class="py-2 px-3 text-right">Bytes</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-200/80 dark:divide-slate-800/60 font-mono">
                {#each filteredTopList.slice(0, 200) as row}
                  <tr class="hover:bg-slate-50 dark:hover:bg-slate-800/40">
                    <td class="py-2 px-3 font-sans truncate max-w-[200px]" title={row.Name}>{row.Name}</td>
                    <td class="py-2 px-3 text-right">{row.Count.toLocaleString()}</td>
                    <td class="py-2 px-3 text-right">{renderBytes(row.Bytes)}</td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        </div>
      </div>
    </div>
  {:else if activeTab === "topList3D"}
    <div class="space-y-3">
      <div class="flex justify-end">
        <select bind:value={topListType} class="rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-3 py-1.5 text-xs">
          <option value="sender">{$_("logReport.flow.sumSender")}</option>
          <option value="sender_mac">{$_("logReport.flow.sumSenderMac")}</option>
          <option value="service">{$_("logReport.flow.sumService")}</option>
          <option value="flow">{$_("logReport.flow.sumFlow")}</option>
          <option value="flow_mac">{$_("logReport.flow.sumFlowMac")}</option>
          <option value="reason">{$_("log.col.reason")}</option>
        </select>
      </div>
      <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
        <div id="sfTop3DChart" class="h-[calc(90vh-16rem)] min-h-[380px] w-full"></div>
      </div>
    </div>
  {:else if activeTab === "flow"}
    <div class="space-y-3">
      <div class="flex flex-wrap justify-end gap-2 items-center">
        <label class="flex items-center gap-1.5 text-xs">
          <input type="checkbox" bind:checked={flowMac} class="rounded" />
          <span>MAC</span>
        </label>
        <select bind:value={flowMode} class="rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-3 py-1.5 text-xs">
          <option value="force">Force</option>
          <option value="circular">Circular</option>
        </select>
        <select bind:value={flowType} class="rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-3 py-1.5 text-xs">
          <option value="bytes">Bytes</option>
          <option value="count">Count</option>
        </select>
      </div>
      <div class="space-y-4">
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <div id="sfFlowChart" class="h-80 w-full"></div>
        </div>
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 overflow-hidden shadow-sm">
          <div class="p-3 border-b border-slate-200 dark:border-slate-800">
            <input type="text" bind:value={flowSearch} placeholder={$_("logReport.common.searchPlaceholder")} class="w-full rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-900 px-3 py-1.5 text-xs" />
          </div>
          <div class="max-h-72 overflow-y-auto">
            <table class="w-full text-left text-xs">
              <thead class="sticky top-0 bg-slate-100 dark:bg-slate-900 border-b border-slate-200 dark:border-slate-800 text-[10px] uppercase text-slate-600 dark:text-slate-400">
                <tr>
                  <th class="py-2 px-3">Source</th>
                  <th class="py-2 px-3">Target</th>
                  <th class="py-2 px-3 text-right">Bytes</th>
                  <th class="py-2 px-3 text-right">Count</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-200/80 dark:divide-slate-800/60 font-mono">
                {#each filteredFlowList.slice(0, 200) as row}
                  <tr class="hover:bg-slate-50 dark:hover:bg-slate-800/40">
                    <td class="py-2 px-3 text-[11px]">{row.source}</td>
                    <td class="py-2 px-3 text-[11px]">{row.target}</td>
                    <td class="py-2 px-3 text-right">{renderBytes(row.Bytes)}</td>
                    <td class="py-2 px-3 text-right">{row.Count.toLocaleString()}</td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        </div>
      </div>
    </div>
  {:else if activeTab === "fft"}
    <div class="space-y-3">
      <div class="flex flex-wrap justify-end gap-2">
        <select bind:value={fftSrc} class="rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-3 py-1.5 text-xs">
          {#each fftSrcOptions as opt}
            <option value={opt}>{opt}</option>
          {/each}
        </select>
        <select bind:value={fftDispType} class="rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-3 py-1.5 text-xs">
          <option value="freq">Frequency (Hz)</option>
          <option value="period">Period (s)</option>
        </select>
      </div>
      <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
        <div id="sfFFTChart" class="h-[calc(90vh-16rem)] min-h-[380px] w-full"></div>
      </div>
    </div>
  {:else if activeTab === "fft3d"}
    <div class="space-y-3">
      <div class="flex justify-end">
        <select bind:value={fftDispType} class="rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-3 py-1.5 text-xs">
          <option value="freq">Frequency (Hz)</option>
          <option value="period">Period (s)</option>
        </select>
      </div>
      <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
        <div id="sfFFT3DChart" class="h-[calc(90vh-16rem)] min-h-[380px] w-full"></div>
      </div>
    </div>
  {:else if activeTab === "map"}
    <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-2 shadow-sm">
      <div id="sfMapContainer" class="h-[calc(90vh-13.5rem)] min-h-[400px] w-full rounded-xl overflow-hidden"></div>
    </div>
  {:else if activeTab === "ai"}
    <LogReportAITab {buildPrompt} />
  {/if}
</LogReportShell>
