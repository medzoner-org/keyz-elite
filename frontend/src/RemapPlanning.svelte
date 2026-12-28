<script lang="ts">
  import { t } from "./i18n.svelte";
  import {
    isRemapPlan,
    planFailure,
    type InputPlanner,
    type RemapPlan,
  } from "./input-planner";

  let { planner }: { planner: InputPlanner } = $props();
  let busy = $state(false);
  let failure = $state("");
  let plan = $state.raw<RemapPlan>();

  const button =
    "rounded-lg border border-white/15 px-4 py-2 text-sm hover:bg-white/5 disabled:opacity-50";

  async function remap(reverse: boolean): Promise<void> {
    if (busy) return;
    busy = true;
    failure = "";
    plan = undefined;
    try {
      const result = await planner.RemapDemo(reverse);
      if (!isRemapPlan(result)) throw new Error(t("invalid remap response."));
      plan = result;
    } catch (error) {
      failure = planFailure(error);
    } finally {
      busy = false;
    }
  }
</script>

<section
  class="panel"
  aria-labelledby="offline-remapping-title"
  aria-busy={busy}
>
  <h2 id="offline-remapping-title" class="text-lg font-medium">
    {t("Offline remapping")}
  </h2>
  <p class="mt-2 text-sm text-zinc-400">
    {t(
      "No keyboard is required or queried. These plans use Linux codes and fictional interfaces; no key is remapped.",
    )}
  </p>
  <div class="mt-4 flex flex-wrap gap-3">
    <button
      type="button"
      class={button}
      disabled={busy}
      onclick={() => remap(false)}
    >
      {t("Plan Caps Lock → F5")}
    </button>
    <button
      type="button"
      class={button}
      disabled={busy}
      onclick={() => remap(true)}
    >
      {t("Plan the reverse F5 → Caps Lock")}
    </button>
  </div>
  {#if failure}
    <p class="mt-4 text-sm text-amber-100" role="alert">{failure}</p>
  {/if}
  {#if plan}
    <div class="mt-4 text-sm" role="status">
      <p>
        {t("Linux scancode:")}
        <code>0x{plan.scan_code.toString(16)}</code>
      </p>
      <ul class="mt-2 list-inside list-disc">
        {#each plan.changes as change (change.interface)}
          <li>
            {t(
              "Fictional interface {0}: {1} → {2}",
              change.interface,
              change.before,
              change.after,
            )}
          </li>
        {/each}
      </ul>
    </div>
  {/if}
</section>
