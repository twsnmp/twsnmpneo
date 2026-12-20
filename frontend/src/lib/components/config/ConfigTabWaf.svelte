<script lang="ts">
  import { onMount } from "svelte";
  import { _ } from "svelte-i18n";
  import {
    fetchWAFConfig,
    fetchWAFStatus,
    saveWAFConfig,
    resetWAFStats,
    type WAFConfEnt,
    type WAFEventEnt,
    type WAFStatus,
    type UserEnt,
  } from "../../api";
  import {
    Save,
    RefreshCw,
    Shield,
    ShieldAlert,
    ShieldCheck,
    RotateCcw,
    AlertTriangle,
    CheckCircle2,
    Plus,
  } from "@lucide/svelte";

  let {
    currentUser = null,
    onSaved,
  }: {
    currentUser?: UserEnt | null;
    onSaved?: () => void;
  } = $props();

  let loading = $state(false);
  let saving = $state(false);
  let msg = $state("");
  let errMsg = $state("");

  let status = $state<WAFStatus | null>(null);
  let events = $state<WAFEventEnt[]>([]);

  let mode = $state<"off" | "detection" | "on">("off");
  let paranoiaLevel = $state(1);
  let anomalyThreshold = $state(5);
  let maxBodyKB = $state(1024);
  let rateLimitPerMin = $state(30);
  let applyPreset = $state(true);
  let trustedProxiesText = $state("");
  let allowedIPsText = $state("");
  let excludedPathsText = $state("");
  let disabledRuleIDsText = $state("");

  const isAdmin = $derived(currentUser?.role === "admin");

  const splitLinesOrCommas = (text: string): string[] =>
    text
      .split(/[\n,]+/)
      .map((s) => s.trim())
      .filter((s) => s.length > 0);

  export const loadWAF = async () => {
    loading = true;
    errMsg = "";
    try {
      if (currentUser?.role === "admin") {
        const res = await fetchWAFConfig();
        status = res.status;
        events = res.events || [];
        const c = res.config;
        mode = c.Mode || "off";
        paranoiaLevel = c.ParanoiaLevel || 1;
        anomalyThreshold = c.InboundAnomalyThreshold || 5;
        maxBodyKB = c.MaxRequestBodyKB || 1024;
        rateLimitPerMin = c.RateLimitPerMin ?? 30;
        applyPreset = c.ApplyTWSNMPPreset ?? true;
        trustedProxiesText = (c.TrustedProxies || []).join("\n");
        allowedIPsText = (c.AllowedIPs || []).join("\n");
        excludedPathsText = (c.ExcludedPaths || []).join("\n");
        disabledRuleIDsText = (c.DisabledRuleIDs || []).join(", ");
      } else {
        status = await fetchWAFStatus();
      }
    } catch (e: any) {
      errMsg = e.message || $_("waf.loadError");
    } finally {
      loading = false;
    }
  };

  const handleSave = async () => {
    saving = true;
    msg = "";
    errMsg = "";
    try {
      const ruleIds: number[] = [];
      for (const token of splitLinesOrCommas(disabledRuleIDsText)) {
        const n = Number(token);
        if (!Number.isInteger(n) || n < 1) {
          throw new Error(`${$_("waf.invalidRuleId")}: ${token}`);
        }
        ruleIds.push(n);
      }
      const payload: WAFConfEnt = {
        Mode: mode,
        ParanoiaLevel: Number(paranoiaLevel) || 1,
        InboundAnomalyThreshold: Number(anomalyThreshold) || 5,
        MaxRequestBodyKB: Number(maxBodyKB) || 1024,
        ApplyTWSNMPPreset: applyPreset,
        TrustedProxies: splitLinesOrCommas(trustedProxiesText),
        AllowedIPs: splitLinesOrCommas(allowedIPsText),
        ExcludedPaths: splitLinesOrCommas(excludedPathsText),
        DisabledRuleIDs: ruleIds,
        RateLimitPerMin: Math.max(0, Number(rateLimitPerMin) || 0),
      };
      const res = await saveWAFConfig(payload);
      status = res.waf_status;
      msg = $_("waf.saved");
      if (onSaved) onSaved();
    } catch (e: any) {
      errMsg = e.message || $_("waf.saveError");
    } finally {
      saving = false;
    }
  };

  const handleResetStats = async () => {
    errMsg = "";
    msg = "";
    try {
      await resetWAFStats();
      await loadWAF();
    } catch (e: any) {
      errMsg = e.message || $_("waf.loadError");
    }
  };

  const addDisabledRuleID = (id: number) => {
    const existing = splitLinesOrCommas(disabledRuleIDsText).map((s) => Number(s)).filter((n) => !Number.isNaN(n));
    if (!existing.includes(id)) {
      existing.push(id);
      existing.sort((a, b) => a - b);
      disabledRuleIDsText = existing.join(", ");
    }
  };

  const formatTime = (ns: number) => {
    if (!ns) return "-";
    return new Date(Math.floor(ns / 1e6)).toLocaleString();
  };

  onMount(() => {
    loadWAF();
  });
