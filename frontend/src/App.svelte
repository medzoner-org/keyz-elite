<script lang="ts">
  import { LOCALES, locale, msg, setLocale, t } from "./i18n.svelte";
  import { onDestroy, onMount, tick } from "svelte";
  import About from "./About.svelte";
  import { isExperimental, loadDetails } from "./about";
  import Keyboard from "./keyboard/Keyboard.svelte";
  import AudioRGBPreview from "./keyboard/AudioRGBPreview.svelte";
  import RGBDraft from "./keyboard/RGBDraft.svelte";
  import HardwareApply from "./keyboard/HardwareApply.svelte";
  import InputPlanning from "./InputPlanning.svelte";
  import LocalProfiles from "./LocalProfiles.svelte";
  import SteamGames from "./SteamGames.svelte";
  import { wailsProfiles } from "./local-profiles";
  import { steamGames, type SteamGamesBinding } from "./steam-games";
  import ReplaceConsent from "./keyboard/ReplaceConsent.svelte";
  import { replaceAllowed } from "./keyboard/replace-consent";
  import StoredKeys from "./keyboard/StoredKeys.svelte";
  import {
    wailsStoredKeys,
    type StoredKeysBinding,
  } from "./keyboard/stored-keys";
  import Navigation from "./Navigation.svelte";
  import RemapPlanning from "./RemapPlanning.svelte";
  import { wailsInputPlanner, type InputPlanner } from "./input-planner";
  import { SECTIONS, effectLabel, type MenuItem, type SectionId } from "./menu";
  import { keys } from "./keyboard/model";
  import {
    FakeEngine,
    LEVELS,
    timeoutScheduler,
    type EngineView,
    type Phase,
    type Settings,
  } from "./keyboard/engine";
  import {
    StatusProbe,
    type ProbeState,
    wailsGateway,
  } from "./keyboard/device-status";
  import {
    HardwarePreview,
    flashes,
    targetLabel,
    type PreviewState,
  } from "./keyboard/hardware-preview";
  import {
    isAnimationTier,
    probeAnimation,
    wailsAnimationBindings,
    type AnimationProbeState,
    type AnimationTier,
  } from "./keyboard/hardware-animation";

  const PHASES: Record<Phase, string> = {
    simulation: msg("Simulation"),
    apercu: msg("Preview in progress"),
    application: msg("Applied"),
  };

  const READ_MESSAGES: Record<
    "indisponible" | "inactif" | "lecture" | "deconnecte",
    string
  > = {
    indisponible: msg(
      "No Wails environment: the simulation stays usable, no hardware read.",
    ),
    inactif: msg("No read performed yet."),
    lecture: msg("Reading…"),
    deconnecte: msg("No KEYZ keyboard detected on the USB port."),
  };

  const engine = new FakeEngine({
    schedule: (task, delay) =>
      timeoutScheduler.schedule(() => {
        task();
        refresh();
      }, delay),
    cancel: timeoutScheduler.cancel,
  });
  const probe = new StatusProbe();
  const receiverProbe = new StatusProbe(() =>
    wailsGateway("ReadReceiverStatus"),
  );
  const hardware = new HardwarePreview();
  let view = $state<EngineView>(engine.view());
  let probeState = $state<ProbeState>(probe.state);
  let receiverState = $state<ProbeState>(receiverProbe.state);
  let previewState = $state<PreviewState>(hardware.state);
  let animationState = $state<AnimationProbeState>({ phase: "indisponible" });
  let animationTier = $state<AnimationTier>(1);
  let animationColorful = $state(false);
  let applying = $state(false);
  let kept = $state(0);
  let recoveryPending = $state(false);
  let selectedId = $state<string | null>(null);
  let planner = $state.raw<InputPlanner>();
  let storedKeys = $state.raw<StoredKeysBinding>();
  let canReplace = $state(false);
  let games = $state.raw<SteamGamesBinding>();
  let sectionId = $state<SectionId>("lighting");
  /** Entry opened in the section; empty for its default view. */
  let itemId = $state("");
  let content: HTMLElement;

  onDestroy(() => {
    engine.cancel();
    // l'aperçu matériel ne survit pas à l'interface : le backend restaure
    void hardware.cancel();
  });
  $effect(() => {
    document.documentElement.lang = locale();
  });
  onMount(() => {
    planner = wailsInputPlanner();
    games = steamGames();
    if (wailsGateway("ReadReceiverStatus"))
      receiverState = { phase: "inactif" };
    void refreshPreview();
    void refreshAnimation();
    storedKeys = wailsStoredKeys();
    // A late answer never takes back a consent given meanwhile.
    void replaceAllowed().then((allowed) => (canReplace ||= allowed));
  });

  const selected = $derived(keys.find((key) => key.id === selectedId) ?? null);
  const reading = $derived(
    probeState.phase === "lecture" || receiverState.phase === "lecture",
  );
  const section = $derived(
    SECTIONS.find(({ id }) => id === sectionId) ?? SECTIONS[0],
  );
  const items = $derived(section.items.filter(isAvailable));
  const showsEffects = $derived(sectionId === "lighting" && itemId === "");
  const activeItem = $derived(
    showsEffects ? view.draft.effect : itemId || section.items[0].id,
  );
  const readFeedback = $derived(feedback(probeState));

  function feedback(state: ProbeState): string {
    if (state.phase === "connecte") {
      const { name, effect, brightness } = state.status;
      return t(
        "Keyboard detected: {0} (effect {1}), {2} %.",
        name,
        effect,
        brightness,
      );
    }
    if (state.phase === "erreur") return t("Read failed: {0}", state.message);
    return t(READ_MESSAGES[state.phase]);
  }

  async function readStatus(): Promise<void> {
    const pending = probe.read();
    probeState = probe.state;
    probeState = await pending;
  }

  async function readReceiverStatus(): Promise<void> {
    const pending = receiverProbe.read();
    receiverState = receiverProbe.state;
    receiverState = await pending;
  }

  async function refreshPreview(): Promise<void> {
    previewState = await hardware.init();
  }

  /** Lit l'éligibilité Neon Stream ; sans bindings, rien n'est masqué. */
  async function refreshAnimation(): Promise<void> {
    const bindings = wailsAnimationBindings();
    if (!bindings) {
      animationState = { phase: "indisponible" };
      return;
    }
    animationState = { phase: "lecture" };
    animationState = await probeAnimation(bindings);
    if (animationState.phase === "autorise") {
      animationTier = animationState.speed;
      animationColorful = animationState.colorful;
    }
  }

  function requestSpeedPreview(): void {
    previewState = hardware.requestSpeed(animationTier);
  }

  function requestColorfulPreview(): void {
    previewState = hardware.requestColorful(animationColorful);
  }

  function setAnimationTier(event: Event): void {
    const tier = Number((event.target as HTMLSelectElement).value);
    if (isAnimationTier(tier)) animationTier = tier;
  }

  function requestPreview(): void {
    previewState = hardware.request(view.draft.effect);
  }

  /** L'état « aperçu en cours » est exposé immédiatement, avant la promesse. */
  function confirmPreview(): void {
    const pending = hardware.confirm();
    previewState = hardware.state;
    void pending.then((state) => {
      previewState = state;
    });
  }

  async function cancelPreview(): Promise<void> {
    previewState = await hardware.cancel();
  }

  function refresh(): void {
    view = engine.view();
  }

  function setLevel(event: Event): void {
    engine.setLevel(Number((event.target as HTMLInputElement).value));
    refresh();
  }

  function isAvailable({ id }: MenuItem): boolean {
    if (id === "stored-keys") return storedKeys !== undefined;
    if (id === "steam-games") return games !== undefined;
    if (id === "receiver") return receiverState.phase !== "indisponible";
    if (id === "macro-document") return planner?.NormalizeMacro !== undefined;
    if (id === "macro-collection")
      return planner?.LoadMacroCollection !== undefined;
    // The offline demo explains what the desktop app adds.
    if (id === "local-profiles") return !planner || wailsProfiles() !== null;
    return true;
  }

  function openSection(id: SectionId): void {
    sectionId = id;
    itemId = "";
    content.scrollTop = 0;
  }

  async function openItem({ id, effect }: MenuItem): Promise<void> {
    if (effect) {
      if (!showsEffects) openSection("lighting");
      engine.setEffect(effect);
      refresh();
      return;
    }
    itemId = id;
    await tick(); // the panel may have just been revealed
    document.getElementById(id)?.scrollIntoView({ block: "start" });
  }

  function loadProfile(settings: Settings): void {
    engine.loadDraft(settings);
    refresh();
  }
