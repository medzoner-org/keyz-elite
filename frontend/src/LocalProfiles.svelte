<script lang="ts">
  import { onMount } from "svelte";
  import type { Settings } from "./keyboard/engine";
  import {
    MAX_PROFILE_BYTES,
    parseExport,
    parseHistory,
    parseProfile,
    parseProfiles,
    readProfileFile,
    wailsProfiles,
    type LocalProfile,
    type Revision,
  } from "./local-profiles";

  let {
    draft,
    onload,
  }: { draft: Settings; onload: (settings: Settings) => void } = $props();
  let profiles = $state<LocalProfile[]>([]);
  let selectedID = $state("");
  let name = $state("");
  let history = $state<Revision[] | null>(null);
  let target = $state("");
  let confirmingDelete = $state(false);
  let busy = $state(false);
  let binding = $state<ReturnType<typeof wailsProfiles>>(null);
  let message = $state(
    "Local profiles require the desktop app. Simulation stays available.",
  );
  const selected = $derived(profiles.find(({ id }) => id === selectedID));
  const named = $derived(name.length > 0);

  const button =
    "rounded-lg border border-white/15 px-3 py-2 text-sm hover:bg-white/5 disabled:opacity-50";
  const field =
    "w-full rounded-lg border border-white/15 bg-zinc-950 p-2 text-sm";

  onMount(() => {
    binding = wailsProfiles();
    if (binding) refreshProfiles();
  });

  async function run(work: () => Promise<string>): Promise<void> {
    if (busy) return;
    busy = true;
    message = "Working…";
    try {
      message = await work();
    } catch (error) {
      const detail = error instanceof Error ? error.message : error;
      message =
        typeof detail === "string"
          ? `Local profile operation failed: ${detail.slice(0, 240)}`
          : "Local profile operation failed.";
    } finally {
      busy = false;
    }
  }

  function select(profile?: LocalProfile): void {
    selectedID = profile?.id ?? "";
    name = profile?.name ?? "";
    history = null;
    target = "";
    confirmingDelete = false;
  }

  function refreshProfiles(): void {
    const api = binding;
    if (!api) return;
    void run(async () => {
      profiles = parseProfiles(await api.List());
      select(profiles.find(({ id }) => id === selectedID));
      return profiles.length === 0
        ? "No local profiles yet."
        : "Local profiles are ready.";
    });
  }

  function saveEntry(value: unknown, previous?: LocalProfile): void {
    const entry = parseProfile(value);
    if (
      previous
        ? previous.id !== entry.id
        : profiles.some(({ id }) => id === entry.id)
    ) {
      throw new Error("Unexpected local profile identifier; refresh the list.");
    }
    profiles = [...profiles.filter(({ id }) => id !== entry.id), entry];
    select(entry);
  }

  function create(): void {
    const api = binding;
    if (!api || !named) return;
    void run(async () => {
      saveEntry(await api.Create(name, draft.effect, draft.level));
      return "Profile created from the simulation draft.";
    });
  }

  function edit(action: "save" | "rename" | "duplicate" | "restore"): void {
    const api = binding;
    const entry = selected;
    if (!api || !entry) return;
    const { id, revision } = entry;
    void run(async () => {
      switch (action) {
        case "save":
          saveEntry(
            await api.Save(id, revision, draft.effect, draft.level),
            entry,
          );
          return "Simulation draft saved to the local profile.";
        case "rename":
          saveEntry(await api.Rename(id, revision, name), entry);
          return "Profile renamed.";
        case "duplicate":
          saveEntry(await api.Duplicate(id, revision, name));
          return "Profile duplicated.";
        case "restore": {
          const previous = history?.find(({ revision }) => revision === target);
          if (!previous || previous.revision === revision)
            return "Choose an earlier revision.";
          saveEntry(await api.Restore(id, revision, previous.revision), entry);
          return "Revision restored to the local profile. Simulation unchanged.";
        }
      }
    });
  }

  function showHistory(): void {
    const api = binding;
    const entry = selected;
    if (!api || !entry) return;
    void run(async () => {
      history = null;
      target = "";
      const revisions = parseHistory(await api.History(entry.id));
      if (revisions[0].revision !== entry.revision) {
        throw new Error("The profile changed; refresh the list and try again.");
      }
      history = revisions;
      return "Profile history loaded. Choose an earlier revision to restore.";
    });
  }

  function remove(): void {
    const api = binding;
    const entry = selected;
    if (!api || !entry || !confirmingDelete) return;
    void run(async () => {
      confirmingDelete = false;
      await api.Delete(entry.id, entry.revision);
      profiles = profiles.filter(({ id }) => id !== entry.id);
      select();
      return "Profile and its history deleted.";
    });
  }

  function importFile(
    event: Event & { currentTarget: HTMLInputElement },
  ): void {
    const api = binding;
    const file = event.currentTarget.files?.[0];
    event.currentTarget.value = "";
    if (!api || !file) return;
    void run(async () => {
      saveEntry(await api.ImportJSON(await readProfileFile(file)));
      return "JSON profile imported. Simulation unchanged.";
    });
  }

  function exportFile(): void {
    const api = binding;
    const entry = selected;
    if (!api || !entry) return;
    void run(async () =>
      parseExport(await api.Export(entry.id, entry.revision))
        ? "JSON profile exported."
        : "Export cancelled.",
    );
  }

  function load(): void {
    if (!selected) return;
    onload({ level: selected.level, effect: selected.effect });
    message = "Profile loaded into the simulation draft. No USB write.";
  }
