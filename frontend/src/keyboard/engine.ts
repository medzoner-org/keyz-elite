import { msg, t } from "../i18n.svelte";

// Petit moteur de simulation : il reproduit les cas d'utilisation de la CLI
// (luminosité, effet, aperçu, application, annulation) sans matériel, sans
// stockage et sans appel natif. Aucune écriture n'est possible depuis l'UI.

/** Paliers de luminosité pris en charge, identiques à la CLI. */
export const LEVELS = [0, 20, 40, 60, 80, 100] as const;
export type Level = (typeof LEVELS)[number];

/** Effets ordinaires exposés par la CLI Go (codec interne/keyz/codec.go). */
export const EFFECTS = [
  "static",
  "breathe",
  "rainbow",
  "flash-away",
  "raindrops",
  "ripples",
  "stars",
  "shadow",
  "snake",
  "neon-stream",
  "reaction",
  "sine-wave",
  "windmill",
  "waterfall",
  "blossoming",
] as const;
export type Effect = (typeof EFFECTS)[number];

export interface Settings {
  level: Level;
  effect: Effect;
}

/** État du cycle : simulation, aperçu en cours, application permanente. */
export type Phase = "simulation" | "apercu" | "application";

export interface EngineView {
  phase: Phase;
  /** Réglage du clavier simulé, affiché comme s'il était lu sur le matériel. */
  device: Settings;
  /** Réglage choisi par l'utilisateur, encore non appliqué. */
  draft: Settings;
  message: string;
  canCancel: boolean;
}

/** Horloge injectable : les tests pilotent l'aperçu sans attendre cinq secondes. */
export interface Scheduler {
  schedule(task: () => void, delayMs: number): unknown;
  cancel(handle: unknown): void;
}

export const PREVIEW_MS = 5000;

export const timeoutScheduler: Scheduler = {
  schedule: (task, delayMs) => setTimeout(task, delayMs),
  cancel: (handle) => clearTimeout(handle as ReturnType<typeof setTimeout>),
};

const clamp = (value: number): number => Math.min(100, Math.max(0, value));

/** Ramène une valeur au palier le plus proche des six niveaux. */
export function snapLevel(value: number): Level {
  if (!Number.isFinite(value))
    throw new RangeError("brightness must be a finite number");
  const index = Math.round(clamp(value) / 20);
  return LEVELS[index];
}

const clone = (settings: Settings): Settings => ({ ...settings });

export class FakeEngine {
  readonly #scheduler: Scheduler;
  #timer: unknown = null;
  #phase: Phase = "simulation";
  #device: Settings = { level: 80, effect: "static" };
  #draft: Settings = { level: 80, effect: "static" };
  #snapshot: Settings | null = null;
  #message: string = msg(
    "Offline simulation: nothing is sent to the keyboard.",
  );

  constructor(scheduler: Scheduler = timeoutScheduler) {
    this.#scheduler = scheduler;
  }

  view(): EngineView {
    return {
      phase: this.#phase,
      device: clone(this.#device),
      draft: clone(this.#draft),
      message: this.#message,
      canCancel: this.#snapshot !== null,
    };
  }

  setLevel(value: number): void {
    const level = snapLevel(value);
    this.#draft = { ...this.#draft, level };
    this.#message = t("Draft at {0} %, not applied.", level);
  }

  setEffect(effect: Effect): void {
    this.#draft = { ...this.#draft, effect };
    this.#message = t("Draft effect: {0}.", effect);
  }

  loadDraft({ level, effect }: Settings): void {
    this.#draft = { level, effect };
    this.#message = msg("Local profile loaded into the draft, not applied.");
  }

  preview(): void {
    if (this.#phase === "apercu") {
      this.#message = msg("A preview is already running.");
      return;
    }
    this.#snapshot = clone(this.#device);
    this.#device = clone(this.#draft);
    this.#phase = "apercu";
    this.#message = t(
      "Preview for {0} s, no hardware write.",
      PREVIEW_MS / 1000,
    );
    this.#timer = this.#scheduler.schedule(
      () => this.#endPreview(),
      PREVIEW_MS,
    );
  }

  apply(): void {
    if (this.#phase === "apercu") {
      this.#message = msg("Finish or cancel the preview before applying.");
      return;
    }
    this.#snapshot = clone(this.#device);
    this.#device = clone(this.#draft);
    this.#phase = "application";
    this.#message = msg("Setting applied to the simulation.");
  }

  cancel(): void {
    if (this.#phase === "apercu") this.#stopTimer();
    if (!this.#snapshot) {
      this.#message = msg("Nothing to undo.");
      return;
    }
    this.#device = clone(this.#snapshot);
    this.#snapshot = null;
    this.#phase = "simulation";
    this.#message = msg("Change cancelled, previous state restored.");
  }

  #endPreview(): void {
    this.#timer = null;
    if (this.#phase !== "apercu") return;
    if (this.#snapshot) this.#device = clone(this.#snapshot);
    this.#snapshot = null;
    this.#phase = "simulation";
    this.#message = msg("Preview finished, previous setting restored.");
  }

  #stopTimer(): void {
    if (this.#timer === null) return;
    this.#scheduler.cancel(this.#timer);
    this.#timer = null;
  }
}
