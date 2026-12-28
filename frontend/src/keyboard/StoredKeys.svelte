<script lang="ts">
  import { onMount } from "svelte";
  import { SvelteMap } from "svelte/reactivity";
  import { keys, type Key } from "./model";
  import {
    KEYS_NOT_SAVED,
    encodeConfiguration,
    keysFailure,
    parseCollection,
    parseConfiguration,
    type Choice,
    type StoredKeysBinding,
    type StoredMacro,
    type Target,
  } from "./stored-keys";

  let {
    binding,
    loadCollection,
    selected,
    blocked = false,
    busy = $bindable(false),
  }: {
    binding: StoredKeysBinding;
    loadCollection?: () => Promise<unknown>;
    selected: Key | null;
    blocked?: boolean;
    busy?: boolean;
  } = $props();

  type Pending = { document: string; reset: boolean };

  const labels = new Map(keys.map(({ id, name }) => [id, name]));
  const targets = new SvelteMap<Key["id"], Target>();
  const macros = new SvelteMap<StoredMacro["id"], StoredMacro>();
  let choices = $state.raw<Choice[]>([]);
  let ready = $state(false);
  let loading = $state(false);
  let pending = $state.raw<Pending>();
  let message = $state("");

  const choiceById = $derived(new Map(choices.map((c) => [c.id, c])));
  const labelByCode = $derived(
    new Map(choices.map(({ id, code }) => [code, labels.get(id)])),
  );
  const assignable = $derived(
    selected !== null && choiceById.get(selected.id)?.assignable === true,
  );
  const value = $derived(selected ? optionOf(targets.get(selected.id)) : "");

  onMount(() => void load());

  async function load(): Promise<void> {
    try {
      const saved = parseConfiguration(await binding.KeysConfiguration());
      choices = saved.choices;
      for (const macro of saved.macros) macros.set(macro.id, macro);
      for (const [id, target] of saved.targets) targets.set(id, target);
    } catch {
      message = "The last sent configuration is unavailable.";
      return;
    }
    // A macro already sent keeps its content until an explicit reload.
    await loadMacros(false);
    ready = true;
  }

  async function loadMacros(replace: boolean): Promise<void> {
    if (!loadCollection || loading) return;
    loading = true;
    pending = undefined;
    try {
      const collection = parseCollection(await loadCollection());
      if (replace) dropUnusedMacros();
      for (const macro of collection)
        if (replace || !macros.has(macro.id)) macros.set(macro.id, macro);
    } catch {
      message = "The saved macro collection is unavailable.";
    } finally {
      loading = false;
    }
  }

  /** Macros still assigned stay, even if the collection lost them. */
  function dropUnusedMacros(): void {
    const used = new Set([...targets.values()].map(optionOf));
    for (const id of [...macros.keys()])
      if (!used.has(optionOf({ macro: id }))) macros.delete(id);
  }

  function optionOf(target: Target | undefined): string {
    if (!target) return "";
    return "macro" in target ? `macro:${target.macro}` : `key:${target.key}`;
  }

  function describe(target: Target): string {
    if ("macro" in target)
      return `macro ${macros.get(target.macro)?.name ?? target.macro}`;
    return labelByCode.get(target.key) ?? `Linux code ${target.key}`;
  }

  function assign(event: Event): void {
    if (!selected) return;
    const option = (event.currentTarget as HTMLSelectElement).value;
    pending = undefined;
    if (option === "") {
      targets.delete(selected.id);
      return;
    }
    const at = option.indexOf(":") + 1;
    const name = option.slice(at);
    targets.set(
      selected.id,
      option.startsWith("macro:") ? { macro: name } : { key: Number(name) },
    );
  }

  function remove(id: Key["id"]): void {
    pending = undefined;
    targets.delete(id);
  }

  function prepare(reset: boolean): void {
    pending = {
      document: encodeConfiguration(reset ? [] : targets, macros.values()),
      reset,
    };
  }

  async function send(): Promise<void> {
    if (!pending || blocked || busy) return;
    const { document, reset } = pending;
    pending = undefined;
    busy = true;
    message = "Sending…";
    try {
      if ((await binding.ApplyKeys(document)) !== true) throw new Error();
      if (reset) targets.clear();
      message = reset
        ? "Factory keys sent. The readable part was verified."
        : "Keys and macros stored. The readable part was verified.";
    } catch (error) {
      const code = error instanceof Error ? error.message : error;
      if (reset && code === KEYS_NOT_SAVED) targets.clear();
      message = keysFailure(error);
    } finally {
      busy = false;
    }
  }
