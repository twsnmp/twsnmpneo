<script lang="ts">
  import { copyTextToClipboard } from "../../common";
  import { Check, Copy, Languages, Sparkles } from "@lucide/svelte";
  import { _, locale } from "svelte-i18n";
  import { askAI } from "../../api";
  import AIMarkdown from "../common/AIMarkdown.svelte";
  import AnimatedCatLogo from "../common/AnimatedCatLogo.svelte";

  let {
    buildPrompt,
  }: {
    buildPrompt: (lang: "ja" | "en") => { prompt: string; system: string };
  } = $props();

  const isJaLocale = $derived($locale?.startsWith("ja") ?? true);
  let aiLanguage = $state<"ja" | "en">("ja");
  let aiSummary = $state("");
  let aiLoading = $state(false);
  let copied = $state(false);

  $effect(() => {
    aiLanguage = isJaLocale ? "ja" : "en";
  });

  const runAIReport = async () => {
    aiLoading = true;
    aiSummary = "";
    try {
      const { prompt, system } = buildPrompt(aiLanguage);
      aiSummary = await askAI(prompt, system);
    } catch (e: any) {
      aiSummary = $_('logReport.aiError', { values: { error: e?.message || String(e) } });
    } finally {
      aiLoading = false;
    }
  };

  const handleCopy = async () => {
    if (!aiSummary) return;
    const ok = await copyTextToClipboard(aiSummary);
    if (ok) {
      copied = true;
      setTimeout(() => (copied = false), 2000);
    }
  };
</script>

<div class="space-y-4">
  <div class="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-cyan-500/20 bg-cyan-500/5 p-4">
    <div class="flex flex-wrap items-center gap-4">
      <div class="flex items-center gap-2.5 text-xs text-cyan-600 dark:text-cyan-400 font-semibold">
        <Sparkles class="h-4 w-4" />
        <span>{$_('logReport.aiSectionTitle')}</span>
      </div>

      {#if isJaLocale}
        <div class="flex items-center gap-2 text-xs">
          <span class="flex items-center gap-1 font-semibold text-slate-600 dark:text-slate-300">
            <Languages class="h-3.5 w-3.5 text-cyan-500" />
            <span>{$_('logReport.aiQueryLanguage') || '回答言語'}:</span>
          </span>
          <div class="inline-flex rounded-lg border border-slate-300 dark:border-slate-700 p-0.5 bg-white dark:bg-slate-800 shadow-xs">
            <button
              type="button"
              disabled={aiLoading}
              onclick={() => (aiLanguage = "ja")}
              class="px-2.5 py-1 text-xs font-medium rounded-md transition-colors cursor-pointer {aiLanguage === 'ja' ? 'bg-cyan-600 text-white shadow-xs font-semibold' : 'text-slate-600 dark:text-slate-300'}"
            >
              {$_('logReport.aiLangJa') || '日本語'}
            </button>
            <button
              type="button"
              disabled={aiLoading}
              onclick={() => (aiLanguage = "en")}
              class="px-2.5 py-1 text-xs font-medium rounded-md transition-colors cursor-pointer {aiLanguage === 'en' ? 'bg-cyan-600 text-white shadow-xs font-semibold' : 'text-slate-600 dark:text-slate-300'}"
            >
              {$_('logReport.aiLangEn') || 'English'}
            </button>
          </div>
        </div>
      {/if}
    </div>

    <div class="flex items-center gap-2">
      {#if aiSummary && !aiLoading}
        <button
          type="button"
          onclick={handleCopy}
          class="flex items-center gap-1.5 rounded-xl border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800 hover:bg-slate-100 dark:hover:bg-slate-700 px-3.5 py-1.5 text-xs font-semibold text-slate-700 dark:text-slate-200 transition-colors cursor-pointer"
        >
          {#if copied}
            <Check class="h-4 w-4 text-emerald-500" />
            <span class="text-emerald-500 font-medium">{$_('common.copied')}</span>
          {:else}
            <Copy class="h-4 w-4" />
            <span>{$_('common.copy')}</span>
          {/if}
        </button>
      {/if}

      <button
        type="button"
        onclick={runAIReport}
        disabled={aiLoading}
        class="flex items-center gap-1.5 rounded-xl bg-gradient-to-r from-cyan-600 to-teal-600 hover:from-cyan-500 hover:to-teal-500 disabled:opacity-50 text-white px-4 py-2 text-xs font-bold transition-all shadow-md shadow-cyan-600/20 cursor-pointer"
      >
        <Sparkles class="h-3.5 w-3.5" />
        <span>{aiSummary ? ($_('logReport.btnReanalyze') || '再分析') : ($_('logReport.aiStartReport') || 'AIレポート生成を実行')}</span>
      </button>
    </div>
  </div>

  <div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950/90 p-6 text-sm leading-relaxed text-slate-800 dark:text-slate-200 shadow-sm">
    {#if aiLoading}
      <div class="flex flex-col items-center justify-center py-16 space-y-4">
        <AnimatedCatLogo mode="loading" size="lg" />
        <p class="text-sm font-bold text-cyan-600 dark:text-cyan-400 animate-pulse">
          {$_('logReport.aiAnalyzing')}
        </p>
      </div>
    {:else if aiSummary}
      <AIMarkdown content={aiSummary} />
    {:else}
      <div class="py-12 text-center text-slate-400">
        <div class="p-3 rounded-2xl bg-cyan-50 dark:bg-cyan-950/40 text-cyan-500 border border-cyan-200 dark:border-cyan-800/50 inline-flex mb-3">
          <Sparkles class="h-8 w-8" />
        </div>
        <p class="text-sm">{$_('logReport.aiPlaceholder')}</p>
      </div>
    {/if}
  </div>
</div>
