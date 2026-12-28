<script lang="ts">
  import { msg, t } from "../i18n.svelte";
  import { onDestroy } from "svelte";

  const title = $props.id();
  const bands = [msg("Bass"), msg("Mid"), msg("Treble")] as const;
  const colors = ["bg-rose-400", "bg-emerald-400", "bg-sky-400"] as const;
  // Relative levels for a short, fixed synthetic sample. No audio is captured
  // or played; these values only drive the simulated lighting.
  const frames = [
    [18, 30, 12],
    [74, 44, 28],
    [48, 67, 37],
    [30, 50, 73],
    [79, 58, 44],
    [51, 37, 21],
    [24, 17, 12],
  ] as const;
  const frameDurationMs = 400;
  let frame = $state<number | null>(null);
  const levels = $derived(frame === null ? null : frames[frame]);
  let timer: ReturnType<typeof setInterval> | undefined;
  let feedback = $state<string>(msg("Ready."));

  function clearTimer(): void {
    clearInterval(timer);
    timer = undefined;
  }

  function stop(message: string): void {
    clearTimer();
    frame = null;
    feedback = message;
  }

  function play(): void {
    if (timer !== undefined) return;
    frame = 0;
    feedback = msg("Playing synthetic lighting sample.");
    timer = setInterval(() => {
      const next = (frame ?? 0) + 1;
      if (next < frames.length) {
        frame = next;
        return;
      }
      stop(msg("Sample finished."));
    }, frameDurationMs);
  }

  onDestroy(clearTimer);
</script>

<section class="panel" aria-labelledby={title}>
  <h2 id={title} class="text-lg font-medium">{t("Audio-reactive RGB demo")}</h2>
  <p class="mt-2 text-sm text-zinc-400">
    {t(
      "Three lighting zones follow a synthetic signal. This offline demo uses no microphone, system audio or keyboard connection.",
    )}
  </p>
  <div class="mt-4 grid gap-3 sm:grid-cols-3">
    {#each bands as band, i (band)}
      <div class="rounded-lg border border-white/10 bg-zinc-950 p-3">
        <div class="flex justify-between gap-2 text-sm">
          <span>{t(band)}</span>
          <span aria-label={t("{0} level", t(band))} class="tabular-nums">
            {levels?.[i] ?? 0} %
          </span>
        </div>
        <div
          class="mt-2 h-2 overflow-hidden rounded bg-zinc-800"
          aria-hidden="true"
        >
          <div
            class={`h-full motion-safe:transition-[width] ${colors[i]}`}
            style:width={`${levels?.[i] ?? 0}%`}
          ></div>
        </div>
      </div>
    {/each}
  </div>
  <div class="mt-4 flex flex-wrap gap-3">
    <button
      type="button"
      class="rounded-lg border border-accent/40 px-4 py-2 text-sm disabled:opacity-50"
      onclick={play}
      disabled={frame !== null}
    >
      {t("Play synthetic sample")}
    </button>
    <button
      type="button"
      class="rounded-lg border border-white/15 px-4 py-2 text-sm disabled:opacity-50"
      onclick={() => stop(msg("Sample stopped."))}
      disabled={frame === null}
    >
      {t("Stop sample")}
    </button>
  </div>
  <p role="status" class="mt-3 text-sm text-zinc-200">{t(feedback)}</p>
</section>
