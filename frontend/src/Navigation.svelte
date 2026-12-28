<script lang="ts">
  import { t } from "./i18n.svelte";
  import {
    SECTIONS,
    type MenuItem,
    type Section,
    type SectionId,
  } from "./menu";

  let {
    section,
    items,
    activeItem,
    onsection,
    onitem,
  }: {
    section: Section;
    items: readonly MenuItem[];
    activeItem: string;
    onsection: (id: SectionId) => void;
    onitem: (item: MenuItem) => void;
  } = $props();

  let expanded = $state(true);

  function open(id: SectionId): void {
    expanded = true;
    onsection(id);
  }
</script>

<nav
  class="flex shrink-0 flex-col items-center gap-4 overflow-y-auto bg-surface px-2 py-6"
  aria-label={t("Sections")}
>
  {#each SECTIONS as { id, label, icon } (id)}
    <button
      type="button"
      class={[
        "rounded-lg p-2 hover:bg-white/5",
        id === section.id ? "text-accent" : "text-zinc-200",
      ]}
      aria-label={t(label)}
      aria-current={id === section.id ? "page" : undefined}
      title={t(label)}
      onclick={() => open(id)}
    >
      <svg
        class="size-7"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="1.6"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <path d={icon} />
      </svg>
    </button>
  {/each}
</nav>

<nav
  class={[
    "flex shrink-0 flex-col border-r border-white/10",
    expanded && "w-36 sm:w-56",
  ]}
  aria-label={t(section.title)}
>
  <div class="flex items-center justify-between gap-2 p-3">
    {#if expanded}
      <h2 class="truncate font-medium">{t(section.title)}</h2>
    {/if}
    <button
      type="button"
      class="rounded px-2 text-xl leading-none hover:bg-white/5"
      aria-label={expanded ? t("Collapse menu") : t("Expand menu")}
      aria-expanded={expanded}
      onclick={() => (expanded = !expanded)}
    >
      <span aria-hidden="true">{expanded ? "«" : "»"}</span>
    </button>
  </div>
  {#if expanded}
    <ul class="min-h-0 flex-1 overflow-y-auto pb-4">
      {#each items as item (item.id)}
        <li>
          <button
            type="button"
            class={[
              "w-full px-4 py-1.5 text-left text-sm font-medium",
              item.id === activeItem
                ? "bg-accent text-zinc-950"
                : "text-zinc-300 hover:bg-white/5",
            ]}
            aria-current={item.id === activeItem ? "true" : undefined}
            onclick={() => onitem(item)}
          >
            {t(item.label)}
          </button>
        </li>
      {/each}
    </ul>
  {/if}
</nav>
