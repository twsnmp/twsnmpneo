<script lang="ts">
  import { copyTextToClipboard } from "../../common";
  import { onMount } from "svelte";
  import { KeyRound, Copy, Check, RefreshCw, Plus, Trash2 } from "@lucide/svelte";
  import { _ } from "svelte-i18n";
  import {
    type CredentialEnt,
    type AllowedSSHCommandsResp,
    fetchCredentials,
    saveCredential,
    deleteCredential,
    fetchSystemSSHPublicKey,
    regenerateSystemSSHPublicKey,
    fetchAllowedSSHCommands,
  } from "../../api";

  let {
    onError,
  }: {
    onError?: (msg: string) => void;
  } = $props();

  let credentials = $state<CredentialEnt[]>([]);
  let credName = $state("");
  let credUser = $state("");
  let credPass = $state("");
  let credUseSystemKey = $state(true);
  let systemPublicKey = $state("");
  let keyCopied = $state(false);
  let busy = $state(false);
  let noticeMsg = $state("");
  let allowedInfo = $state<AllowedSSHCommandsResp>({ builtin: [], custom: [], commands: [], file_path: "" });

  export const loadSSH = async () => {
    try {
      const [creds, pubKey, allowResp] = await Promise.all([
        fetchCredentials().catch(() => [] as CredentialEnt[]),
        fetchSystemSSHPublicKey().catch(() => ""),
        fetchAllowedSSHCommands().catch(() => ({ builtin: [], custom: [], commands: [], file_path: "" })),
      ]);
      credentials = creds;
      systemPublicKey = pubKey;
      allowedInfo = allowResp;
    } catch (e: any) {
      onError?.(e?.message || String(e));
    }
  };

  onMount(() => {
    loadSSH();
  });

  const handleCopyPubKey = async () => {
    if (!systemPublicKey) return;
    const ok = await copyTextToClipboard(systemPublicKey);
    if (ok) {
      keyCopied = true;
      setTimeout(() => (keyCopied = false), 2000);
    }
  };

  const handleRegenerateKey = async () => {
    busy = true;
    noticeMsg = "";
    try {
      systemPublicKey = await regenerateSystemSSHPublicKey();
      noticeMsg = $_("sshops.keyRegenerated");
    } catch (e: any) {
      onError?.(e?.message || String(e));
    } finally {
      busy = false;
    }
  };

  const handleSaveCred = async () => {
    if (!credName.trim()) return;
    busy = true;
    noticeMsg = "";
    try {
      await saveCredential({
        name: credName.trim(),
        type: "ssh",
        ssh_user: credUser.trim(),
        password: credPass,
        use_system_key: credUseSystemKey,
      });
      credName = "";
      credUser = "";
      credPass = "";
      credUseSystemKey = true;
      await loadSSH();
      noticeMsg = $_("sshops.credSaved");
    } catch (e: any) {
      onError?.(e?.message || String(e));
    } finally {
      busy = false;
    }
  };

  const handleDeleteCred = async (id: string) => {
    busy = true;
    try {
      await deleteCredential(id);
      await loadSSH();
    } catch (e: any) {
      onError?.(e?.message || String(e));
    } finally {
      busy = false;
    }
  };
</script>