</script>

<section class="panel" aria-labelledby="stored-keys-title">
  <h2 id="stored-keys-title" class="text-lg font-medium">
    Keys in the keyboard
  </h2>
  <p class="mt-2 text-sm text-zinc-400">
    Experimental, wired USB only. The keyboard runs these keys and macros by
    itself. The list starts from the last configuration verified from this
    computer, not from a reading of the keyboard. Keep its WIN/IOS switch on
    WIN.
  </p>

  {#if ready}
    <div class="mt-4 flex flex-wrap items-end gap-3">
      {#if !selected}
        <p class="text-sm text-zinc-300">
          Select a key on the diagram to change it.
        </p>
      {:else if !assignable}
        <p class="text-sm text-amber-100">
          {selected.name} cannot be changed: its setting cannot be verified.
        </p>
      {:else}
        <label class="grid gap-1 text-sm">
          Action of {selected.name}
          <select
            class="rounded-lg border border-white/15 bg-zinc-950 p-2"
            {value}
            disabled={busy}
            onchange={assign}
          >
            <option value="">Factory action</option>
            <optgroup label="Keys">
              {#each keys as key (key.id)}
                {const choice = $derived(choiceById.get(key.id))}
                {#if choice}
                  <option value={`key:${choice.code}`}>{key.name}</option>
                {/if}
              {/each}
            </optgroup>
            {#if macros.size > 0}
              <optgroup label="Macros">
                {#each macros.values() as macro (macro.id)}
                  <option value={`macro:${macro.id}`}>{macro.name}</option>
                {/each}
              </optgroup>
            {/if}
          </select>
        </label>
      {/if}
      {#if loadCollection}
        <button
          type="button"
          disabled={busy || loading}
          onclick={() => loadMacros(true)}
        >
          Reload saved macros
        </button>
      {/if}
    </div>

    {#if targets.size > 0}
      <ul class="mt-4 grid gap-2 text-sm" aria-label="Changed keys">
        {#each targets as [id, target] (id)}
          <li class="flex items-center gap-3">
            <span>{labels.get(id) ?? id} → {describe(target)}</span>
            <button
              type="button"
              aria-label={`Remove ${labels.get(id) ?? id}`}
              disabled={busy}
              onclick={() => remove(id)}
            >
              Remove
            </button>
          </li>
        {/each}
      </ul>
    {/if}

    <div class="mt-4 flex flex-wrap items-center gap-3">
      {#if pending}
        <p class="text-sm text-amber-100">
          {pending.reset
            ? "Restore the factory keys?"
            : "Store these keys in the keyboard?"} This replaces every assignment
          and macro already stored, including those made with other software. They
          cannot be fully backed up.
        </p>
        <button type="button" disabled={blocked || busy} onclick={send}>
          Replace the keyboard keys
        </button>
        <button type="button" onclick={() => (pending = undefined)}>
          Back
        </button>
      {:else}
        <button
          type="button"
          disabled={blocked || busy || loading || targets.size === 0}
          onclick={() => prepare(false)}
        >
          Send keys to the keyboard
        </button>
        <button
          type="button"
          disabled={blocked || busy || loading}
          onclick={() => prepare(true)}
        >
          Restore factory keys
        </button>
      {/if}
    </div>
  {/if}

  <p
    class="mt-3 text-sm text-zinc-200"
    role="status"
    aria-label="Stored keys feedback"
  >
    {message}
  </p>
</section>

<style>
  button {
    border: 1px solid rgb(255 255 255 / 0.15);
    border-radius: 0.5rem;
    padding: 0.5rem 1rem;
    font-size: 0.875rem;
  }

  button:disabled {
    opacity: 0.5;
  }
</style>
