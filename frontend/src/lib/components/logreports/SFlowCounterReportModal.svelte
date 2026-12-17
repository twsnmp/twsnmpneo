<script lang="ts">
  import { tick } from "svelte";
  import { Calendar, Cpu, HardDrive, MemoryStick, Network, Sparkles, TrendingUp } from "@lucide/svelte";
  import { _ } from "svelte-i18n";
  import { formatTimeStr, renderBytes, renderSpeed } from "../../common";
  import { showLogHeatmap } from "../../charts/eventlog";
  import {
    parseSFlowCounterGroups,
    showSFlowCpuCounterChart,
    showSFlowDiskCounterChart,
    showSFlowIFCounterChart,
    showSFlowMemCounterChart,
    showSFlowNetCounterChart,
  } from "../../charts/sflowCounter";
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
  let ifSrc = $state("");
  let cpuSrc = $state("");
  let memSrc = $state("");
  let diskSrc = $state("");
  let netSrc = $state("");

  const tabs: ReportTabDef[] = $derived([
    { id: "heatmap", label: $_("logReport.tabHeatmap"), icon: Calendar },
    { id: "if_bps", label: "I/F BPS", icon: TrendingUp },
    { id: "if_pps", label: "I/F PPS", icon: TrendingUp },
    { id: "cpu", label: "CPU", icon: Cpu },
    { id: "mem", label: "Memory", icon: MemoryStick },
    { id: "disk", label: "Disk", icon: HardDrive },
    { id: "net", label: "Network", icon: Network },
    { id: "ai", label: $_("logReport.tabAi"), icon: Sparkles, isAi: true },
  ]);

  const groups = $derived(parseSFlowCounterGroups(logs || []));

  const ifSrcList = $derived(Array.from(groups.ifCounters.keys()));
  const cpuSrcList = $derived(Array.from(groups.cpuCounters.keys()));
  const memSrcList = $derived(Array.from(groups.memCounters.keys()));
  const diskSrcList = $derived(Array.from(groups.diskCounters.keys()));
  const netSrcList = $derived(Array.from(groups.netCounters.keys()));

  $effect(() => {
    if (!ifSrc || !groups.ifCounters.has(ifSrc)) ifSrc = ifSrcList[0] || "";
    if (!cpuSrc || !groups.cpuCounters.has(cpuSrc)) cpuSrc = cpuSrcList[0] || "";
    if (!memSrc || !groups.memCounters.has(memSrc)) memSrc = memSrcList[0] || "";
    if (!diskSrc || !groups.diskCounters.has(diskSrc)) diskSrc = diskSrcList[0] || "";
    if (!netSrc || !groups.netCounters.has(netSrc)) netSrc = netSrcList[0] || "";
  });

  const summaries = $derived.by(() => {
    let maxIfBps = 0;
    let maxIfSrc = "-";
    let maxCpuPct = 0;
    let maxCpuSrc = "-";

    const ifRows: any[] = [];
    groups.ifCounters.forEach((arr, key) => {
      const sorted = [...arr].sort((a, b) => a._ms - b._ms);
      let maxRx = 0;
      let maxTx = 0;
      for (let i = 1; i < sorted.length; i++) {
        const dt = (sorted[i]._ms - sorted[i - 1]._ms) / 1000;
        if (dt <= 0) continue;
        const rx = (((sorted[i].InOctets || 0) - (sorted[i - 1].InOctets || 0)) * 8) / dt;
        const tx = (((sorted[i].OutOctets || 0) - (sorted[i - 1].OutOctets || 0)) * 8) / dt;
        if (rx >= 0 && rx > maxRx) maxRx = rx;
        if (tx >= 0 && tx > maxTx) maxTx = tx;
      }
      const peak = Math.max(maxRx, maxTx);
      if (peak > maxIfBps) {
        maxIfBps = peak;
        maxIfSrc = key;
      }
      ifRows.push({ src: key, samples: sorted.length, maxRx, maxTx, lastTime: sorted[sorted.length - 1]?._ms || 0 });
    });
    ifRows.sort((a, b) => Math.max(b.maxRx, b.maxTx) - Math.max(a.maxRx, a.maxTx));

    const cpuRows: any[] = [];
    groups.cpuCounters.forEach((arr, key) => {
      const sorted = [...arr].sort((a, b) => a._ms - b._ms);
      let sumPct = 0;
      let cnt = 0;
      let maxPct = 0;
      for (let i = 1; i < sorted.length; i++) {
        const sys = (sorted[i].CPUSys || 0) - (sorted[i - 1].CPUSys || 0);
        const user = (sorted[i].CPUUser || 0) - (sorted[i - 1].CPUUser || 0);
        const io = (sorted[i].CPUWio || 0) - (sorted[i - 1].CPUWio || 0);
        const idle = (sorted[i].CPUIdle || 0) - (sorted[i - 1].CPUIdle || 0);
        const total = sys + user + io + idle;
        if (total <= 0) continue;
        const usedPct = (100 * (total - idle)) / total;
        if (usedPct >= 0 && usedPct <= 100) {
          sumPct += usedPct;
          cnt++;
          if (usedPct > maxPct) maxPct = usedPct;
        }
      }
      if (maxPct > maxCpuPct) {
        maxCpuPct = maxPct;
        maxCpuSrc = key;
      }
      cpuRows.push({ src: key, samples: sorted.length, avgPct: cnt > 0 ? sumPct / cnt : 0, maxPct, lastTime: sorted[sorted.length - 1]?._ms || 0 });
    });
    cpuRows.sort((a, b) => b.maxPct - a.maxPct);

    const memRows: any[] = [];
    groups.memCounters.forEach((arr, key) => {
      const sorted = [...arr].sort((a, b) => a._ms - b._ms);
      let sumPct = 0;
      let maxPct = 0;
      let totalBytes = 0;
      let cnt = 0;
      for (const m of sorted) {
        if (m.Total > 0) {
          totalBytes = m.Total;
          const pct = (100 * (m.Total - (m.Free || 0) - (m.Buffers || 0) - (m.Cached || 0))) / m.Total;
          sumPct += pct;
          cnt++;
          if (pct > maxPct) maxPct = pct;
        }
      }
      memRows.push({ src: key, samples: sorted.length, avgPct: cnt > 0 ? sumPct / cnt : 0, maxPct, totalBytes, lastTime: sorted[sorted.length - 1]?._ms || 0 });
    });
    memRows.sort((a, b) => b.maxPct - a.maxPct);

    const diskRows: any[] = [];
    groups.diskCounters.forEach((arr, key) => {
      const sorted = [...arr].sort((a, b) => a._ms - b._ms);
      let sumPct = 0;
      let maxPct = 0;
      let totalBytes = 0;
      let cnt = 0;
      for (const d of sorted) {
        if (d.Total > 0) {
          totalBytes = d.Total;
          const pct = (100 * (d.Total - (d.Free || 0))) / d.Total;
          sumPct += pct;
          cnt++;
          if (pct > maxPct) maxPct = pct;
        }
      }
      diskRows.push({ src: key, samples: sorted.length, avgPct: cnt > 0 ? sumPct / cnt : 0, maxPct, totalBytes, lastTime: sorted[sorted.length - 1]?._ms || 0 });
    });
    diskRows.sort((a, b) => b.maxPct - a.maxPct);

    const hostSet = new Set<string>();
    const sumMap = new Map<string, { remote: string; type: string; samples: number; lastTime: number }>();
    for (const e of logs || []) {
      const rem = String(e.remote ?? e.src ?? "-");
      const typ = String(e.counterType ?? e.type ?? "-");
      const tm = Number(e.time || 0);
      hostSet.add(rem);
      const k = `${rem}\t${typ}`;
      let se = sumMap.get(k);
      if (!se) {
        se = { remote: rem, type: typ, samples: 0, lastTime: 0 };
        sumMap.set(k, se);
      }
      se.samples++;
      if (tm > se.lastTime) se.lastTime = tm;
    }

    return {
      totalSamples: (logs || []).length,
      uniqueHosts: hostSet.size,
      uniqueIfs: groups.ifCounters.size,
      maxIfBps,
      maxIfSrc,
      maxCpuPct,
      maxCpuSrc,
      summaryRows: Array.from(sumMap.values()).sort((a, b) => b.samples - a.samples),
      ifRows,
      cpuRows,
      memRows,
      diskRows,
    };
  });

  const renderChart = async () => {
    await tick();
    if (!show) return;
    if (activeTab === "heatmap") showLogHeatmap("sfcHeatmapChart", logs);
    else if (activeTab === "if_bps") showSFlowIFCounterChart("sfcIfBpsChart", groups.ifCounters.get(ifSrc) || [], "bps");
    else if (activeTab === "if_pps") showSFlowIFCounterChart("sfcIfPpsChart", groups.ifCounters.get(ifSrc) || [], "pps");
    else if (activeTab === "cpu") showSFlowCpuCounterChart("sfcCpuChart", groups.cpuCounters.get(cpuSrc) || []);
    else if (activeTab === "mem") showSFlowMemCounterChart("sfcMemChart", groups.memCounters.get(memSrc) || []);
    else if (activeTab === "disk") showSFlowDiskCounterChart("sfcDiskChart", groups.diskCounters.get(diskSrc) || []);
    else if (activeTab === "net") showSFlowNetCounterChart("sfcNetChart", groups.netCounters.get(netSrc) || []);
  };

  $effect(() => {
    if (show) {
      activeTab;
      ifSrc;
      cpuSrc;
      memSrc;
      diskSrc;
      netSrc;
      logs;
      renderChart();
    }
  });

  const exportCsv = () => {
    let csv = "\uFEFFRemote,CounterType,Samples,LastTime\n";
    csv += summaries.summaryRows
      .map((r) => `"${r.remote}","${r.type}",${r.samples},"${formatTimeStr(r.lastTime)}"`)
      .join("\n");
    const blob = new Blob([csv], { type: "text/csv;charset=utf-8;" });
    const link = document.createElement("a");
    link.href = URL.createObjectURL(blob);
    link.download = `twsnmp_sflow_counter_report_${Date.now()}.csv`;
    link.click();
  };

  const buildPrompt = (lang: "ja" | "en") => {
    if (lang === "ja") {
      return {
        system: "あなたはサーバー・ネットワーク運用のシニアインフラエンジニアです。日本語で簡潔にマークダウン形式で回答してください。",
        prompt:
          `以下の sFlow Counter 集計データを解析し、リソースボトルネックや推奨アクションをレポートしてください。\n\n` +
          `- 総サンプル数: ${summaries.totalSamples}\n- 監視ホスト数 / I/F数: ${summaries.uniqueHosts} / ${summaries.uniqueIfs}\n` +
          `- 最大I/F帯域: ${renderSpeed(summaries.maxIfBps)} (${summaries.maxIfSrc})\n- 最大CPU使用率: ${summaries.maxCpuPct.toFixed(1)}% (${summaries.maxCpuSrc})`,
      };
    }
    return {
      system: "You are a senior infrastructure engineer. Reply concisely in English markdown format.",
      prompt:
        `Analyze the following sFlow Counter summary data and report resource bottlenecks and recommended actions.\n\n` +
        `- Total Samples: ${summaries.totalSamples}\n- Hosts / IFs: ${summaries.uniqueHosts} / ${summaries.uniqueIfs}\n` +
        `- Peak IF Bandwidth: ${renderSpeed(summaries.maxIfBps)} (${summaries.maxIfSrc})\n- Max CPU: ${summaries.maxCpuPct.toFixed(1)}% (${summaries.maxCpuSrc})`,
    };
  };
