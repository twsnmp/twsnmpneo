<script lang="ts">
  import { tick } from "svelte";
  import {
    Activity,
    AlertTriangle,
    Box,
    Calendar,
    ChevronDown,
    ChevronRight,
    FileText,
    PieChart,
    Play,
    Server,
    ShieldAlert,
    Sparkles,
  } from "@lucide/svelte";
  import { _ } from "svelte-i18n";
  import {
    analyzeSigmaLogs,
    calculateSyslogAnomaly,
    getSigmaPacks,
    type SigmaPackInfo,
    type SigmaReportResp,
    type SyslogAnalyzeInput,
    type SyslogAnomalyItem,
  } from "../../api";
  import { formatTimeStr, getStatusBadgeClass } from "../../common";
  import { showLogHeatmap } from "../../charts/eventlog";
  import {
    getSyslogSummary,
    showSyslogAnomalyChart,
    showSyslogFFT3DChart,
    showSyslogHost3DChart,
    showSyslogHostChart,
    showSyslogLevelChart,
    showSyslogSummaryChart,
  } from "../../charts/syslog";
  import {
    showSigmaSeverityChart,
    showSigmaTagsChart,
    showSigmaTimelineChart,
  } from "../../charts/sigma";
  import LogReportShell, { type ReportTabDef } from "./LogReportShell.svelte";
  import LogReportAITab from "./LogReportAITab.svelte";

  let {
    show = $bindable(false),
    logs = [],
  }: {
    show: boolean;
    logs: any[];
  } = $props();

  let activeTab = $state("level");
  let hostSearch = $state("");
  let summarySearch = $state("");
  let expandedPattern = $state<string | null>(null);

  // ML Anomaly states
  let anomalyAlgo = $state("iforest");
  let anomalyVMode = $state("tfidf");
  let anomalyBusy = $state(false);
  let anomalyDuration = $state("");
  let anomalyLogs = $state<SyslogAnomalyItem[]>([]);
  let anomalySearch = $state("");

  // Sigma states
  let sigmaPacks = $state<SigmaPackInfo[]>([]);
  let sigmaPack = $state("all");
  let sigmaMode = $state<"threats" | "compliance" | "all" | "rules" | "tags">("threats");
  let sigmaChartType = $state<"severity" | "tags" | "timeline">("severity");
  let sigmaBusy = $state(false);
  let sigmaDuration = $state("");
  let sigmaResult = $state<SigmaReportResp | null>(null);
  let expandedSigmaIdx = $state<number | null>(null);

  $effect(() => {
    if (show && sigmaPacks.length === 0) {
      getSigmaPacks().then((p) => (sigmaPacks = p || [])).catch(() => {});
    }
  });

  const toSyslogInputs = (): SyslogAnalyzeInput[] =>
    (logs || []).map((l) => {
      const raw = l.raw || l;
      let sev = 6;
      let fac = 1;
      if (raw?.log && typeof raw.log === "string") {
        try {
          const p = JSON.parse(raw.log);
          if (typeof p.severity === "number") sev = p.severity;
          if (typeof p.facility === "number") fac = p.facility;
        } catch {
          // ignore
        }
      }
      return {
        Time: Number(l.time ?? 0),
        Host: String(l.host ?? l.src ?? "-"),
        Tag: String(l.tag ?? ""),
        Severity: sev,
        Facility: fac,
        Message: String(l.message ?? l.log ?? ""),
      };
    });

  const runAnomaly = async () => {
    if (!logs || logs.length === 0 || anomalyBusy) return;
    anomalyBusy = true;
    anomalyDuration = "";
    try {
      const res = await calculateSyslogAnomaly(toSyslogInputs(), anomalyAlgo, anomalyVMode);
      anomalyLogs = [...(res.Logs || [])].sort((a, b) => b.Score - a.Score);
      anomalyDuration = `${res.DurationMs} ms`;
      await tick();
      showSyslogAnomalyChart("syslogAnomalyChart", anomalyLogs);
    } catch (e) {
      console.error(e);
    } finally {
      anomalyBusy = false;
    }
  };

  const runSigma = async () => {
    if (!logs || logs.length === 0 || sigmaBusy) return;
    sigmaBusy = true;
    sigmaDuration = "";
    const st = Date.now();
    try {
      const packs = sigmaPack === "all" ? [] : [sigmaPack];
      sigmaResult = await analyzeSigmaLogs(toSyslogInputs(), packs, []);
      sigmaDuration = `${Date.now() - st} ms`;
      expandedSigmaIdx = null;
      await renderSigmaChart();
    } catch (e) {
      console.error(e);
    } finally {
      sigmaBusy = false;
    }
  };

  const renderSigmaChart = async () => {
    await tick();
    if (!show || activeTab !== "sigma" || !sigmaResult) return;
    if (sigmaChartType === "severity") showSigmaSeverityChart("syslogSigmaChart", sigmaResult.Stats);
    else if (sigmaChartType === "tags") showSigmaTagsChart("syslogSigmaChart", sigmaResult.Stats.TopTags);
    else if (sigmaChartType === "timeline") showSigmaTimelineChart("syslogSigmaChart", sigmaResult.Stats.Timeline);
  };

  const filteredAnomalyLogs = $derived(
    anomalySearch.trim()
      ? anomalyLogs.filter(
          (r) =>
            r.Host.toLowerCase().includes(anomalySearch.toLowerCase()) ||
            r.Tag.toLowerCase().includes(anomalySearch.toLowerCase()) ||
            r.Message.toLowerCase().includes(anomalySearch.toLowerCase())
        )
      : anomalyLogs
  );

  const filteredSigmaItems = $derived.by(() => {
    if (!sigmaResult) return [];
    const items = sigmaResult.Items || [];
    if (sigmaMode === "threats") return items.filter((i) => !i.IsCompliance);
    if (sigmaMode === "compliance") return items.filter((i) => i.IsCompliance);
    return items;
  });

  const tabs: ReportTabDef[] = $derived([
    { id: "level", label: $_("logReport.syslog.tabLevel"), icon: PieChart },
    { id: "heatmap", label: $_("logReport.tabHeatmap"), icon: Calendar },
    { id: "host", label: $_("logReport.syslog.tabHost"), icon: Server },
    { id: "summary", label: $_("logReport.syslog.tabSummary"), icon: FileText },
    { id: "host3D", label: $_("logReport.syslog.tab3D"), icon: Box },
    { id: "fft", label: $_("logReport.syslog.tabFFT"), icon: Activity },
    { id: "anomaly", label: $_("logReport.syslog.tabAnomaly"), icon: AlertTriangle },
    { id: "sigma", label: $_("logReport.syslog.tabSigma"), icon: ShieldAlert },
    { id: "ai", label: $_("logReport.tabAi"), icon: Sparkles, isAi: true },
  ]);

  const stats = $derived.by(() => {
    const levelMap = new Map<string, { level: string; count: number; hosts: Set<string>; lastTime: number }>();
    const hostMap = new Map<string, { host: string; total: number; high: number; warn: number; lastTime: number }>();
    let highCount = 0;
    let warnCount = 0;

    for (const l of logs || []) {
      const lv = String(l.level ?? "info").toLowerCase();
      const h = String(l.host || l.src || "-");
      const tm = Number(l.time || 0);

      if (lv === "high") highCount++;
      else if (lv === "warn") warnCount++;

      let le = levelMap.get(lv);
      if (!le) {
        le = { level: lv, count: 0, hosts: new Set(), lastTime: 0 };
        levelMap.set(lv, le);
      }
      le.count++;
      le.hosts.add(h);
      if (tm > le.lastTime) le.lastTime = tm;

      let he = hostMap.get(h);
      if (!he) {
        he = { host: h, total: 0, high: 0, warn: 0, lastTime: 0 };
        hostMap.set(h, he);
      }
      he.total++;
      if (lv === "high") he.high++;
      else if (lv === "warn") he.warn++;
      if (tm > he.lastTime) he.lastTime = tm;
    }

    const total = (logs || []).length;
    const levelRows = Array.from(levelMap.values())
      .map((e) => ({
        level: e.level,
        count: e.count,
        ratio: total > 0 ? ((e.count / total) * 100).toFixed(1) + "%" : "0.0%",
        hosts: e.hosts.size,
        lastTime: e.lastTime,
      }))
      .sort((a, b) => b.count - a.count);

    const hostRows = Array.from(hostMap.values()).sort((a, b) => b.total - a.total);
    return {
      total,
      highCount,
      warnCount,
      uniqueHosts: hostMap.size,
      topHost: hostRows[0]?.host || "-",
      topHostCount: hostRows[0]?.total || 0,
      levelRows,
      hostRows,
    };
  });

  const summaryRows = $derived(getSyslogSummary(logs || []));
  const filteredHostRows = $derived(
    hostSearch.trim()
      ? stats.hostRows.filter((r) => r.host.toLowerCase().includes(hostSearch.toLowerCase()))
      : stats.hostRows
  );
  const filteredSummaryRows = $derived(
    summarySearch.trim()
      ? summaryRows.filter((r) => r.pattern.toLowerCase().includes(summarySearch.toLowerCase()))
      : summaryRows
  );

  const renderChart = async () => {
    await tick();
    if (!show) return;
    if (activeTab === "level") showSyslogLevelChart("syslogLevelChart", logs);
    else if (activeTab === "heatmap") showLogHeatmap("syslogHeatmapChart", logs);
    else if (activeTab === "host") showSyslogHostChart("syslogHostChart", logs);
    else if (activeTab === "summary") showSyslogSummaryChart("syslogSummaryChart", summaryRows);
    else if (activeTab === "host3D") showSyslogHost3DChart("syslogHost3DChart", logs);
    else if (activeTab === "fft") showSyslogFFT3DChart("syslogFFT3DChart", logs);
    else if (activeTab === "anomaly" && anomalyLogs.length > 0) showSyslogAnomalyChart("syslogAnomalyChart", anomalyLogs);
    else if (activeTab === "sigma" && sigmaResult) await renderSigmaChart();
  };

  $effect(() => {
    if (show) {
      activeTab;
      logs;
      renderChart();
    }
  });

  const exportCsv = () => {
    let csv = "\uFEFFHost,Total,High,Warn,LastTime\n";
    csv += stats.hostRows
      .map((r) => `"${r.host}",${r.total},${r.high},${r.warn},"${formatTimeStr(r.lastTime)}"`)
      .join("\n");
    const blob = new Blob([csv], { type: "text/csv;charset=utf-8;" });
    const link = document.createElement("a");
    link.href = URL.createObjectURL(blob);
    link.download = `twsnmp_syslog_report_${Date.now()}.csv`;
    link.click();
  };

  const buildPrompt = (lang: "ja" | "en") => {
    const topHosts = stats.hostRows.slice(0, 5).map((h) => `${h.host}(${h.total}, high:${h.high}, warn:${h.warn})`).join(", ");
    const topPatterns = summaryRows.slice(0, 5).map((p) => `[${p.count}] ${p.pattern.slice(0, 80)}`).join("\n");
    if (lang === "ja") {
      return {
        system: "あなたはセキュリティとネットワーク運用のシニアインフラエンジニアです。日本語で簡潔にマークダウン形式で回答してください。",
        prompt:
          `以下の Syslog 集計データを解析し、異常傾向・リスク・推奨対応をレポートしてください。\n\n` +
          `- 総ログ数: ${stats.total}\n- 重度(High): ${stats.highCount}\n- 警告(Warn): ${stats.warnCount}\n` +
          `- 送信ホスト数: ${stats.uniqueHosts}\n- 上位ホスト: ${topHosts || "なし"}\n- 主なメッセージパターン:\n${topPatterns || "なし"}`,
      };
    }
    return {
      system: "You are a senior infrastructure and security engineer. Reply concisely in English markdown format.",
      prompt:
        `Analyze the following Syslog summary data and report anomaly trends, risks, and recommended actions.\n\n` +
        `- Total Logs: ${stats.total}\n- High: ${stats.highCount}\n- Warn: ${stats.warnCount}\n` +
        `- Unique Hosts: ${stats.uniqueHosts}\n- Top Hosts: ${topHosts || "None"}\n- Top Patterns:\n${topPatterns || "None"}`,
    };
  };