</script>

{#snippet desktopOnly(feature: string)}
  <p class="panel text-sm text-zinc-400">
    {t("{0} requires the desktop app.", feature)}
  </p>
{/snippet}

<div class="flex h-screen flex-col">
  <header
    class="flex shrink-0 items-center justify-between gap-3 bg-surface pr-6"
  >
    <h1
      class="brand bg-accent py-4 pr-16 pl-6 text-2xl font-black tracking-tight text-zinc-950 uppercase"
    >
      KEYZ Elite 400
    </h1>
    {#if !planner}
      <span class="rounded-full bg-accent/10 px-3 py-1 text-sm text-accent">
        {t("Offline demo")}
      </span>
    {/if}
    {#await loadDetails() then details}
      {#if isExperimental(details ?? [])}
        <span class="rounded-full bg-accent/10 px-3 py-1 text-sm text-accent">
          {t("Experimental version")}
        </span>
      {/if}
    {:catch}
      <!-- The About section reports this failure. -->
    {/await}
  </header>

  <div class="flex min-h-0 flex-1">
    <Navigation
      {section}
      {items}
      {activeItem}
      onsection={openSection}
      onitem={openItem}
    />

    <!-- Panels stay mounted: drafts, running previews and undo actions survive navigation. -->
    <main class="min-w-0 flex-1 overflow-y-auto" bind:this={content}>
      <div hidden={sectionId !== "settings"}>
        <section id="device" class="panel" aria-labelledby="titre-lecture">
          <div class="flex flex-wrap items-baseline justify-between gap-2">
            <h2 id="titre-lecture" class="text-lg font-medium">
              {t("Read from the connected keyboard")}
            </h2>
            <span class="text-xs text-zinc-500">{t("Read-only · Wails")}</span>
          </div>
          <p class="mt-2 text-sm text-zinc-400">
            {t(
              "Wired USB only. No settings are changed and the raw profile is not sent to the UI.",
            )}
          </p>
          <div class="mt-4 flex flex-wrap items-center gap-4">
            <button
              class="rounded-lg border border-accent/40 px-4 py-2 text-sm text-zinc-200 hover:bg-accent/10 disabled:cursor-not-allowed disabled:opacity-50"
              disabled={reading || applying || previewState.phase === "preview"}
              onclick={readStatus}
            >
              {t("Read status")}
            </button>
            {#if probeState.phase === "connecte"}
              <dl class="flex flex-wrap gap-4 text-sm">
                <div>
                  <dt class="text-zinc-500">{t("Effect read")}</dt>
                  <dd class="font-mono">
                    {probeState.status.name} ({probeState.status.effect})
                  </dd>
                </div>
                <div>
                  <dt class="text-zinc-500">{t("Brightness read")}</dt>
                  <dd class="font-mono">{probeState.status.brightness} %</dd>
                </div>
              </dl>
            {/if}
          </div>
          <p
            class="mt-3 text-sm text-zinc-200"
            role="status"
            aria-live="polite"
            aria-label={t("Hardware read feedback")}
          >
            {readFeedback}
          </p>
        </section>
        {#if receiverState.phase !== "indisponible"}
          <section
            id="receiver"
            class="panel"
            aria-labelledby="receiver-status-title"
          >
            <h2 id="receiver-status-title" class="text-lg font-medium">
              {t("2.4 GHz receiver")}
            </h2>
            <p class="mt-2 text-sm text-zinc-400">
              {t("Read-only. Keep the paired keyboard idle during the read.")}
            </p>
            <button
              class="mt-4 rounded-lg border border-accent/40 px-4 py-2 text-sm text-zinc-200 disabled:opacity-50"
              disabled={reading || applying || previewState.phase === "preview"}
              onclick={readReceiverStatus}
            >
              {t("Read receiver status")}
            </button>
            <p
              class="mt-3 text-sm text-zinc-200"
              role="status"
              aria-label={t("Receiver status feedback")}
            >
              {receiverState.phase === "deconnecte"
                ? t("No compatible 2.4 GHz receiver detected.")
                : feedback(receiverState)}
            </p>
          </section>
        {/if}
        <section id="language" class="panel" aria-labelledby="language-title">
          <h2 id="language-title" class="text-lg font-medium">
            {t("Language")}
          </h2>
          <p class="mt-2 text-sm text-zinc-400">
            {t("Technical details of an error stay in English.")}
          </p>
          <select
            class="mt-4 rounded-lg border border-white/15 bg-zinc-950 p-2 text-sm"
            aria-labelledby="language-title"
            value={locale()}
            onchange={(event) => setLocale(event.currentTarget.value)}
          >
            {#each Object.entries(LOCALES) as [value, name] (value)}
              <option {value} lang={value}>{name}</option>
            {/each}
          </select>
        </section>
        <About />
      </div>

      <section
        id="diagram"
        hidden={sectionId !== "keys" && !showsEffects}
        class="panel"
        aria-labelledby="titre-clavier"
      >
        <div class="flex flex-wrap items-baseline justify-between gap-2">
          <h2 id="titre-clavier" class="text-lg font-medium">
            {t("AZERTY keyboard diagram")}
          </h2>
          <span
            class="rounded-full bg-white/5 px-2 py-0.5 text-xs text-zinc-300"
          >
            {t(PHASES[view.phase])}
          </span>
        </div>
        <div class="mt-4">
          <Keyboard
            level={view.draft.level}
            previewing={view.phase === "apercu"}
            {selectedId}
            onselect={(id) => (selectedId = id)}
          />
        </div>
        <p class="mt-4 text-sm text-zinc-300">
          {#if selected}
            {t("Selected key: {0} — id", selected.name)}
            <code class="font-mono text-accent">{selected.id}</code>
          {:else}
            {t("Select a key to show its diagram id.")}
          {/if}
        </p>
        <p class="mt-1 text-xs text-zinc-500">
          {t(
            "These ids name keys of the diagram. They are not raw hardware numbers.",
          )}
        </p>
      </section>

      {#if storedKeys}
        <div id="stored-keys" hidden={sectionId !== "keys"}>
          {#if canReplace}
            <StoredKeys
              binding={storedKeys}
              loadCollection={planner?.LoadMacroCollection}
              {selected}
              blocked={reading || previewState.phase === "preview"}
              bind:busy={applying}
            />
          {:else}
            <section class="panel" aria-labelledby="stored-keys-title">
              <h2 id="stored-keys-title" class="text-lg font-medium">
                {t("Keys in the keyboard")}
              </h2>
              <ReplaceConsent bind:allowed={canReplace} />
            </section>
          {/if}
        </div>
      {/if}

      <div id="remap" hidden={sectionId !== "keys"}>
        {#if planner}
          <RemapPlanning {planner} />
        {:else}
          {@render desktopOnly(t("The remapping plan"))}
        {/if}
      </div>

      <div hidden={!showsEffects}>
        <HardwareApply
          effect={view.draft.effect}
          blocked={reading || previewState.phase === "preview"}
          bind:busy={applying}
          bind:pending={recoveryPending}
          lastReadBrightness={probeState.phase === "connecte"
            ? probeState.status.brightness
            : undefined}
          onread={readStatus}
          {kept}
          onkept={() => (kept += 1)}
        />

        <section class="panel" aria-labelledby="titre-reglages">
          <h2 id="titre-reglages" class="text-lg font-medium">
            {t("Simulated settings")}
          </h2>
          <div class="mt-4 grid gap-6 sm:grid-cols-2">
            <div>
              <label class="flex justify-between" for="brightness">
                {t("Simulated brightness")}
                <span class="font-mono">{view.draft.level} %</span>
              </label>
              <input
                class="mt-3 w-full accent-accent"
                id="brightness"
                type="range"
                min="0"
                max="100"
                step="20"
                value={view.draft.level}
                oninput={setLevel}
              />
              <ul
                class="mt-1 flex justify-between text-xs text-zinc-500"
                aria-hidden="true"
              >
                {#each LEVELS as level}
                  <li>{level}</li>
                {/each}
              </ul>
            </div>
            <div>
              <p>{t("Simulated effect")}</p>
              <p class="mt-3 text-accent">
                {t(effectLabel(view.draft.effect))}
              </p>
            </div>
          </div>
          <div class="mt-6 flex flex-wrap gap-3">
            <button
              class="rounded-lg bg-accent px-4 py-2 text-sm font-medium text-zinc-950 hover:bg-accent/85"
              onclick={() => {
                engine.preview();
                refresh();
              }}
            >
              {t("Preview 5 s")}
            </button>
            <button
              class="rounded-lg border border-white/15 px-4 py-2 text-sm hover:bg-white/5"
              onclick={() => {
                engine.apply();
                refresh();
              }}
            >
              {t("Apply to the simulation")}
            </button>
            <button
              class="rounded-lg border border-white/15 px-4 py-2 text-sm hover:bg-white/5"
              disabled={!view.canCancel}
              onclick={() => {
                engine.cancel();
                refresh();
              }}
            >
              {t("Cancel")}
            </button>
          </div>
        </section>

        <section class="panel" aria-labelledby="titre-etat">
          <h2 id="titre-etat" class="text-lg font-medium">
            {t("Simulated keyboard state")}
          </h2>
          <dl class="mt-3 grid grid-cols-2 gap-2 text-sm sm:grid-cols-3">
            <div>
              <dt class="text-zinc-500">{t("Brightness")}</dt>
              <dd class="font-mono">{view.device.level} %</dd>
            </div>
            <div>
              <dt class="text-zinc-500">{t("Effect")}</dt>
              <dd class="font-mono">{view.device.effect}</dd>
            </div>
            <div>
              <dt class="text-zinc-500">{t("Draft")}</dt>
              <dd class="font-mono">
                {view.draft.level} % · {view.draft.effect}
              </dd>
            </div>
          </dl>
          <p
            class="mt-4 text-sm text-zinc-200"
            role="status"
            aria-live="polite"
            aria-label={t("Simulation feedback")}
          >
            {t(view.message)}
          </p>
        </section>

        <section class="panel" aria-labelledby="titre-apercu-materiel">
          <div class="flex flex-wrap items-baseline justify-between gap-2">
            <h2 id="titre-apercu-materiel" class="text-lg font-medium">
              {t("Hardware preview of the selected effect")}
            </h2>
            <span class="text-xs text-zinc-500">{t("Opt-in · Wails")}</span>
          </div>
          <p class="mt-2 text-sm text-zinc-400">
            <code class="font-mono">Keyboard.PreviewEffect</code>{t(
              ": effect only on the connected keyboard, with no hardware brightness and no permanent apply; the keyboard then returns to its original profile.",
            )}
          </p>

          {#if previewState.phase === "confirmation" && previewState.target.kind === "effect"}
            <div
              class="mt-4 rounded-lg border border-amber-300/40 bg-amber-300/10 p-4 text-sm text-amber-100"
            >
              <p>
                <strong>{t("Warning:")}</strong>
                {t(
                  "the preview writes straight to the connected keyboard and some effects flash quickly (photosensitivity).",
                )}
              </p>
              {#if flashes(previewState.target.effect)}
                <p class="mt-1">
                  {t("Effect")}
                  <code class="font-mono">
                    {previewState.target.effect}
                  </code>
                  {t("flashes the keys.")}
                </p>
              {/if}
              <p class="mt-1">
                {t("Requested effect:")}
                <code class="font-mono">{previewState.target.effect}</code>
                {t("— no brightness, no permanent setting.")}
              </p>
            </div>
            <div class="mt-4 flex flex-wrap gap-3">
              <button
                class="rounded-lg bg-accent px-4 py-2 text-sm font-medium text-zinc-950 hover:bg-accent/85"
                disabled={reading || applying}
                onclick={confirmPreview}
              >
                {t("Confirm hardware preview")}
              </button>
              <button
                class="rounded-lg border border-white/15 px-4 py-2 text-sm hover:bg-white/5"
                onclick={cancelPreview}
              >
                {t("Back")}
              </button>
            </div>
          {:else if previewState.phase === "preview" && previewState.target.kind === "effect"}
            <div class="mt-4 flex flex-wrap gap-3">
              <button
                class="rounded-lg border border-amber-300/40 px-4 py-2 text-sm text-amber-100 hover:bg-amber-300/10"
                onclick={cancelPreview}
              >
                {t("Cancel hardware preview")}
              </button>
            </div>
          {:else if previewState.phase === "inactif"}
            <div class="mt-4 flex flex-wrap gap-3">
              <button
                class="rounded-lg border border-accent/40 px-4 py-2 text-sm text-zinc-200 hover:bg-accent/10"
                onclick={requestPreview}
              >
                {t("Hardware preview")}
              </button>
            </div>
          {/if}

          <p
            class="mt-3 text-sm text-zinc-200"
            role="status"
            aria-live="polite"
            aria-label={t("Hardware preview feedback")}
          >
            {t(previewState.message)}
          </p>
        </section>

        {#if animationState.phase !== "indisponible"}
          <section class="panel" aria-labelledby="titre-apercu-animation">
            <div class="flex flex-wrap items-baseline justify-between gap-2">
              <h2 id="titre-apercu-animation" class="text-lg font-medium">
                {t("Neon Stream animation preview")}
              </h2>
              <span class="text-xs text-zinc-500">{t("Opt-in · Wails")}</span>
            </div>
            <p class="mt-2 text-sm text-zinc-400">
              <code class="font-mono">Keyboard.PreviewSpeed</code>
              {t("and")}
              <code class="font-mono">Keyboard.PreviewColorful</code>{t(
                ": five seconds on the connected keyboard while Neon Stream is active, then the original profile comes back. No permanent setting.",
              )}
            </p>

            {#if animationState.phase === "autorise"}
              {#if previewState.phase === "inactif"}
                <div class="mt-4 flex flex-wrap items-center gap-4">
                  <label
                    class="flex items-center gap-2 text-sm"
                    for="animation-speed"
                  >
                    {t("Speed tier")}
                    <select
                      class="rounded-lg border border-white/10 bg-zinc-950 p-2 text-sm"
                      id="animation-speed"
                      value={animationTier}
                      onchange={setAnimationTier}
                    >
                      {#each [1, 2, 3, 4, 5] as tier}
                        <option value={tier}>{tier}</option>
                      {/each}
                    </select>
                  </label>
                  <label class="flex items-center gap-2 text-sm">
                    <input
                      class="accent-accent"
                      type="checkbox"
                      bind:checked={animationColorful}
                    />
                    {t("Multicolor")}
                  </label>
                  <button
                    class="rounded-lg border border-accent/40 px-4 py-2 text-sm text-zinc-200 hover:bg-accent/10 disabled:cursor-not-allowed disabled:opacity-50"
                    disabled={reading || applying}
                    onclick={requestSpeedPreview}
                  >
                    {t("Preview the speed tier")}
                  </button>
                  <button
                    class="rounded-lg border border-accent/40 px-4 py-2 text-sm text-zinc-200 hover:bg-accent/10 disabled:cursor-not-allowed disabled:opacity-50"
                    disabled={reading || applying}
                    onclick={requestColorfulPreview}
                  >
                    {t("Preview multicolor")}
                  </button>
                </div>
                <p class="mt-3 text-sm text-zinc-400">
                  {t(
                    "Active on the keyboard: speed {0}, multicolor {1}.",
                    animationState.speed,
                    animationState.colorful ? t("on") : t("off"),
                  )}
                </p>
              {:else if previewState.phase === "confirmation" && previewState.target.kind !== "effect"}
                <div
                  class="mt-4 rounded-lg border border-amber-300/40 bg-amber-300/10 p-4 text-sm text-amber-100"
                >
                  <p>
                    <strong>{t("Warning:")}</strong>
                    {t(
                      "the preview writes straight to the connected keyboard for five seconds.",
                    )}
                  </p>
                  <p class="mt-1">
                    {t("Requested:")}
                    <code class="font-mono">
                      {targetLabel(previewState.target)}
                    </code>
                    {t(
                      "— no permanent setting, the original profile comes back.",
                    )}
                  </p>
                </div>
                <div class="mt-4 flex flex-wrap gap-3">
                  <button
                    class="rounded-lg bg-accent px-4 py-2 text-sm font-medium text-zinc-950 hover:bg-accent/85"
                    disabled={reading || applying}
                    onclick={confirmPreview}
                  >
                    {t("Confirm animation preview")}
                  </button>
                  <button
                    class="rounded-lg border border-white/15 px-4 py-2 text-sm hover:bg-white/5"
                    onclick={cancelPreview}
                  >
                    {t("Back")}
                  </button>
                </div>
              {:else if previewState.phase === "preview" && previewState.target.kind !== "effect"}
                <div class="mt-4 flex flex-wrap gap-3">
                  <button
                    class="rounded-lg border border-amber-300/40 px-4 py-2 text-sm text-amber-100 hover:bg-amber-300/10"
                    onclick={cancelPreview}
                  >
                    {t("Cancel animation preview")}
                  </button>
                </div>
              {:else if previewState.phase === "indisponible"}
                <p class="mt-4 text-sm text-amber-100">
                  {t(
                    "Animation previews need the hardware preview opt-in: {0}",
                    t(previewState.message),
                  )}
                </p>
              {/if}
            {:else if animationState.phase === "refuse" || animationState.phase === "erreur"}
              <p
                class="mt-4 text-sm text-amber-100"
                role="status"
                aria-live="polite"
                aria-label={t("Animation preview feedback")}
              >
                {t(animationState.message)}
              </p>
            {:else if animationState.phase === "lecture"}
              <p class="mt-4 text-sm text-zinc-400">
                {t("Reading animation settings…")}
              </p>
            {/if}
          </section>
        {/if}
      </div>

      <div id="per-key" hidden={activeItem !== "per-key"}>
        <RGBDraft
          bind:allowed={canReplace}
          blocked={reading || previewState.phase === "preview"}
          bind:busy={applying}
          bind:pending={recoveryPending}
          {kept}
          onkept={() => (kept += 1)}
        />
      </div>
      {#if games}
        <div id="steam-games" hidden={activeItem !== "steam-games"}>
          <SteamGames
            binding={games}
            visible={activeItem === "steam-games"}
            blocked={reading || applying || previewState.phase === "preview"}
            onkept={() => (kept += 1)}
          />
        </div>
      {/if}
      <div id="local-profiles" hidden={activeItem !== "local-profiles"}>
        <LocalProfiles draft={view.draft} onload={loadProfile} />
      </div>
      <div id="audio" hidden={sectionId !== "audio"}>
        <AudioRGBPreview />
      </div>
      <div hidden={sectionId !== "macros"}>
        {#if planner}
          <InputPlanning {planner} />
        {:else}
          {@render desktopOnly(t("Macro planning"))}
        {/if}
      </div>
    </main>
  </div>
</div>

<style>
  .brand {
    clip-path: polygon(0 0, 100% 0, calc(100% - 2.5rem) 100%, 0 100%);
  }
</style>
