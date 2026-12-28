<script lang="ts">
  import { msg, t } from "./i18n.svelte";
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
  let message = $state<string>(
    msg("Local profiles require the desktop app. Simulation stays available."),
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
    message = msg("Working…");
    try {
      message = await work();
    } catch (error) {
      const detail = error instanceof Error ? error.message : error;
      message =
        typeof detail === "string"
          ? t("Local profile operation failed: {0}", detail.slice(0, 240))
          : msg("Local profile operation failed.");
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
        ? msg("No local profiles yet.")
        : msg("Local profiles are ready.");
    });
  }

  function saveEntry(value: unknown, previous?: LocalProfile): void {
    const entry = parseProfile(value);
    if (
      previous
        ? previous.id !== entry.id
        : profiles.some(({ id }) => id === entry.id)
    ) {
      throw new Error(
        t("Unexpected local profile identifier; refresh the list."),
      );
    }
    profiles = [...profiles.filter(({ id }) => id !== entry.id), entry];
    select(entry);
  }

  function create(): void {
    const api = binding;
    if (!api || !named) return;
    void run(async () => {
      saveEntry(await api.Create(name, draft.effect, draft.level));
      return msg("Profile created from the simulation draft.");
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
          return msg("Simulation draft saved to the local profile.");
        case "rename":
          saveEntry(await api.Rename(id, revision, name), entry);
          return msg("Profile renamed.");
        case "duplicate":
          saveEntry(await api.Duplicate(id, revision, name));
          return msg("Profile duplicated.");
        case "restore": {
          const previous = history?.find(({ revision }) => revision === target);
          if (!previous || previous.revision === revision)
            return msg("Choose an earlier revision.");
          saveEntry(await api.Restore(id, revision, previous.revision), entry);
          return msg(
            "Revision restored to the local profile. Simulation unchanged.",
          );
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
        throw new Error(
          t("The profile changed; refresh the list and try again."),
        );
      }
      history = revisions;
      return msg(
        "Profile history loaded. Choose an earlier revision to restore.",
      );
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
      return msg("Profile and its history deleted.");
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
      return msg("JSON profile imported. Simulation unchanged.");
    });
  }

  function exportFile(): void {
    const api = binding;
    const entry = selected;
    if (!api || !entry) return;
    void run(async () =>
      parseExport(await api.Export(entry.id, entry.revision))
        ? msg("JSON profile exported.")
        : msg("Export cancelled."),
    );
  }

  function load(): void {
    if (!selected) return;
    onload({ level: selected.level, effect: selected.effect });
    message = msg("Profile loaded into the simulation draft. No USB write.");
  }
</script>

<section class="panel" aria-labelledby="local-profiles-title">
  <h2 id="local-profiles-title" class="text-lg font-medium">
    {t("Local lighting profiles")}
  </h2>
  <p class="mt-2 text-sm text-zinc-400">
    {t(
      "Save or load the simulation draft. Profiles and history are stored locally; none of these actions writes to USB.",
    )}
  </p>
  <p class="mt-2 text-sm">
    {t("Current draft: {0}, {1} %", draft.effect, draft.level)}
  </p>

  {#if binding}
    <fieldset class="mt-4 grid gap-3" disabled={busy}>
      <legend class="sr-only">{t("Manage local profiles")}</legend>
      <div class="grid gap-3 sm:grid-cols-2">
        <label class="text-sm" for="local-profile">
          {t("Saved profile")}
          <select
            id="local-profile"
            class={field}
            value={selectedID}
            onchange={(event) =>
              select(
                profiles.find(({ id }) => id === event.currentTarget.value),
              )}
          >
            <option value="">{t("Select a profile")}</option>
            {#each profiles as profile (profile.id)}
              <option value={profile.id}>
                {profile.name} — {profile.effect}, {profile.level} %
              </option>
            {/each}
          </select>
        </label>
        <label class="text-sm" for="local-profile-name">
          {t("Profile name")}
          <input
            id="local-profile-name"
            class={field}
            bind:value={name}
            maxlength="32"
            aria-describedby="local-name-hint"
          />
          <span id="local-name-hint" class="text-xs text-zinc-400">
            {t("Up to 32 UTF-8 bytes.")}
          </span>
        </label>
      </div>
      <div class="flex flex-wrap gap-2">
        <button class={button} disabled={!named} onclick={create}>
          {t("Create from draft")}
        </button>
        <button class={button} disabled={!selected} onclick={load}>
          {t("Load into simulation")}
        </button>
        <button
          class={button}
          disabled={!selected}
          onclick={() => edit("save")}
        >
          {t("Save draft to profile")}
        </button>
        <button
          class={button}
          disabled={!selected || !named}
          onclick={() => edit("rename")}
        >
          {t("Rename profile")}
        </button>
        <button
          class={button}
          disabled={!selected || !named}
          onclick={() => edit("duplicate")}
        >
          {t("Duplicate profile")}
        </button>
      </div>
      <div class="flex flex-wrap gap-2">
        <button class={button} disabled={!selected} onclick={showHistory}>
          {t("Show history")}
        </button>
        <button class={button} disabled={!selected} onclick={exportFile}>
          {t("Export JSON")}
        </button>
        <button
          class={button}
          disabled={!selected || confirmingDelete}
          onclick={() => (confirmingDelete = true)}
        >
          {t("Delete profile")}
        </button>
        <button class={button} onclick={refreshProfiles}>
          {t("Refresh profiles")}
        </button>
      </div>
      {#if confirmingDelete && selected}
        <div class="rounded-lg border border-amber-400/40 p-3 text-sm">
          <p>
            {t(
              "Delete “{0}” and its local history? This cannot be undone.",
              selected.name,
            )}
          </p>
          <button class={button} onclick={remove}>
            {t("Confirm deletion")}
          </button>
          <button class={button} onclick={() => (confirmingDelete = false)}>
            {t("Keep profile")}
          </button>
        </div>
      {/if}
      {#if history}
        <div class="grid gap-2">
          <label class="text-sm" for="local-revision">
            {t("Profile history")}
            <select id="local-revision" class={field} bind:value={target}>
              <option value="">{t("Select an earlier revision")}</option>
              {#each history as revision (revision.revision)}
                <option
                  value={revision.revision}
                  disabled={revision.revision === selected?.revision}
                >
                  {revision.revision} — {revision.name} · {revision.effect}, {revision.level}
                  %{revision.revision === selected?.revision
                    ? ` ${t("(current)")}`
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
            {t("Restore revision")}
          </button>
        </div>
      {/if}
      <label class="text-sm" for="local-profile-import">
        {t("Import JSON profile (up to {0} bytes)", MAX_PROFILE_BYTES)}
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
    aria-label={t("Local profile feedback")}
  >
    {t(message)}
  </p>
</section>