</script>

<LogReportShell
  bind:show
  title={$_("logReport.title", { values: { type: "SFLOW COUNTER" } })}
  subtitle={$_("logReport.subtitle", { values: { count: summaries.totalSamples.toLocaleString() } })}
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
          <div class="text-xl font-mono font-black">{summaries.totalSamples.toLocaleString()}</div>
        </div>
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <span class="text-[11px] font-medium text-slate-500 dark:text-slate-400 block mb-1">{$_("logReport.sflowCounter.uniqueHosts")}</span>
          <div class="text-xl font-mono font-black">{summaries.uniqueHosts.toLocaleString()} <span class="text-xs font-normal text-slate-400">/ {summaries.uniqueIfs.toLocaleString()} I/F</span></div>
        </div>
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <span class="text-[11px] font-medium text-slate-500 dark:text-slate-400 block mb-1">{$_("logReport.sflowCounter.peakIfBps")}</span>
          <div class="text-lg font-mono font-black text-emerald-600 dark:text-emerald-400">{renderSpeed(summaries.maxIfBps)}</div>
          <div class="text-[11px] text-slate-400 truncate" title={summaries.maxIfSrc}>{summaries.maxIfSrc}</div>
        </div>
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <span class="text-[11px] font-medium text-slate-500 dark:text-slate-400 block mb-1">{$_("logReport.sflowCounter.maxCpu")}</span>
          <div class="text-xl font-mono font-black {summaries.maxCpuPct >= 80 ? 'text-rose-600 dark:text-rose-400' : 'text-amber-600 dark:text-amber-400'}">
            {summaries.maxCpuPct.toFixed(1)}%
          </div>
          <div class="text-[11px] text-slate-400 truncate" title={summaries.maxCpuSrc}>{summaries.maxCpuSrc}</div>
        </div>
      </div>

      <div class="space-y-4">
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <div id="sfcHeatmapChart" class="h-64 w-full"></div>
        </div>
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 overflow-hidden shadow-sm">
          <div class="max-h-72 overflow-y-auto">
            <table class="w-full text-left text-xs">
              <thead class="sticky top-0 bg-slate-100 dark:bg-slate-900 border-b border-slate-200 dark:border-slate-800 text-[10px] uppercase text-slate-600 dark:text-slate-400">
                <tr>
                  <th class="py-2 px-3">{$_("log.col.host")}</th>
                  <th class="py-2 px-3">{$_("log.col.counterType")}</th>
                  <th class="py-2 px-3 text-right">{$_("logReport.sflow.samples")}</th>
                  <th class="py-2 px-3 text-right">{$_("logReport.common.lastTime")}</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-200/80 dark:divide-slate-800/60 font-mono">
                {#each summaries.summaryRows as row}
                  <tr class="hover:bg-slate-50 dark:hover:bg-slate-800/40">
                    <td class="py-2 px-3">{row.remote}</td>
                    <td class="py-2 px-3 font-sans">{row.type}</td>
                    <td class="py-2 px-3 text-right">{row.samples.toLocaleString()}</td>
                    <td class="py-2 px-3 text-right">{formatTimeStr(row.lastTime)}</td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        </div>
      </div>
    </div>
  {:else if activeTab === "if_bps" || activeTab === "if_pps"}
    <div class="space-y-3">
      <div class="flex justify-end">
        <select bind:value={ifSrc} class="rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-3 py-1.5 text-xs">
          {#each ifSrcList as s}
            <option value={s}>{s}</option>
          {/each}
        </select>
      </div>
      <div class="space-y-4">
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          {#if activeTab === "if_bps"}
            <div id="sfcIfBpsChart" class="h-72 w-full"></div>
          {:else}
            <div id="sfcIfPpsChart" class="h-72 w-full"></div>
          {/if}
        </div>
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 overflow-hidden shadow-sm">
          <div class="max-h-72 overflow-y-auto">
            <table class="w-full text-left text-xs">
              <thead class="sticky top-0 bg-slate-100 dark:bg-slate-900 border-b border-slate-200 dark:border-slate-800 text-[10px] uppercase text-slate-600 dark:text-slate-400">
                <tr>
                  <th class="py-2 px-3">Host:Index</th>
                  <th class="py-2 px-3 text-right">Samples</th>
                  <th class="py-2 px-3 text-right">Max Rx</th>
                  <th class="py-2 px-3 text-right">Max Tx</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-200/80 dark:divide-slate-800/60 font-mono">
                {#each summaries.ifRows as row}
                  <tr class="hover:bg-slate-50 dark:hover:bg-slate-800/40 cursor-pointer" onclick={() => (ifSrc = row.src)}>
                    <td class="py-2 px-3 font-semibold">{row.src}</td>
                    <td class="py-2 px-3 text-right">{row.samples}</td>
                    <td class="py-2 px-3 text-right">{renderSpeed(row.maxRx)}</td>
                    <td class="py-2 px-3 text-right">{renderSpeed(row.maxTx)}</td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        </div>
      </div>
    </div>
  {:else if activeTab === "cpu"}
    <div class="space-y-3">
      <div class="flex justify-end">
        <select bind:value={cpuSrc} class="rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-3 py-1.5 text-xs">
          {#each cpuSrcList as s}<option value={s}>{s}</option>{/each}
        </select>
      </div>
      <div class="space-y-4">
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <div id="sfcCpuChart" class="h-72 w-full"></div>
        </div>
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 overflow-hidden shadow-sm">
          <table class="w-full text-left text-xs">
            <thead class="bg-slate-100 dark:bg-slate-900 border-b border-slate-200 dark:border-slate-800 text-[10px] uppercase">
              <tr><th class="py-2 px-3">Host</th><th class="py-2 px-3 text-right">Samples</th><th class="py-2 px-3 text-right">Avg %</th><th class="py-2 px-3 text-right">Max %</th></tr>
            </thead>
            <tbody class="divide-y divide-slate-200/80 dark:divide-slate-800/60 font-mono">
              {#each summaries.cpuRows as row}
                <tr class="hover:bg-slate-50 dark:hover:bg-slate-800/40 cursor-pointer" onclick={() => (cpuSrc = row.src)}>
                  <td class="py-2 px-3">{row.src}</td>
                  <td class="py-2 px-3 text-right">{row.samples}</td>
                  <td class="py-2 px-3 text-right">{row.avgPct.toFixed(1)}%</td>
                  <td class="py-2 px-3 text-right">{row.maxPct.toFixed(1)}%</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  {:else if activeTab === "mem"}
    <div class="space-y-3">
      <div class="flex justify-end">
        <select bind:value={memSrc} class="rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-3 py-1.5 text-xs">
          {#each memSrcList as s}<option value={s}>{s}</option>{/each}
        </select>
      </div>
      <div class="space-y-4">
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <div id="sfcMemChart" class="h-72 w-full"></div>
        </div>
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 overflow-hidden shadow-sm">
          <table class="w-full text-left text-xs">
            <thead class="bg-slate-100 dark:bg-slate-900 border-b border-slate-200 dark:border-slate-800 text-[10px] uppercase">
              <tr><th class="py-2 px-3">Host</th><th class="py-2 px-3 text-right">Total</th><th class="py-2 px-3 text-right">Avg %</th><th class="py-2 px-3 text-right">Max %</th></tr>
            </thead>
            <tbody class="divide-y divide-slate-200/80 dark:divide-slate-800/60 font-mono">
              {#each summaries.memRows as row}
                <tr class="hover:bg-slate-50 dark:hover:bg-slate-800/40 cursor-pointer" onclick={() => (memSrc = row.src)}>
                  <td class="py-2 px-3">{row.src}</td>
                  <td class="py-2 px-3 text-right">{renderBytes(row.totalBytes)}</td>
                  <td class="py-2 px-3 text-right">{row.avgPct.toFixed(1)}%</td>
                  <td class="py-2 px-3 text-right">{row.maxPct.toFixed(1)}%</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  {:else if activeTab === "disk"}
    <div class="space-y-3">
      <div class="flex justify-end">
        <select bind:value={diskSrc} class="rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-3 py-1.5 text-xs">
          {#each diskSrcList as s}<option value={s}>{s}</option>{/each}
        </select>
      </div>
      <div class="space-y-4">
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <div id="sfcDiskChart" class="h-72 w-full"></div>
        </div>
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 overflow-hidden shadow-sm">
          <table class="w-full text-left text-xs">
            <thead class="bg-slate-100 dark:bg-slate-900 border-b border-slate-200 dark:border-slate-800 text-[10px] uppercase">
              <tr><th class="py-2 px-3">Host</th><th class="py-2 px-3 text-right">Total</th><th class="py-2 px-3 text-right">Avg %</th><th class="py-2 px-3 text-right">Max %</th></tr>
            </thead>
            <tbody class="divide-y divide-slate-200/80 dark:divide-slate-800/60 font-mono">
              {#each summaries.diskRows as row}
                <tr class="hover:bg-slate-50 dark:hover:bg-slate-800/40 cursor-pointer" onclick={() => (diskSrc = row.src)}>
                  <td class="py-2 px-3">{row.src}</td>
                  <td class="py-2 px-3 text-right">{renderBytes(row.totalBytes)}</td>
                  <td class="py-2 px-3 text-right">{row.avgPct.toFixed(1)}%</td>
                  <td class="py-2 px-3 text-right">{row.maxPct.toFixed(1)}%</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  {:else if activeTab === "net"}
    <div class="space-y-3">
      <div class="flex justify-end">
        <select bind:value={netSrc} class="rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-3 py-1.5 text-xs">
          {#each netSrcList as s}<option value={s}>{s}</option>{/each}
        </select>
      </div>
      <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
        <div id="sfcNetChart" class="h-[calc(90vh-16rem)] min-h-[380px] w-full"></div>
      </div>
    </div>
  {:else if activeTab === "ai"}
    <LogReportAITab {buildPrompt} />
  {/if}
</LogReportShell>
