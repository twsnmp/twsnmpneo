<script lang="ts">
  import {
    X,
    Terminal,
    KeyRound,
    History,
    Play,
    Save,
    Trash2,
    Plus,
    RefreshCw,
    CheckCircle2,
    AlertTriangle,
    Copy,
    Check,
  } from "@lucide/svelte";
  import { _ } from "svelte-i18n";
  import {
    type NodeEnt,
    type CredentialEnt,
    type SSHExecResult,
    type ConfigBackupEnt,
    fetchCredentials,
    saveCredential,
    deleteCredential,
    execSSHBatch,
    backupSSHConfigs,
    fetchConfigBackups,
    deleteConfigBackup,
    fetchSystemSSHPublicKey,
    regenerateSystemSSHPublicKey,
  } from "../api";

  let {
    show = $bindable(false),
    nodes = [],
  }: {
    show: boolean;
    nodes: NodeEnt[];
  } = $props();

  let activeTab = $state<"exec" | "backups">("exec");
  let busy = $state(false);
  let errorMsg = $state("");
  let noticeMsg = $state("");

  // Batch Exec state
  let selectedNodeIDs = $state<string[]>([]);
  let command = $state("show running-config");
  let sshPort = $state(22);
  let execResults = $state<SSHExecResult[]>([]);

  // Backups state
  let backups = $state<ConfigBackupEnt[]>([]);
  let selectedBackup = $state<ConfigBackupEnt | null>(null);

  // Credentials state
  let credentials = $state<CredentialEnt[]>([]);
  let credName = $state("");
  let credUser = $state("");
  let credPass = $state("");
  let credUseSystemKey = $state(true);
  let credDesc = $state("");
  let systemPublicKey = $state("");
  let keyCopied = $state(false);

  const presets = [
    { label: "Cisco IOS: show running-config", cmd: "show running-config" },
    { label: "Cisco IOS: show version", cmd: "show version" },
    { label: "Yamaha: show config", cmd: "show config" },
    { label: "OpenWrt: uci export", cmd: "uci export" },
    { label: "Linux: uname -a && df -h", cmd: "uname -a && df -h" },
  ];

  const loadData = async () => {
    try {
      const [creds, bkps, pubKey] = await Promise.all([
        fetchCredentials().catch(() => [] as CredentialEnt[]),
        fetchConfigBackups().catch(() => [] as ConfigBackupEnt[]),
        fetchSystemSSHPublicKey().catch(() => ""),
      ]);
      credentials = creds;
      backups = bkps;
      systemPublicKey = pubKey;
    } catch {}
  };

  const handleCopyPubKey = async () => {
    if (!systemPublicKey) return;
    try {
      await navigator.clipboard.writeText(systemPublicKey);
      keyCopied = true;
      setTimeout(() => (keyCopied = false), 2000);
    } catch {}
  };

  const handleRegenerateKey = async () => {
    busy = true;
    errorMsg = "";
    noticeMsg = "";
    try {
      systemPublicKey = await regenerateSystemSSHPublicKey();
      noticeMsg = $_("sshops.keyRegenerated");
    } catch (e: any) {
      errorMsg = e?.message || String(e);
    } finally {
      busy = false;
    }
  };

  $effect(() => {
    if (show) {
      loadData();
    }
  });

  const toggleNode = (id: string) => {
    if (selectedNodeIDs.includes(id)) {
      selectedNodeIDs = selectedNodeIDs.filter((x) => x !== id);
    } else {
      selectedNodeIDs = [...selectedNodeIDs, id];
    }
  };

  const toggleAllNodes = () => {
    if (selectedNodeIDs.length === nodes.length) {
      selectedNodeIDs = [];
    } else {
      selectedNodeIDs = nodes.map((n) => n.id || n.ID || "").filter(Boolean);
    }
  };

  const handleExec = async () => {
    if (selectedNodeIDs.length === 0 || !command.trim()) return;
    busy = true;
    errorMsg = "";
    noticeMsg = "";
    try {
      const res = await execSSHBatch({
        node_ids: selectedNodeIDs,
        command: command.trim(),
        port: sshPort,
      });
      execResults = res.results || [];
      noticeMsg = `${res.ok}/${res.total} succeeded`;
    } catch (e: any) {
      errorMsg = e?.message || String(e);
    } finally {
      busy = false;
    }
  };

  const handleBackup = async () => {
    if (selectedNodeIDs.length === 0) return;
    busy = true;
    errorMsg = "";
    noticeMsg = "";
    try {
      const res = await backupSSHConfigs({
        node_ids: selectedNodeIDs,
        command: command.trim() || "show running-config",
        port: sshPort,
      });
      execResults = res.exec_results || [];
      await loadData();
      activeTab = "backups";
      noticeMsg = `${res.backups?.length || 0} backup(s) saved`;
    } catch (e: any) {
      errorMsg = e?.message || String(e);
    } finally {
      busy = false;
    }
  };

  const handleSaveCred = async () => {
    if (!credName.trim()) return;
    busy = true;
    errorMsg = "";
    try {
      await saveCredential({
        name: credName.trim(),
        type: "ssh",
        ssh_user: credUser.trim(),
        password: credPass,
        use_system_key: credUseSystemKey,
        description: credDesc.trim(),
      });
      credName = "";
      credUser = "";
      credPass = "";
      credUseSystemKey = true;
      credDesc = "";
      await loadData();
    } catch (e: any) {
      errorMsg = e?.message || String(e);
    } finally {
      busy = false;
    }
  };

  const handleDeleteCred = async (id: string) => {
    busy = true;
    try {
      await deleteCredential(id);
      await loadData();
    } catch (e: any) {
      errorMsg = e?.message || String(e);
    } finally {
      busy = false;
    }
  };

  const handleDeleteBackup = async (id: string) => {
    busy = true;
    try {
      await deleteConfigBackup(id);
      if (selectedBackup?.id === id) selectedBackup = null;
      await loadData();
    } catch (e: any) {
      errorMsg = e?.message || String(e);
    } finally {
      busy = false;
    }
  };
