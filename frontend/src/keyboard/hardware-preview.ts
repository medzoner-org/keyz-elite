// Aperçu matériel de l'effet sélectionné, de la vitesse 1-5 et du multicolore
// via le binding Wails : le backend écrit sur le clavier branché, puis restaure
// le profil d'origine. Aucune luminosité matérielle, aucune application
// permanente, aucun chemin de fichier ni identité HID côté interface. L'aperçu
// n'est exposé que si les trois bindings de base sont présents et si CanPreview
// confirme l'opt-in ; la passerelle est injectée : les tests n'accèdent jamais
// au matériel.

import type { Effect } from "./engine";
import {
  wailsAnimationBindings,
  type AnimationTier,
} from "./hardware-animation";

export type PreviewOutcome = "restored" | "cancelled";

/** Une cible d'aperçu : effet, palier de vitesse ou drapeau multicolore. */
export type PreviewTarget =
  | { kind: "effect"; effect: Effect }
  | { kind: "speed"; tier: AnimationTier }
  | { kind: "colorful"; enabled: boolean };

export interface PreviewGateway {
  canPreview(): Promise<unknown>;
  preview(target: PreviewTarget): Promise<unknown>;
  cancel(): Promise<unknown>;
}

export type PreviewUnavailableReason = "binding" | "optin" | "erreur";

export type PreviewState =
  | { phase: "indisponible"; reason: PreviewUnavailableReason; message: string }
  | { phase: "inactif"; message: string }
  | { phase: "confirmation"; target: PreviewTarget; message: string }
  | { phase: "preview"; target: PreviewTarget; message: string };

/** Libellé lisible d'une cible, utilisé dans les messages d'état. */
export function targetLabel(target: PreviewTarget): string {
  if (target.kind === "effect") return target.effect;
  if (target.kind === "speed") return `speed tier ${target.tier}`;
  return `multicolor ${target.enabled ? "on" : "off"}`;
}

/** Effets aux transitions rapides : l'avertissement photosensible s'affiche. */
export const FLASHING_EFFECTS = [
  "flash-away",
  "raindrops",
  "ripples",
  "stars",
  "reaction",
  "sine-wave",
  "windmill",
  "waterfall",
  "blossoming",
  "neon-stream",
] as const;

export function flashes(effect: Effect): boolean {
  return (FLASHING_EFFECTS as readonly string[]).includes(effect);
}

const BINDING_MISSING =
  "Hardware preview unavailable: incomplete Wails binding.";
const OPT_IN_ABSENT =
  "Hardware preview disabled: CanPreview does not confirm the opt-in.";
const MAX_MESSAGE = 200;

const unavailable = (
  reason: PreviewUnavailableReason,
  message: string,
): PreviewState => ({ phase: "indisponible", reason, message });

const invalid: (reason: string) => never = (reason) => {
  throw new Error(`unexpected response: ${reason}`);
};

/** Contrôle la forme des réponses Go avant toute utilisation. */
export function parseCanPreview(payload: unknown): boolean {
  if (typeof payload !== "boolean") invalid("CanPreview must be a boolean");
  return payload;
}

export function parsePreviewOutcome(payload: unknown): PreviewOutcome {
  if (payload !== "restored" && payload !== "cancelled") {
    invalid("PreviewEffect must return restored or cancelled");
  }
  return payload;
}

interface WailsKeyboardBinding {
  CanPreview?: () => Promise<unknown>;
  PreviewEffect?: (name: string) => Promise<unknown>;
  PreviewSpeed?: (tier: number) => Promise<unknown>;
  PreviewColorful?: (enabled: boolean) => Promise<unknown>;
  CancelPreview?: () => Promise<unknown>;
}

/**
 * Cherche les trois bindings de base de window.go.main.Keyboard. Si un seul
 * manque, il n'y a aucune passerelle : rien n'est activé. Les cibles
 * d'animation sont refusées tant que leurs bindings dédiés sont absents.
 */
export function wailsPreviewGateway(): PreviewGateway | null {
  if (typeof window === "undefined") return null;
  const keyboard = (
    window as { go?: { main?: { Keyboard?: WailsKeyboardBinding } } }
  ).go?.main?.Keyboard;
  const can = keyboard?.CanPreview;
  const preview = keyboard?.PreviewEffect;
  const cancel = keyboard?.CancelPreview;
  if (
    typeof can !== "function" ||
    typeof preview !== "function" ||
    typeof cancel !== "function"
  ) {
    return null;
  }
  return {
    canPreview: () => can.call(keyboard),
    preview: (target) => {
      if (target.kind === "effect")
        return preview.call(keyboard, target.effect);
      const animation = wailsAnimationBindings();
      if (!animation) return Promise.reject(new Error(BINDING_MISSING));
      return target.kind === "speed"
        ? animation.speed(target.tier)
        : animation.colorful(target.enabled);
    },
    cancel: () => cancel.call(keyboard),
  };
}

const describeError = (error: unknown): string =>
  error instanceof Error ? error.message : String(error);

/** Messages bornés : le motif natif ne gonfle pas l'interface. */
const bound = (message: string): string =>
  message.length > MAX_MESSAGE ? `${message.slice(0, MAX_MESSAGE)}…` : message;

