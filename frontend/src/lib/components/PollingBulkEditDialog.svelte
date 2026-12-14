<script lang="ts">
  import { untrack } from "svelte";
  import { _ } from "svelte-i18n";
  import { bulkUpdatePollings, type BulkUpdatePollingsReq } from "../api";
  import { X, Save, RotateCw, SlidersHorizontal } from "@lucide/svelte";

  let {
    show = $bindable(false),
    selectedIds = [],
    onSave = () => {},
  } = $props<{
    show: boolean;
    selectedIds: string[];
    onSave?: () => void | Promise<void>;
  }>();

  const levels = ["high", "low", "warn", "info", "off"];

  // Enable toggles (only checked fields are sent)
  let applyLevel = $state(false);
  let applyLogMode = $state(false);
  let applyParams = $state(false);
  let applyPollInt = $state(false);
  let applyTimeout = $state(false);
  let applyRetry = $state(false);
  let applyFailTolerance = $state(false);
  let applyRepairTolerance = $state(false);
  let applyFailAction = $state(false);
  let applyRepairAction = $state(false);

  // Field values
  let level = $state("warn");
  let logMode = $state(0);
  let params = $state("");
  let pollInt = $state(60);
  let timeout = $state(1);
  let retry = $state(1);
  let failTolerance = $state(0);
  let repairTolerance = $state(0);
  let failAction = $state("");
  let repairAction = $state("");

  let saveError = $state("");
  let isSubmitting = $state(false);

  const hasAnyChange = $derived(
    applyLevel ||
      applyLogMode ||
      applyParams ||
      applyPollInt ||
      applyTimeout ||
      applyRetry ||
      applyFailTolerance ||
      applyRepairTolerance ||
      applyFailAction ||
      applyRepairAction
  );

  $effect(() => {
    if (!show) return;
    untrack(() => {
      saveError = "";
      isSubmitting = false;
      applyLevel = false;
      applyLogMode = false;
      applyParams = false;
      applyPollInt = false;
      applyTimeout = false;
      applyRetry = false;
      applyFailTolerance = false;
      applyRepairTolerance = false;
      applyFailAction = false;
      applyRepairAction = false;
      level = "warn";
      logMode = 0;
      params = "";
      pollInt = 60;
      timeout = 1;
      retry = 1;
      failTolerance = 0;
      repairTolerance = 0;
      failAction = "";
      repairAction = "";
    });
  });

  const controlClass =
    "w-full rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-3 py-2 text-slate-900 dark:text-slate-100 focus:border-cyan-500 focus:outline-none disabled:opacity-45 disabled:cursor-not-allowed";

  const handleSubmit = async (e: SubmitEvent) => {
    e.preventDefault();
    if (!hasAnyChange || isSubmitting || selectedIds.length === 0) return;

    saveError = "";
    isSubmitting = true;
    try {
      const req: BulkUpdatePollingsReq = { ids: selectedIds };
      if (applyLevel) req.level = level;
      if (applyLogMode) req.log_mode = logMode;
      if (applyParams) req.params = params;
      if (applyPollInt) req.poll_int = Number(pollInt);
      if (applyTimeout) req.timeout = Number(timeout);
      if (applyRetry) req.retry = Number(retry);
      if (applyFailTolerance) req.fail_tolerance = Number(failTolerance);
      if (applyRepairTolerance) req.repair_tolerance = Number(repairTolerance);
      if (applyFailAction) req.fail_action = failAction;
      if (applyRepairAction) req.repair_action = repairAction;

      await bulkUpdatePollings(req);
      show = false;
      await onSave();
    } catch (err: any) {
      saveError = err?.message || String(err);
    } finally {
      isSubmitting = false;
    }
  };
</script>

