<script lang="ts">
  import "maplibre-gl/dist/maplibre-gl.css";
  import type { Map as MapGl } from "maplibre-gl";
  import { onDestroy, onMount, tick } from "svelte";
  import {
    Activity,
    Globe,
    MapPin,
    Shield,
    ShieldAlert,
    ShieldCheck,
    Server,
    Sparkles,
  } from "@lucide/svelte";
  import { _ } from "svelte-i18n";
  import { fetchLocConf, type LocConfEnt } from "../../api";
  import { formatTimeStr } from "../../common";
  import {
    parseWAFGeoLoc,
    showWAFTimelineChart,
    showWAFRuleChart,
    showWAFIPChart,
    showWAFCountryChart,
    renderWAFGeoMap,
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
  let countrySearch = $state("");

  let timelineEl: HTMLElement | undefined = $state();
  let ruleChartEl: HTMLElement | undefined = $state();
  let ipChartEl: HTMLElement | undefined = $state();
  let countryChartEl: HTMLElement | undefined = $state();
  let locConf = $state<LocConfEnt | null>(null);
  let mapInstance: MapGl | null = null;

  const tabs: ReportTabDef[] = $derived([
    { id: "summary", label: $_("logReport.waf.tabSummary"), icon: Activity },
    { id: "rules", label: $_("logReport.waf.tabRules"), icon: Shield },
    { id: "ips", label: $_("logReport.waf.tabIps"), icon: Server },
    { id: "countries", label: $_("logReport.waf.tabCountries"), icon: Globe },
    { id: "map", label: $_("logReport.waf.tabMap"), icon: MapPin },
    { id: "ai", label: $_("logReport.tabAi"), icon: Sparkles, isAi: true },
  ]);

  const wafLogs = $derived<WAFLogItem[]>(
    (logs || []).map((l) => ({
      time: Number(l.time || 0),
      client_ip: String(l.client_ip ?? l.src ?? ""),
      src_loc: String(l.srcLoc ?? l.src_loc ?? l.SrcLoc ?? ""),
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
      { ip: string; loc: string; total: number; blocked: number; detected: number; lastTime: number }
    >();
    const ruleMap = new Map<
      number,
      { ruleId: number; total: number; blocked: number; detected: number; sampleMsg: string }
    >();
    const countryMap = new Map<
      string,
      {
        country: string;
        total: number;
        blocked: number;
        detected: number;
        ips: Set<string>;
        cities: Set<string>;
        lastTime: number;
      }
    >();

    for (const l of wafLogs) {
      if (l.action === "blocked") blocked++;
      else detected++;

      const parsedLoc = parseWAFGeoLoc(l.src_loc);
      const ip = l.client_ip || "unknown";
      let ipEnt = ipMap.get(ip);
      if (!ipEnt) {
        ipEnt = { ip, loc: parsedLoc.label, total: 0, blocked: 0, detected: 0, lastTime: 0 };
        ipMap.set(ip, ipEnt);
      } else if (ipEnt.loc === "-" && parsedLoc.label !== "-") {
        ipEnt.loc = parsedLoc.label;
      }
      ipEnt.total++;
      if (l.action === "blocked") ipEnt.blocked++;
      else ipEnt.detected++;
      if (l.time > ipEnt.lastTime) ipEnt.lastTime = l.time;

      let cEnt = countryMap.get(parsedLoc.country);
      if (!cEnt) {
        cEnt = {
          country: parsedLoc.country,
          total: 0,
          blocked: 0,
          detected: 0,
          ips: new Set(),
          cities: new Set(),
          lastTime: 0,
        };
        countryMap.set(parsedLoc.country, cEnt);
      }
      cEnt.total++;
      if (l.action === "blocked") cEnt.blocked++;
      else cEnt.detected++;
      if (l.client_ip) cEnt.ips.add(l.client_ip);
      if (parsedLoc.city) cEnt.cities.add(parsedLoc.city);
      if (l.time > cEnt.lastTime) cEnt.lastTime = l.time;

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
    const countryRows = Array.from(countryMap.values())
      .map((c) => ({
        country: c.country,
        total: c.total,
        blocked: c.blocked,
        detected: c.detected,
        uniqueIPs: c.ips.size,
        cities: Array.from(c.cities).slice(0, 5).join(", "),
        lastTime: c.lastTime,
      }))
      .sort((a, b) => b.total - a.total);

    return {
      total: wafLogs.length,
      blocked,
      detected,
      uniqueIPs: ipMap.size,
      uniqueRules: ruleMap.size,
      uniqueCountries: countryRows.filter((c) => c.country !== "Unknown" && c.country !== "LOCAL").length,
      ipRows,
      ruleRows,
      countryRows,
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
      ? stats.ipRows.filter(
          (r) =>
            r.ip.toLowerCase().includes(ipSearch.toLowerCase()) ||
            r.loc.toLowerCase().includes(ipSearch.toLowerCase())
        )
      : stats.ipRows
  );

  const filteredCountryRows = $derived(
    countrySearch.trim()
      ? stats.countryRows.filter(
          (r) =>
            r.country.toLowerCase().includes(countrySearch.toLowerCase()) ||
            r.cities.toLowerCase().includes(countrySearch.toLowerCase())
        )
      : stats.countryRows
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
    } else if (activeTab === "countries" && countryChartEl) {
      showWAFCountryChart(countryChartEl, wafLogs);
    } else if (activeTab === "map") {
      mapInstance = renderWAFGeoMap("wafMapContainer", locConf, wafLogs, mapInstance);
    }
  };

  $effect(() => {
    if (show) {
      if (!locConf) {
        fetchLocConf().then((c) => (locConf = c)).catch(() => {});
      }
      activeTab;
      wafLogs;
      locConf;
      renderChart();
    } else if (mapInstance) {
      mapInstance.remove();
      mapInstance = null;
    }
  });

  onMount(() => {
    window.addEventListener("resize", resizeWAFCharts);
  });

  onDestroy(() => {
    if (typeof window !== "undefined") {
      window.removeEventListener("resize", resizeWAFCharts);
    }
    if (mapInstance) {
      mapInstance.remove();
      mapInstance = null;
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
      csv += "ClientIP,Location,Total,Blocked,Detected,LastTime\n";
      csv += stats.ipRows
        .map((r) => [r.ip, r.loc, r.total, r.blocked, r.detected, formatTimeStr(r.lastTime)].map(esc).join(","))
        .join("\n");
    } else if (activeTab === "countries") {
      csv += "Country,Total,Blocked,Detected,UniqueIPs,Cities,LastTime\n";
      csv += stats.countryRows
        .map((r) => [r.country, r.total, r.blocked, r.detected, r.uniqueIPs, r.cities, formatTimeStr(r.lastTime)].map(esc).join(","))
        .join("\n");
    } else {
      csv += "Time,Action,ClientIP,Location,Method,URI,Host,RuleIDs,Message\n";
      csv += wafLogs
        .map((l) =>
          [
            formatTimeStr(l.time),
            l.action,
            l.client_ip,
            parseWAFGeoLoc(l.src_loc).label,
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
      .map((r) => `${r.ip}${r.loc && r.loc !== "-" ? ` [${r.loc}]` : ""}: ${r.total} (blocked:${r.blocked}, detected:${r.detected})`)
      .join("; ");
    const topCountries = stats.countryRows
      .slice(0, 8)
      .map((r) => `${r.country}: ${r.total} (blocked:${r.blocked}, detected:${r.detected}, IPs:${r.uniqueIPs})`)
      .join("; ");

    if (lang === "ja") {
      return {
        system: "あなたはWebアプリケーションセキュリティのシニアエンジニアです。日本語で簡潔にマークダウン形式で回答してください。",
        prompt:
          `以下の Coraza WAF 検知・ブロックログの集計データを分析し、攻撃傾向、送信元地域の特徴、誤検知の可能性、および推奨される対処（ルールチューニングやアクセス制御）をレポートしてください。\n\n` +
          `- 一致ログ件数: ${stats.total}\n` +
          `- ブロック数: ${stats.blocked}\n` +
          `- 検知のみ: ${stats.detected}\n` +
          `- ユニーク送信元 IP / ルール数: ${stats.uniqueIPs} / ${stats.uniqueRules}\n` +
          `- 上位検出ルール: ${topRules || "なし"}\n` +
          `- 上位送信元 IP: ${topIps || "なし"}\n` +
          `- 上位送信元国 (GeoIP): ${topCountries || "なし"}`,
      };
    }
    return {
      system: "You are a senior web application security engineer. Reply concisely in English markdown format.",
      prompt:
        `Analyze the following Coraza WAF detection/block summary data and report attack trends, geographic patterns, potential false positives, and recommended mitigations.\n\n` +
        `- Total Events: ${stats.total}\n` +
        `- Blocked: ${stats.blocked}\n` +
        `- Detected: ${stats.detected}\n` +
        `- Unique Source IPs / Rules: ${stats.uniqueIPs} / ${stats.uniqueRules}\n` +
        `- Top Rules: ${topRules || "None"}\n` +
        `- Top Source IPs: ${topIps || "None"}\n` +
        `- Top Source Countries (GeoIP): ${topCountries || "None"}`,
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
                <th class="py-2 px-3">{$_("log.col.srcLoc")}</th>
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
                  <td class="py-2 px-3 font-sans text-slate-600 dark:text-slate-300">{row.loc || "-"}</td>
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
  {:else if activeTab === "countries"}
    <div class="space-y-4">
      <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
        <h3 class="text-xs font-bold text-slate-700 dark:text-slate-200 mb-3">{$_("logReport.waf.chartTopCountries")}</h3>
        <div bind:this={countryChartEl} class="h-64 w-full"></div>
      </div>
      <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 overflow-hidden shadow-sm">
        <div class="p-3 border-b border-slate-200 dark:border-slate-800">
          <input
            type="text"
            bind:value={countrySearch}
            placeholder={$_("logReport.common.searchPlaceholder")}
            class="w-full rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-900 px-3 py-1.5 text-xs"
          />
        </div>
        <div class="max-h-72 overflow-y-auto">
          <table class="w-full text-left text-xs">
            <thead class="sticky top-0 bg-slate-100 dark:bg-slate-900 border-b border-slate-200 dark:border-slate-800 text-[10px] uppercase text-slate-600 dark:text-slate-400">
              <tr>
                <th class="py-2 px-3">{$_("logReport.waf.colCountry")}</th>
                <th class="py-2 px-3 text-right">{$_("logReport.common.count")}</th>
                <th class="py-2 px-3 text-right">{$_("waf.blocked")}</th>
                <th class="py-2 px-3 text-right">{$_("waf.detected")}</th>
                <th class="py-2 px-3 text-right">{$_("logReport.waf.colUniqueIPs")}</th>
                <th class="py-2 px-3">{$_("logReport.waf.colCities")}</th>
                <th class="py-2 px-3 text-right">{$_("logReport.common.lastTime")}</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-slate-200/80 dark:divide-slate-800/60 font-mono">
              {#each filteredCountryRows as row}
                <tr class="hover:bg-slate-50 dark:hover:bg-slate-800/40">
                  <td class="py-2 px-3 font-semibold text-cyan-600 dark:text-cyan-400">{row.country}</td>
                  <td class="py-2 px-3 text-right">{row.total.toLocaleString()}</td>
                  <td class="py-2 px-3 text-right text-rose-500">{row.blocked.toLocaleString()}</td>
                  <td class="py-2 px-3 text-right text-amber-500">{row.detected.toLocaleString()}</td>
                  <td class="py-2 px-3 text-right">{row.uniqueIPs.toLocaleString()}</td>
                  <td class="py-2 px-3 font-sans text-slate-600 dark:text-slate-300 max-w-xs truncate" title={row.cities}>{row.cities || "-"}</td>
                  <td class="py-2 px-3 text-right">{formatTimeStr(row.lastTime)}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  {:else if activeTab === "map"}
    <div class="flex h-full min-h-[480px] flex-col rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
      <div class="flex shrink-0 items-center justify-between mb-3">
        <h3 class="text-xs font-bold text-slate-700 dark:text-slate-200">{$_("logReport.waf.mapTitle")}</h3>
        <div class="flex items-center gap-3 text-[11px] text-slate-500 dark:text-slate-400">
          <span class="flex items-center gap-1"><span class="inline-block h-2.5 w-2.5 rounded-full bg-rose-500"></span>{$_("waf.blocked")}</span>
          <span class="flex items-center gap-1"><span class="inline-block h-2.5 w-2.5 rounded-full bg-amber-500"></span>{$_("waf.detected")}</span>
        </div>
      </div>
      <div id="wafMapContainer" class="flex-1 min-h-0 w-full rounded-xl overflow-hidden border border-slate-200 dark:border-slate-800"></div>
    </div>
  {:else if activeTab === "ai"}
    <LogReportAITab {buildPrompt} />
  {/if}
</LogReportShell>