/**
 * Cycle de l'aperçu matériel : indisponible (binding absent, opt-in refusé ou
 * réponse invalide), puis confirmation explicite, puis aperçu en cours pendant
 * lequel l'annulation reste possible. Un seul aperçu à la fois.
 */
export class HardwarePreview {
  readonly #manual: boolean;
  readonly #gateway: PreviewGateway | null;
  #state: PreviewState = unavailable("binding", BINDING_MISSING);
  #running: Promise<PreviewState> | null = null;
  #cancelling = false;

  constructor(gateway?: PreviewGateway | null) {
    this.#manual = gateway !== undefined;
    this.#gateway = gateway ?? null;
  }

  get state(): PreviewState {
    return this.#state;
  }

  /** Demande l'opt-in au backend ; sans confirmation, rien n'est exposé. */
  async init(): Promise<PreviewState> {
    const gateway = this.#current();
    if (!gateway) {
      this.#state = unavailable("binding", BINDING_MISSING);
      return this.#state;
    }
    try {
      if (!parseCanPreview(await gateway.canPreview())) {
        this.#state = unavailable("optin", OPT_IN_ABSENT);
        return this.#state;
      }
    } catch (error) {
      this.#state = unavailable(
        "erreur",
        bound(`Hardware preview unavailable: ${describeError(error)}`),
      );
      return this.#state;
    }
    this.#state = {
      phase: "inactif",
      message: "Hardware preview available: opt-in confirmed by CanPreview.",
    };
    return this.#state;
  }

  /** Ouvre la confirmation explicite ; tout double démarrage est bloqué. */
  request(effect: Effect): PreviewState {
    return this.#request({ kind: "effect", effect });
  }

  /** Ouvre la confirmation pour un palier de vitesse Neon Stream. */
  requestSpeed(tier: AnimationTier): PreviewState {
    return this.#request({ kind: "speed", tier });
  }

  /** Ouvre la confirmation pour le drapeau multicolore Neon Stream. */
  requestColorful(enabled: boolean): PreviewState {
    return this.#request({ kind: "colorful", enabled });
  }

  #request(target: PreviewTarget): PreviewState {
    if (this.#state.phase === "inactif") {
      this.#state = {
        phase: "confirmation",
        target,
        message: `Explicit confirmation required to preview ${targetLabel(target)}.`,
      };
      return this.#state;
    }
    return this.#state;
  }

  /** Lance PreviewEffect ; un aperçu déjà en cours n'est pas redémarré. */
  confirm(): Promise<PreviewState> {
    if (this.#state.phase !== "confirmation") {
      return Promise.resolve(this.#state);
    }
    if (this.#running) return this.#running;
    const gateway = this.#current();
    if (!gateway) {
      this.#state = unavailable("binding", BINDING_MISSING);
      return Promise.resolve(this.#state);
    }
    const target = this.#state.target;
    this.#state = {
      phase: "preview",
      target,
      message: `Hardware preview of ${targetLabel(target)} running, cancellation possible.`,
    };
    const running = this.#run(gateway, target).finally(() => {
      this.#running = null;
    });
    this.#running = running;
    return running;
  }

  /**
   * Annulation accessible pendant l'opération : elle appelle CancelPreview
   * tant que PreviewEffect est en vol, et referme la confirmation sinon.
   */
  async cancel(): Promise<PreviewState> {
    if (this.#state.phase === "confirmation") {
      this.#state = {
        phase: "inactif",
        message: "Confirmation closed: nothing was written to the keyboard.",
      };
      return this.#state;
    }
    if (this.#state.phase !== "preview" || this.#cancelling) {
      return this.#state;
    }
    const gateway = this.#current();
    if (!gateway) return this.#state;
    this.#cancelling = true;
    try {
      const cancelled = await gateway.cancel();
      if (typeof cancelled !== "boolean") {
        invalid("CancelPreview must return a boolean");
      }
      this.#state = { ...this.#state, message: this.#cancelMessage(cancelled) };
    } catch (error) {
      this.#state = {
        ...this.#state,
        message: bound(`Cancellation failed: ${describeError(error)}`),
      };
    } finally {
      this.#cancelling = false;
    }
    return this.#state;
  }

  #cancelMessage(cancelled: boolean): string {
    if (!cancelled) return "No hardware preview to cancel on the native side.";
    return "Cancellation requested: original profile is being restored.";
  }

  async #run(
    gateway: PreviewGateway,
    target: PreviewTarget,
  ): Promise<PreviewState> {
    try {
      const outcome = parsePreviewOutcome(await gateway.preview(target));
      this.#state = {
        phase: "inactif",
        message:
          outcome === "cancelled"
            ? "Hardware preview cancelled: original profile restored."
            : "Hardware preview finished: original profile restored.",
      };
    } catch (error) {
      this.#state = {
        phase: "inactif",
        message: bound(`Hardware preview failed: ${describeError(error)}`),
      };
    }
    return this.#state;
  }

  #current(): PreviewGateway | null {
    // hors mode manuel, la fenêtre Wails peut apparaître après le chargement
    return this.#manual ? this.#gateway : wailsPreviewGateway();
  }
}
