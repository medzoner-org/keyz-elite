<script lang="ts">
  import { locale, msg, t } from "../i18n.svelte";
  import { onMount } from "svelte";
  import { SvelteMap } from "svelte/reactivity";
  import { applyFailure, isRecoveryPending } from "./apply-failure";
  import KeepLighting from "./KeepLighting.svelte";
  import Keyboard from "./Keyboard.svelte";
  import { keys, type Key } from "./model";
  import ReplaceConsent from "./ReplaceConsent.svelte";
  import {
    wailsPerKey,
    isColor,
    parseSentDrawings,
    type Color,
    type Drawing,
    type PerKeyBinding,
    type SentDrawing,
  } from "./per-key";

  let {
    blocked = false,
    busy = $bindable(false),
    pending = $bindable(false),
    allowed = $bindable(false),
    kept,
    onkept,
  }: {
    blocked?: boolean;
    busy?: boolean;
    /** An earlier change blocks new ones; shared by all panels. */
    pending?: boolean;
    /** The user accepted to replace the stored colors; shared with the keys. */
    allowed?: boolean;
    /** Changes each time a lighting is kept, here or in another panel. */
    kept: number;
    onkept: () => void;
  } = $props();

  const tools = {
    select: { label: msg("One key"), keyPrefix: msg("Draft key") },
    paint: { label: msg("Paint"), keyPrefix: msg("Paint key") },
    erase: { label: msg("Erase"), keyPrefix: msg("Erase key") },
  } as const;
  type Tool = keyof typeof tools;

  const defaultColor: Color = "#ffffff";
  const headingId = $props.id();
  const keyColors = new SvelteMap<Key["id"], Color>();
  let selected = $state.raw<Key | null>(null);
  let color = $state<string>(defaultColor);
  let tool = $state<Tool>("select");
  const appliedColor = $derived(selected && keyColors.get(selected.id));

  function selectKey(id: Key["id"]): void {
    const key = keys.find((key) => key.id === id) ?? null;
    if (key === selected) return;
    selected = key;
    color = (key && keyColors.get(key.id)) ?? defaultColor;
  }

  function chooseTool(next: Tool): void {
    tool = next;
    if (next === "select")
      color = (selected && keyColors.get(selected.id)) ?? defaultColor;
  }

  function paintKey(id: Key["id"]): void {
    if (!isColor(color)) return;
    confirmed = undefined;
    keyColors.set(id, color);
  }

  function eraseKey(id: Key["id"]): void {
    confirmed = undefined;
    keyColors.delete(id);
  }

  // Each tool has its own function: the diagram cancels a stroke when it changes.
  function painter(): ((id: Key["id"]) => void) | undefined {
    if (tool === "select") return undefined;
    return tool === "erase" ? eraseKey : paintKey;
  }

  function applyColor(): void {
    if (busy || !selected || !isColor(color)) return;
    confirmed = undefined;
    keyColors.set(selected.id, color);
  }

  function resetColor(): void {
    if (busy || !selected) return;
    confirmed = undefined;
    keyColors.delete(selected.id);
    color = defaultColor;
  }

  let available = $state.raw<PerKeyBinding>();
  const binding = $derived<PerKeyBinding | undefined>(
    allowed ? available : undefined,
  );
  let background = $state<string>("#000000");
  let sent = $state.raw<SentDrawing[]>([]);
  let confirmed = $state.raw<Drawing>();
  let undoable = $state(false);
  let message = $state("");

  $effect(() => {
    if (kept === 0) return;
    undoable = false;
    pending = false;
    message = t("The current lighting is kept.");
  });

  onMount(() => {
    available = wailsPerKey();
  });
  $effect(() => {
    if (binding) void refreshHistory();
  });

  async function refreshHistory(): Promise<void> {
    if (!binding) return;
    try {
      sent = parseSentDrawings(await binding.SentDrawings());
    } catch {
      sent = [];
      message = t("The history of sent drawings is unavailable.");
    }
  }

  function prepare(): void {
    if (!isColor(background)) return;
    confirmed = { background, keys: Object.fromEntries(keyColors) };
  }

  async function send(): Promise<void> {
    if (!binding || !confirmed || blocked || busy) return;
    const drawing = confirmed;
    confirmed = undefined;
    busy = true;
    message = t("Sending…");
    try {
      const result = (await binding.ApplyPerKey(drawing)) as {
        undoable?: unknown;
      } | null;
      if (typeof result?.undoable !== "boolean") throw new Error();
      undoable = result.undoable;
      message = t("Drawing sent. Per-key mode verified on the keyboard.");
    } catch (error) {
      message = applyFailure(error);
      pending = isRecoveryPending(error);
    } finally {
      busy = false;
    }
    await refreshHistory();
  }

  async function undo(): Promise<void> {
    if (!binding || blocked || busy || !undoable) return;
    busy = true;
    message = t("Restoring…");
    try {
      if ((await binding.UndoEffect()) !== true) throw new Error();
      pending = false;
      undoable = false;
      message = t(
        "Original lighting profile restored. The keyboard keeps the drawing you sent.",
      );
    } catch {
      message = t(
        "Undo not confirmed. Keep the backup and consult the recovery procedure.",
      );
    } finally {
      busy = false;
    }
  }

  function load(index: number): void {
    const entry = sent[index];
    if (busy || !entry) return;
    confirmed = undefined;
    background = entry.drawing.background;
    keyColors.clear();
    for (const [id, value] of Object.entries(entry.drawing.keys))
      keyColors.set(id, value);
    chooseTool("select");
    message = t("Drawing loaded into the draft. Nothing sent.");
  }
