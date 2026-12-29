<script lang="ts">
  import { msg, t } from "../i18n.svelte";
  import { allowReplace } from "./replace-consent";

  let { allowed = $bindable(false) }: { allowed?: boolean } = $props();
  let message = $state("");

  async function allow(): Promise<void> {
    allowed = await allowReplace();
    message = allowed
      ? ""
      : msg("Hardware writes are disabled. No write performed.");
  }
</script>

<div class="mt-4 grid justify-items-start gap-3">
  <p class="text-sm text-amber-100">
    {t(
      "Sending keys, macros or per-key colors permanently replaces those stored in the keyboard, including those made with other software. KEYZ cannot back them up. Allow it only if you accept to lose them.",
    )}
  </p>
  <button
    type="button"
    class="rounded-lg border border-white/15 px-4 py-2 text-sm hover:bg-white/5"
    onclick={allow}
  >
    {t("Allow until the app closes")}
  </button>
  <p class="text-sm text-zinc-200" role="status">{t(message)}</p>
</div>
