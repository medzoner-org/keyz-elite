<script lang="ts">
  import { t } from "./i18n.svelte";
  import {
    MAX_CODE,
    MAX_CYCLES,
    MAX_DELAY,
    MAX_DURATION,
    MAX_EVENTS,
    integer,
    isMacroPlan,
    isRecord,
    planFailure,
    type Action,
    type InputPlanner,
    type MacroEvent,
    type MacroPlan,
  } from "./input-planner";
  import { keys, type Key } from "./keyboard/model";

  let { planner }: { planner: InputPlanner } = $props();

  const MACRO_FORMAT = "keyz-macro-v1";
  const MAX_DOCUMENT = 8192;
  const MAX_SAVED_MACROS = 16;

  type DraftEvent = {
    id: number;
    code: number | undefined;
    action: Action;
    delay_ms: number | undefined;
  };
  type Preview = { plan: MacroPlan; trigger?: Key };
  type Assignment = { key: Key; plan: MacroPlan };
  type SavedMacro = { id: string; name: string; document: string };
  type DocumentAction = "import" | "export" | "save" | "load";

  let busy = $state(false);
  let message = $state("");
  let preview = $state<Preview>();
  let triggerId = $state("");
  let assignment = $state.raw<Assignment>();
  let macroId = $state("demo-f5");
  let macroName = $state(t("Demo F5"));
  let documentText = $state("");
  let documentMessage = $state("");
  let documentFailed = $state(false);
  let collection = $state.raw<readonly SavedMacro[]>([]);
  let collectionRevision = $state("");
  let selectedMacroId = $state("");
  const selectedMacro = $derived(
    collection.find((macro) => macro.id === selectedMacroId),
  );
  let cycles = $state<number | undefined>(1);
  let nextId = 3;
  let draft = $state<DraftEvent[]>([
    { id: 1, code: 63, action: 1, delay_ms: 0 },
    { id: 2, code: 63, action: 0, delay_ms: 100 },
  ]);

  async function showPlan(calculate: () => Promise<Preview>): Promise<void> {
    if (busy) return;
    busy = true;
    message = "";
    preview = undefined;
    try {
      preview = await calculate();
    } catch (error) {
      message = planFailure(error);
    } finally {
      busy = false;
    }
  }

  function calculateMacro(event: SubmitEvent): void {
    event.preventDefault();
    void showPlan(async () => ({ plan: await planDraft() }));
  }

  async function planDraft(): Promise<MacroPlan> {
    const count = cycles;
    if (!integer(count, 1, MAX_CYCLES))
      throw new Error(t("enter between 1 and {0} cycles.", MAX_CYCLES));
    const events: MacroEvent[] = [];
    let cycleDuration = 0;
    for (const [index, row] of draft.entries()) {
      if (
        !integer(row.code, 1, MAX_CODE) ||
        !integer(row.delay_ms, 0, MAX_DELAY)
      )
        throw new Error(t("event {0}: invalid code or delay.", index + 1));
      events.push({
        code: row.code,
        action: row.action,
        delay_ms: row.delay_ms,
      });
      cycleDuration += row.delay_ms;
    }
    if (count * cycleDuration > MAX_DURATION)
      throw new Error(t("the total duration exceeds {0} ms.", MAX_DURATION));
    const plan = await planner.Macro(events, count);
    if (!isMacroPlan(plan, events.length * count))
      throw new Error(t("invalid macro response."));
    return plan;
  }

  function assignDraft(): void {
    const key = keys.find((item) => item.id === triggerId);
    if (!key) return;
    void showPlan(async () => {
      const plan = await planDraft();
      assignment = { key, plan };
      return { plan };
    });
  }

  function previewAssignment(): void {
    if (!assignment || busy) return;
    message = "";
    preview = { plan: assignment.plan, trigger: assignment.key };
  }

  function clearAssignment(): void {
    assignment = undefined;
    if (preview?.trigger) preview = undefined;
  }

  function addEvent(): void {
    if (busy || draft.length >= MAX_EVENTS) return;
    draft.push({ id: nextId++, code: 63, action: 1, delay_ms: 0 });
  }

  function readDocument(text: string) {
    const value: unknown = JSON.parse(text);
    if (
      !isRecord(value) ||
      value.format !== MACRO_FORMAT ||
      typeof value.id !== "string" ||
      value.id.length > 48 ||
      typeof value.name !== "string" ||
      value.name.length > 100 ||
      !integer(value.cycles, 1, MAX_CYCLES) ||
      !Array.isArray(value.events) ||
      value.events.length < 1 ||
      value.events.length > MAX_EVENTS
    )
      throw new Error(t("invalid macro document response"));
    const events: MacroEvent[] = [];
    for (const event of value.events as unknown[]) {
      if (
        !isRecord(event) ||
        !integer(event.code, 1, MAX_CODE) ||
        (event.action !== 0 && event.action !== 1) ||
        !integer(event.delay_ms, 0, MAX_DELAY)
      )
        throw new Error(t("invalid macro event response"));
      events.push({
        code: event.code,
        action: event.action,
        delay_ms: event.delay_ms,
      });
    }
    return { id: value.id, name: value.name, cycles: value.cycles, events };
  }

  function saveMacro(macro: SavedMacro): void {
    if (collection.some(({ id }) => id === macro.id))
      throw new Error(t("that macro ID is already in the collection."));
    if (collection.length >= MAX_SAVED_MACROS)
      throw new Error(
        t("the collection is limited to {0} macros.", MAX_SAVED_MACROS),
      );
    collection = [...collection, macro];
    selectedMacroId = macro.id;
  }

  function removeMacro(): void {
    if (busy || !selectedMacro) return;
    collection = collection.filter(({ id }) => id !== selectedMacroId);
    selectedMacroId = "";
    documentFailed = false;
    documentMessage = t("Macro removed from the session collection.");
  }

  function isRevision(value: unknown): value is string {
    return (
      typeof value === "string" &&
      value.length === 64 &&
      /^[0-9a-f]+$/.test(value) &&
      /[1-9a-f]/.test(value)
    );
  }

  function isDocument(value: unknown): value is string {
    return (
      typeof value === "string" &&
      value.length <= MAX_DOCUMENT &&
      new TextEncoder().encode(value).length <= MAX_DOCUMENT
    );
  }

  function replaceCollection(value: unknown): void {
    if (
      !isRecord(value) ||
      (value.revision !== "" && !isRevision(value.revision)) ||
      !Array.isArray(value.documents) ||
      value.documents.length > MAX_SAVED_MACROS ||
      (value.revision === "" && value.documents.length !== 0)
    )
      throw new Error(t("invalid saved collection response"));
    const next = new Map<string, SavedMacro>();
    for (const document of value.documents as unknown[]) {
      if (!isDocument(document))
        throw new Error(t("invalid saved macro document"));
      const { id, name } = readDocument(document);
      if (next.has(id)) throw new Error(t("duplicate saved macro ID"));
      next.set(id, { id, name, document });
    }
    collection = [...next.values()];
    collectionRevision = value.revision;
    selectedMacroId = "";
  }

  function loadStoredCollection(): void {
    const load = planner.LoadMacroCollection;
    if (!load) return;
    void withDocumentFeedback(async () => {
      replaceCollection(await load());
      documentMessage = t("Saved collection loaded into the session.");
    });
  }

  function saveStoredCollection(): void {
    const save = planner.SaveMacroCollection;
    if (!save) return;
    void withDocumentFeedback(async () => {
      const revision = await save(
        collectionRevision,
        collection.map(({ document }) => document),
      );
      if (!isRevision(revision))
        throw new Error(t("invalid save revision; reload before saving"));
      collectionRevision = revision;
      documentMessage = t("Collection saved on this computer.");
    });
  }

  async function exchangeDocument(action: DocumentAction): Promise<void> {
    const normalize = planner.NormalizeMacro;
    if (!normalize) return;
    await withDocumentFeedback(async () => {
      const existing = action === "load" ? selectedMacro?.document : undefined;
      if (action === "load" && existing === undefined) return;
      const text =
        existing ??
        (action === "import"
          ? documentText
          : JSON.stringify({
              format: MACRO_FORMAT,
              id: macroId,
              name: macroName,
              cycles,
              events: draft.map(({ code, action, delay_ms }) => ({
                code,
                action,
                delay_ms,
              })),
            }));
      if (!isDocument(text))
        throw new Error(t("macro document exceeds 8192 bytes"));
      const normalized = await normalize(text);
      if (!isDocument(normalized))
        throw new Error(t("invalid macro document response"));
      const loaded = readDocument(normalized);
      if (action === "save") {
        saveMacro({ id: loaded.id, name: loaded.name, document: normalized });
        documentMessage = t("Macro added to the session collection.");
        return;
      }
      if (action === "import" || action === "load") {
        macroId = loaded.id;
        macroName = loaded.name;
        cycles = loaded.cycles;
        draft = loaded.events.map((event) => ({ ...event, id: nextId++ }));
        preview = undefined;
        message = "";
      }
      documentText = normalized;
      documentMessage =
        action === "export"
          ? t("Validated JSON is ready to copy.")
          : t("Macro loaded into the editor.");
    });
  }

  async function withDocumentFeedback(
    operation: () => Promise<void>,
  ): Promise<void> {
    if (busy) return;
    busy = true;
    documentMessage = "";
    documentFailed = false;
    try {
      await operation();
    } catch (error) {
      const detail = error instanceof Error ? error.message : error;
      documentFailed = true;
      documentMessage =
        typeof detail === "string"
          ? t("Macro document unavailable: {0}", detail.slice(0, 240))
          : t("Macro document unavailable.");
    } finally {
      busy = false;
    }
  }