</script>

<section class="panel" aria-labelledby="local-profiles-title">
  <h2 id="local-profiles-title" class="text-lg font-medium">
    Local lighting profiles
  </h2>
  <p class="mt-2 text-sm text-zinc-400">
    Save or load the simulation draft. Profiles and history are stored locally;
    none of these actions writes to USB.
  </p>
  <p class="mt-2 text-sm">Current draft: {draft.effect}, {draft.level} %</p>

  {#if binding}
    <fieldset class="mt-4 grid gap-3" disabled={busy}>
      <legend class="sr-only">Manage local profiles</legend>
      <div class="grid gap-3 sm:grid-cols-2">
        <label class="text-sm" for="local-profile">
          Saved profile
          <select
            id="local-profile"
            class={field}
            value={selectedID}
            onchange={(event) =>
              select(
                profiles.find(({ id }) => id === event.currentTarget.value),
              )}
          >
            <option value="">Select a profile</option>
            {#each profiles as profile (profile.id)}
              <option value={profile.id}>
                {profile.name} — {profile.effect}, {profile.level} %
              </option>
            {/each}
          </select>
        </label>
        <label class="text-sm" for="local-profile-name">
          Profile name
          <input
            id="local-profile-name"
            class={field}
            bind:value={name}
            maxlength="32"
            aria-describedby="local-name-hint"
          />
          <span id="local-name-hint" class="text-xs text-zinc-400">
            Up to 32 UTF-8 bytes.
          </span>
        </label>
      </div>
      <div class="flex flex-wrap gap-2">
        <button class={button} disabled={!named} onclick={create}>
          Create from draft
        </button>
        <button class={button} disabled={!selected} onclick={load}>
          Load into simulation
        </button>
        <button
          class={button}
          disabled={!selected}
          onclick={() => edit("save")}
        >
          Save draft to profile
        </button>
        <button
          class={button}
          disabled={!selected || !named}
          onclick={() => edit("rename")}
        >
          Rename profile
        </button>
        <button
          class={button}
          disabled={!selected || !named}
          onclick={() => edit("duplicate")}
        >
          Duplicate profile
        </button>
      </div>
      <div class="flex flex-wrap gap-2">
        <button class={button} disabled={!selected} onclick={showHistory}>
          Show history
        </button>
        <button class={button} disabled={!selected} onclick={exportFile}>
          Export JSON
        </button>
        <button
          class={button}
          disabled={!selected || confirmingDelete}
          onclick={() => (confirmingDelete = true)}
        >
          Delete profile
        </button>
        <button class={button} onclick={refreshProfiles}>
          Refresh profiles
        </button>
      </div>
      {#if confirmingDelete && selected}
        <div class="rounded-lg border border-amber-400/40 p-3 text-sm">
          <p>
            Delete “{selected.name}” and its local history? This cannot be
            undone.
          </p>
          <button class={button} onclick={remove}>Confirm deletion</button>
          <button class={button} onclick={() => (confirmingDelete = false)}>
            Keep profile
          </button>
        </div>
      {/if}
      {#if history}
        <div class="grid gap-2">
          <label class="text-sm" for="local-revision">
            Profile history
            <select id="local-revision" class={field} bind:value={target}>
              <option value="">Select an earlier revision</option>
              {#each history as revision (revision.revision)}
                <option
                  value={revision.revision}
                  disabled={revision.revision === selected?.revision}
                >
                  {revision.revision} — {revision.name} · {revision.effect}, {revision.level}
                  %{revision.revision === selected?.revision
                    ? " (current)"
                    : ""}
                </option>
              {/each}
            </select>
          </label>
          <button
            class="{button} justify-self-start"
            disabled={!target}
            onclick={() => edit("restore")}
          >
            Restore revision
          </button>
        </div>
      {/if}
      <label class="text-sm" for="local-profile-import">
        Import JSON profile (up to {MAX_PROFILE_BYTES} bytes)
        <input
          id="local-profile-import"
          class={field}
          type="file"
          accept=".json,application/json"
          onchange={importFile}
        />
      </label>
    </fieldset>
  {/if}

  <p
    class="mt-3 text-sm text-zinc-200"
    role="status"
    aria-label="Local profile feedback"
  >
    {message}
  </p>
</section>
