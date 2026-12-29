<script lang="ts">
  import { snmpModeList } from "../../common";
  import { Eye, EyeOff } from "@lucide/svelte";
  import { _ } from "svelte-i18n";

  let {
    snmpMode = $bindable("v2c"),
    community = $bindable("public"),
    snmpPort = $bindable(161),
    snmpUser = $bindable(""),
    snmpPassword = $bindable(""),
    idPrefix = "entity",
  }: {
    snmpMode: string;
    community: string;
    snmpPort: number;
    snmpUser: string;
    snmpPassword: string;
    idPrefix?: string;
  } = $props();

  let showSnmpPassword = $state(false);
  let isV3 = $derived(snmpMode.toLowerCase().startsWith("v3"));
</script>

<div class="space-y-3.5 pt-1">
  <div class="grid grid-cols-1 sm:grid-cols-3 gap-3.5">
    <div class="sm:col-span-2">
      <label for={`${idPrefix}-snmp-mode`} class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">
        {$_('node.snmpMode')}
      </label>
      <select
        id={`${idPrefix}-snmp-mode`}
        data-testid={`${idPrefix}-snmp-mode`}
        bind:value={snmpMode}
        class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs font-medium text-slate-800 dark:text-slate-200 focus:border-cyan-500 focus:outline-none transition-colors"
      >
        {#each snmpModeList as sm}
          <option value={sm.value}>{sm.name}</option>
        {/each}
      </select>
    </div>

    <div>
      <label for={`${idPrefix}-snmp-port`} class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">
        {$_('node.snmpPort')}
      </label>
      <input
        id={`${idPrefix}-snmp-port`}
        type="number"
        min={1}
        max={65535}
        bind:value={snmpPort}
        placeholder="161"
        class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs font-mono text-cyan-600 dark:text-cyan-400 focus:border-cyan-500 focus:outline-none transition-colors"
      />
    </div>
  </div>

  {#if isV3}
    <div class="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
      <div>
        <label for={`${idPrefix}-snmp-user`} class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">
          {$_('node.snmpUser')}
        </label>
        <input
          id={`${idPrefix}-snmp-user`}
          data-testid={`${idPrefix}-snmp-user`}
          type="text"
          bind:value={snmpUser}
          autocomplete="off"
          placeholder=""
          class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs font-medium text-slate-800 dark:text-slate-200 focus:border-cyan-500 focus:outline-none transition-colors"
        />
      </div>

      <div>
        <label for={`${idPrefix}-snmp-password`} class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">
          {$_('node.snmpPassword')}
        </label>
        <div class="relative">
          <input
            id={`${idPrefix}-snmp-password`}
            data-testid={`${idPrefix}-snmp-password`}
            type={showSnmpPassword ? "text" : "password"}
            bind:value={snmpPassword}
            autocomplete="new-password"
            placeholder=""
            class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 pl-3.5 pr-10 py-2 text-xs font-medium text-slate-800 dark:text-slate-200 focus:border-cyan-500 focus:outline-none transition-colors"
          />
          <button
            type="button"
            onclick={() => (showSnmpPassword = !showSnmpPassword)}
            class="absolute right-2.5 top-1/2 -translate-y-1/2 p-1 text-slate-400 hover:text-slate-200 cursor-pointer"
          >
            {#if showSnmpPassword}
              <EyeOff class="w-3.5 h-3.5" />
            {:else}
              <Eye class="w-3.5 h-3.5" />
            {/if}
          </button>
        </div>
      </div>
    </div>
  {:else}
    <div>
      <label for={`${idPrefix}-snmp-community`} class="block text-xs font-semibold text-slate-600 dark:text-slate-400 mb-1.5">
        {$_('node.community')}
      </label>
      <input
        id={`${idPrefix}-snmp-community`}
        data-testid={`${idPrefix}-snmp-community`}
        type="text"
        bind:value={community}
        placeholder="public"
        class="w-full rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs font-mono text-cyan-600 dark:text-cyan-400 focus:border-cyan-500 focus:outline-none transition-colors"
      />
    </div>
  {/if}
</div>
