<script lang="ts">
  import { t } from "../i18n.svelte";
  import { onMount } from "svelte";
  import { applyFailure, isRecoveryPending } from "./apply-failure";
  import KeepLighting from "./KeepLighting.svelte";
  import { LEVELS, type Effect, type Level } from "./engine";

  type LightingTarget =
    { kind: "effect"; effect: Effect } | { kind: "brightness"; level: Level };

  interface ApplyBinding {
    CanApplyEffect(): Promise<unknown>;
    ApplyEffect(effect: Effect): Promise<unknown>;
    ApplyBrightness?: (level: Level) => Promise<unknown>;
    AdjustBrightness?: (level: Level) => Promise<unknown>;
    UndoEffect(): Promise<unknown>;
  }

  let {
    effect: chosenEffect,
    blocked,
    busy = $bindable(false),
    pending = $bindable(false),
    lastReadBrightness,
    kept,
    onread,
    onkept,
  }: {
    effect: Effect;
    blocked: boolean;
    busy?: boolean;
    /** An earlier change blocks new ones; shared by all panels. */
    pending?: boolean;
    lastReadBrightness?: number;
    /** Changes each time a lighting is kept, here or in another panel. */
    kept: number;
    onread: () => Promise<void>;
    onkept: () => void;
  } = $props();

  let binding = $state<ApplyBinding>();
  const brightnessLabel = $props.id();
  let confirmed = $state<LightingTarget>();
  let level = $state<Level>();
  let undoKind = $state<LightingTarget["kind"]>();
  const canAdjust = $derived(
    undoKind === "brightness" && binding?.AdjustBrightness !== undefined,
  );
  let message = $state("");

  $effect(() => {
    if (kept === 0) return;
    undoKind = undefined;
    pending = false;
    message = t("The current lighting is kept.");
  });

  onMount(() => {
    const keyboard = (
      window as { go?: { main?: { Keyboard?: Partial<ApplyBinding> } } }
    ).go?.main?.Keyboard;
    const canApply = keyboard?.CanApplyEffect;
    const applyEffect = keyboard?.ApplyEffect;
    const applyBrightness = keyboard?.ApplyBrightness;
    const adjustBrightness = keyboard?.AdjustBrightness;
    const undoEffect = keyboard?.UndoEffect;
    if (
      typeof canApply !== "function" ||
      typeof applyEffect !== "function" ||
      typeof undoEffect !== "function"
    )
      return;
    void enable({
      CanApplyEffect: () => canApply.call(keyboard),
      ApplyEffect: (target) => applyEffect.call(keyboard, target),
      ApplyBrightness:
        typeof applyBrightness === "function"
          ? (value) => applyBrightness.call(keyboard, value)
          : undefined,
      AdjustBrightness:
        typeof adjustBrightness === "function"
          ? (value) => adjustBrightness.call(keyboard, value)
          : undefined,
      UndoEffect: () => undoEffect.call(keyboard),
    });
  });

  async function enable(keyboard: ApplyBinding): Promise<void> {
    try {
      if ((await keyboard.CanApplyEffect()) === true) binding = keyboard;
    } catch {
      // An unavailable or incompatible bridge must not expose writes.
    }
  }

  async function apply(): Promise<void> {
    if (!binding || !confirmed || blocked || busy) return;
    const target = confirmed;
    if (undoKind && (target.kind !== "brightness" || !canAdjust)) return;
    const setBrightness = undoKind
      ? binding.AdjustBrightness
      : binding.ApplyBrightness;
    if (target.kind === "brightness" && !setBrightness) return;
    confirmed = undefined;
    busy = true;
    message = t("Applying…");
    try {
      const result =
        target.kind === "effect"
          ? await binding.ApplyEffect(target.effect)
          : await setBrightness?.(target.level);
      if (typeof result !== "boolean") throw new Error();
      if (result) undoKind = target.kind;
      const setting = target.kind === "effect" ? t("Effect") : t("Brightness");
      message = result
        ? t(
            "{0} applied and verified. Restore the original profile, or keep this lighting to make other changes and allow game lighting.",
            setting,
          )
        : t("{0} already matches. Nothing changed.", setting);
      void onread();
    } catch (error) {
      message = applyFailure(error);
      pending = isRecoveryPending(error);
    } finally {
      busy = false;
    }
  }

  async function undo(): Promise<void> {
    if (!binding || blocked || busy || !undoKind) return;
    busy = true;
    message = t("Restoring…");
    try {
      if ((await binding.UndoEffect()) !== true) throw new Error();
      pending = false;
      undoKind = undefined;
      message = t("Original profile restored and verified.");
      void onread();
    } catch {
      message = t(
        "Undo not confirmed. Keep the backup and consult the recovery procedure.",
      );
    } finally {
      busy = false;
    }
  }
