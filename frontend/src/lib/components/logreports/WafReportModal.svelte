<script lang="ts">
  import { onDestroy, onMount, tick } from "svelte";
  import {
    Activity,
    Shield,
    ShieldAlert,
    ShieldCheck,
    Server,
    Sparkles,
  } from "@lucide/svelte";
  import { _ } from "svelte-i18n";
  import { formatTimeStr } from "../../common";
  import {
    showWAFTimelineChart,
    showWAFRuleChart,
    showWAFIPChart,
    resizeWAFCharts,
    disposeWAFCharts,
    type WAFLogItem,
  } from "../../charts/waf";
  import LogReportShell, { type ReportTabDef } from "./LogReportShell.svelte";
  import LogReportAITab from "./LogReportAITab.svelte";

  let {
    show = $bindable(false),
    logs = [],
  }: {
    show: boolean;
    logs: any[];
  } = $props();

  let activeTab = $state("summary");
  let ruleSearch = $state("");
  let ipSearch = $state("");

  let timelineEl: HTMLElement | undefined = $state();
  let ruleChartEl: HTMLElement | undefined = $state();
  let ipChartEl: HTMLElement | undefined = $state();

  const tabs: ReportTabDef[] = $derived([
    { id: "summary", label: $_("logReport.waf.tabSummary"), icon: Activity },
    { id: "rules", label: $_("logReport.waf.tabRules"), icon: Shield },
    { id: "ips", label: $_("logReport.waf.tabIps"), icon: Server },
    { id: "ai", label: $_("logReport.tabAi"), icon: Sparkles, isAi: true },
  ]);

  const wafLogs = $derived<WAFLogItem[]>(
    (logs || []).map((l) => ({
      time: Number(l.time || 0),
      client_ip: String(l.client_ip ?? l.src ?? ""),
      method: String(l.method ?? ""),
      uri: String(l.uri ?? ""),
      host: String(l.host ?? ""),
      action: l.action === "blocked" ? "blocked" : "detected",
      rule_ids: Array.isArray(l.rule_ids) ? l.rule_ids : [],
      message: String(l.message ?? ""),
      level: String(l.level ?? "warn"),
    }))
  );

  const stats = $derived.by(() => {
    let blocked = 0;
    let detected = 0;
    const ipMap = new Map<
      string,
      { ip: string; total: number; blocked: number; detected: number; lastTime: number }
    >();
    const ruleMap = new Map<
      number,
      { ruleId: number; total: number; blocked: number; detected: number; sampleMsg: string }
    >();

    for (const l of wafLogs) {
      if (l.action === "blocked") blocked++;
      else detected++;

      const ip = l.client_ip || "unknown";
      let ipEnt = ipMap.get(ip);
      if (!ipEnt) {
        ipEnt = { ip, total: 0, blocked: 0, detected: 0, lastTime: 0 };
        ipMap.set(ip, ipEnt);
      }
      ipEnt.total++;
      if (l.action === "blocked") ipEnt.blocked++;
      else ipEnt.detected++;
      if (l.time > ipEnt.lastTime) ipEnt.lastTime = l.time;

      for (const rid of l.rule_ids || []) {
        let rEnt = ruleMap.get(rid);
        if (!rEnt) {
          rEnt = { ruleId: rid, total: 0, blocked: 0, detected: 0, sampleMsg: l.message || "" };
          ruleMap.set(rid, rEnt);
        }
        rEnt.total++;
        if (l.action === "blocked") rEnt.blocked++;
        else rEnt.detected++;
        if (!rEnt.sampleMsg && l.message) rEnt.sampleMsg = l.message;
      }
    }

    const ipRows = Array.from(ipMap.values()).sort((a, b) => b.total - a.total);
    const ruleRows = Array.from(ruleMap.values()).sort((a, b) => b.total - a.total);

    return {
      total: wafLogs.length,
      blocked,
      detected,
      uniqueIPs: ipMap.size,
      uniqueRules: ruleMap.size,
      ipRows,
      ruleRows,
    };
  });

  const filteredRuleRows = $derived(
    ruleSearch.trim()
      ? stats.ruleRows.filter(
          (r) =>
            String(r.ruleId).includes(ruleSearch.trim()) ||
            r.sampleMsg.toLowerCase().includes(ruleSearch.toLowerCase())
        )
      : stats.ruleRows
  );

  const filteredIpRows = $derived(
    ipSearch.trim()
      ? stats.ipRows.filter((r) => r.ip.toLowerCase().includes(ipSearch.toLowerCase()))
      : stats.ipRows
  );

  const renderChart = async () => {
    await tick();
    if (!show) return;
    if (activeTab === "summary" && timelineEl) {
      showWAFTimelineChart(timelineEl, wafLogs);
    } else if (activeTab === "rules" && ruleChartEl) {
      showWAFRuleChart(ruleChartEl, wafLogs);
    } else if (activeTab === "ips" && ipChartEl) {
      showWAFIPChart(ipChartEl, wafLogs);
    }
  };

  $effect(() => {
    if (show) {
      activeTab;
      wafLogs;
      renderChart();
    }
  });

  onMount(() => {
    window.addEventListener("resize", resizeWAFCharts);
  });

  onDestroy(() => {
    if (typeof window !== "undefined") {
      window.removeEventListener("resize", resizeWAFCharts);
    }
    disposeWAFCharts();
  });

  const exportCsv = () => {
    const esc = (v: unknown) => `"${String(v ?? "").replace(/"/g, '""')}"`;
    let csv = "\uFEFF";
    if (activeTab === "rules") {
      csv += "RuleID,Total,Blocked,Detected,Message\n";
      csv += stats.ruleRows
        .map((r) => [r.ruleId, r.total, r.blocked, r.detected, r.sampleMsg].map(esc).join(","))
        .join("\n");
    } else if (activeTab === "ips") {
      csv += "ClientIP,Total,Blocked,Detected,LastTime\n";
      csv += stats.ipRows
        .map((r) => [r.ip, r.total, r.blocked, r.detected, formatTimeStr(r.lastTime)].map(esc).join(","))
        .join("\n");
    } else {
      csv += "Time,Action,ClientIP,Method,URI,Host,RuleIDs,Message\n";
      csv += wafLogs
        .map((l) =>
          [
            formatTimeStr(l.time),
            l.action,
            l.client_ip,
            l.method,
            l.uri,
            l.host,
            (l.rule_ids || []).join(";"),
            l.message,
          ]
            .map(esc)
            .join(",")
        )
        .join("\n");
    }
    const blob = new Blob([csv], { type: "text/csv;charset=utf-8;" });
    const link = document.createElement("a");
    link.href = URL.createObjectURL(blob);
    link.download = `twsnmp_waf_report_${Date.now()}.csv`;
    link.click();
    URL.revokeObjectURL(link.href);
  };

  const buildPrompt = (lang: "ja" | "en") => {
    const topRules = stats.ruleRows
      .slice(0, 8)
      .map((r) => `Rule ${r.ruleId}: ${r.total} (blocked:${r.blocked}, detected:${r.detected}) ${r.sampleMsg}`)
      .join("; ");
    const topIps = stats.ipRows
      .slice(0, 8)
      .map((r) => `${r.ip}: ${r.total} (blocked:${r.blocked}, detected:${r.detected})`)
      .join("; ");

    if (lang === "ja") {
      return {
        system: "あなたはWebアプリケーションセキュリティのシニアエンジニアです。日本語で簡潔にマークダウン形式で回答してください。",
        prompt:
          `以下の Coraza WAF 検知・ブロックログの集計データを分析し、攻撃傾向、誤検知の可能性、および推奨される対処（ルールチューニングやアクセス制御）をレポートしてください。\n\n` +
          `- 一致ログ件数: ${stats.total}\n` +
          `- ブロック数: ${stats.blocked}\n` +
          `- 検知のみ: ${stats.detected}\n` +
          `- ユニーク送信元 IP / ルール数: ${stats.uniqueIPs} / ${stats.uniqueRules}\n` +
          `- 上位検出ルール: ${topRules || "なし"}\n` +
          `- 上位送信元 IP: ${topIps || "なし"}`,
      };
    }
    return {
      system: "You are a senior web application security engineer. Reply concisely in English markdown format.",
      prompt:
        `Analyze the following Coraza WAF detection/block summary data and report attack trends, potential false positives, and recommended mitigations.\n\n` +
        `- Total Events: ${stats.total}\n` +
        `- Blocked: ${stats.blocked}\n` +
        `- Detected: ${stats.detected}\n` +
        `- Unique Source IPs / Rules: ${stats.uniqueIPs} / ${stats.uniqueRules}\n` +
        `- Top Rules: ${topRules || "None"}\n` +
        `- Top Source IPs: ${topIps || "None"}`,
    };
  };
