<script lang="ts">
  import { Globe, Plus, Trash2, ExternalLink } from "@lucide/svelte";
  import { _ } from "svelte-i18n";

  let {
    urlList = $bindable<string[]>([""]),
    idPrefix = "entity",
  }: {
    urlList: string[];
    idPrefix?: string;
  } = $props();

  const addUrl = () => {
    urlList = [...urlList, ""];
  };

  const removeUrl = (index: number) => {
    urlList = urlList.filter((_, i) => i !== index);
    if (urlList.length === 0) {
      urlList = [""];
    }
  };

  const openUrl = (targetUrl: string) => {
    if (!targetUrl) return;
    const trimmed = targetUrl.trim();
    if (!trimmed) return;
    const fullUrl =
      trimmed.startsWith("http://") || trimmed.startsWith("https://")
        ? trimmed
        : "http://" + trimmed;
    window.open(fullUrl, "_blank", "noopener,noreferrer");
  };
</script>

<div class="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/80 p-5 shadow-sm dark:shadow-lg space-y-3">
  <div class="flex items-center justify-between border-b border-slate-200 dark:border-slate-800 pb-2.5">
    <h3 class="text-xs font-bold text-slate-900 dark:text-slate-100 flex items-center gap-2">
      <Globe class="w-4 h-4 text-cyan-500 dark:text-cyan-400" />
      {$_('node.urlList')}
    </h3>
    <button
      type="button"
      onclick={addUrl}
      class="flex items-center gap-1 px-2.5 py-1 text-[11px] font-semibold text-cyan-600 dark:text-cyan-400 hover:text-cyan-500 bg-cyan-500/10 hover:bg-cyan-500/20 rounded-lg transition-colors cursor-pointer"
    >
      <Plus class="w-3.5 h-3.5" />
      {$_('node.addUrl')}
    </button>
  </div>

  <div class="space-y-2">
    {#each urlList as u, idx}
      <div class="flex items-center gap-2">
        <input
          id={`${idPrefix}-url-${idx}`}
          type="text"
          bind:value={urlList[idx]}
          placeholder="http://example.com"
          class="flex-1 min-w-0 rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 px-3.5 py-2 text-xs font-mono text-slate-800 dark:text-slate-200 focus:border-cyan-500 focus:outline-none transition-colors"
        />
        <button
          type="button"
          disabled={!u.trim()}
          onclick={() => openUrl(u)}
          title={$_('node.openUrl')}
          class="p-2 rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 text-slate-500 hover:text-cyan-500 hover:border-cyan-500 disabled:opacity-40 disabled:cursor-not-allowed transition-colors shrink-0 cursor-pointer"
        >
          <ExternalLink class="w-3.5 h-3.5" />
        </button>
        <button
          type="button"
          onclick={() => removeUrl(idx)}
          title={$_('node.removeUrl')}
          class="p-2 rounded-xl border border-slate-300 dark:border-slate-800 bg-slate-50 dark:bg-slate-950 text-slate-400 hover:text-rose-500 hover:border-rose-500/40 transition-colors shrink-0 cursor-pointer"
        >
          <Trash2 class="w-3.5 h-3.5" />
        </button>
      </div>
    {/each}
  </div>
</div>