</script>

{#snippet brightnessControl()}
  <label for={brightnessLabel}>{t("Hardware brightness")}</label>
  <select
    id={brightnessLabel}
    bind:value={level}
    disabled={blocked || busy}
    class="rounded-lg border border-white/30 bg-zinc-900 p-2"
  >
    <option value={undefined}>{t("Select a level")}</option>
    {#each LEVELS as value (value)}
      <option {value}>{value}%</option>
    {/each}
  </select>
  <button
    disabled={blocked || busy || level === undefined}
    onclick={() => {
      if (level !== undefined) confirmed = { kind: "brightness", level };
    }}
  >
    {t("Apply brightness to the keyboard")}
  </button>
{/snippet}

{#if binding}
  <section class="panel" aria-labelledby="titre-application-materielle">
    <h2 id="titre-application-materielle" class="text-lg font-medium">
      {t("Hardware lighting")}
    </h2>
    <p class="mt-2 text-sm text-zinc-400">
      {t(
        "Apply one effect or adjust brightness on the wired keyboard. Undo restores the original profile in this session on the same connection only.",
      )}
    </p>
    <div class="mt-4 flex flex-wrap items-center gap-3">
      <p class="text-sm text-zinc-300">
        {t(
          "Last hardware brightness reading: {0}",
          lastReadBrightness === undefined
            ? t("not available")
            : `${lastReadBrightness}%`,
        )}
      </p>
      <button disabled={blocked || busy} onclick={() => void onread()}>
        {t("Read hardware brightness")}
      </button>
    </div>
    <div class="mt-4 flex flex-wrap items-center gap-3">
      {#if confirmed}
        <p class="text-sm text-amber-100">
          {#if confirmed.kind === "effect"}
            {t(
              "Save {0} to the keyboard? Some effects flash quickly (photosensitivity).",
              confirmed.effect,
            )}
          {:else}
            {t(
              "Set the active effect’s hardware brightness to {0}%?",
              confirmed.level,
            )}
          {/if}
        </p>
        <button disabled={blocked || busy} onclick={apply}>
          {t("Confirm permanent apply")}
        </button>
        <button onclick={() => (confirmed = undefined)}>{t("Back")}</button>
      {:else if undoKind}
        <button disabled={blocked || busy} onclick={undo}>
          {t("Restore the original profile")}
        </button>
        {#if canAdjust}
          {@render brightnessControl()}
        {/if}
      {:else}
        <button
          disabled={blocked || busy}
          onclick={() => (confirmed = { kind: "effect", effect: chosenEffect })}
        >
          {t("Apply an effect to the keyboard")}
        </button>
        {#if binding.ApplyBrightness}
          {@render brightnessControl()}
        {/if}
      {/if}
      {#if undoKind || pending}
        <KeepLighting disabled={blocked} bind:busy {onkept} />
      {/if}
    </div>
    <p
      class="mt-3 text-sm text-zinc-200"
      role="status"
      aria-label={t("Hardware apply feedback")}
    >
      {message}
    </p>
  </section>
{/if}

<style>
  button {
    border: 1px solid currentColor;
    border-radius: 0.5rem;
    padding: 0.5rem 1rem;
  }

  button:disabled {
    opacity: 0.5;
  }
</style>
