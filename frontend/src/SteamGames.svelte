<script lang="ts">
  import { untrack } from "svelte";
  import { SvelteMap } from "svelte/reactivity";
  import { EFFECTS, LEVELS } from "./keyboard/engine";
  import KeepLighting from "./keyboard/KeepLighting.svelte";
  import { effectLabel } from "./menu";
  import {
    encodeSettings,
    parseSnapshot,
    settingOf,
    type GameId,
    type Service,
    type Setting,
    type Snapshot,
    type SteamGamesBinding,
  } from "./steam-games";

  let {
    binding,
    visible,
    blocked = false,
    onkept,
  }: {
    binding: SteamGamesBinding;
    visible: boolean;
    blocked?: boolean;
    onkept: () => void;
  } = $props();

  const settings = new SvelteMap<GameId, Setting>();
  let snapshot = $state.raw<Snapshot>();
  /** Revision the draft comes from, which can be older than the snapshot. */
  let draftRevision = "";
  let busy = $state(false);
  let dirty = $state(false);
  let message = $state("");

  const on = $derived(
    snapshot !== undefined &&
      (snapshot.service.enabled || snapshot.service.active),
  );
  const stopped = $derived(on && snapshot?.service.active === false);

  function describe({ installed, enabled, active, error }: Service): string {
    if (error) return `Unknown state: ${error}`;
    if (!installed)
      return "Not available: install the Debian package to use it.";
    if (enabled && active) return "On. It also starts with your session.";
    if (active) return "On until you log out.";
    if (enabled)
      return "Stopped. Close any “keyz games watch” terminal, then start it again.";
    return "Off. The games below change nothing until you turn it on.";
  }

  const refresh = (): Promise<void> => run("", () => binding.LoadGames());

  // Other panels can change what blocks game lighting. The draft is kept.
  $effect(() => {
    if (visible) untrack(() => void refresh());
  });

  function resume(): void {
    onkept();
    void refresh();
  }

  const reload = (): Promise<void> => {
    dirty = false;
    return refresh();
  };

  /** Runs one action at a time, then shows the state it returns. */
  async function run(
    done: string,
    action: () => Promise<unknown>,
  ): Promise<void> {
    if (busy) return;
    busy = true;
    message = "";
    try {
      show(await action());
      message = done;
    } catch (error) {
      message = `Failed: ${error instanceof Error ? error.message : String(error)}`;
      // A failed action can still have changed the service.
      await binding.LoadGames().then(show, () => undefined);
    } finally {
      busy = false;
    }
  }

  /** Unsaved choices are kept, with the revision they were made from. */
  function show(payload: unknown): void {
    snapshot = parseSnapshot(payload);
    if (!dirty) loadDraft(snapshot);
  }

  function loadDraft(saved: Snapshot): void {
    settings.clear();
    for (const [id, setting] of saved.settings) settings.set(id, setting);
    draftRevision = saved.revision;
  }

  function choose(id: GameId, option: string): void {
    dirty = true;
    if (option === "") {
      settings.delete(id);
      return;
    }
    settings.set(id, settingOf(option));
  }

  const save = (): Promise<void> =>
    run("Games saved.", async () => {
      const saved = await binding.SaveGames(
        draftRevision,
        encodeSettings(settings),
      );
      dirty = false;
      return saved;
    });

  const turn = (enabled: boolean): Promise<void> =>
    run(enabled ? "" : "Game lighting turned off.", () =>
      binding.SetGamesService(enabled),
    );
</script>

<section class="panel" aria-labelledby="steam-games-title">
  <h2 id="steam-games-title" class="text-lg font-medium">
    Lighting per Steam game
  </h2>
  <p class="mt-2 text-sm text-zinc-400">
    Experimental, wired USB only. The keyboard changes when a game starts, then
    returns to its usual lighting when the game closes. Some effects flash
    quickly.
  </p>

  {#if snapshot}
    {#if snapshot.blocked}
      <p class="mt-4 text-sm text-amber-100">
        A lighting change made from this app is still pending, which blocks game
        lighting. If the keyboard looks right, keep the current lighting.
        Otherwise, undo the change in Hardware lighting or follow the recovery
        instructions of the documentation.
      </p>
      <div class="mt-3 flex flex-wrap items-center gap-3">
        <KeepLighting disabled={blocked || busy} onkept={resume} />
      </div>
    {/if}

    <div class="mt-4 flex flex-wrap items-center gap-3">
      <button
        type="button"
        role="switch"
        aria-checked={on}
        disabled={busy ||
          (!on && (!snapshot.service.installed || snapshot.revision === ""))}
        onclick={() => turn(!on)}
      >
        Game lighting
      </button>
      {#if stopped}
        <button
          type="button"
          disabled={busy || snapshot.revision === ""}
          onclick={() => turn(true)}
        >
          Start again
        </button>
      {/if}
      <p class="text-sm text-zinc-300">{describe(snapshot.service)}</p>
    </div>

    {#if snapshot.error}
      <p class="mt-4 text-sm text-amber-100">
        The games file cannot be used and was left as it is: {snapshot.error}
      </p>
    {/if}

    {#if snapshot.games.length === 0}
      <p class="mt-4 text-sm text-zinc-300">No installed Steam game found.</p>
    {/if}
    <ul class="mt-4 grid gap-2 text-sm" aria-label="Steam games">
      {#each snapshot.games as { id, name } (id)}
        <li>
          <label class="flex flex-wrap items-center justify-between gap-3">
            {name}
            <select
              class="rounded-lg border border-white/15 bg-zinc-950 p-2"
              value={String(settings.get(id) ?? "")}
              disabled={busy || snapshot.error !== ""}
              onchange={({ currentTarget }) => choose(id, currentTarget.value)}
            >
              <option value="">Usual lighting</option>
              <optgroup label="Effect">
                {#each EFFECTS as effect (effect)}
                  <option value={effect}>{effectLabel(effect)}</option>
                {/each}
              </optgroup>
              <optgroup label="Brightness">
                {#each LEVELS as level (level)}
                  <option value={String(level)}>{level} %</option>
                {/each}
              </optgroup>
            </select>
          </label>
        </li>
      {/each}
    </ul>
  {/if}

  <div class="mt-4 flex flex-wrap items-center gap-3">
    {#if snapshot && !snapshot.error}
      <button type="button" disabled={busy || !dirty} onclick={save}>
        Save games
      </button>
    {/if}
    <button type="button" disabled={busy} onclick={reload}>
      {dirty ? "Discard changes and reload" : "Reload"}
    </button>
  </div>

  <p
    class="mt-3 text-sm text-zinc-200"
    role="status"
    aria-label="Steam games feedback"
  >
    {busy ? "Working…" : message}
  </p>
</section>

<style>
  button {
    border: 1px solid rgb(255 255 255 / 0.15);
    border-radius: 0.5rem;
    padding: 0.5rem 1rem;
    font-size: 0.875rem;
  }

  button[aria-checked="true"] {
    border-color: var(--color-accent);
  }

  button:disabled {
    opacity: 0.5;
  }
</style>
