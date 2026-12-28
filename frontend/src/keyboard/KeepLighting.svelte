<script lang="ts" module>
  interface KeepBinding {
    KeepLighting(): Promise<unknown>;
  }

  function keepBinding(): KeepBinding | undefined {
    const keyboard = (
      window as { go?: { main?: { Keyboard?: Partial<KeepBinding> } } }
    ).go?.main?.Keyboard;
    return typeof keyboard?.KeepLighting === "function"
      ? (keyboard as KeepBinding)
      : undefined;
  }
</script>

<script lang="ts">
  import { t } from "../i18n.svelte";
  import { onMount } from "svelte";

  let {
    disabled = false,
    busy = $bindable(false),
    onkept,
  }: { disabled?: boolean; busy?: boolean; onkept: () => void } = $props();

  let binding = $state.raw<KeepBinding>();
  let failed = $state(false);

  onMount(() => {
    binding = keepBinding();
  });

  async function keep(): Promise<void> {
    if (!binding || disabled || busy) return;
    busy = true;
    failed = false;
    try {
      if ((await binding.KeepLighting()) !== true) throw new Error();
      onkept();
    } catch {
      failed = true;
    } finally {
      busy = false;
    }
  }
</script>

{#if binding}
  <button
    type="button"
    class="rounded-lg border border-accent/40 px-4 py-2 text-sm text-zinc-200 hover:bg-accent/10 disabled:opacity-50"
    disabled={disabled || busy}
    onclick={keep}
  >
    {t("Keep the current lighting")}
  </button>
  {#if failed}
    <p class="text-sm text-amber-100" role="alert">
      {t(
        "Nothing changed: the current lighting could not be verified. Connect the keyboard over USB and try again.",
      )}
    </p>
  {/if}
{/if}