</script>

<LogReportShell
  bind:show
  title={$_("logReport.title", { values: { type: "SYSLOG" } })}
  subtitle={$_("logReport.subtitle", { values: { count: stats.total.toLocaleString() } })}
  {tabs}
  {activeTab}
  onTabChange={(id) => (activeTab = id)}
  onExportCsv={exportCsv}
>
  {#if activeTab === "level"}
    <div class="space-y-5">
      <div class="grid grid-cols-2 sm:grid-cols-4 gap-3.5">
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <span class="text-[11px] font-medium text-slate-500 dark:text-slate-400 block mb-1">{$_("logReport.syslog.totalLogs")}</span>
          <div class="text-xl font-mono font-black">{stats.total.toLocaleString()}</div>
        </div>
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <span class="text-[11px] font-medium text-slate-500 dark:text-slate-400 block mb-1">{$_("logReport.syslog.highCount")}</span>
          <div class="text-xl font-mono font-black {stats.highCount > 0 ? 'text-rose-600 dark:text-rose-400' : 'text-emerald-600 dark:text-emerald-400'}">
            {stats.highCount.toLocaleString()}
          </div>
        </div>
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <span class="text-[11px] font-medium text-slate-500 dark:text-slate-400 block mb-1">{$_("logReport.syslog.warnCount")}</span>
          <div class="text-xl font-mono font-black text-amber-600 dark:text-amber-400">{stats.warnCount.toLocaleString()}</div>
        </div>
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <span class="text-[11px] font-medium text-slate-500 dark:text-slate-400 block mb-1">{$_("logReport.syslog.uniqueHosts")}</span>
          <div class="text-xl font-mono font-black">{stats.uniqueHosts.toLocaleString()}</div>
          <div class="text-[11px] text-slate-400 truncate" title={stats.topHost}>Top: {stats.topHost} ({stats.topHostCount.toLocaleString()})</div>
        </div>
      </div>

      <div class="space-y-4">
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <div id="syslogLevelChart" class="h-64 w-full"></div>
        </div>
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 overflow-hidden shadow-sm">
          <div class="max-h-72 overflow-y-auto">
            <table class="w-full text-left text-xs">
              <thead class="sticky top-0 bg-slate-100 dark:bg-slate-900 border-b border-slate-200 dark:border-slate-800 text-[10px] uppercase text-slate-600 dark:text-slate-400">
                <tr>
                  <th class="py-2 px-3">{$_("log.col.level")}</th>
                  <th class="py-2 px-3 text-right">{$_("logReport.common.count")}</th>
                  <th class="py-2 px-3 text-right">{$_("logReport.common.ratio")}</th>
                  <th class="py-2 px-3 text-right">{$_("logReport.syslog.uniqueHosts")}</th>
                  <th class="py-2 px-3 text-right">{$_("logReport.common.lastTime")}</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-200/80 dark:divide-slate-800/60 font-mono">
                {#each stats.levelRows as row}
                  <tr class="hover:bg-slate-50 dark:hover:bg-slate-800/40">
                    <td class="py-2 px-3 font-sans">
                      <span class="rounded px-2 py-0.5 text-[10px] font-bold uppercase {getStatusBadgeClass(row.level)}">{row.level}</span>
                    </td>
                    <td class="py-2 px-3 text-right">{row.count.toLocaleString()}</td>
                    <td class="py-2 px-3 text-right">{row.ratio}</td>
                    <td class="py-2 px-3 text-right">{row.hosts}</td>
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
      <div id="syslogHeatmapChart" class="h-[calc(90vh-15.5rem)] min-h-[380px] w-full"></div>
    </div>
  {:else if activeTab === "host"}
    <div class="space-y-4">
      <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
        <div id="syslogHostChart" class="h-72 w-full"></div>
      </div>
      <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 overflow-hidden shadow-sm">
        <div class="p-3 border-b border-slate-200 dark:border-slate-800">
          <input
            type="text"
            bind:value={hostSearch}
            placeholder={$_("logReport.common.searchPlaceholder")}
            class="w-full rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-900 px-3 py-1.5 text-xs"
          />
        </div>
        <div class="max-h-72 overflow-y-auto">
          <table class="w-full text-left text-xs">
            <thead class="sticky top-0 bg-slate-100 dark:bg-slate-900 border-b border-slate-200 dark:border-slate-800 text-[10px] uppercase text-slate-600 dark:text-slate-400">
              <tr>
                <th class="py-2 px-3">{$_("log.col.host")}</th>
                <th class="py-2 px-3 text-right">{$_("logReport.common.count")}</th>
                <th class="py-2 px-3 text-right">High</th>
                <th class="py-2 px-3 text-right">Warn</th>
                <th class="py-2 px-3 text-right">{$_("logReport.common.lastTime")}</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-slate-200/80 dark:divide-slate-800/60 font-mono">
              {#each filteredHostRows as row}
                <tr class="hover:bg-slate-50 dark:hover:bg-slate-800/40">
                  <td class="py-2 px-3 font-sans font-semibold">{row.host}</td>
                  <td class="py-2 px-3 text-right">{row.total.toLocaleString()}</td>
                  <td class="py-2 px-3 text-right text-rose-500">{row.high.toLocaleString()}</td>
                  <td class="py-2 px-3 text-right text-amber-500">{row.warn.toLocaleString()}</td>
                  <td class="py-2 px-3 text-right">{formatTimeStr(row.lastTime)}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  {:else if activeTab === "summary"}
    <div class="space-y-4">
      <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
        <div id="syslogSummaryChart" class="h-64 w-full"></div>
      </div>
      <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 overflow-hidden shadow-sm">
        <div class="p-3 border-b border-slate-200 dark:border-slate-800">
          <input
            type="text"
            bind:value={summarySearch}
            placeholder={$_("logReport.common.searchPlaceholder")}
            class="w-full rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-900 px-3 py-1.5 text-xs"
          />
        </div>
        <div class="max-h-72 overflow-y-auto">
          <table class="w-full text-left text-xs">
            <thead class="sticky top-0 bg-slate-100 dark:bg-slate-900 border-b border-slate-200 dark:border-slate-800 text-[10px] uppercase text-slate-600 dark:text-slate-400">
              <tr>
                <th class="py-2 px-3 w-8"></th>
                <th class="py-2 px-3">{$_("logReport.syslog.pattern")}</th>
                <th class="py-2 px-3 text-right w-24">{$_("logReport.common.count")}</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-slate-200/80 dark:divide-slate-800/60">
              {#each filteredSummaryRows.slice(0, 200) as row}
                <tr
                  class="hover:bg-slate-50 dark:hover:bg-slate-800/40 cursor-pointer"
                  onclick={() => (expandedPattern = expandedPattern === row.pattern ? null : row.pattern)}
                >
                  <td class="py-2 px-3 text-slate-400">
                    {#if expandedPattern === row.pattern}
                      <ChevronDown class="h-3.5 w-3.5" />
                    {:else}
                      <ChevronRight class="h-3.5 w-3.5" />
                    {/if}
                  </td>
                  <td class="py-2 px-3 font-mono text-[11px] break-all">{row.pattern}</td>
                  <td class="py-2 px-3 text-right font-mono font-bold">{row.count.toLocaleString()}</td>
                </tr>
                {#if expandedPattern === row.pattern}
                  <tr class="bg-slate-100/80 dark:bg-slate-900/80">
                    <td colspan="3" class="p-3">
                      <pre class="text-[11px] font-mono whitespace-pre-wrap break-all text-slate-700 dark:text-emerald-300 bg-white dark:bg-slate-950 p-2.5 rounded-lg border border-slate-200 dark:border-slate-800">{row.sample}</pre>
                    </td>
                  </tr>
                {/if}
              {/each}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  {:else if activeTab === "host3D"}
    <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
      <div id="syslogHost3DChart" class="h-[calc(90vh-13.5rem)] min-h-[400px] w-full"></div>
    </div>
  {:else if activeTab === "fft"}
    <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
      <div id="syslogFFT3DChart" class="h-[calc(90vh-13.5rem)] min-h-[400px] w-full"></div>
    </div>
  {:else if activeTab === "anomaly"}
    <div class="space-y-4">
      <div class="flex flex-wrap items-center gap-3 rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-3.5 shadow-sm">
        <label class="flex items-center gap-1.5 text-xs">
          <span class="text-slate-500 dark:text-slate-400 font-medium">{$_("logReport.syslog.algo")}:</span>
          <select bind:value={anomalyAlgo} class="rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-900 px-2.5 py-1.5 text-xs">
            <option value="iforest">Isolation Forest</option>
            <option value="zscore">Z-Score</option>
            <option value="lof">Local Outlier Factor</option>
            <option value="knn">k-NN</option>
            <option value="mahalanobis">Mahalanobis</option>
            <option value="autoencoder">Auto Encoder</option>
            <option value="lstm">LSTM</option>
          </select>
        </label>
        <label class="flex items-center gap-1.5 text-xs">
          <span class="text-slate-500 dark:text-slate-400 font-medium">{$_("logReport.syslog.vmode")}:</span>
          <select bind:value={anomalyVMode} class="rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-900 px-2.5 py-1.5 text-xs">
            <option value="tfidf">{$_("logReport.syslog.vmodeTfidf")}</option>
            <option value="security">{$_("logReport.syslog.vmodeSecurity")}</option>
            <option value="alltime">{$_("logReport.syslog.vmodeAlltime")}</option>
            <option value="time">{$_("logReport.syslog.vmodeTime")}</option>
            <option value="num">{$_("logReport.syslog.vmodeNum")}</option>
          </select>
        </label>
        <button
          type="button"
          onclick={runAnomaly}
          disabled={anomalyBusy || logs.length === 0}
          class="flex items-center gap-1.5 rounded-xl bg-cyan-600 hover:bg-cyan-500 disabled:opacity-50 text-white px-4 py-1.5 text-xs font-bold cursor-pointer"
        >
          <Play class="h-3.5 w-3.5" />
          <span>{anomalyBusy ? $_("logReport.syslog.running") : $_("logReport.syslog.btnRun")}</span>
        </button>
        {#if anomalyDuration}
          <span class="text-xs text-slate-500 dark:text-slate-400">{$_("logReport.syslog.duration")}: {anomalyDuration}</span>
        {/if}
      </div>

      {#if anomalyLogs.length > 0}
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <div id="syslogAnomalyChart" class="h-72 w-full"></div>
        </div>
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 overflow-hidden shadow-sm">
          <div class="p-3 border-b border-slate-200 dark:border-slate-800">
            <input type="text" bind:value={anomalySearch} placeholder={$_("logReport.common.searchPlaceholder")} class="w-full rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-900 px-3 py-1.5 text-xs" />
          </div>
          <div class="max-h-72 overflow-auto">
            <table class="w-full text-left text-xs">
              <thead class="sticky top-0 bg-slate-100 dark:bg-slate-900 border-b border-slate-200 dark:border-slate-800 text-[10px] uppercase text-slate-600 dark:text-slate-400">
                <tr>
                  <th class="py-1 px-2 text-right whitespace-nowrap">{$_("logReport.syslog.score")}</th>
                  <th class="py-1 px-2 whitespace-nowrap">{$_("log.col.time")}</th>
                  <th class="py-1 px-2 whitespace-nowrap">{$_("log.col.host")}</th>
                  <th class="py-1 px-2 whitespace-nowrap">{$_("log.col.tag")}</th>
                  <th class="py-1 px-2">{$_("log.col.message")}</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-200/80 dark:divide-slate-800/60 font-mono">
                {#each filteredAnomalyLogs.slice(0, 300) as item}
                  <tr class="hover:bg-slate-50 dark:hover:bg-slate-800/40 align-top">
                    <td class="py-1 px-2 text-right font-bold whitespace-nowrap {item.Score >= 70 ? 'text-rose-500' : item.Score >= 60 ? 'text-amber-500' : 'text-cyan-500'}">
                      {item.Score.toFixed(2)}
                    </td>
                    <td class="py-1 px-2 whitespace-nowrap">{formatTimeStr(item.Time)}</td>
                    <td class="py-1 px-2 font-sans whitespace-nowrap truncate max-w-[140px]">{item.Host}</td>
                    <td class="py-1 px-2 font-sans whitespace-nowrap truncate max-w-[110px]">{item.Tag}</td>
                    <td class="py-1 px-2 font-sans text-[11px] break-all">{item.Message}</td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        </div>
      {:else}
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-12 text-center text-slate-400 text-xs">
          {$_("logReport.syslog.anomalyGuide")}
        </div>
      {/if}
    </div>
  {:else if activeTab === "sigma"}
    <div class="space-y-4">
      <div class="flex flex-wrap items-center gap-3 rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-3.5 shadow-sm">
        <label class="flex items-center gap-1.5 text-xs">
          <span class="text-slate-500 dark:text-slate-400 font-medium">{$_("logReport.syslog.sigmaMode")}:</span>
          <select bind:value={sigmaMode} class="rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-900 px-2.5 py-1.5 text-xs">
            <option value="threats">{$_("logReport.syslog.sigmaThreats")}</option>
            <option value="compliance">{$_("logReport.syslog.sigmaCompliance")}</option>
            <option value="all">{$_("logReport.syslog.sigmaAll")}</option>
            <option value="rules">{$_("logReport.syslog.sigmaRules")}</option>
            <option value="tags">{$_("logReport.syslog.sigmaTags")}</option>
          </select>
        </label>
        <label class="flex items-center gap-1.5 text-xs">
          <span class="text-slate-500 dark:text-slate-400 font-medium">{$_("logReport.syslog.sigmaChartType")}:</span>
          <select bind:value={sigmaChartType} onchange={renderSigmaChart} class="rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-900 px-2.5 py-1.5 text-xs">
            <option value="severity">{$_("logReport.syslog.sigmaChartSeverity")}</option>
            <option value="tags">{$_("logReport.syslog.sigmaChartTags")}</option>
            <option value="timeline">{$_("logReport.syslog.sigmaChartTimeline")}</option>
          </select>
        </label>
        <label class="flex items-center gap-1.5 text-xs">
          <span class="text-slate-500 dark:text-slate-400 font-medium">{$_("logReport.syslog.sigmaPacks")}:</span>
          <select bind:value={sigmaPack} class="rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-900 px-2.5 py-1.5 text-xs">
            <option value="all">{$_("logReport.syslog.sigmaAllPacks")}</option>
            {#each sigmaPacks as p}
              <option value={p.name}>{p.name} ({p.rule_count})</option>
            {/each}
          </select>
        </label>
        <button
          type="button"
          onclick={runSigma}
          disabled={sigmaBusy || logs.length === 0}
          class="flex items-center gap-1.5 rounded-xl bg-cyan-600 hover:bg-cyan-500 disabled:opacity-50 text-white px-4 py-1.5 text-xs font-bold cursor-pointer"
        >
          <ShieldAlert class="h-3.5 w-3.5" />
          <span>{sigmaBusy ? $_("logReport.syslog.running") : $_("logReport.syslog.btnRun")}</span>
        </button>
        {#if sigmaDuration}
          <span class="text-xs text-slate-500 dark:text-slate-400">{$_("logReport.syslog.duration")}: {sigmaDuration}</span>
        {/if}
      </div>

      {#if sigmaResult}
        <div class="grid grid-cols-2 sm:grid-cols-4 md:grid-cols-8 gap-2 text-center">
          <div class="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-2">
            <div class="text-[10px] text-slate-400">{$_("logReport.syslog.sigmaTotalScanned")}</div>
            <div class="text-sm font-mono font-bold">{sigmaResult.Stats.TotalLogs.toLocaleString()}</div>
          </div>
          <div class="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-2">
            <div class="text-[10px] text-rose-400">{$_("logReport.syslog.sigmaTotalHits")}</div>
            <div class="text-sm font-mono font-bold text-rose-500">{sigmaResult.Stats.TotalDetections.toLocaleString()}</div>
          </div>
          <div class="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-2">
            <div class="text-[10px] text-red-500">Critical</div>
            <div class="text-sm font-mono font-bold text-red-500">{sigmaResult.Stats.Critical.toLocaleString()}</div>
          </div>
          <div class="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-2">
            <div class="text-[10px] text-orange-400">High</div>
            <div class="text-sm font-mono font-bold text-orange-400">{sigmaResult.Stats.High.toLocaleString()}</div>
          </div>
          <div class="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-2">
            <div class="text-[10px] text-amber-400">Medium</div>
            <div class="text-sm font-mono font-bold text-amber-400">{sigmaResult.Stats.Medium.toLocaleString()}</div>
          </div>
          <div class="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-2">
            <div class="text-[10px] text-blue-400">Low / Info</div>
            <div class="text-sm font-mono font-bold text-blue-400">{(sigmaResult.Stats.Low + sigmaResult.Stats.Informational).toLocaleString()}</div>
          </div>
          <div class="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-2">
            <div class="text-[10px] text-emerald-400">{$_("logReport.syslog.sigmaComplianceHits")}</div>
            <div class="text-sm font-mono font-bold text-emerald-500">{sigmaResult.Stats.ComplianceHits.toLocaleString()}</div>
          </div>
          <div class="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-2">
            <div class="text-[10px] text-slate-400">{$_("logReport.syslog.sigmaActiveRules")}</div>
            <div class="text-sm font-mono font-bold">{sigmaResult.Stats.ActiveRules.toLocaleString()}</div>
          </div>
        </div>

        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <div id="syslogSigmaChart" class="h-72 w-full"></div>
        </div>

        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 overflow-hidden shadow-sm">
          <div class="max-h-72 overflow-auto">
            {#if sigmaMode === "rules"}
              <table class="w-full text-left text-xs">
                <thead class="sticky top-0 bg-slate-100 dark:bg-slate-900 border-b border-slate-200 dark:border-slate-800 text-[10px] uppercase">
                  <tr>
                    <th class="py-1 px-2 text-right whitespace-nowrap">{$_("logReport.common.count")}</th>
                    <th class="py-1 px-2 whitespace-nowrap">Level</th>
                    <th class="py-1 px-2">Title</th>
                    <th class="py-1 px-2 whitespace-nowrap">Source</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-slate-200/80 dark:divide-slate-800/60">
                  {#each sigmaResult.Stats.TopRules || [] as r}
                    <tr class="hover:bg-slate-50 dark:hover:bg-slate-800/40">
                      <td class="py-1 px-2 text-right font-mono font-bold whitespace-nowrap">{r.Count.toLocaleString()}</td>
                      <td class="py-1 px-2 uppercase font-bold text-[10px] whitespace-nowrap">{r.Level}</td>
                      <td class="py-1 px-2">{r.Title}</td>
                      <td class="py-1 px-2 font-mono text-[11px] whitespace-nowrap">{r.Source.replace("pack:", "")}</td>
                    </tr>
                  {/each}
                </tbody>
              </table>
            {:else if sigmaMode === "tags"}
              <table class="w-full text-left text-xs">
                <thead class="sticky top-0 bg-slate-100 dark:bg-slate-900 border-b border-slate-200 dark:border-slate-800 text-[10px] uppercase">
                  <tr>
                    <th class="py-1 px-2 text-right whitespace-nowrap">{$_("logReport.common.count")}</th>
                    <th class="py-1 px-2 whitespace-nowrap">Category</th>
                    <th class="py-1 px-2">Tag</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-slate-200/80 dark:divide-slate-800/60">
                  {#each sigmaResult.Stats.TopTags || [] as t}
                    <tr class="hover:bg-slate-50 dark:hover:bg-slate-800/40">
                      <td class="py-1 px-2 text-right font-mono font-bold whitespace-nowrap">{t.Count.toLocaleString()}</td>
                      <td class="py-1 px-2 uppercase text-[10px] font-bold whitespace-nowrap">{t.Category}</td>
                      <td class="py-1 px-2 font-mono">{t.Tag}</td>
                    </tr>
                  {/each}
                </tbody>
              </table>
            {:else}
              <table class="w-full text-left text-xs">
                <thead class="sticky top-0 bg-slate-100 dark:bg-slate-900 border-b border-slate-200 dark:border-slate-800 text-[10px] uppercase">
                  <tr>
                    <th class="py-1 px-1.5 w-6"></th>
                    <th class="py-1 px-2 whitespace-nowrap">Level</th>
                    <th class="py-1 px-2 whitespace-nowrap">{$_("log.col.time")}</th>
                    <th class="py-1 px-2 whitespace-nowrap">{$_("log.col.host")}</th>
                    <th class="py-1 px-2">Rule</th>
                    <th class="py-1 px-2">{$_("log.col.message")}</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-slate-200/80 dark:divide-slate-800/60">
                  {#each filteredSigmaItems.slice(0, 300) as item, idx}
                    <tr class="hover:bg-slate-50 dark:hover:bg-slate-800/40 cursor-pointer align-top" onclick={() => (expandedSigmaIdx = expandedSigmaIdx === idx ? null : idx)}>
                      <td class="py-1 px-1.5 text-slate-400">
                        {#if expandedSigmaIdx === idx}<ChevronDown class="h-3.5 w-3.5" />{:else}<ChevronRight class="h-3.5 w-3.5" />{/if}
                      </td>
                      <td class="py-1 px-2 uppercase font-bold text-[10px] whitespace-nowrap">{item.Level}</td>
                      <td class="py-1 px-2 font-mono whitespace-nowrap">{formatTimeStr(item.Time)}</td>
                      <td class="py-1 px-2 whitespace-nowrap truncate max-w-[140px]">{item.Host}</td>
                      <td class="py-1 px-2 font-semibold">{item.Title}</td>
                      <td class="py-1 px-2 text-[11px] break-all">{item.Message}</td>
                    </tr>
                    {#if expandedSigmaIdx === idx}
                      <tr class="bg-slate-100/80 dark:bg-slate-900/80">
                        <td colspan="6" class="p-2.5 space-y-1 text-[11px]">
                          <div><strong>Rule ID:</strong> <span class="font-mono">{item.RuleID}</span> | <strong>Source:</strong> <span class="font-mono">{item.Source}</span></div>
                          <div><strong>Tags:</strong> <span class="font-mono">{(item.Tags || []).join(", ")}</span></div>
                          <pre class="p-2 rounded bg-white dark:bg-slate-950 border border-slate-200 dark:border-slate-800 font-mono whitespace-pre-wrap break-all">{item.Log || item.Message}</pre>
                        </td>
                      </tr>
                    {/if}
                  {/each}
                </tbody>
              </table>
            {/if}
          </div>
        </div>
      {:else}
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-12 text-center text-slate-400 text-xs">
          {$_("logReport.syslog.sigmaGuide")}
        </div>
      {/if}
    </div>
  {:else if activeTab === "ai"}
    <LogReportAITab {buildPrompt} />
  {/if}
</LogReportShell>