{#if show}
  <div
    class="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/60 dark:bg-slate-950/80 backdrop-blur-xs p-4"
    role="dialog"
    aria-modal="true"
    aria-labelledby="bulk-edit-polling-title"
  >
    <div class="w-full max-w-2xl max-h-[90vh] flex flex-col overflow-hidden rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 shadow-2xl">
      <!-- Header -->
      <div class="flex items-center justify-between border-b border-slate-200 dark:border-slate-800 px-5 py-4 shrink-0">
        <div class="flex items-center gap-2.5">
          <div class="flex h-8 w-8 items-center justify-center rounded-xl bg-cyan-500/10 text-cyan-600 dark:text-cyan-400">
            <SlidersHorizontal class="h-4 w-4" />
          </div>
          <div>
            <h3 id="bulk-edit-polling-title" class="text-sm font-bold text-slate-900 dark:text-slate-100">
              {$_("polling.bulkEdit.title")}
            </h3>
            <p class="text-[11px] text-slate-500 dark:text-slate-400">
              {$_("polling.bulkEdit.subtitle", { values: { count: selectedIds.length } })}
            </p>
          </div>
        </div>
        <button
          type="button"
          onclick={() => (show = false)}
          class="rounded-lg p-1.5 text-slate-400 hover:bg-slate-100 dark:hover:bg-slate-800 hover:text-slate-700 dark:hover:text-slate-200 transition-colors cursor-pointer"
          title={$_("common.close")}
          aria-label={$_("common.close")}
        >
          <X class="h-4 w-4" />
        </button>
      </div>

      <!-- Body -->
      <form onsubmit={handleSubmit} class="flex-1 overflow-y-auto p-5 space-y-5 text-xs">
        {#if saveError}
          <div class="rounded-xl border border-rose-500/30 bg-rose-500/10 p-3 text-rose-600 dark:text-rose-300 font-medium">
            {saveError}
          </div>
        {/if}

        <p class="text-[11px] text-slate-500 dark:text-slate-400">
          {$_("polling.bulkEdit.hint")}
        </p>

        <!-- Section 1 & 2: Level & LogMode -->
        <div class="grid gap-4 sm:grid-cols-2">
          <!-- Level -->
          <div class="rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50/50 dark:bg-slate-950/40 p-3.5 space-y-2">
            <label class="flex items-center gap-2 font-semibold text-slate-800 dark:text-slate-200 cursor-pointer select-none">
              <input
                type="checkbox"
                data-testid="bulk-check-level"
                bind:checked={applyLevel}
                class="h-4 w-4 rounded border-slate-300 dark:border-slate-700 text-cyan-600 focus:ring-cyan-500"
              />
              <span>{$_("polling.bulkEdit.changeLevel")}</span>
            </label>
            <select
              data-testid="bulk-input-level"
              bind:value={level}
              disabled={!applyLevel}
              class={controlClass}
            >
              {#each levels as value}
                <option {value}>{value.toUpperCase()}</option>
              {/each}
            </select>
          </div>

          <!-- LogMode -->
          <div class="rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50/50 dark:bg-slate-950/40 p-3.5 space-y-2">
            <label class="flex items-center gap-2 font-semibold text-slate-800 dark:text-slate-200 cursor-pointer select-none">
              <input
                type="checkbox"
                data-testid="bulk-check-logmode"
                bind:checked={applyLogMode}
                class="h-4 w-4 rounded border-slate-300 dark:border-slate-700 text-cyan-600 focus:ring-cyan-500"
              />
              <span>{$_("polling.bulkEdit.changeLogMode")}</span>
            </label>
            <select
              data-testid="bulk-input-logmode"
              value={logMode}
              onchange={(e) => (logMode = Number((e.currentTarget as HTMLSelectElement).value))}
              disabled={!applyLogMode}
              class={controlClass}
            >
              <option value={0}>{$_("polling.logModes.none")}</option>
              <option value={1}>{$_("polling.logModes.always")}</option>
              <option value={2}>{$_("polling.logModes.onChange")}</option>
              <option value={3}>{$_("polling.logModes.ai")}</option>
            </select>
          </div>
        </div>

        <!-- Section 3: Parameters -->
        <div class="rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50/50 dark:bg-slate-950/40 p-4 space-y-4">
          <div class="font-bold text-slate-800 dark:text-slate-200">
            {$_("polling.bulkEdit.changeParams")}
          </div>

          <!-- Params string -->
          <div class="space-y-1.5">
            <label class="flex items-center gap-2 font-semibold text-slate-700 dark:text-slate-300 cursor-pointer select-none">
              <input
                type="checkbox"
                data-testid="bulk-check-params"
                bind:checked={applyParams}
                class="h-4 w-4 rounded border-slate-300 dark:border-slate-700 text-cyan-600 focus:ring-cyan-500"
              />
              <span>{$_("polling.params")}</span>
            </label>
            <input
              type="text"
              data-testid="bulk-input-params"
              bind:value={params}
              disabled={!applyParams}
              class={`${controlClass} font-mono`}
            />
          </div>

          <!-- Interval / Timeout / Retry -->
          <div class="grid gap-3 sm:grid-cols-3">
            <div class="space-y-1.5">
              <label class="flex items-center gap-2 font-semibold text-slate-700 dark:text-slate-300 cursor-pointer select-none">
                <input
                  type="checkbox"
                  data-testid="bulk-check-pollint"
                  bind:checked={applyPollInt}
                  class="h-4 w-4 rounded border-slate-300 dark:border-slate-700 text-cyan-600 focus:ring-cyan-500"
                />
                <span>{$_("polling.pollInterval")}</span>
              </label>
              <input
                type="number"
                min="1"
                max="86400"
                data-testid="bulk-input-pollint"
                bind:value={pollInt}
                disabled={!applyPollInt}
                class={controlClass}
              />
            </div>

            <div class="space-y-1.5">
              <label class="flex items-center gap-2 font-semibold text-slate-700 dark:text-slate-300 cursor-pointer select-none">
                <input
                  type="checkbox"
                  data-testid="bulk-check-timeout"
                  bind:checked={applyTimeout}
                  class="h-4 w-4 rounded border-slate-300 dark:border-slate-700 text-cyan-600 focus:ring-cyan-500"
                />
                <span>{$_("polling.timeout")}</span>
              </label>
              <input
                type="number"
                min="0"
                max="3600"
                data-testid="bulk-input-timeout"
                bind:value={timeout}
                disabled={!applyTimeout}
                class={controlClass}
              />
            </div>

            <div class="space-y-1.5">
              <label class="flex items-center gap-2 font-semibold text-slate-700 dark:text-slate-300 cursor-pointer select-none">
                <input
                  type="checkbox"
                  data-testid="bulk-check-retry"
                  bind:checked={applyRetry}
                  class="h-4 w-4 rounded border-slate-300 dark:border-slate-700 text-cyan-600 focus:ring-cyan-500"
                />
                <span>{$_("polling.retry")}</span>
              </label>
              <input
                type="number"
                min="0"
                max="50"
                data-testid="bulk-input-retry"
                bind:value={retry}
                disabled={!applyRetry}
                class={controlClass}
              />
            </div>
          </div>

          <!-- Tolerance (Fail / Repair) -->
          <div class="grid gap-3 sm:grid-cols-2">
            <div class="space-y-1.5">
              <label class="flex items-center gap-2 font-semibold text-slate-700 dark:text-slate-300 cursor-pointer select-none">
                <input
                  type="checkbox"
                  data-testid="bulk-check-failtol"
                  bind:checked={applyFailTolerance}
                  class="h-4 w-4 rounded border-slate-300 dark:border-slate-700 text-cyan-600 focus:ring-cyan-500"
                />
                <span>{$_("polling.failTolerance")}</span>
              </label>
              <input
                type="number"
                min="0"
                max="86400"
                data-testid="bulk-input-failtol"
                bind:value={failTolerance}
                disabled={!applyFailTolerance}
                class={controlClass}
              />
            </div>

            <div class="space-y-1.5">
              <label class="flex items-center gap-2 font-semibold text-slate-700 dark:text-slate-300 cursor-pointer select-none">
                <input
                  type="checkbox"
                  data-testid="bulk-check-repairtol"
                  bind:checked={applyRepairTolerance}
                  class="h-4 w-4 rounded border-slate-300 dark:border-slate-700 text-cyan-600 focus:ring-cyan-500"
                />
                <span>{$_("polling.repairTolerance")}</span>
              </label>
              <input
                type="number"
                min="0"
                max="86400"
                data-testid="bulk-input-repairtol"
                bind:value={repairTolerance}
                disabled={!applyRepairTolerance}
                class={controlClass}
              />
            </div>
          </div>

          <!-- Actions (Fail / Repair) -->
          <div class="grid gap-3 sm:grid-cols-2">
            <div class="space-y-1.5">
              <label class="flex items-center gap-2 font-semibold text-slate-700 dark:text-slate-300 cursor-pointer select-none">
                <input
                  type="checkbox"
                  data-testid="bulk-check-failaction"
                  bind:checked={applyFailAction}
                  class="h-4 w-4 rounded border-slate-300 dark:border-slate-700 text-cyan-600 focus:ring-cyan-500"
                />
                <span>{$_("polling.failAction")}</span>
              </label>
              <input
                type="text"
                data-testid="bulk-input-failaction"
                bind:value={failAction}
                disabled={!applyFailAction}
                class={`${controlClass} font-mono`}
              />
            </div>

            <div class="space-y-1.5">
              <label class="flex items-center gap-2 font-semibold text-slate-700 dark:text-slate-300 cursor-pointer select-none">
                <input
                  type="checkbox"
                  data-testid="bulk-check-repairaction"
                  bind:checked={applyRepairAction}
                  class="h-4 w-4 rounded border-slate-300 dark:border-slate-700 text-cyan-600 focus:ring-cyan-500"
                />
                <span>{$_("polling.repairAction")}</span>
              </label>
              <input
                type="text"
                data-testid="bulk-input-repairaction"
                bind:value={repairAction}
                disabled={!applyRepairAction}
                class={`${controlClass} font-mono`}
              />
            </div>
          </div>
        </div>

        <!-- Footer -->
        <div class="flex items-center justify-end gap-2 pt-2 border-t border-slate-200 dark:border-slate-800">
          <button
            type="button"
            onclick={() => (show = false)}
            class="rounded-xl border border-slate-300 dark:border-slate-700 bg-slate-100 hover:bg-slate-200 dark:bg-slate-800 dark:hover:bg-slate-700 px-4 py-2 text-xs font-semibold text-slate-700 dark:text-slate-200 transition-colors cursor-pointer"
          >
            {$_("common.cancel")}
          </button>
          <button
            type="submit"
            data-testid="btn-bulk-edit-submit"
            disabled={!hasAnyChange || isSubmitting || selectedIds.length === 0}
            class="flex items-center gap-1.5 rounded-xl bg-gradient-to-r from-cyan-600 to-cyan-500 hover:from-cyan-500 hover:to-cyan-400 disabled:opacity-45 disabled:cursor-not-allowed px-4 py-2 text-xs font-bold text-white shadow-md shadow-cyan-600/30 transition-all cursor-pointer"
          >
            {#if isSubmitting}
              <RotateCw class="h-3.5 w-3.5 animate-spin" />
            {:else}
              <Save class="h-3.5 w-3.5" />
            {/if}
            <span>{$_("polling.bulkEdit.apply")}</span>
          </button>
        </div>
      </form>
    </div>
  </div>
{/if}