</script>

<div class="space-y-5">
  <div class="flex items-center justify-between">
    <div>
      <h3 class="text-sm font-bold text-slate-900 dark:text-slate-100 flex items-center gap-2">
        <Shield class="h-4 w-4 text-cyan-600 dark:text-cyan-400" />
        {$_("waf.title")}
      </h3>
      <p class="text-[11px] text-slate-500 dark:text-slate-400 mt-0.5">{$_("waf.subtitle")}</p>
    </div>
    <button
      type="button"
      onclick={loadWAF}
      disabled={loading}
      class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800 px-3 py-1.5 text-xs font-medium text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-700 cursor-pointer"
    >
      <RefreshCw class="h-3.5 w-3.5 {loading ? 'animate-spin' : ''}" />
      {$_("waf.btnReload")}
    </button>
  </div>

  {#if msg}
    <div class="flex items-center gap-2 rounded-xl border border-emerald-500/40 bg-emerald-500/10 p-3 text-xs text-emerald-700 dark:text-emerald-300">
      <CheckCircle2 class="h-4 w-4 shrink-0" />
      <span>{msg}</span>
    </div>
  {/if}
  {#if errMsg}
    <div class="flex items-center gap-2 rounded-xl border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-700 dark:text-rose-300">
      <AlertTriangle class="h-4 w-4 shrink-0" />
      <span>{errMsg}</span>
    </div>
  {/if}

  {#if status}
    <div class="grid grid-cols-2 sm:grid-cols-4 gap-3">
      <div class="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/60 p-3">
        <div class="text-[10px] text-slate-500 dark:text-slate-400">{$_("waf.statusMode")}</div>
        <div class="mt-1 font-bold text-xs uppercase flex items-center gap-1.5">
          {#if status.mode === "on"}
            <ShieldCheck class="h-3.5 w-3.5 text-emerald-500" />
            <span class="text-emerald-600 dark:text-emerald-400">ON</span>
          {:else if status.mode === "detection"}
            <ShieldAlert class="h-3.5 w-3.5 text-amber-500" />
            <span class="text-amber-600 dark:text-amber-400">DETECTION</span>
          {:else}
            <Shield class="h-3.5 w-3.5 text-slate-400" />
            <span class="text-slate-500">OFF</span>
          {/if}
        </div>
      </div>
      <div class="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/60 p-3">
        <div class="text-[10px] text-slate-500 dark:text-slate-400">{$_("waf.checked")}</div>
        <div class="mt-1 font-mono font-bold text-sm text-slate-900 dark:text-slate-100">{status.checked}</div>
      </div>
      <div class="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/60 p-3">
        <div class="text-[10px] text-slate-500 dark:text-slate-400">{$_("waf.detected")}</div>
        <div class="mt-1 font-mono font-bold text-sm text-amber-600 dark:text-amber-400">{status.detected}</div>
      </div>
      <div class="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/60 p-3">
        <div class="text-[10px] text-slate-500 dark:text-slate-400">{$_("waf.blocked")}</div>
        <div class="mt-1 font-mono font-bold text-sm text-rose-600 dark:text-rose-400">{status.blocked}</div>
      </div>
    </div>
  {/if}

  {#if !isAdmin}
    <div class="rounded-xl border border-amber-500/40 bg-amber-500/10 p-3 text-xs text-amber-700 dark:text-amber-300">
      {$_("waf.adminOnlyHint")}
    </div>
  {:else}
    <div class="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/60 p-4 space-y-4">
      <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
        <div>
          <label class="block text-[11px] font-semibold text-slate-700 dark:text-slate-300 mb-1" for="waf-mode">{$_("waf.mode")}</label>
          <select
            id="waf-mode"
            bind:value={mode}
            class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-3 py-2 text-xs text-slate-900 dark:text-slate-100"
          >
            <option value="off">{$_("waf.modeOff")}</option>
            <option value="detection">{$_("waf.modeDetection")}</option>
            <option value="on">{$_("waf.modeOn")}</option>
          </select>
        </div>

        <div>
          <label class="block text-[11px] font-semibold text-slate-700 dark:text-slate-300 mb-1" for="waf-paranoia">{$_("waf.paranoiaLevel")}</label>
          <select
            id="waf-paranoia"
            bind:value={paranoiaLevel}
            class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-3 py-2 text-xs text-slate-900 dark:text-slate-100"
          >
            <option value={1}>1 - {$_("waf.pl1")}</option>
            <option value={2}>2 - {$_("waf.pl2")}</option>
            <option value={3}>3 - {$_("waf.pl3")}</option>
            <option value={4}>4 - {$_("waf.pl4")}</option>
          </select>
        </div>

        <div>
          <label class="block text-[11px] font-semibold text-slate-700 dark:text-slate-300 mb-1" for="waf-threshold">{$_("waf.anomalyThreshold")}</label>
          <input
            id="waf-threshold"
            type="number"
            min="1"
            max="100"
            bind:value={anomalyThreshold}
            class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-3 py-2 text-xs text-slate-900 dark:text-slate-100"
          />
        </div>

        <div>
          <label class="block text-[11px] font-semibold text-slate-700 dark:text-slate-300 mb-1" for="waf-body-limit">{$_("waf.maxBodyKB")}</label>
          <input
            id="waf-body-limit"
            type="number"
            min="64"
            max="16384"
            bind:value={maxBodyKB}
            class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-3 py-2 text-xs text-slate-900 dark:text-slate-100"
          />
        </div>

        <div class="flex items-center pt-4 sm:col-span-2">
          <label class="inline-flex items-center gap-2 cursor-pointer text-xs text-slate-700 dark:text-slate-300">
            <input type="checkbox" bind:checked={applyPreset} class="rounded border-slate-400 text-cyan-600 focus:ring-cyan-500" />
            <span>{$_("waf.applyPreset")}</span>
          </label>
        </div>
      </div>

      <div class="rounded-lg border border-cyan-500/30 bg-cyan-500/5 px-3 py-2 text-[11px] text-cyan-700 dark:text-cyan-300">
        {$_("waf.parquetNote")}
      </div>

      <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
        <div>
          <label class="block text-[11px] font-semibold text-slate-700 dark:text-slate-300 mb-1" for="waf-trusted-proxies">{$_("waf.trustedProxies")}</label>
          <textarea
            id="waf-trusted-proxies"
            rows="2"
            bind:value={trustedProxiesText}
            placeholder="127.0.0.1/32&#10;10.0.0.0/8"
            class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-3 py-2 text-xs font-mono text-slate-900 dark:text-slate-100"
          ></textarea>
        </div>

        <div>
          <label class="block text-[11px] font-semibold text-slate-700 dark:text-slate-300 mb-1" for="waf-allowed-ips">{$_("waf.allowedIPs")}</label>
          <textarea
            id="waf-allowed-ips"
            rows="2"
            bind:value={allowedIPsText}
            placeholder="192.168.1.0/24"
            class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-3 py-2 text-xs font-mono text-slate-900 dark:text-slate-100"
          ></textarea>
        </div>

        <div>
          <label class="block text-[11px] font-semibold text-slate-700 dark:text-slate-300 mb-1" for="waf-excluded-paths">{$_("waf.excludedPaths")}</label>
          <textarea
            id="waf-excluded-paths"
            rows="2"
            bind:value={excludedPathsText}
            placeholder="/api/custom/"
            class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-3 py-2 text-xs font-mono text-slate-900 dark:text-slate-100"
          ></textarea>
        </div>

        <div>
          <label class="block text-[11px] font-semibold text-slate-700 dark:text-slate-300 mb-1" for="waf-disabled-rules">{$_("waf.disabledRuleIDs")}</label>
          <textarea
            id="waf-disabled-rules"
            rows="2"
            bind:value={disabledRuleIDsText}
            placeholder="941100, 942100"
            class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-3 py-2 text-xs font-mono text-slate-900 dark:text-slate-100"
          ></textarea>
        </div>
      </div>

      <div class="flex items-center justify-between pt-2 border-t border-slate-200 dark:border-slate-800">
        <button
          type="button"
          onclick={handleResetStats}
          class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-3 py-2 text-xs font-medium text-slate-700 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800 cursor-pointer"
        >
          <RotateCcw class="h-3.5 w-3.5" />
          {$_("waf.btnResetStats")}
        </button>

        <button
          type="button"
          onclick={handleSave}
          disabled={saving}
          class="inline-flex items-center gap-1.5 rounded-xl bg-gradient-to-r from-cyan-600 to-cyan-500 px-4 py-2 text-xs font-semibold text-white shadow-md shadow-cyan-600/20 hover:from-cyan-500 hover:to-cyan-400 disabled:opacity-50 cursor-pointer"
        >
          <Save class="h-3.5 w-3.5" />
          {$_("waf.btnSave")}
        </button>
      </div>
    </div>

    <!-- Recent Events Table -->
    <div class="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/60 p-4 space-y-3">
      <div class="flex items-center justify-between">
        <h4 class="text-xs font-bold text-slate-800 dark:text-slate-200">{$_("waf.recentEvents")}</h4>
        <span class="text-[11px] text-slate-500 dark:text-slate-400">{events.length}</span>
      </div>

      {#if events.length === 0}
        <div class="text-center py-6 text-xs text-slate-500 dark:text-slate-400">{$_("waf.noEvents")}</div>
      {:else}
        <div class="overflow-x-auto max-h-64 overflow-y-auto">
          <table class="w-full text-left border-collapse text-[11px]">
            <thead class="sticky top-0 bg-slate-100 dark:bg-slate-900 text-slate-600 dark:text-slate-400">
              <tr>
                <th class="p-2 font-semibold">{$_("waf.colTime")}</th>
                <th class="p-2 font-semibold">{$_("waf.colAction")}</th>
                <th class="p-2 font-semibold">{$_("waf.colIP")}</th>
                <th class="p-2 font-semibold">{$_("waf.colRequest")}</th>
                <th class="p-2 font-semibold">{$_("waf.colRules")}</th>
                <th class="p-2 font-semibold">{$_("waf.colMessage")}</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-slate-200 dark:divide-slate-800">
              {#each events as ev}
                <tr class="hover:bg-slate-50 dark:hover:bg-slate-900/60">
                  <td class="p-2 font-mono whitespace-nowrap text-slate-500 dark:text-slate-400">{formatTime(ev.time)}</td>
                  <td class="p-2">
                    <span class="px-1.5 py-0.5 rounded font-semibold uppercase text-[10px] {ev.action === 'blocked' ? 'bg-rose-500/20 text-rose-600 dark:text-rose-400' : 'bg-amber-500/20 text-amber-600 dark:text-amber-400'}">
                      {ev.action}
                    </span>
                  </td>
                  <td class="p-2 font-mono text-slate-700 dark:text-slate-300">
                    <div>{ev.client_ip}</div>
                    {#if ev.src_loc}
                      <div class="text-[10px] font-sans text-slate-400 dark:text-slate-500">{ev.src_loc}</div>
                    {/if}
                  </td>
                  <td class="p-2 font-mono text-slate-800 dark:text-slate-200 max-w-[180px] truncate" title="{ev.method} {ev.uri}">
                    {ev.method} {ev.uri}
                  </td>
                  <td class="p-2">
                    <div class="flex flex-wrap gap-1">
                      {#each ev.rule_ids || [] as rid}
                        <button
                          type="button"
                          onclick={() => addDisabledRuleID(rid)}
                          title={$_("waf.clickToExclude")}
                          class="inline-flex items-center gap-0.5 px-1.5 py-0.5 rounded bg-slate-200 dark:bg-slate-800 hover:bg-cyan-500/20 text-slate-700 dark:text-slate-300 font-mono text-[10px] cursor-pointer"
                        >
                          <Plus class="h-2.5 w-2.5" />{rid}
                        </button>
                      {/each}
                    </div>
                  </td>
                  <td class="p-2 text-slate-600 dark:text-slate-400 max-w-[220px] truncate" title={ev.message}>{ev.message}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {/if}
    </div>
  {/if}
</div>
