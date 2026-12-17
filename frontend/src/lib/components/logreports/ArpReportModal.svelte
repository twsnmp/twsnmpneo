<script lang="ts">
  import { tick } from "svelte";
  import { BarChart3, Box, Sparkles } from "@lucide/svelte";
  import { _ } from "svelte-i18n";
  import { formatTimeStr } from "../../common";
  import { showArpLogIP3DChart, showArpLogIPChart } from "../../charts/arp";
  import LogReportShell, { type ReportTabDef } from "./LogReportShell.svelte";
  import LogReportAITab from "./LogReportAITab.svelte";

  let {
    show = $bindable(false),
    logs = [],
  }: {
    show: boolean;
    logs: any[];
  } = $props();

  let activeTab = $state("ip");
  let ipSearch = $state("");

  const tabs: ReportTabDef[] = $derived([
    { id: "ip", label: $_("logReport.arp.tabIp"), icon: BarChart3 },
    { id: "ip3D", label: $_("logReport.arp.tab3D"), icon: Box },
    { id: "ai", label: $_("logReport.tabAi"), icon: Sparkles, isAi: true },
  ]);

  const stats = $derived.by(() => {
    const ipMap = new Map<
      string,
      { ip: string; total: number; newCount: number; changeCount: number; lastMac: string; oldMac: string; lastTime: number }
    >();
    const macSet = new Set<string>();
    let newCount = 0;
    let changeCount = 0;

    for (const l of logs || []) {
      const ip = String(l.ip ?? l.src ?? "-");
      const tm = Number(l.time || 0);
      const isNew = l.state === "New";
      const isChange = l.state === "Change";
      if (isNew) newCount++;
      if (isChange) changeCount++;
      if (l.newMac) macSet.add(l.newMac);
      if (l.oldMac) macSet.add(l.oldMac);

      let e = ipMap.get(ip);
      if (!e) {
        e = { ip, total: 0, newCount: 0, changeCount: 0, lastMac: l.newMac || "-", oldMac: l.oldMac || "-", lastTime: 0 };
        ipMap.set(ip, e);
      }
      e.total++;
      if (isNew) e.newCount++;
      if (isChange) e.changeCount++;
      if (tm >= e.lastTime) {
        e.lastTime = tm;
        if (l.newMac) e.lastMac = l.newMac;
        if (l.oldMac) e.oldMac = l.oldMac;
      }
    }

    const ipRows = Array.from(ipMap.values()).sort((a, b) => b.changeCount - a.changeCount || b.total - a.total);
    return {
      total: (logs || []).length,
      newCount,
      changeCount,
      uniqueIPs: ipMap.size,
      uniqueMACs: macSet.size,
      ipRows,
    };
  });

  const filteredIpRows = $derived(
    ipSearch.trim()
      ? stats.ipRows.filter(
          (r) =>
            r.ip.toLowerCase().includes(ipSearch.toLowerCase()) ||
            r.lastMac.toLowerCase().includes(ipSearch.toLowerCase()) ||
            r.oldMac.toLowerCase().includes(ipSearch.toLowerCase())
        )
      : stats.ipRows
  );

  const renderChart = async () => {
    await tick();
    if (!show) return;
    if (activeTab === "ip") showArpLogIPChart("arpIpChart", logs);
    else if (activeTab === "ip3D") showArpLogIP3DChart("arpIp3DChart", logs);
  };

  $effect(() => {
    if (show) {
      activeTab;
      logs;
      renderChart();
    }
  });

  const exportCsv = () => {
    let csv = "\uFEFFIP,Total,New,Change,NewMAC,OldMAC,LastTime\n";
    csv += stats.ipRows
      .map((r) => `"${r.ip}",${r.total},${r.newCount},${r.changeCount},"${r.lastMac}","${r.oldMac}","${formatTimeStr(r.lastTime)}"`)
      .join("\n");
    const blob = new Blob([csv], { type: "text/csv;charset=utf-8;" });
    const link = document.createElement("a");
    link.href = URL.createObjectURL(blob);
    link.download = `twsnmp_arp_report_${Date.now()}.csv`;
    link.click();
  };

  const buildPrompt = (lang: "ja" | "en") => {
    const changes = stats.ipRows.filter((r) => r.changeCount > 0).slice(0, 10)
      .map((r) => `${r.ip}(changes:${r.changeCount}, new:${r.lastMac}, old:${r.oldMac})`)
      .join("; ");
    if (lang === "ja") {
      return {
        system: "あなたはネットワークセキュリティのシニアインフラエンジニアです。日本語で簡潔にマークダウン形式で回答してください。",
        prompt:
          `以下の ARP Watch 集計データを解析し、ARPスプーフィング等のリスクや異常有無、推奨対応をレポートしてください。\n\n` +
          `- 総イベント数: ${stats.total}\n- 新規(New): ${stats.newCount}\n- MAC変更(Change): ${stats.changeCount}\n` +
          `- ユニークIP/MAC: ${stats.uniqueIPs} / ${stats.uniqueMACs}\n- MAC変更ホスト: ${changes || "なし"}`,
      };
    }
    return {
      system: "You are a senior network security engineer. Reply concisely in English markdown format.",
      prompt:
        `Analyze the following ARP Watch summary data and report risks (such as ARP spoofing) and recommended actions.\n\n` +
        `- Total Events: ${stats.total}\n- New: ${stats.newCount}\n- MAC Change: ${stats.changeCount}\n` +
        `- Unique IP/MAC: ${stats.uniqueIPs} / ${stats.uniqueMACs}\n- Changed Hosts: ${changes || "None"}`,
    };
  };
