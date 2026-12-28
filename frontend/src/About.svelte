<script lang="ts">
  import { t } from "./i18n.svelte";
  import { onMount } from "svelte";
  import {
    LINKS,
    formatDetails,
    loadDetails,
    wailsRuntime,
    type Detail,
  } from "./about";

  let details = $state.raw<Detail[]>([]);
  let message = $state("");

  onMount(async () => {
    try {
      details = (await loadDetails()) ?? [];
    } catch {
      message = t("The version details are unavailable.");
    }
  });

  /** Opens the system browser; the plain link works outside Wails. */
  function open(event: MouseEvent, url: string): void {
    const runtime = wailsRuntime();
    if (!runtime?.BrowserOpenURL) return;
    event.preventDefault();
    runtime.BrowserOpenURL(url);
  }

  async function copy(): Promise<void> {
    const report = formatDetails(details);
    try {
      const runtime = wailsRuntime();
      const copied = runtime?.ClipboardSetText
        ? await runtime.ClipboardSetText(report)
        : await navigator.clipboard.writeText(report).then(() => true);
      message = copied ? t("Details copied.") : t("Copy failed.");
    } catch {
      message = t("Copy failed.");
    }
  }
</script>

<section id="about" class="panel" aria-labelledby="about-title">
  <h2 id="about-title" class="text-lg font-medium">{t("About")}</h2>
  <p class="mt-2 text-sm text-zinc-300">
    {t(
      "Unofficial Linux configurator for the wired The G-Lab KEYZ Elite 400. This project is not affiliated with The G-Lab.",
    )}
  </p>
  <p class="mt-1 text-sm text-zinc-400">{t("Apache License 2.0")}</p>

  {#if details.length > 0}
    <dl class="mt-4 grid gap-x-6 gap-y-2 text-sm sm:grid-cols-[auto_1fr]">
      {#each details as { label, value } (label)}
        <dt class="text-zinc-500">{t(label)}</dt>
        <dd class="font-mono break-all select-text">{value}</dd>
      {/each}
    </dl>
    <button
      type="button"
      class="mt-4 rounded-lg border border-white/15 px-4 py-2 text-sm hover:bg-white/5"
      onclick={copy}
    >
      {t("Copy details")}
    </button>
  {/if}
  <p
    class="mt-3 text-sm text-zinc-200"
    role="status"
    aria-label={t("About feedback")}
  >
    {message}
  </p>

  <ul class="mt-2 flex flex-wrap gap-4 text-sm">
    {#each LINKS as { label, url } (url)}
      <li>
        <a
          class="text-accent underline"
          href={url}
          target="_blank"
          rel="noreferrer"
          onclick={(event) => open(event, url)}
        >
          {t(label)}
        </a>
      </li>
    {/each}
  </ul>

  <p class="mt-4 text-sm text-zinc-400">
    {t(
      "Approximate diagram: the knob is decorative and widths are indicative. The simulation has no hardware access and no per-key remapping.",
    )}
  </p>
</section>
