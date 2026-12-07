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
    fetchAllowedSSHCommands,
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
  let allowedCommands = $state<string[]>([]);
  let command = $state("");
  let sshPort = $state(22);
  let execResults = $state<SSHExecResult[]>([]);

  // Backups state
  let backups = $state<ConfigBackupEnt[]>([]);
  let selectedBackup = $state<ConfigBackupEnt | null>(null);

  const loadData = async () => {
    try {
      const [bkps, allowResp] = await Promise.all([
        fetchConfigBackups().catch(() => [] as ConfigBackupEnt[]),
        fetchAllowedSSHCommands().catch(() => ({ builtin: [], custom: [], commands: [], file_path: "" })),
      ]);
      backups = bkps;
      allowedCommands = allowResp.commands || [];
      if (!command && allowedCommands.length > 0) {
        command = allowedCommands[0];
      }
    } catch {}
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
                  <div class="flex-1 min-w-[220px] space-y-1">
                    <label for="ssh-allowed-cmd" class="block text-[11px] font-semibold text-slate-600 dark:text-slate-400">
                      {$_("sshops.allowedCmdLabel")}
                    </label>
                    <select
                      id="ssh-allowed-cmd"
                      bind:value={command}
                      class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-3 py-2 text-xs font-mono"
                    >
                      {#each allowedCommands as cmd}
                        <option value={cmd}>{cmd}</option>
                      {/each}
                    </select>
                  </div>
                  <div class="space-y-1">
                    <label for="ssh-batch-port" class="block text-[11px] font-semibold text-slate-600 dark:text-slate-400">Port</label>
                    <input id="ssh-batch-port" type="number" bind:value={sshPort} min="1" max="65535" class="w-20 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-2.5 py-2 text-xs font-mono" />
                  </div>
                </div>
                <p class="text-[11px] text-slate-500 dark:text-slate-400">{$_("sshops.allowlistNote")}</p>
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
        {/if}
      </div>
    </div>
  </div>
{/if}
