<script lang="ts">
  import type { CredentialEnt } from "../../api";
  import { Eye, EyeOff, KeyRound, UserCheck } from "@lucide/svelte";
  import { _ } from "svelte-i18n";

  let {
    sshAuthMode = $bindable<"custom" | "profile">("custom"),
    sshUser = $bindable(""),
    sshPassword = $bindable(""),
    credentialId = $bindable(""),
    publicKey = $bindable(""),
    credentialsList = [],
    idPrefix = "entity",
  }: {
    sshAuthMode: "custom" | "profile";
    sshUser: string;
    sshPassword: string;
    credentialId: string;
    publicKey: string;
    credentialsList: CredentialEnt[];
    idPrefix?: string;
  } = $props();

  let showSshPassword = $state(false);
  let selectedProfile = $derived(
    credentialsList.find((c) => c.id === credentialId) || null
  );
</script>

<div class="space-y-4 pt-1">
  <!-- Auth mode switcher -->
  <div>
    <span class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">
      {$_('node.sshAuthMode')}
    </span>
    <div class="grid grid-cols-2 gap-2 p-1 rounded-xl bg-slate-100 dark:bg-slate-950 border border-slate-200 dark:border-slate-800">
      <button
        type="button"
        data-testid={`${idPrefix}-ssh-mode-custom`}
        onclick={() => (sshAuthMode = "custom")}
        class="px-3 py-1.5 rounded-lg text-xs font-semibold transition-all cursor-pointer {sshAuthMode === 'custom'
          ? 'bg-white dark:bg-slate-800 text-cyan-600 dark:text-cyan-400 shadow-sm border border-cyan-500/30'
          : 'text-slate-500 dark:text-slate-400 hover:text-slate-700 dark:hover:text-slate-200'}"
      >
        {$_('node.sshAuthCustom')}
      </button>
      <button
        type="button"
        data-testid={`${idPrefix}-ssh-mode-profile`}
        onclick={() => (sshAuthMode = "profile")}
        class="px-3 py-1.5 rounded-lg text-xs font-semibold transition-all cursor-pointer {sshAuthMode === 'profile'
          ? 'bg-white dark:bg-slate-800 text-cyan-600 dark:text-cyan-400 shadow-sm border border-cyan-500/30'
          : 'text-slate-500 dark:text-slate-400 hover:text-slate-700 dark:hover:text-slate-200'}"
      >
        {$_('node.sshAuthProfile')}
      </button>
    </div>
  </div>

  {#if sshAuthMode === "profile"}
    <div class="space-y-2.5">
      <div>
        <label for={`${idPrefix}-ssh-cred`} class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">
          {$_('sshops.credProfile')}
        </label>
        <select
          id={`${idPrefix}-ssh-cred`}
          data-testid={`${idPrefix}-ssh-cred`}
          bind:value={credentialId}
          class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs text-slate-800 dark:text-slate-200 focus:border-cyan-500 focus:outline-none transition-colors"
        >
          <option value="">-</option>
          {#each credentialsList as c}
            <option value={c.id}>{c.name} ({c.ssh_user || c.type})</option>
          {/each}
        </select>
      </div>

      {#if selectedProfile}
        <div class="flex flex-wrap items-center gap-2 rounded-xl border border-slate-200 dark:border-slate-800/80 bg-slate-50 dark:bg-slate-950/60 px-3 py-2 text-[11px] text-slate-600 dark:text-slate-300">
          <span class="inline-flex items-center gap-1 font-medium">
            <UserCheck class="w-3.5 h-3.5 text-cyan-500" />
            {selectedProfile.ssh_user || $_('node.sshProfileNoUser')}
          </span>
          {#if selectedProfile.has_password}
            <span class="px-1.5 py-0.5 rounded bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border border-emerald-500/20 text-[10px] font-semibold">
              {$_('node.sshProfilePasswordSet')}
            </span>
          {/if}
          {#if selectedProfile.use_system_key}
            <span class="inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-cyan-500/10 text-cyan-600 dark:text-cyan-400 border border-cyan-500/20 text-[10px] font-semibold">
              <KeyRound class="w-3 h-3" />
              {$_('node.sshProfileUseKey')}
            </span>
          {/if}
        </div>
      {/if}

      <p class="text-[11px] text-slate-400">
        {$_('node.sshProfileHint')}
      </p>
    </div>
  {:else}
    <div class="space-y-2.5">
      <div class="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
        <div>
          <label for={`${idPrefix}-ssh-user`} class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">
            {$_('node.sshUser')}
          </label>
          <input
            id={`${idPrefix}-ssh-user`}
            data-testid={`${idPrefix}-ssh-user`}
            type="text"
            bind:value={sshUser}
            autocomplete="off"
            placeholder=""
            class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs font-medium text-slate-800 dark:text-slate-200 focus:border-cyan-500 focus:outline-none transition-colors"
          />
        </div>

        <div>
          <label for={`${idPrefix}-ssh-password`} class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">
            {$_('node.sshPassword')}
          </label>
          <div class="relative">
            <input
              id={`${idPrefix}-ssh-password`}
              data-testid={`${idPrefix}-ssh-password`}
              type={showSshPassword ? "text" : "password"}
              bind:value={sshPassword}
              autocomplete="new-password"
              placeholder=""
              class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 pl-3.5 pr-10 py-2 text-xs font-medium text-slate-800 dark:text-slate-200 focus:border-cyan-500 focus:outline-none transition-colors"
            />
            <button
              type="button"
              onclick={() => (showSshPassword = !showSshPassword)}
              class="absolute right-2.5 top-1/2 -translate-y-1/2 p-1 text-slate-400 hover:text-slate-200 cursor-pointer"
            >
              {#if showSshPassword}
                <EyeOff class="w-3.5 h-3.5" />
              {:else}
                <Eye class="w-3.5 h-3.5" />
              {/if}
            </button>
          </div>
        </div>
      </div>

      <p class="text-[11px] text-slate-400">
        {$_('node.sshCustomHint')}
      </p>
    </div>
  {/if}

  <div>
    <label for={`${idPrefix}-ssh-key`} class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">
      {$_('node.publicKey')}
    </label>
    <input
      id={`${idPrefix}-ssh-key`}
      type="text"
      bind:value={publicKey}
      placeholder=""
      class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs font-mono text-slate-800 dark:text-slate-200 focus:border-cyan-500 focus:outline-none transition-colors"
    />
  </div>
</div>