</script>

<section class="panel" aria-labelledby={headingId}>
  <h2 id={headingId} class="text-lg font-medium">{t("Per-key RGB draft")}</h2>
  <p class="mt-2 text-sm text-zinc-400">
    {#if binding}
      {t(
        "Colors stay in this diagram until you send them. Sent drawings are saved on this computer.",
      )}
    {:else}
      {t(
        "Offline only: colors affect this diagram, not the physical keyboard. The draft is not saved.",
      )}
    {/if}
  </p>

  <fieldset
    class="mt-4 flex flex-wrap items-center gap-4 text-sm"
    disabled={busy}
  >
    <legend class="sr-only">{t("Coloring tool")}</legend>
    {#each Object.entries(tools) as [value, { label }] (value)}
      <label class="flex items-center gap-2">
        <input
          type="radio"
          name={`${headingId}-tool`}
          class="accent-accent"
          checked={tool === value}
          onchange={() => chooseTool(value as Tool)}
        />
        {t(label)}
      </label>
    {/each}
  </fieldset>

  <div class="mt-4 flex flex-wrap items-end gap-3">
    <label class="grid gap-1 text-sm">
      {t("Diagram key")}
      <select
        class="rounded-lg border border-white/15 bg-zinc-950 p-2 disabled:opacity-50"
        disabled={busy || tool !== "select"}
        value={selected?.id ?? ""}
        onchange={(event) => selectKey(event.currentTarget.value)}
      >
        <option value="">{t("Select a key")}</option>
        {#each keys as key (key.id)}
          <option value={key.id}>{key.name} ({key.id})</option>
        {/each}
      </select>
    </label>
    <label class="grid gap-1 text-sm">
      {t("Draft color")}
      <input
        class="h-9 w-16 rounded-lg border border-white/15 bg-zinc-950 p-1 disabled:opacity-50"
        type="color"
        disabled={busy || tool === "erase" || (tool === "select" && !selected)}
        bind:value={color}
      />
    </label>
    <button
      type="button"
      class="rounded-lg bg-accent px-4 py-2 text-sm font-medium text-zinc-950 hover:bg-accent/85 disabled:opacity-50"
      disabled={busy || !selected || tool !== "select"}
      onclick={applyColor}
    >
      {t("Apply draft color")}
    </button>
    <button
      type="button"
      class="rounded-lg border border-white/15 px-4 py-2 text-sm hover:bg-white/5 disabled:opacity-50"
      disabled={busy || !selected || tool !== "select"}
      onclick={resetColor}
    >
      {t("Reset key color")}
    </button>
  </div>

  <p class="mt-3 text-sm text-zinc-200" role="status">
    {#if tool !== "select"}
      {tool === "paint"
        ? t(
            "Click or drag across the diagram to paint keys. Colored keys: {0}.",
            keyColors.size,
          )
        : t(
            "Click or drag across the diagram to erase keys. Colored keys: {0}.",
            keyColors.size,
          )}
    {:else if selected}
      {selected.name} ({selected.id}): {appliedColor ??
        t("no draft color applied")}
    {:else}
      {t("Select a key in the list or diagram.")}
    {/if}
  </p>

  <div class="mt-4">
    <Keyboard
      selectedId={tool === "select" ? selected?.id : null}
      onselect={selectKey}
      onpaint={painter()}
      disabled={busy}
      {keyColors}
      baseColor={binding && isColor(background) ? background : undefined}
      keyLabelPrefix={tools[tool].keyPrefix}
    />
  </div>

  {#if binding}
    <div class="mt-4 flex flex-wrap items-end gap-3">
      <label class="grid gap-1 text-sm">
        {t("Uncolored keys")}
        <input
          class="h-9 w-16 rounded-lg border border-white/15 bg-zinc-950 p-1"
          type="color"
          disabled={busy}
          bind:value={background}
          oninput={() => (confirmed = undefined)}
        />
      </label>
      {#if sent.length > 0}
        <label class="grid gap-1 text-sm">
          {t("Sent drawings")}
          <select
            class="rounded-lg border border-white/15 bg-zinc-950 p-2"
            disabled={busy}
            value=""
            onchange={(event) => {
              const { value } = event.currentTarget;
              event.currentTarget.value = "";
              if (value !== "") load(Number(value));
            }}
          >
            <option value="">{t("Load a drawing")}</option>
            {#each sent as entry, index (index)}
              <option value={index}>
                {new Date(entry.sentAt).toLocaleString(locale())}
              </option>
            {/each}
          </select>
        </label>
      {/if}
      {#if confirmed}
        <p class="text-sm text-amber-100">
          {t(
            "Send this drawing? It permanently replaces the per-key colors stored in the keyboard. Only drawings sent from this app can be sent again.",
          )}
        </p>
        <button
          type="button"
          class="rounded-lg bg-amber-300 px-4 py-2 text-sm font-medium text-zinc-950 disabled:opacity-50"
          disabled={blocked || busy}
          onclick={send}
        >
          {t("Replace the keyboard colors")}
        </button>
        <button
          type="button"
          class="rounded-lg border border-white/15 px-4 py-2 text-sm"
          onclick={() => (confirmed = undefined)}
        >
          {t("Back")}
        </button>
      {:else}
        <button
          type="button"
          class="rounded-lg border border-white/15 px-4 py-2 text-sm hover:bg-white/5 disabled:opacity-50"
          disabled={blocked || busy}
          onclick={prepare}
        >
          {t("Send drawing to the keyboard")}
        </button>
      {/if}
      {#if undoable}
        <button
          type="button"
          class="rounded-lg border border-white/15 px-4 py-2 text-sm hover:bg-white/5 disabled:opacity-50"
          disabled={blocked || busy}
          onclick={undo}
        >
          {t("Restore the previous lighting")}
        </button>
      {/if}
      {#if undoable || pending}
        <KeepLighting disabled={blocked} bind:busy {onkept} />
      {/if}
    </div>
    <p
      class="mt-3 text-sm text-zinc-200"
      role="status"
      aria-label={t("Per-key hardware feedback")}
    >
      {message}
    </p>
  {:else if available}
    <ReplaceConsent bind:allowed />
  {/if}
</section>
