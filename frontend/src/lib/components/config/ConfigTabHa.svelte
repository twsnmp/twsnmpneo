<script lang="ts">
  import { onMount } from "svelte";
  import { _ } from "svelte-i18n";
  import {
    fetchHAConfig,
    fetchHAStatus,
    saveHAConfig,
    generateHASecret,
    getHAPeerErrorKey,
    triggerHASwitchover,
    triggerHASync,
    type HAConfig,
    type HAStatus,
    type UserEnt,
  } from "../../api";
  import { showConfirm } from "../../stores/modalStore";
  import {
    Save,
    KeyRound,
    Copy,
    Check,
    Eye,
    EyeOff,
    RefreshCw,
    ArrowLeftRight,
    ShieldCheck,
    AlertTriangle,
    CheckCircle2,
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
  let switching = $state(false);
  let syncing = $state(false);
  let showSecret = $state(false);
  let copiedSecret = $state(false);
  let copiedHealth = $state(false);
  let msg = $state("");
  let errMsg = $state("");

  let status = $state<HAStatus | null>(null);
  let enable = $state(false);
  let nodeId = $state("");
  let priority = $state<"primary" | "secondary">("primary");
  let peerUrl = $state("");
  let secret = $state("");
  let hasSecret = $state(false);
  let allowedPeerIps = $state("");
  let witnessIps = $state("");
  let heartbeatSec = $state(5);
  let failThreshold = $state(3);
  let syncIntervalSec = $state(60);
  let syncParquet = $state(true);
  let standbyReceiver = $state<"silent_drop" | "close">("silent_drop");
  let insecureSkipVerify = $state(false);

  const isAdmin = $derived(currentUser?.role === "admin");

  export const loadHA = async () => {
    loading = true;
    errMsg = "";
    try {
      const st = await fetchHAStatus();
      status = st;
      if (currentUser?.role === "admin") {
        const cfg = await fetchHAConfig();
        enable = cfg.enable;
        nodeId = cfg.node_id || "";
        priority = cfg.priority === "secondary" ? "secondary" : "primary";
        peerUrl = cfg.peer_url || "";
        secret = "";
        hasSecret = !!cfg.has_secret;
        allowedPeerIps = cfg.allowed_peer_ips || "";
        witnessIps = cfg.witness_ips || "";
        heartbeatSec = cfg.heartbeat_sec || 5;
        failThreshold = cfg.fail_threshold || 3;
        syncIntervalSec = cfg.sync_interval_sec || 60;
        syncParquet = cfg.sync_parquet ?? true;
        standbyReceiver = cfg.standby_receiver === "close" ? "close" : "silent_drop";
        insecureSkipVerify = !!cfg.insecure_skip_verify;
      }
    } catch (e: any) {
      errMsg = e.message || $_("ha.loadError");
    } finally {
      loading = false;
    }
  };

  const handleGenerateSecret = async () => {
    errMsg = "";
    try {
      const generated = await generateHASecret();
      secret = generated;
      showSecret = true;
    } catch (e: any) {
      errMsg = e.message || $_("ha.saveError");
    }
  };

  const handleCopySecret = async () => {
    if (!secret) return;
    try {
      await navigator.clipboard.writeText(secret);
      copiedSecret = true;
      setTimeout(() => (copiedSecret = false), 2000);
    } catch {
      // ignore
    }
  };

  const healthCheckPath = "/api/health?ha=active";
  const handleCopyHealthUrl = async () => {
    try {
      const full =
        typeof window !== "undefined"
          ? `${window.location.origin}${healthCheckPath}`
          : healthCheckPath;
      await navigator.clipboard.writeText(full);
      copiedHealth = true;
      setTimeout(() => (copiedHealth = false), 2000);
    } catch {
      // ignore
    }
  };

  const handleSave = async () => {
    saving = true;
    msg = "";
    errMsg = "";
    try {
      const payload: HAConfig = {
        enable,
        node_id: nodeId.trim(),
        priority,
        peer_url: peerUrl.trim(),
        secret: secret.trim(),
        allowed_peer_ips: allowedPeerIps.trim(),
        witness_ips: witnessIps.trim(),
        heartbeat_sec: Number(heartbeatSec) || 5,
        fail_threshold: Number(failThreshold) || 3,
        sync_interval_sec: Number(syncIntervalSec) || 60,
        sync_parquet: syncParquet,
        standby_receiver: standbyReceiver,
        insecure_skip_verify: insecureSkipVerify,
      };
      const res = await saveHAConfig(payload);
      status = res.ha_status;
      hasSecret = !!res.config.has_secret;
      secret = "";
      msg = $_("ha.saved");
      setTimeout(() => (msg = ""), 4000);
      if (typeof window !== "undefined") {
        window.dispatchEvent(new CustomEvent("twsnmp:ha-updated"));
      }
      onSaved?.();
    } catch (e: any) {
      errMsg = e.message || $_("ha.saveError");
    } finally {
      saving = false;
    }
  };

  const handleSwitchover = async () => {
    const confirmed = await showConfirm({
      title: $_("ha.switchoverTitle"),
      message: $_("ha.switchoverConfirm"),
      confirmText: $_("ha.btnSwitchover"),
    });
    if (!confirmed) return;

    switching = true;
    msg = "";
    errMsg = "";
    try {
      await triggerHASwitchover();
      await loadHA();
      msg = $_("ha.switchoverSuccess");
      if (typeof window !== "undefined") {
        window.dispatchEvent(new CustomEvent("twsnmp:ha-updated"));
        window.dispatchEvent(new CustomEvent("twsnmp:reload-map"));
      }
    } catch (e: any) {
      errMsg = e.message || $_("ha.switchoverError");
    } finally {
      switching = false;
    }
  };

  const handleSyncNow = async () => {
    syncing = true;
    msg = "";
    errMsg = "";
    try {
      status = await triggerHASync();
      msg = $_("ha.syncSuccess");
      if (typeof window !== "undefined") {
        window.dispatchEvent(new CustomEvent("twsnmp:ha-updated"));
        window.dispatchEvent(new CustomEvent("twsnmp:reload-map"));
      }
    } catch (e: any) {
      errMsg = e.message || $_("ha.syncError");
    } finally {
      syncing = false;
    }
  };

  onMount(() => {
    void loadHA();
  });
</script>

<div class="space-y-5">
  {#if msg}
    <div class="flex items-center gap-2 rounded-xl border border-emerald-300 dark:border-emerald-800/60 bg-emerald-50 dark:bg-emerald-950/40 p-3 text-xs font-medium text-emerald-800 dark:text-emerald-300">
      <CheckCircle2 class="h-4 w-4 shrink-0 text-emerald-600 dark:text-emerald-400" />
      <span>{msg}</span>
    </div>
  {/if}

  {#if errMsg}
    <div class="flex items-center gap-2 rounded-xl border border-rose-300 dark:border-rose-800/60 bg-rose-50 dark:bg-rose-950/40 p-3 text-xs font-medium text-rose-800 dark:text-rose-300">
      <AlertTriangle class="h-4 w-4 shrink-0 text-rose-600 dark:text-rose-400" />
      <span>{errMsg}</span>
    </div>
  {/if}

  <!-- Live HA Status Summary Banner -->
  {#if status}
    <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-3 shadow-xs">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex items-center gap-2.5">
          <ShieldCheck class="h-4 w-4 text-cyan-600 dark:text-cyan-400" />
          <span class="text-xs font-bold text-slate-900 dark:text-slate-100">{$_("ha.liveStatus")}</span>

          {#if status.role === "active"}
            <span class="inline-flex items-center gap-1.5 rounded px-1.5 py-0.5 text-[9px] font-bold uppercase border leading-none bg-emerald-50 text-emerald-700 border-emerald-200 dark:bg-emerald-950/40 dark:text-emerald-300 dark:border-emerald-800/60">
              <span class="h-1.5 w-1.5 rounded-full bg-emerald-500 shrink-0"></span>
              ACTIVE
            </span>
          {:else if status.role === "standby"}
            <span class="inline-flex items-center gap-1.5 rounded px-1.5 py-0.5 text-[9px] font-bold uppercase border leading-none bg-amber-50 text-amber-700 border-amber-200 dark:bg-amber-950/40 dark:text-amber-300 dark:border-amber-800/60">
              <span class="h-1.5 w-1.5 rounded-full bg-amber-500 shrink-0"></span>
              STANDBY
            </span>
          {:else}
            <span class="inline-flex items-center gap-1.5 rounded px-1.5 py-0.5 text-[9px] font-bold uppercase border leading-none bg-slate-100 text-slate-600 border-slate-200 dark:bg-slate-800 dark:text-slate-400 dark:border-slate-700">
              <span class="h-1.5 w-1.5 rounded-full bg-slate-500 shrink-0"></span>
              OFF
            </span>
          {/if}

          {#if status.enable}
            <span class="text-[11px] font-mono text-slate-500 dark:text-slate-400">
              Epoch #{status.epoch} · {status.priority.toUpperCase()}
            </span>
          {/if}
        </div>

        <div class="flex items-center gap-2">
          <button
            type="button"
            onclick={loadHA}
            disabled={loading}
            class="flex items-center gap-1.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800 hover:bg-slate-100 dark:hover:bg-slate-700 px-2.5 py-1.5 text-xs font-semibold text-slate-700 dark:text-slate-200 transition-colors cursor-pointer disabled:opacity-40"
          >
            <RefreshCw class="h-3.5 w-3.5 {loading ? 'animate-spin' : ''}" />
            <span>{$_("ha.btnReload")}</span>
          </button>

          {#if isAdmin && status.enable && status.role === "standby"}
            <button
              type="button"
              onclick={handleSyncNow}
              disabled={syncing}
              class="flex items-center gap-1.5 rounded-lg border border-blue-300 dark:border-blue-800/60 bg-blue-50 dark:bg-blue-950/40 hover:bg-blue-100 dark:hover:bg-blue-900/40 px-2.5 py-1.5 text-xs font-semibold text-blue-800 dark:text-blue-300 transition-colors cursor-pointer disabled:opacity-40"
            >
              <RefreshCw class="h-3.5 w-3.5 {syncing ? 'animate-spin' : ''}" />
              <span>{$_("ha.btnSyncNow")}</span>
            </button>
          {/if}

          {#if isAdmin && status.enable}
            <button
              type="button"
              data-testid="ha-btn-switchover"
              onclick={handleSwitchover}
              disabled={switching}
              class="flex items-center gap-1.5 rounded-lg border border-indigo-300 dark:border-indigo-800/60 bg-indigo-50 dark:bg-indigo-950/40 hover:bg-indigo-100 dark:hover:bg-indigo-900/40 px-2.5 py-1.5 text-xs font-semibold text-indigo-800 dark:text-indigo-300 transition-colors cursor-pointer disabled:opacity-40"
            >
              <ArrowLeftRight class="h-3.5 w-3.5 {switching ? 'animate-spin' : ''}" />
              <span>{$_("ha.btnSwitchover")}</span>
            </button>
          {/if}
        </div>
      </div>

      {#if status.enable}
        <div class="grid grid-cols-1 md:grid-cols-3 gap-3 pt-2 border-t border-slate-200/80 dark:border-slate-800/60 text-[11px]">
          <div>
            <span class="text-slate-500 dark:text-slate-400">{$_("ha.peerStatus")}: </span>
            {#if status.peer_reachable}
              <span class="font-semibold text-emerald-700 dark:text-emerald-400">
                ONLINE ({(status.peer_role || "").toUpperCase()})
              </span>
            {:else}
              <span class="font-semibold text-amber-700 dark:text-amber-400">
                {$_("ha.peerUnreachable")}
              </span>
            {/if}
          </div>
          <div>
            <span class="text-slate-500 dark:text-slate-400">{$_("ha.lastSync")}: </span>
            <span class="font-mono text-slate-800 dark:text-slate-200">
              {status.last_sync_time ? `${status.sync_lag_sec}s ${$_("ha.ago")}` : "-"}
            </span>
          </div>
          <div class="truncate">
            <span class="text-slate-500 dark:text-slate-400">{$_("ha.nodeId")}: </span>
            <span class="font-mono text-slate-800 dark:text-slate-200">{status.node_id}</span>
          </div>
        </div>
        {#if status.last_peer_error}
          {@const peerErrKey = getHAPeerErrorKey(status.last_peer_error)}
          <div class="flex items-start gap-2 rounded-lg border border-rose-300 dark:border-rose-800/60 bg-rose-50 dark:bg-rose-950/40 px-3 py-2 text-[11px] text-rose-700 dark:text-rose-300">
            <AlertTriangle class="h-3.5 w-3.5 shrink-0 mt-0.5 text-rose-600 dark:text-rose-400" />
            <div class="min-w-0 break-all">
              <span class="font-semibold">{$_("ha.peerError")}: </span>
              <span>{peerErrKey ? $_(peerErrKey) : status.last_peer_error}</span>
              {#if peerErrKey}
                <span class="ml-1 font-mono text-[10px] opacity-80">({status.last_peer_error})</span>
              {/if}
            </div>
          </div>
        {/if}
        {#if status.last_sync_error}
          <div class="text-[11px] text-rose-600 dark:text-rose-400 font-mono break-all">
            {$_("ha.syncError")}: {status.last_sync_error}
          </div>
        {/if}
      {/if}
    </div>
  {/if}

  {#if !isAdmin}
    <div class="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 text-xs text-slate-600 dark:text-slate-400">
      {$_("ha.adminOnlyHint")}
    </div>
  {:else}
    <!-- HA Configuration Form -->
    <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-4 shadow-xs">
      <div class="flex items-center justify-between border-b border-slate-200 dark:border-slate-800 pb-3">
        <div>
          <h3 class="text-xs font-bold text-slate-900 dark:text-slate-100">{$_("ha.title")}</h3>
          <p class="text-[11px] text-slate-500 dark:text-slate-400 mt-0.5">{$_("ha.desc")}</p>
        </div>
        <label class="flex items-center gap-2 cursor-pointer select-none">
          <input
            type="checkbox"
            data-testid="ha-enable-checkbox"
            bind:checked={enable}
            class="h-4 w-4 rounded border-slate-300 dark:border-slate-700 text-cyan-600 focus:ring-cyan-500"
          />
          <span class="text-xs font-bold text-slate-800 dark:text-slate-200">{$_("ha.enable")}</span>
        </label>
      </div>

      <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
        <!-- Priority -->
        <div class="space-y-1">
          <label for="ha-priority" class="block text-xs font-semibold text-slate-700 dark:text-slate-300">
            {$_("ha.priority")}
          </label>
          <select
            id="ha-priority"
            bind:value={priority}
            class="w-full rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 px-3 py-2 text-xs text-slate-900 dark:text-slate-100 focus:border-cyan-500 focus:outline-none"
          >
            <option value="primary">{$_("ha.priorityPrimary")}</option>
            <option value="secondary">{$_("ha.prioritySecondary")}</option>
          </select>
        </div>

        <!-- Node ID -->
        <div class="space-y-1">
          <label for="ha-node-id" class="block text-xs font-semibold text-slate-700 dark:text-slate-300">
            {$_("ha.nodeId")}
          </label>
          <input
            id="ha-node-id"
            type="text"
            bind:value={nodeId}
            placeholder="twsnmp-node-1"
            class="w-full rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 px-3 py-2 text-xs font-mono text-slate-900 dark:text-slate-100 focus:border-cyan-500 focus:outline-none"
          />
        </div>

        <!-- Peer URL -->
        <div class="space-y-1 md:col-span-2">
          <label for="ha-peer-url" class="block text-xs font-semibold text-slate-700 dark:text-slate-300">
            {$_("ha.peerUrl")}
          </label>
          <div class="flex flex-wrap items-center gap-3">
            <input
              id="ha-peer-url"
              type="text"
              bind:value={peerUrl}
              placeholder="https://192.168.1.102:8080"
              class="flex-1 min-w-[240px] rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 px-3 py-2 text-xs font-mono text-slate-900 dark:text-slate-100 focus:border-cyan-500 focus:outline-none"
            />
            <label class="flex items-center gap-1.5 cursor-pointer text-xs text-slate-600 dark:text-slate-400">
              <input
                type="checkbox"
                bind:checked={insecureSkipVerify}
                class="h-3.5 w-3.5 rounded border-slate-300 dark:border-slate-700 text-cyan-600"
              />
              <span>{$_("ha.insecureSkipVerify")}</span>
            </label>
          </div>
        </div>

        <!-- Shared Secret (HMAC-SHA256) -->
        <div class="space-y-1 md:col-span-2">
          <label for="ha-secret" class="block text-xs font-semibold text-slate-700 dark:text-slate-300">
            {$_("ha.secret")}
          </label>
          <div class="flex flex-wrap items-center gap-2">
            <div class="relative flex-1 min-w-[240px]">
              <input
                id="ha-secret"
                type={showSecret ? "text" : "password"}
                bind:value={secret}
                placeholder={hasSecret ? $_("ha.secretSavedPlaceholder") : $_("ha.secretPlaceholder")}
                class="w-full rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 pl-3 pr-9 py-2 text-xs font-mono text-slate-900 dark:text-slate-100 focus:border-cyan-500 focus:outline-none"
              />
              <button
                type="button"
                onclick={() => (showSecret = !showSecret)}
                class="absolute right-2.5 top-1/2 -translate-y-1/2 text-slate-400 hover:text-slate-600 dark:hover:text-slate-200 cursor-pointer"
                title="Toggle visibility"
              >
                {#if showSecret}
                  <EyeOff class="h-3.5 w-3.5" />
                {:else}
                  <Eye class="h-3.5 w-3.5" />
                {/if}
              </button>
            </div>
            <button
              type="button"
              onclick={handleGenerateSecret}
              class="flex items-center gap-1.5 rounded-xl border border-blue-300 dark:border-blue-800/60 bg-blue-50 dark:bg-blue-950/40 hover:bg-blue-100 dark:hover:bg-blue-900/40 px-3 py-2 text-xs font-semibold text-blue-800 dark:text-blue-300 transition-colors cursor-pointer"
            >
              <KeyRound class="h-3.5 w-3.5" />
              <span>{$_("ha.btnGenerateSecret")}</span>
            </button>
            <button
              type="button"
              onclick={handleCopySecret}
              disabled={!secret}
              class="flex items-center gap-1.5 rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800 hover:bg-slate-100 dark:hover:bg-slate-700 px-3 py-2 text-xs font-semibold text-slate-700 dark:text-slate-200 transition-colors cursor-pointer disabled:opacity-40"
            >
              {#if copiedSecret}
                <Check class="h-3.5 w-3.5 text-emerald-500" />
              {:else}
                <Copy class="h-3.5 w-3.5" />
              {/if}
              <span>{$_("ha.btnCopy")}</span>
            </button>
          </div>
          <p class="text-[11px] text-slate-500 dark:text-slate-400">{$_("ha.secretHint")}</p>
        </div>

        <!-- Allowed Peer IPs -->
        <div class="space-y-1">
          <label for="ha-allowed-ips" class="block text-xs font-semibold text-slate-700 dark:text-slate-300">
            {$_("ha.allowedPeerIps")}
          </label>
          <input
            id="ha-allowed-ips"
            type="text"
            bind:value={allowedPeerIps}
            placeholder="192.168.1.102, 10.0.0.0/24"
            class="w-full rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 px-3 py-2 text-xs font-mono text-slate-900 dark:text-slate-100 focus:border-cyan-500 focus:outline-none"
          />
          <p class="text-[10px] text-slate-500 dark:text-slate-400">{$_("ha.allowedPeerIpsHint")}</p>
        </div>

        <!-- Witness IPs -->
        <div class="space-y-1">
          <label for="ha-witness-ips" class="block text-xs font-semibold text-slate-700 dark:text-slate-300">
            {$_("ha.witnessIps")}
          </label>
          <input
            id="ha-witness-ips"
            type="text"
            bind:value={witnessIps}
            placeholder="192.168.1.1, 8.8.8.8:53"
            class="w-full rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 px-3 py-2 text-xs font-mono text-slate-900 dark:text-slate-100 focus:border-cyan-500 focus:outline-none"
          />
          <p class="text-[10px] text-slate-500 dark:text-slate-400">{$_("ha.witnessIpsHint")}</p>
        </div>

        <!-- Timers -->
        <div class="grid grid-cols-3 gap-3 md:col-span-2">
          <div class="space-y-1">
            <label for="ha-hb-sec" class="block text-xs font-semibold text-slate-700 dark:text-slate-300">
              {$_("ha.heartbeatSec")}
            </label>
            <input
              id="ha-hb-sec"
              type="number"
              min="1"
              max="300"
              bind:value={heartbeatSec}
              class="w-full rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 px-3 py-2 text-xs font-mono text-slate-900 dark:text-slate-100 focus:border-cyan-500 focus:outline-none"
            />
          </div>
          <div class="space-y-1">
            <label for="ha-fail-th" class="block text-xs font-semibold text-slate-700 dark:text-slate-300">
              {$_("ha.failThreshold")}
            </label>
            <input
              id="ha-fail-th"
              type="number"
              min="1"
              max="60"
              bind:value={failThreshold}
              class="w-full rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 px-3 py-2 text-xs font-mono text-slate-900 dark:text-slate-100 focus:border-cyan-500 focus:outline-none"
            />
          </div>
          <div class="space-y-1">
            <label for="ha-sync-sec" class="block text-xs font-semibold text-slate-700 dark:text-slate-300">
              {$_("ha.syncIntervalSec")}
            </label>
            <input
              id="ha-sync-sec"
              type="number"
              min="5"
              max="86400"
              bind:value={syncIntervalSec}
              class="w-full rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 px-3 py-2 text-xs font-mono text-slate-900 dark:text-slate-100 focus:border-cyan-500 focus:outline-none"
            />
          </div>
        </div>

        <!-- Standby Receiver & Parquet Sync -->
        <div class="space-y-1">
          <label for="ha-standby-recv" class="block text-xs font-semibold text-slate-700 dark:text-slate-300">
            {$_("ha.standbyReceiver")}
          </label>
          <select
            id="ha-standby-recv"
            bind:value={standbyReceiver}
            class="w-full rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 px-3 py-2 text-xs text-slate-900 dark:text-slate-100 focus:border-cyan-500 focus:outline-none"
          >
            <option value="silent_drop">{$_("ha.standbyReceiverSilentDrop")}</option>
            <option value="close">{$_("ha.standbyReceiverClose")}</option>
          </select>
        </div>

        <div class="flex items-center pt-5">
          <label class="flex items-center gap-2 cursor-pointer select-none">
            <input
              type="checkbox"
              bind:checked={syncParquet}
              class="h-4 w-4 rounded border-slate-300 dark:border-slate-700 text-cyan-600 focus:ring-cyan-500"
            />
            <span class="text-xs font-medium text-slate-800 dark:text-slate-200">{$_("ha.syncParquet")}</span>
          </label>
        </div>
      </div>

      <!-- External LB / Keepalived Health Check Info -->
      <div class="rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950/60 p-3.5 space-y-1.5">
        <div class="flex items-center justify-between gap-2">
          <span class="text-xs font-bold text-slate-800 dark:text-slate-200">{$_("ha.healthEndpointTitle")}</span>
          <button
            type="button"
            onclick={handleCopyHealthUrl}
            class="flex items-center gap-1 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800 hover:bg-slate-100 dark:hover:bg-slate-700 px-2 py-1 text-[11px] font-semibold text-slate-700 dark:text-slate-200 cursor-pointer"
          >
            {#if copiedHealth}
              <Check class="h-3 w-3 text-emerald-500" />
            {:else}
              <Copy class="h-3 w-3" />
            {/if}
            <span>{$_("ha.btnCopy")}</span>
          </button>
        </div>
        <code class="block text-[11px] font-mono text-cyan-700 dark:text-cyan-300">GET {healthCheckPath}</code>
        <p class="text-[11px] text-slate-500 dark:text-slate-400">{$_("ha.healthEndpointDesc")}</p>
      </div>

      <div class="flex justify-end pt-2">
        <button
          type="button"
          data-testid="ha-save-btn"
          onclick={handleSave}
          disabled={saving}
          class="flex items-center gap-2 rounded-xl border border-blue-300 dark:border-blue-800/60 bg-blue-50 dark:bg-blue-950/40 hover:bg-blue-100 dark:hover:bg-blue-900/40 px-4 py-2 text-xs font-bold text-blue-800 dark:text-blue-300 transition-colors cursor-pointer disabled:opacity-40"
        >
          <Save class="h-4 w-4" />
          <span>{$_("ha.btnSave")}</span>
        </button>
      </div>
    </div>
  {/if}
</div>