</script>

<LogReportShell
  bind:show
  title={$_("logReport.title", { values: { type: "ARP WATCH" } })}
  subtitle={$_("logReport.subtitle", { values: { count: stats.total.toLocaleString() } })}
  {tabs}
  {activeTab}
  onTabChange={(id) => (activeTab = id)}
  onExportCsv={exportCsv}
>
  {#if activeTab === "ip"}
    <div class="space-y-5">
      <div class="grid grid-cols-2 sm:grid-cols-4 gap-3.5">
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <span class="text-[11px] font-medium text-slate-500 dark:text-slate-400 block mb-1">{$_("logReport.arp.totalEvents")}</span>
          <div class="text-xl font-mono font-black">{stats.total.toLocaleString()}</div>
        </div>
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <span class="text-[11px] font-medium text-slate-500 dark:text-slate-400 block mb-1">{$_("logReport.arp.newCount")}</span>
          <div class="text-xl font-mono font-black text-cyan-600 dark:text-cyan-400">{stats.newCount.toLocaleString()}</div>
        </div>
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <span class="text-[11px] font-medium text-slate-500 dark:text-slate-400 block mb-1">{$_("logReport.arp.changeCount")}</span>
          <div class="text-xl font-mono font-black {stats.changeCount > 0 ? 'text-rose-600 dark:text-rose-400' : 'text-emerald-600 dark:text-emerald-400'}">
            {stats.changeCount.toLocaleString()}
          </div>
        </div>
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <span class="text-[11px] font-medium text-slate-500 dark:text-slate-400 block mb-1">{$_("logReport.arp.uniqueIps")}</span>
          <div class="text-xl font-mono font-black">
            {stats.uniqueIPs.toLocaleString()} <span class="text-xs font-normal text-slate-400">/ {stats.uniqueMACs.toLocaleString()} MAC</span>
          </div>
        </div>
      </div>

      <div class="space-y-4">
        <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
          <div id="arpIpChart" class="h-64 w-full"></div>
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
                  <th class="py-2 px-3">{$_("log.col.ip")}</th>
                  <th class="py-2 px-3 text-right">{$_("logReport.common.count")}</th>
                  <th class="py-2 px-3 text-right">New</th>
                  <th class="py-2 px-3 text-right">Change</th>
                  <th class="py-2 px-3">{$_("log.col.newMac")}</th>
                  <th class="py-2 px-3">{$_("log.col.oldMac")}</th>
                  <th class="py-2 px-3 text-right">{$_("logReport.common.lastTime")}</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-200/80 dark:divide-slate-800/60 font-mono">
                {#each filteredIpRows as row}
                  <tr class="hover:bg-slate-50 dark:hover:bg-slate-800/40">
                    <td class="py-2 px-3 font-semibold">{row.ip}</td>
                    <td class="py-2 px-3 text-right">{row.total.toLocaleString()}</td>
                    <td class="py-2 px-3 text-right text-cyan-500">{row.newCount}</td>
                    <td class="py-2 px-3 text-right {row.changeCount > 0 ? 'text-rose-500 font-bold' : ''}">{row.changeCount}</td>
                    <td class="py-2 px-3 text-[11px]">{row.lastMac}</td>
                    <td class="py-2 px-3 text-[11px]">{row.oldMac}</td>
                    <td class="py-2 px-3 text-right">{formatTimeStr(row.lastTime)}</td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        </div>
      </div>
    </div>
  {:else if activeTab === "ip3D"}
    <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/70 p-4 shadow-sm">
      <div id="arpIp3DChart" class="h-[calc(90vh-13.5rem)] min-h-[400px] w-full"></div>
    </div>
  {:else if activeTab === "ai"}
    <LogReportAITab {buildPrompt} />
  {/if}
</LogReportShell>