</script>

{#if show}
  <div
    role="dialog"
    aria-modal="true"
    tabindex="-1"
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/60 backdrop-blur-sm p-4"
    onkeydown={(e) => e.key === "Escape" && (show = false)}
  >
    <div class="w-full max-w-5xl h-[88vh] rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 shadow-2xl overflow-hidden flex flex-col text-slate-800 dark:text-slate-100">
      <!-- Header -->
      <div class="flex items-center justify-between border-b border-slate-200 dark:border-slate-800 px-5 py-3.5 bg-slate-50 dark:bg-slate-950/60">
        <div class="flex items-center gap-2.5">
          <Terminal class="h-5 w-5 text-cyan-500" />
          <h2 class="text-sm font-bold">{$_("sshops.title")}</h2>
        </div>
        <div class="flex items-center gap-2">
          <button
            type="button"
            onclick={() => (activeTab = "exec")}
            class="inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-semibold cursor-pointer {activeTab === 'exec' ? 'bg-cyan-600 text-white' : 'bg-slate-200 dark:bg-slate-800 text-slate-700 dark:text-slate-300'}"
          >
            <Terminal class="h-3.5 w-3.5" />
            <span>{$_("sshops.tabExec")}</span>
          </button>
          <button
            type="button"
            onclick={() => (activeTab = "backups")}
            class="inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-semibold cursor-pointer {activeTab === 'backups' ? 'bg-cyan-600 text-white' : 'bg-slate-200 dark:bg-slate-800 text-slate-700 dark:text-slate-300'}"
          >
            <History class="h-3.5 w-3.5" />
            <span>{$_("sshops.tabBackups")} ({backups.length})</span>
          </button>
          <button
            type="button"
            onclick={() => (show = false)}
            class="ml-2 rounded-lg p-1.5 text-slate-500 hover:bg-slate-200 dark:hover:bg-slate-800 cursor-pointer"
          >
            <X class="h-4 w-4" />
          </button>
        </div>
      </div>

      <!-- Body -->
      <div class="flex-1 min-h-0 overflow-y-auto p-5 space-y-4">
        {#if errorMsg}
          <div class="rounded-xl border border-rose-300 dark:border-rose-800/60 bg-rose-50 dark:bg-rose-950/40 px-3.5 py-2 text-xs text-rose-700 dark:text-rose-300">
            {errorMsg}
          </div>
        {/if}
        {#if noticeMsg}
          <div class="rounded-xl border border-emerald-300 dark:border-emerald-800/60 bg-emerald-50 dark:bg-emerald-950/40 px-3.5 py-2 text-xs text-emerald-700 dark:text-emerald-300">
            {noticeMsg}
          </div>
        {/if}

        {#if activeTab === "exec"}
          <div class="grid gap-4 lg:grid-cols-3">
            <!-- Target Nodes -->
            <div class="rounded-xl border border-slate-200 dark:border-slate-800 p-3 space-y-2 flex flex-col max-h-96">
              <div class="flex items-center justify-between border-b border-slate-200 dark:border-slate-800 pb-2">
                <span class="text-xs font-bold">{$_("sshops.targetNodes")} ({selectedNodeIDs.length}/{nodes.length})</span>
                <button type="button" onclick={toggleAllNodes} class="text-[11px] font-semibold text-cyan-600 dark:text-cyan-400 cursor-pointer">
                  {$_("sshops.toggleAll")}
                </button>
              </div>
              <div class="flex-1 overflow-y-auto space-y-1">
                {#each nodes as n}
                  {@const nid = n.id || n.ID || ""}
                  <label class="flex items-center gap-2 rounded-lg px-2 py-1 text-xs hover:bg-slate-100 dark:hover:bg-slate-800/60 cursor-pointer">
                    <input type="checkbox" checked={selectedNodeIDs.includes(nid)} onchange={() => toggleNode(nid)} />
                    <span class="truncate font-medium">{n.name || n.Name}</span>
                    <span class="ml-auto font-mono text-[10px] text-slate-500">{n.ip || n.IP}</span>
                  </label>
                {/each}
              </div>
            </div>

            <!-- Command & Results -->
            <div class="lg:col-span-2 space-y-3">
              <div class="rounded-xl border border-slate-200 dark:border-slate-800 p-3.5 space-y-3 bg-slate-50 dark:bg-slate-950/40">
                <div class="flex flex-wrap items-center gap-2">
                  <select
                    onchange={(e) => {
                      const val = (e.target as HTMLSelectElement).value;
                      if (val) command = val;
                    }}
                    class="rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-2.5 py-1.5 text-xs"
                  >
                    <option value="">{$_("sshops.selectPreset")}</option>
                    {#each presets as p}
                      <option value={p.cmd}>{p.label}</option>
                    {/each}
                  </select>
                  <div class="flex items-center gap-1.5 ml-auto">
                    <span class="text-xs text-slate-500">Port:</span>
                    <input type="number" bind:value={sshPort} min="1" max="65535" class="w-20 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-2 py-1 text-xs font-mono" />
                  </div>
                </div>
                <textarea
                  bind:value={command}
                  rows="2"
                  placeholder="show running-config"
                  class="w-full rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-3 py-2 text-xs font-mono focus:outline-none focus:ring-2 focus:ring-cyan-500/40"
                ></textarea>
                <div class="flex flex-wrap gap-2">
                  <button
                    type="button"
                    onclick={handleExec}
                    disabled={busy || selectedNodeIDs.length === 0 || !command.trim()}
                    class="inline-flex items-center gap-1.5 rounded-xl border border-blue-300 dark:border-blue-800/60 bg-blue-50 dark:bg-blue-950/40 px-4 py-2 text-xs font-bold text-blue-800 dark:text-blue-300 hover:bg-blue-100 cursor-pointer disabled:opacity-40"
                  >
                    <Play class="h-3.5 w-3.5" />
                    <span>{$_("sshops.runBatch")}</span>
                  </button>
                  <button
                    type="button"
                    onclick={handleBackup}
                    disabled={busy || selectedNodeIDs.length === 0}
                    class="inline-flex items-center gap-1.5 rounded-xl border border-emerald-300 dark:border-emerald-800/60 bg-emerald-50 dark:bg-emerald-950/40 px-4 py-2 text-xs font-bold text-emerald-800 dark:text-emerald-300 hover:bg-emerald-100 cursor-pointer disabled:opacity-40"
                  >
                    <Save class="h-3.5 w-3.5" />
                    <span>{$_("sshops.saveBackup")}</span>
                  </button>
                </div>
              </div>

              {#if execResults.length > 0}
                <div class="space-y-2">
                  {#each execResults as r}
                    <div class="rounded-xl border border-slate-200 dark:border-slate-800 p-3 space-y-1.5">
                      <div class="flex items-center justify-between text-xs">
                        <div class="flex items-center gap-2 font-bold">
                          {#if r.ok}
                            <CheckCircle2 class="h-4 w-4 text-emerald-500" />
                          {:else}
                            <AlertTriangle class="h-4 w-4 text-rose-500" />
                          {/if}
                          <span>{r.node_name} ({r.ip})</span>
                        </div>
                        <span class="font-mono text-[11px] text-slate-500">exit={r.exit_code} / {r.rtt_ms}ms</span>
                      </div>
                      <pre class="max-h-40 overflow-auto rounded-lg bg-slate-950 text-slate-100 p-2.5 text-[11px] font-mono whitespace-pre-wrap">{r.output || r.error || "(no output)"}</pre>
                    </div>
                  {/each}
                </div>
              {/if}
            </div>
          </div>
        {:else if activeTab === "backups"}
          <div class="flex justify-end">
            <button type="button" onclick={loadData} class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 dark:border-slate-700 px-3 py-1.5 text-xs font-semibold cursor-pointer">
              <RefreshCw class="h-3.5 w-3.5" />
              <span>{$_("common.reload")}</span>
            </button>
          </div>
          {#if backups.length === 0}
            <p class="text-xs text-slate-500 italic">{$_("sshops.noBackups")}</p>
          {:else}
            <div class="grid gap-4 lg:grid-cols-2">
              <div class="overflow-x-auto rounded-xl border border-slate-200 dark:border-slate-800 max-h-96 overflow-y-auto">
                <table class="w-full text-left text-xs">
                  <thead class="bg-slate-100 dark:bg-slate-800/80 sticky top-0">
                    <tr>
                      <th class="px-3 py-2 font-semibold">{$_("sshops.node")}</th>
                      <th class="px-3 py-2 font-semibold">{$_("sshops.time")}</th>
                      <th class="px-3 py-2 font-semibold">{$_("sshops.drift")}</th>
                      <th class="px-3 py-2 font-semibold text-right">{$_("common.actions")}</th>
                    </tr>
                  </thead>
                  <tbody class="divide-y divide-slate-200/80 dark:divide-slate-800/40">
                    {#each backups as b}
                      <tr onclick={() => (selectedBackup = b)} class="cursor-pointer {selectedBackup?.id === b.id ? 'bg-cyan-50 dark:bg-cyan-950/40' : 'hover:bg-slate-50 dark:hover:bg-slate-800/40'}">
                        <td class="px-3 py-2 font-semibold">{b.node_name}</td>
                        <td class="px-3 py-2 font-mono text-[11px]">{new Date(Math.floor(b.created_at / 1_000_000)).toLocaleString()}</td>
                        <td class="px-3 py-2">
                          {#if b.changed}
                            <span class="rounded px-1.5 py-0.5 text-[10px] font-bold bg-amber-100 text-amber-800 dark:bg-amber-950/60 dark:text-amber-300">CHANGED</span>
                          {:else}
                            <span class="rounded px-1.5 py-0.5 text-[10px] font-bold bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300">SAME</span>
                          {/if}
                        </td>
                        <td class="px-3 py-2 text-right">
                          <button type="button" onclick={(e) => { e.stopPropagation(); handleDeleteBackup(b.id); }} class="rounded p-1 text-rose-600 hover:bg-rose-100 dark:hover:bg-rose-950/40 cursor-pointer">
                            <Trash2 class="h-3.5 w-3.5" />
                          </button>
                        </td>
                      </tr>
                    {/each}
                  </tbody>
                </table>
              </div>
              <div class="rounded-xl border border-slate-200 dark:border-slate-800 p-3 space-y-2">
                {#if selectedBackup}
                  <div class="text-xs font-bold">{selectedBackup.node_name} — {selectedBackup.command}</div>
                  {#if selectedBackup.diff_text}
                    <div class="text-[11px] font-bold text-amber-600 dark:text-amber-400">Diff vs Previous:</div>
                    <pre class="max-h-36 overflow-auto rounded-lg bg-slate-950 text-amber-200 p-2.5 text-[11px] font-mono whitespace-pre-wrap">{selectedBackup.diff_text}</pre>
                  {/if}
                  <div class="text-[11px] font-bold text-slate-500">Captured Config:</div>
                  <pre class="max-h-48 overflow-auto rounded-lg bg-slate-950 text-slate-100 p-2.5 text-[11px] font-mono whitespace-pre-wrap">{selectedBackup.content}</pre>
                {:else}
                  <p class="text-xs text-slate-500 italic">{$_("sshops.selectBackupHint")}</p>
                {/if}
              </div>
            </div>
          {/if}
        {:else}
          <!-- System Auto-generated SSH Public Key -->
          <div class="rounded-xl border border-cyan-200 dark:border-cyan-800/60 bg-cyan-50/60 dark:bg-cyan-950/30 p-3.5 space-y-2">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div class="flex items-center gap-2 text-xs font-bold text-cyan-900 dark:text-cyan-200">
                <KeyRound class="h-4 w-4 text-cyan-600 dark:text-cyan-400" />
                <span>{$_("sshops.systemPubKeyTitle")}</span>
              </div>
              <div class="flex items-center gap-1.5">
                <button
                  type="button"
                  onclick={handleCopyPubKey}
                  disabled={!systemPublicKey}
                  class="inline-flex items-center gap-1 rounded-lg border border-cyan-300 dark:border-cyan-700 bg-white dark:bg-slate-900 px-2.5 py-1 text-[11px] font-semibold text-cyan-800 dark:text-cyan-300 hover:bg-cyan-100 dark:hover:bg-cyan-900/40 cursor-pointer"
                >
                  {#if keyCopied}
                    <Check class="h-3 w-3 text-emerald-500" />
                    <span>{$_("sshops.copied")}</span>
                  {:else}
                    <Copy class="h-3 w-3" />
                    <span>{$_("sshops.copyPubKey")}</span>
                  {/if}
                </button>
                <button
                  type="button"
                  onclick={handleRegenerateKey}
                  disabled={busy}
                  class="inline-flex items-center gap-1 rounded-lg border border-amber-300 dark:border-amber-700 bg-amber-50 dark:bg-amber-950/40 px-2.5 py-1 text-[11px] font-semibold text-amber-800 dark:text-amber-300 hover:bg-amber-100 cursor-pointer"
                >
                  <RefreshCw class="h-3 w-3" />
                  <span>{$_("sshops.regenKey")}</span>
                </button>
              </div>
            </div>
            <p class="text-[11px] text-slate-600 dark:text-slate-400">{$_("sshops.systemPubKeyDesc")}</p>
            <pre class="overflow-x-auto rounded-lg bg-slate-950 text-emerald-300 p-2 text-[11px] font-mono select-all">{systemPublicKey || "..."}</pre>
          </div>

          <!-- Credentials Tab -->
          <div class="grid gap-2 sm:grid-cols-5 items-end rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950/50 p-3">
            <div class="space-y-1">
              <label for="cred-name" class="block text-[11px] font-semibold">{$_("sshops.credName")}</label>
              <input id="cred-name" type="text" bind:value={credName} placeholder="Cisco-NetOps" class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-2.5 py-1.5 text-xs" />
            </div>
            <div class="space-y-1">
              <label for="cred-user" class="block text-[11px] font-semibold">{$_("sshops.credUser")}</label>
              <input id="cred-user" type="text" bind:value={credUser} placeholder="netops" class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-2.5 py-1.5 text-xs" />
            </div>
            <div class="space-y-1">
              <label for="cred-pass" class="block text-[11px] font-semibold">{$_("sshops.credPass")}</label>
              <input id="cred-pass" type="password" bind:value={credPass} class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-2.5 py-1.5 text-xs" />
            </div>
            <label class="flex items-center gap-2 text-xs font-medium py-1.5 cursor-pointer">
              <input type="checkbox" bind:checked={credUseSystemKey} />
              <span>{$_("sshops.useSystemKey")}</span>
            </label>
            <button
              type="button"
              onclick={handleSaveCred}
              disabled={busy || !credName.trim()}
              class="inline-flex items-center justify-center gap-1.5 rounded-lg border border-emerald-300 dark:border-emerald-800/60 bg-emerald-50 dark:bg-emerald-950/40 px-3 py-1.5 text-xs font-bold text-emerald-800 dark:text-emerald-300 hover:bg-emerald-100 cursor-pointer disabled:opacity-40"
            >
              <Plus class="h-3.5 w-3.5" />
              <span>{$_("sshops.addCred")}</span>
            </button>
          </div>

          {#if credentials.length > 0}
            <div class="overflow-x-auto rounded-xl border border-slate-200 dark:border-slate-800">
              <table class="w-full text-left text-xs">
                <thead class="bg-slate-100 dark:bg-slate-800/80">
                  <tr>
                    <th class="px-3 py-2 font-semibold">{$_("sshops.credName")}</th>
                    <th class="px-3 py-2 font-semibold">{$_("sshops.credUser")}</th>
                    <th class="px-3 py-2 font-semibold">Auth</th>
                    <th class="px-3 py-2 font-semibold text-right">{$_("common.actions")}</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-slate-200/80 dark:divide-slate-800/40">
                  {#each credentials as c}
                    <tr>
                      <td class="px-3 py-2 font-semibold">{c.name}</td>
                      <td class="px-3 py-2 font-mono">{c.ssh_user || "-"}</td>
                      <td class="px-3 py-2 text-[11px]">
                        {c.use_system_key ? "SystemKey " : ""}{c.has_password ? "Password" : ""}
                      </td>
                      <td class="px-3 py-2 text-right">
                        <button type="button" onclick={() => handleDeleteCred(c.id)} class="rounded p-1 text-rose-600 hover:bg-rose-100 dark:hover:bg-rose-950/40 cursor-pointer">
                          <Trash2 class="h-3.5 w-3.5" />
                        </button>
                      </td>
                    </tr>
                  {/each}
                </tbody>
              </table>
            </div>
          {/if}
        {/if}
      </div>
    </div>
  </div>
{/if}
