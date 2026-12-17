<script lang="ts">
  import { tick } from "svelte";
  import { Box, Calendar, PieChart, Server, Sparkles } from "@lucide/svelte";
  import { _ } from "svelte-i18n";
  import { formatTimeStr } from "../../common";
  import { showLogHeatmap } from "../../charts/eventlog";
  import { showTrapFromAddrChart, showTrapLog3DChart, showTrapTypeChart } from "../../charts/trap";
  import LogReportShell, { type ReportTabDef } from "./LogReportShell.svelte";
  import LogReportAITab from "./LogReportAITab.svelte";

  let {
    show = $bindable(false),
    logs = [],
  }: {
    show: boolean;
    logs: any[];
  } = $props();

  let activeTab = $state("type");
  let typeSearch = $state("");
  let fromSearch = $state("");

  const tabs: ReportTabDef[] = $derived([
    { id: "type", label: $_("logReport.trap.tabType"), icon: PieChart },
    { id: "heatmap", label: $_("logReport.tabHeatmap"), icon: Calendar },
    { id: "from", label: $_("logReport.trap.tabFrom"), icon: Server },
    { id: "trap3D", label: $_("logReport.trap.tab3D"), icon: Box },
    { id: "ai", label: $_("logReport.tabAi"), icon: Sparkles, isAi: true },
  ]);

  const stats = $derived.by(() => {
    const typeMap = new Map<string, { type: string; count: number; sources: Set<string>; lastTime: number }>();
    const fromMap = new Map<string, { from: string; count: number; types: Map<string, number>; lastTime: number }>();

    for (const l of logs || []) {
      const t = String(l.trapType ?? "-");
      const f = String(l.src ?? "-");
      const tm = Number(l.time || 0);

      let te = typeMap.get(t);
      if (!te) {
        te = { type: t, count: 0, sources: new Set(), lastTime: 0 };
        typeMap.set(t, te);
      }
      te.count++;
      te.sources.add(f);
      if (tm > te.lastTime) te.lastTime = tm;

      let fe = fromMap.get(f);
      if (!fe) {
        fe = { from: f, count: 0, types: new Map(), lastTime: 0 };
        fromMap.set(f, fe);
      }
      fe.count++;
      fe.types.set(t, (fe.types.get(t) || 0) + 1);
      if (tm > fe.lastTime) fe.lastTime = tm;
    }

    const total = (logs || []).length;
    const typeRows = Array.from(typeMap.values())
      .map((e) => ({
        type: e.type,
        count: e.count,
        ratio: total > 0 ? ((e.count / total) * 100).toFixed(1) + "%" : "0.0%",
        sources: e.sources.size,
        lastTime: e.lastTime,
      }))
      .sort((a, b) => b.count - a.count);

    const fromRows = Array.from(fromMap.values())
      .map((e) => {
        let topType = "-";
        let topCount = 0;
        e.types.forEach((c, k) => {
          if (c > topCount) {
            topCount = c;
            topType = k;
          }
        });
        return {
          from: e.from,
          count: e.count,
          typeCount: e.types.size,
          topType,
          lastTime: e.lastTime,
        };
      })
      .sort((a, b) => b.count - a.count);

    return {
      total,
      uniqueSources: fromMap.size,
      uniqueTypes: typeMap.size,
      topType: typeRows[0]?.type || "-",
      topTypeCount: typeRows[0]?.count || 0,
      topSource: fromRows[0]?.from || "-",
      topSourceCount: fromRows[0]?.count || 0,
      typeRows,
      fromRows,
    };
  });

  const filteredTypeRows = $derived(
    typeSearch.trim()
      ? stats.typeRows.filter((r) => r.type.toLowerCase().includes(typeSearch.toLowerCase()))
      : stats.typeRows
  );
  const filteredFromRows = $derived(
    fromSearch.trim()
      ? stats.fromRows.filter((r) => r.from.toLowerCase().includes(fromSearch.toLowerCase()))
      : stats.fromRows
  );

  const renderChart = async () => {
    await tick();
    if (!show) return;
    if (activeTab === "type") showTrapTypeChart("trapTypeChart", logs);
    else if (activeTab === "heatmap") showLogHeatmap("trapHeatmapChart", logs);
    else if (activeTab === "from") showTrapFromAddrChart("trapFromChart", logs);
    else if (activeTab === "trap3D") showTrapLog3DChart("trap3DChart", logs);
  };

  $effect(() => {
    if (show) {
      activeTab;
      logs;
      renderChart();
    }
  });

  const exportCsv = () => {
    let csv = "\uFEFFTrapType,Count,Ratio,Sources,LastTime\n";
    csv += stats.typeRows
      .map((r) => `"${r.type}",${r.count},"${r.ratio}",${r.sources},"${formatTimeStr(r.lastTime)}"`)
      .join("\n");
    const blob = new Blob([csv], { type: "text/csv;charset=utf-8;" });
    const link = document.createElement("a");
    link.href = URL.createObjectURL(blob);
    link.download = `twsnmp_trap_report_${Date.now()}.csv`;
    link.click();
  };

  const buildPrompt = (lang: "ja" | "en") => {
    const topTypes = stats.typeRows.slice(0, 5).map((r) => `${r.type}(${r.count})`).join(", ");
    const topSrcs = stats.fromRows.slice(0, 5).map((r) => `${r.from}(${r.count})`).join(", ");
    if (lang === "ja") {
      return {
        system: "あなたはネットワーク運用のシニアインフラエンジニアです。日本語で簡潔にマークダウン形式で回答してください。",
        prompt:
          `以下の SNMP TRAP 集計データを解析し、主な障害兆候と推奨アクションをレポートしてください。\n\n` +
          `- 総Trap数: ${stats.total}\n- 送信元数: ${stats.uniqueSources}\n- Trap種別数: ${stats.uniqueTypes}\n` +
          `- 上位Trap種別: ${topTypes || "なし"}\n- 上位送信元: ${topSrcs || "なし"}`,
      };
    }
    return {
      system: "You are a senior network infrastructure engineer. Reply concisely in English markdown format.",
      prompt:
        `Analyze the following SNMP TRAP summary data and report key incident signals and recommended actions.\n\n` +
        `- Total Traps: ${stats.total}\n- Unique Sources: ${stats.uniqueSources}\n- Unique Trap Types: ${stats.uniqueTypes}\n` +
        `- Top Trap Types: ${topTypes || "None"}\n- Top Sources: ${topSrcs || "None"}`,
    };
  };