<div class="space-y-5">
  {#if noticeMsg}
    <div class="rounded-xl border border-emerald-300 dark:border-emerald-800/60 bg-emerald-50 dark:bg-emerald-950/40 px-3.5 py-2 text-xs text-emerald-700 dark:text-emerald-300">
      {noticeMsg}
    </div>
  {/if}

  <!-- System Auto-generated SSH Public Key -->
  <div class="rounded-2xl border border-cyan-200 dark:border-cyan-800/60 bg-white dark:bg-slate-900/80 p-5 shadow-sm space-y-3">
    <div class="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 dark:border-slate-800 pb-3">
      <h3 class="text-sm font-bold text-slate-900 dark:text-slate-100 flex items-center gap-2">
        <KeyRound class="h-4 w-4 text-cyan-500" />
        <span>{$_("sshops.systemPubKeyTitle")}</span>
      </h3>
      <div class="flex items-center gap-2">
        <button
          type="button"
          onclick={handleCopyPubKey}
          disabled={!systemPublicKey}
          class="inline-flex items-center gap-1 rounded-lg border border-cyan-300 dark:border-cyan-700 bg-cyan-50 dark:bg-cyan-950/40 px-2.5 py-1.5 text-xs font-semibold text-cyan-800 dark:text-cyan-300 hover:bg-cyan-100 dark:hover:bg-cyan-900/40 cursor-pointer"
        >
          {#if keyCopied}
            <Check class="h-3.5 w-3.5 text-emerald-500" />
            <span>{$_("sshops.copied")}</span>
          {:else}
            <Copy class="h-3.5 w-3.5" />
            <span>{$_("sshops.copyPubKey")}</span>
          {/if}
        </button>
        <button
          type="button"
          onclick={handleRegenerateKey}
          disabled={busy}
          class="inline-flex items-center gap-1 rounded-lg border border-amber-300 dark:border-amber-700 bg-amber-50 dark:bg-amber-950/40 px-2.5 py-1.5 text-xs font-semibold text-amber-800 dark:text-amber-300 hover:bg-amber-100 cursor-pointer"
        >
          <RefreshCw class="h-3.5 w-3.5" />
          <span>{$_("sshops.regenKey")}</span>
        </button>
      </div>
    </div>
    <p class="text-[11px] text-slate-600 dark:text-slate-400 leading-relaxed">
      {$_("sshops.systemPubKeyDesc")}
    </p>
    <pre class="overflow-x-auto rounded-xl bg-slate-950 text-emerald-300 p-3 text-xs font-mono select-all">{systemPublicKey || "..."}</pre>
  </div>

  <!-- Shared Credential Profiles -->
  <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/80 p-5 shadow-sm space-y-4">
    <div class="flex items-center justify-between border-b border-slate-200 dark:border-slate-800 pb-3">
      <h3 class="text-sm font-bold text-slate-900 dark:text-slate-100 flex items-center gap-2">
        <KeyRound class="h-4 w-4 text-emerald-500" />
        <span>{$_("sshops.tabCredentials")} ({credentials.length})</span>
      </h3>
    </div>

    <div class="grid gap-3 sm:grid-cols-5 items-end rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950/50 p-3.5">
      <div class="space-y-1">
        <label for="cfg-cred-name" class="block text-[11px] font-semibold text-slate-600 dark:text-slate-400">{$_("sshops.credName")}</label>
        <input id="cfg-cred-name" type="text" bind:value={credName} placeholder="Cisco-NetOps" class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-2.5 py-1.5 text-xs text-slate-900 dark:text-slate-100" />
      </div>
      <div class="space-y-1">
        <label for="cfg-cred-user" class="block text-[11px] font-semibold text-slate-600 dark:text-slate-400">{$_("sshops.credUser")}</label>
        <input id="cfg-cred-user" type="text" bind:value={credUser} placeholder="netops" class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-2.5 py-1.5 text-xs text-slate-900 dark:text-slate-100" />
      </div>
      <div class="space-y-1">
        <label for="cfg-cred-pass" class="block text-[11px] font-semibold text-slate-600 dark:text-slate-400">{$_("sshops.credPass")}</label>
        <input id="cfg-cred-pass" type="password" bind:value={credPass} class="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-2.5 py-1.5 text-xs text-slate-900 dark:text-slate-100" />
      </div>
      <label class="flex items-center gap-2 text-xs font-medium py-1.5 text-slate-700 dark:text-slate-300 cursor-pointer">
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
          <thead class="bg-slate-100 dark:bg-slate-800/80 text-slate-600 dark:text-slate-300">
            <tr>
              <th class="px-3 py-2 font-semibold">{$_("sshops.credName")}</th>
              <th class="px-3 py-2 font-semibold">{$_("sshops.credUser")}</th>
              <th class="px-3 py-2 font-semibold">Auth</th>
              <th class="px-3 py-2 font-semibold text-right">{$_("common.actions")}</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-200/80 dark:divide-slate-800/40">
            {#each credentials as c}
              <tr class="hover:bg-slate-50 dark:hover:bg-slate-800/40">
                <td class="px-3 py-2 font-semibold text-slate-800 dark:text-slate-200">{c.name}</td>
                <td class="px-3 py-2 font-mono text-slate-700 dark:text-slate-300">{c.ssh_user || "-"}</td>
                <td class="px-3 py-2 text-[11px] text-slate-600 dark:text-slate-400">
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
    {:else}
      <p class="text-xs text-slate-500 dark:text-slate-400 italic">{$_("sshops.noCreds")}</p>
    {/if}
  </div>

  <!-- Read-only Allowed SSH Commands List -->
  <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/80 p-5 shadow-sm space-y-3">
    <div class="flex items-center justify-between border-b border-slate-200 dark:border-slate-800 pb-3">
      <h3 class="text-sm font-bold text-slate-900 dark:text-slate-100">
        {$_("sshops.allowedListTitle")} ({allowedInfo.commands.length})
      </h3>
      <span class="rounded px-2 py-0.5 text-[10px] font-bold uppercase bg-slate-100 dark:bg-slate-800 text-slate-600 dark:text-slate-300 border border-slate-200 dark:border-slate-700">
        {$_("sshops.readOnlyBadge")}
      </span>
    </div>
    <p class="text-[11px] text-slate-600 dark:text-slate-400 leading-relaxed">
      {$_("sshops.allowedListDesc")}
    </p>
    {#if allowedInfo.file_path}
      <div class="rounded-lg bg-slate-100 dark:bg-slate-950 px-3 py-1.5 text-[11px] font-mono text-slate-700 dark:text-slate-300 border border-slate-200 dark:border-slate-800">
        {allowedInfo.file_path}
      </div>
    {/if}
    <div class="flex flex-wrap gap-1.5 max-h-40 overflow-y-auto pt-1">
      {#each allowedInfo.builtin as cmd}
        <span class="rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-2 py-1 text-[11px] font-mono text-slate-700 dark:text-slate-300">
          {cmd}
        </span>
      {/each}
      {#each allowedInfo.custom as cmd}
        <span class="rounded-lg border border-emerald-300 dark:border-emerald-800/60 bg-emerald-50 dark:bg-emerald-950/40 px-2 py-1 text-[11px] font-mono text-emerald-800 dark:text-emerald-300">
          {cmd}
        </span>
      {/each}
    </div>
  </div>
</div>
