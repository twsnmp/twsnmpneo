<script lang="ts">
  import type { Snippet } from "svelte";
  import { BarChart3, Download, X } from "@lucide/svelte";
  import { _ } from "svelte-i18n";

  export interface ReportTabDef {
    id: string;
    label: string;
    icon?: any;
    isAi?: boolean;
  }

  let {
    show = $bindable(false),
    title,
    subtitle,
    tabs,
    activeTab,
    onTabChange,
    onExportCsv,
    children,
  }: {
    show: boolean;
    title: string;
    subtitle: string;
    tabs: ReportTabDef[];
    activeTab: string;
    onTabChange: (id: string) => void;
    onExportCsv?: () => void;
    children: Snippet;
  } = $props();
</script>

{#if show}
  <div class="fixed inset-0 z-50 flex items-center justify-center bg-black/80 backdrop-blur-sm p-4 animate-in fade-in duration-150">
    <div class="flex h-[90vh] w-[95vw] max-w-7xl flex-col rounded-3xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 shadow-2xl overflow-hidden text-slate-800 dark:text-slate-100">
      <!-- Header -->
      <div class="flex items-center justify-between border-b border-slate-200 dark:border-slate-800 px-6 py-4 bg-slate-50 dark:bg-slate-950/70 shrink-0">
        <div class="flex items-center gap-3">
          <div class="rounded-xl bg-cyan-500/10 p-2 text-cyan-500 dark:text-cyan-400 border border-cyan-500/20">
            <BarChart3 class="h-5 w-5" />
          </div>
          <div>
            <h2 class="text-base font-bold text-slate-900 dark:text-slate-100">{title}</h2>
            <p class="text-[11px] text-slate-500 dark:text-slate-400">{subtitle}</p>
          </div>
        </div>

        <div class="flex items-center gap-2.5">
          {#if onExportCsv}
            <button
              type="button"
              onclick={onExportCsv}
              class="flex items-center gap-1.5 rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800 hover:bg-slate-100 dark:hover:bg-slate-700 px-3.5 py-1.5 text-xs font-semibold text-slate-700 dark:text-slate-200 transition-colors cursor-pointer"
            >
              <Download class="h-3.5 w-3.5 text-emerald-600 dark:text-emerald-400" />
              <span>{$_('logReport.btnExportCsv')}</span>
            </button>
          {/if}
          <button
            type="button"
            onclick={() => (show = false)}
            class="rounded-xl p-1.5 text-slate-400 hover:bg-slate-100 dark:hover:bg-slate-800 hover:text-slate-600 dark:hover:text-white transition-colors cursor-pointer"
          >
            <X class="h-5 w-5" />
          </button>
        </div>
      </div>

      <!-- Tab Navigation -->
      <div class="flex items-center gap-1 overflow-x-auto border-b border-slate-200 dark:border-slate-800 bg-slate-100/60 dark:bg-slate-950/40 px-6 pt-2 shrink-0">
        {#each tabs as tab}
          {@const IconComp = tab.icon}
          <button
            type="button"
            onclick={() => onTabChange(tab.id)}
            class="flex items-center gap-1.5 whitespace-nowrap border-b-2 px-3.5 py-2.5 text-xs font-semibold transition-all cursor-pointer {activeTab === tab.id
              ? 'border-cyan-500 text-cyan-600 dark:text-cyan-400 font-bold'
              : 'border-transparent text-slate-500 hover:text-slate-800 dark:text-slate-400 dark:hover:text-slate-200'}"
          >
            {#if IconComp}
              <IconComp class="h-4 w-4 {tab.isAi ? 'text-cyan-500 dark:text-cyan-400' : ''}" />
            {/if}
            <span>{tab.label}</span>
          </button>
        {/each}
      </div>

      <!-- Body -->
      <div class="flex-1 overflow-y-auto p-6 min-h-0 bg-slate-50/60 dark:bg-slate-900/60">
        {@render children()}
      </div>
    </div>
  </div>
{/if}