</script>

<LogReportShell
  bind:show
  title={$_("logReport.title", { values: { type: "WAF" } })}
  subtitle={$_("logReport.subtitle", { values: { count: stats.total.toLocaleString() } })}
  {tabs}
  {activeTab}
  onTabChange={(id) => (activeTab = id)}
  onExportCsv={exportCsv}
>
  {#if activeTab === "summary"}
    <div class="space-y-5">
      <div class="grid grid-cols-2 sm:grid-cols-4 gap-3.5">
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <span class="text-[11px] font-medium text-slate-500 dark:text-slate-400 block mb-1">{$_("wafView.kpiTotal")}</span>
          <div class="text-xl font-mono font-black">{stats.total.toLocaleString()}</div>
        </div>
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <span class="text-[11px] font-medium text-slate-500 dark:text-slate-400 flex items-center gap-1.5 mb-1">
            <ShieldCheck class="h-3.5 w-3.5 text-rose-500" />
            {$_("waf.blocked")}
          </span>
          <div class="text-xl font-mono font-black text-rose-600 dark:text-rose-400">{stats.blocked.toLocaleString()}</div>
        </div>
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <span class="text-[11px] font-medium text-slate-500 dark:text-slate-400 flex items-center gap-1.5 mb-1">
            <ShieldAlert class="h-3.5 w-3.5 text-amber-500" />
            {$_("waf.detected")}
          </span>
          <div class="text-xl font-mono font-black text-amber-600 dark:text-amber-400">{stats.detected.toLocaleString()}</div>
        </div>
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <span class="text-[11px] font-medium text-slate-500 dark:text-slate-400 block mb-1">{$_("wafView.kpiUnique")}</span>
          <div class="text-xl font-mono font-black text-cyan-600 dark:text-cyan-400">
            {stats.uniqueIPs.toLocaleString()} <span class="text-xs font-normal text-slate-400">/ {stats.uniqueRules.toLocaleString()} rules</span>
          </div>
        </div>
      </div>

      <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
        <h3 class="text-xs font-bold text-slate-700 dark:text-slate-200 mb-3">{$_("wafView.chartTimeline")}</h3>
        <div bind:this={timelineEl} class="h-80 w-full"></div>
      </div>
    </div>
  {:else if activeTab === "rules"}
    <div class="space-y-4">
      <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
        <h3 class="text-xs font-bold text-slate-700 dark:text-slate-200 mb-3">{$_("wafView.chartTopRules")}</h3>
        <div bind:this={ruleChartEl} class="h-64 w-full"></div>
      </div>
      <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 overflow-hidden shadow-sm">
        <div class="p-3 border-b border-slate-200 dark:border-slate-800">
          <input
            type="text"
            bind:value={ruleSearch}
            placeholder={$_("logReport.common.searchPlaceholder")}
            class="w-full rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-900 px-3 py-1.5 text-xs"
          />
        </div>
        <div class="max-h-72 overflow-y-auto">
          <table class="w-full text-left text-xs">
            <thead class="sticky top-0 bg-slate-100 dark:bg-slate-900 border-b border-slate-200 dark:border-slate-800 text-[10px] uppercase text-slate-600 dark:text-slate-400">
              <tr>
                <th class="py-2 px-3">{$_("waf.colRules")}</th>
                <th class="py-2 px-3 text-right">{$_("logReport.common.count")}</th>
                <th class="py-2 px-3 text-right">{$_("waf.blocked")}</th>
                <th class="py-2 px-3 text-right">{$_("waf.detected")}</th>
                <th class="py-2 px-3">{$_("waf.colMessage")}</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-slate-200/80 dark:divide-slate-800/60 font-mono">
              {#each filteredRuleRows as row}
                <tr class="hover:bg-slate-50 dark:hover:bg-slate-800/40">
                  <td class="py-2 px-3 font-semibold text-cyan-600 dark:text-cyan-400">{row.ruleId}</td>
                  <td class="py-2 px-3 text-right">{row.total.toLocaleString()}</td>
                  <td class="py-2 px-3 text-right text-rose-500">{row.blocked.toLocaleString()}</td>
                  <td class="py-2 px-3 text-right text-amber-500">{row.detected.toLocaleString()}</td>
                  <td class="py-2 px-3 font-sans text-slate-600 dark:text-slate-300 max-w-md truncate" title={row.sampleMsg}>{row.sampleMsg || "-"}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  {:else if activeTab === "ips"}
    <div class="space-y-4">
      <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
        <h3 class="text-xs font-bold text-slate-700 dark:text-slate-200 mb-3">{$_("wafView.chartTopIPs")}</h3>
        <div bind:this={ipChartEl} class="h-64 w-full"></div>
      </div>
      <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 overflow-hidden shadow-sm">
        <div class="p-3 border-b border-slate-200 dark:border-slate-800">
          <input
            type="text"
            bind:value={ipSearch}
            placeholder={$_("logReport.common.searchPlaceholder")}
            class="w-full rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-900 px-3 py-1.5 text-xs"
          />
        </div>
        <div class="max-h-72 overflow-y-auto">
          <table class="w-full text-left text-xs">
            <thead class="sticky top-0 bg-slate-100 dark:bg-slate-900 border-b border-slate-200 dark:border-slate-800 text-[10px] uppercase text-slate-600 dark:text-slate-400">
              <tr>
                <th class="py-2 px-3">{$_("waf.colIP")}</th>
                <th class="py-2 px-3 text-right">{$_("logReport.common.count")}</th>
                <th class="py-2 px-3 text-right">{$_("waf.blocked")}</th>
                <th class="py-2 px-3 text-right">{$_("waf.detected")}</th>
                <th class="py-2 px-3 text-right">{$_("logReport.common.lastTime")}</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-slate-200/80 dark:divide-slate-800/60 font-mono">
              {#each filteredIpRows as row}
                <tr class="hover:bg-slate-50 dark:hover:bg-slate-800/40">
                  <td class="py-2 px-3 font-semibold">{row.ip}</td>
                  <td class="py-2 px-3 text-right">{row.total.toLocaleString()}</td>
                  <td class="py-2 px-3 text-right text-rose-500">{row.blocked.toLocaleString()}</td>
                  <td class="py-2 px-3 text-right text-amber-500">{row.detected.toLocaleString()}</td>
                  <td class="py-2 px-3 text-right">{formatTimeStr(row.lastTime)}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  {:else if activeTab === "ai"}
    <LogReportAITab {buildPrompt} />
  {/if}
</LogReportShell>
