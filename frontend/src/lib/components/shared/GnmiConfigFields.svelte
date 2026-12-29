<script lang="ts">
  import { Eye, EyeOff } from "@lucide/svelte";
  import { _ } from "svelte-i18n";

  let {
    gnmiPort = $bindable("57400"),
    gnmiEncoding = $bindable("json_ietf"),
    gnmiUser = $bindable(""),
    gnmiPassword = $bindable(""),
    idPrefix = "entity",
  }: {
    gnmiPort: string;
    gnmiEncoding: string;
    gnmiUser: string;
    gnmiPassword: string;
    idPrefix?: string;
  } = $props();

  let showGnmiPassword = $state(false);
</script>

<div class="grid grid-cols-1 sm:grid-cols-2 gap-3.5 pt-1">
  <div>
    <label for={`${idPrefix}-gnmi-port`} class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">
      {$_('node.gnmiPort')}
    </label>
    <input
      id={`${idPrefix}-gnmi-port`}
      type="text"
      bind:value={gnmiPort}
      placeholder="57400"
      class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs font-mono text-slate-800 dark:text-slate-200 focus:border-cyan-500 focus:outline-none transition-colors"
    />
  </div>

  <div>
    <label for={`${idPrefix}-gnmi-encoding`} class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">
      {$_('node.gnmiEncoding')}
    </label>
    <select
      id={`${idPrefix}-gnmi-encoding`}
      bind:value={gnmiEncoding}
      class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs text-slate-800 dark:text-slate-200 focus:border-cyan-500 focus:outline-none transition-colors"
    >
      <option value="json_ietf">JSON_IETF</option>
      <option value="json">JSON</option>
      <option value="proto">PROTO</option>
    </select>
  </div>

  <div>
    <label for={`${idPrefix}-gnmi-user`} class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">
      {$_('node.gnmiUser')}
    </label>
    <input
      id={`${idPrefix}-gnmi-user`}
      data-testid={`${idPrefix}-gnmi-user`}
      type="text"
      bind:value={gnmiUser}
      autocomplete="off"
      class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs text-slate-800 dark:text-slate-200 focus:border-cyan-500 focus:outline-none transition-colors"
    />
  </div>

  <div>
    <label for={`${idPrefix}-gnmi-password`} class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">
      {$_('node.gnmiPassword')}
    </label>
    <div class="relative">
      <input
        id={`${idPrefix}-gnmi-password`}
        data-testid={`${idPrefix}-gnmi-password`}
        type={showGnmiPassword ? "text" : "password"}
        bind:value={gnmiPassword}
        autocomplete="new-password"
        class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 pl-3.5 pr-10 py-2 text-xs text-slate-800 dark:text-slate-200 focus:border-cyan-500 focus:outline-none transition-colors"
      />
      <button
        type="button"
        onclick={() => (showGnmiPassword = !showGnmiPassword)}
        class="absolute right-2.5 top-1/2 -translate-y-1/2 p-1 text-slate-400 hover:text-slate-200 cursor-pointer"
      >
        {#if showGnmiPassword}
          <EyeOff class="w-3.5 h-3.5" />
        {:else}
          <Eye class="w-3.5 h-3.5" />
        {/if}
      </button>
    </div>
  </div>
</div>