</script>

<section class="panel" aria-labelledby="offline-macros-title" aria-busy={busy}>
  <h2 id="offline-macros-title" class="text-lg font-medium">
    {t("Offline macros")}
  </h2>
  <p class="mt-2 text-sm text-zinc-400">
    {t(
      "No keyboard is required or queried. Plans use Linux codes; no macro event is ever executed.",
    )}
  </p>
  <form id="macro-sequence" class="mt-6" onsubmit={calculateMacro} novalidate>
    <fieldset disabled={busy}>
      <legend class="font-medium">{t("Macro sequence")}</legend>
      <p class="my-2 text-sm text-zinc-400">
        {t(
          "At most {0} events per cycle, at most {1} cycles, a delay of 0 to {2} ms per event, and a total duration of at most {3} ms.",
          MAX_EVENTS,
          MAX_CYCLES,
          MAX_DELAY,
          MAX_DURATION,
        )}
      </p>
      <ol class="grid gap-3">
        {#each draft as row, index (row.id)}
          <li class="flex flex-wrap items-end gap-3">
            <label>
              {t("Linux code {0}", index + 1)}
              <input
                type="number"
                min="1"
                max={MAX_CODE}
                step="1"
                bind:value={row.code}
              />
            </label>
            <label>
              {t("Action {0}", index + 1)}
              <select bind:value={row.action}>
                <option value={1}>{t("Press (1)")}</option>
                <option value={0}>{t("Release (0)")}</option>
              </select>
            </label>
            <label>
              {t("Delay {0} (ms)", index + 1)}
              <input
                type="number"
                min="0"
                max={MAX_DELAY}
                step="1"
                bind:value={row.delay_ms}
              />
            </label>
            <button
              type="button"
              aria-label={t("Remove event {0}", index + 1)}
              disabled={draft.length === 1}
              onclick={() =>
                (draft = draft.filter((item) => item.id !== row.id))}
            >
              {t("Remove")}
            </button>
          </li>
        {/each}
      </ol>
      <div class="mt-4 flex flex-wrap items-end gap-3">
        <button
          type="button"
          disabled={draft.length >= MAX_EVENTS}
          onclick={addEvent}
        >
          {t("Add an event")}
        </button>
        <label>
          {t("Cycles")}
          <input
            type="number"
            min="1"
            max={MAX_CYCLES}
            step="1"
            bind:value={cycles}
          />
        </label>
        <button type="submit">{t("Calculate the macro plan")}</button>
      </div>
    </fieldset>
  </form>

  <fieldset id="macro-trigger" class="mt-6 grid gap-3" disabled={busy}>
    <legend class="font-medium">{t("Simulated macro assignment")}</legend>
    <p class="text-sm text-zinc-400">
      {t(
        "Assign a snapshot of this draft to one diagram key. Preview from this panel only; pressing the key on a real keyboard does not trigger it. The assignment is not saved.",
      )}
    </p>
    <div class="flex flex-wrap items-end gap-3">
      <label>
        {t("Diagram trigger key")}
        <select bind:value={triggerId}>
          <option value="">{t("Choose a key")}</option>
          {#each keys as key (key.id)}
            <option value={key.id}>{key.name} ({key.id})</option>
          {/each}
        </select>
      </label>
      <button type="button" disabled={!triggerId} onclick={assignDraft}>
        {t("Assign draft")}
      </button>
      {#if assignment}
        <button type="button" onclick={previewAssignment}>
          {t("Preview assigned macro")}
        </button>
        <button type="button" onclick={clearAssignment}>
          {t("Clear assignment")}
        </button>
      {/if}
    </div>
    {#if assignment}
      <p class="text-sm" aria-live="polite">
        {t(
          "Assigned diagram key: {0} ({1}).",
          assignment.key.name,
          assignment.key.id,
        )}
      </p>
    {/if}
  </fieldset>

  {#if planner.NormalizeMacro}
    <fieldset id="macro-document" class="mt-6 grid gap-3" disabled={busy}>
      <legend class="font-medium">{t("Portable macro document")}</legend>
      <p class="text-sm text-zinc-400">
        {t(
          "Paste a v1 document to load it, or export the current draft and copy its JSON. Nothing is saved automatically.",
        )}
      </p>
      <div class="flex flex-wrap gap-3">
        <label>
          {t("Macro ID")}
          <input bind:value={macroId} maxlength="48" />
        </label>
        <label>
          {t("Macro name")}
          <input bind:value={macroName} maxlength="100" />
        </label>
      </div>
      <label>
        {t("Macro JSON")}
        <textarea
          class="rounded-lg border p-2 font-mono"
          rows="4"
          maxlength={MAX_DOCUMENT}
          bind:value={documentText}></textarea>
      </label>
      <div class="flex flex-wrap gap-3">
        <button type="button" onclick={() => void exchangeDocument("import")}>
          {t("Load macro JSON")}
        </button>
        <button type="button" onclick={() => void exchangeDocument("export")}>
          {t("Export macro JSON")}
        </button>
      </div>
    </fieldset>
    <fieldset id="macro-collection" class="mt-6 grid gap-3" disabled={busy}>
      <legend class="font-medium">{t("Session macro collection")}</legend>
      <p class="text-sm text-zinc-400">
        {t(
          "Keep up to {0} validated drafts during this session. Nothing here is automatically saved or restored.",
          MAX_SAVED_MACROS,
        )}
      </p>
      <div class="flex flex-wrap items-end gap-3">
        <label>
          {t("Saved macro")}
          <select bind:value={selectedMacroId}>
            <option value="">{t("Choose a macro")}</option>
            {#each collection as macro (macro.id)}
              <option value={macro.id}>{macro.name} ({macro.id})</option>
            {/each}
          </select>
        </label>
        <button type="button" onclick={() => void exchangeDocument("save")}>
          {t("Add draft to collection")}
        </button>
        <button
          type="button"
          onclick={() => void exchangeDocument("load")}
          disabled={!selectedMacro}
        >
          {t("Load saved macro")}
        </button>
        <button type="button" onclick={removeMacro} disabled={!selectedMacro}>
          {t("Remove saved macro")}
        </button>
      </div>
      {#if planner.LoadMacroCollection && planner.SaveMacroCollection}
        <p class="text-sm text-zinc-400">
          {t(
            "Loading replaces the session collection, but not the current draft or simulated assignment. Saving writes only the collection.",
          )}
        </p>
        <div class="flex flex-wrap gap-3">
          <button type="button" onclick={loadStoredCollection}>
            {collection.length === 0
              ? t("Load collection from disk")
              : t("Replace session with collection from disk")}
          </button>
          <button
            type="button"
            onclick={saveStoredCollection}
            disabled={collection.length === 0 && collectionRevision === ""}
          >
            {t("Save collection to disk")}
          </button>
        </div>
      {/if}
    </fieldset>
    {#if documentMessage}
      <p role={documentFailed ? "alert" : "status"} class="mt-3 text-sm">
        {documentMessage}
      </p>
    {/if}
  {/if}

  {#if busy}
    <p class="mt-4 text-sm" role="status">{t("Working…")}</p>
  {/if}
  {#if message}
    <p class="mt-4 text-sm text-amber-100" role="alert">{message}</p>
  {/if}
  {#if preview}
    <div class="mt-4 text-sm">
      {#if preview.trigger}
        <p>
          {t(
            "Simulated trigger: {0} ({1}).",
            preview.trigger.name,
            preview.trigger.id,
          )}
        </p>
      {/if}
      <p role="status">
        {t("Planned duration: {0} ms", preview.plan.duration_ms)}
      </p>
      <ol
        class="mt-2 list-inside list-decimal"
        aria-label={t("Planned events")}
      >
        {#each preview.plan.events as event}
          <li>
            {t(
              "{0} ms — {1}, code {2}",
              event.at_ms,
              event.action === 1 ? t("press") : t("release"),
              event.code,
            )}
          </li>
        {/each}
      </ol>
    </div>
  {/if}
</section>

<style>
  label {
    display: grid;
    gap: 0.25rem;
    font-size: 0.875rem;
  }

  button,
  input,
  select {
    border: 1px solid currentColor;
    border-radius: 0.5rem;
    padding: 0.5rem;
    font-size: 0.875rem;
  }

  input {
    width: 7rem;
  }

  select {
    background: var(--color-zinc-900);
  }

  :is(button, input, select):disabled {
    opacity: 0.5;
  }
</style>