</script>

<LogReportShell
  bind:show
  title={$_("logReport.title", { values: { type: "SNMP TRAP" } })}
  subtitle={$_("logReport.subtitle", { values: { count: stats.total.toLocaleString() } })}
  {tabs}
  {activeTab}
  onTabChange={(id) => (activeTab = id)}
  onExportCsv={exportCsv}
>
  {#if activeTab === "type"}
    <div class="space-y-5">
      <div class="grid grid-cols-2 sm:grid-cols-4 gap-3.5">
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <span class="text-[11px] font-medium text-slate-500 dark:text-slate-400 block mb-1">{$_("logReport.trap.totalTraps")}</span>
          <div class="text-xl font-mono font-black">{stats.total.toLocaleString()}</div>
        </div>
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <span class="text-[11px] font-medium text-slate-500 dark:text-slate-400 block mb-1">{$_("logReport.trap.uniqueSources")}</span>
          <div class="text-xl font-mono font-black">{stats.uniqueSources.toLocaleString()}</div>
        </div>
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <span class="text-[11px] font-medium text-slate-500 dark:text-slate-400 block mb-1">{$_("logReport.trap.uniqueTypes")}</span>
          <div class="text-xl font-mono font-black">{stats.uniqueTypes.toLocaleString()}</div>
          <div class="text-[11px] text-slate-400 truncate" title={stats.topType}>Top: {stats.topType} ({stats.topTypeCount.toLocaleString()})</div>
        </div>
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <span class="text-[11px] font-medium text-slate-500 dark:text-slate-400 block mb-1">{$_("logReport.trap.topSource")}</span>
          <div class="text-sm font-mono font-bold truncate" title={stats.topSource}>{stats.topSource}</div>
          <div class="text-[11px] text-slate-400">{stats.topSourceCount.toLocaleString()}</div>
        </div>
      </div>

      <div class="space-y-4">
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <div id="trapTypeChart" class="h-64 w-full"></div>
        </div>
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 overflow-hidden shadow-sm">
          <div class="p-3 border-b border-slate-200 dark:border-slate-800">
            <input
              type="text"
              bind:value={typeSearch}
              placeholder={$_("logReport.common.searchPlaceholder")}
              class="w-full rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-900 px-3 py-1.5 text-xs"
            />
          </div>
          <div class="max-h-72 overflow-y-auto">
            <table class="w-full text-left text-xs">
              <thead class="sticky top-0 bg-slate-100 dark:bg-slate-900 border-b border-slate-200 dark:border-slate-800 text-[10px] uppercase text-slate-600 dark:text-slate-400">
                <tr>
                  <th class="py-2 px-3">{$_("log.col.trapType")}</th>
                  <th class="py-2 px-3 text-right">{$_("logReport.common.count")}</th>
                  <th class="py-2 px-3 text-right">{$_("logReport.common.ratio")}</th>
                  <th class="py-2 px-3 text-right">{$_("logReport.trap.uniqueSources")}</th>
                  <th class="py-2 px-3 text-right">{$_("logReport.common.lastTime")}</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-200/80 dark:divide-slate-800/60 font-mono">
                {#each filteredTypeRows as row}
                  <tr class="hover:bg-slate-50 dark:hover:bg-slate-800/40">
                    <td class="py-2 px-3 font-sans font-semibold">{row.type}</td>
                    <td class="py-2 px-3 text-right">{row.count.toLocaleString()}</td>
                    <td class="py-2 px-3 text-right">{row.ratio}</td>
                    <td class="py-2 px-3 text-right">{row.sources}</td>
                    <td class="py-2 px-3 text-right">{formatTimeStr(row.lastTime)}</td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        </div>
      </div>
    </div>
  {:else if activeTab === "heatmap"}
    <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-5 shadow-sm">
      <h3 class="text-xs font-bold text-slate-700 dark:text-slate-300 mb-3">{$_("logReport.heatmapTitle")}</h3>
      <div id="trapHeatmapChart" class="h-[calc(90vh-15.5rem)] min-h-[380px] w-full"></div>
    </div>
  {:else if activeTab === "from"}
    <div class="space-y-4">
      <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
        <div id="trapFromChart" class="h-72 w-full"></div>
      </div>
      <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 overflow-hidden shadow-sm">
        <div class="p-3 border-b border-slate-200 dark:border-slate-800">
          <input
            type="text"
            bind:value={fromSearch}
            placeholder={$_("logReport.common.searchPlaceholder")}
            class="w-full rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-900 px-3 py-1.5 text-xs"
          />
        </div>
        <div class="max-h-72 overflow-y-auto">
          <table class="w-full text-left text-xs">
            <thead class="sticky top-0 bg-slate-100 dark:bg-slate-900 border-b border-slate-200 dark:border-slate-800 text-[10px] uppercase text-slate-600 dark:text-slate-400">
              <tr>
                <th class="py-2 px-3">{$_("log.col.src")}</th>
                <th class="py-2 px-3 text-right">{$_("logReport.common.count")}</th>
                <th class="py-2 px-3 text-right">{$_("logReport.trap.uniqueTypes")}</th>
                <th class="py-2 px-3">{$_("logReport.trap.topType")}</th>
                <th class="py-2 px-3 text-right">{$_("logReport.common.lastTime")}</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-slate-200/80 dark:divide-slate-800/60 font-mono">
              {#each filteredFromRows as row}
                <tr class="hover:bg-slate-50 dark:hover:bg-slate-800/40">
                  <td class="py-2 px-3 font-sans font-semibold">{row.from}</td>
                  <td class="py-2 px-3 text-right">{row.count.toLocaleString()}</td>
                  <td class="py-2 px-3 text-right">{row.typeCount}</td>
                  <td class="py-2 px-3 font-sans">{row.topType}</td>
                  <td class="py-2 px-3 text-right">{formatTimeStr(row.lastTime)}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  {:else if activeTab === "trap3D"}
    <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
      <div id="trap3DChart" class="h-[calc(90vh-13.5rem)] min-h-[400px] w-full"></div>
    </div>
  {:else if activeTab === "ai"}
    <LogReportAITab {buildPrompt} />
  {/if}
</LogReportShell>
