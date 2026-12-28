import { msg, t } from "../i18n.svelte";

// Aperçus d'animation Neon Stream (vitesse 1-5 et multicolore) : lecture de
// l'éligibilité via le binding Wails, en lecture seule. Aucun octet brut, aucun
// chemin de fichier, aucune écriture depuis la simulation ou le profil local.
// Les trois bindings sont exigés ensemble : un ancien mock qui ne les expose
// pas laisse tout l'aperçu d'animation masqué.

export type AnimationTier = 1 | 2 | 3 | 4 | 5;

export type AnimationSettings =
  | { allowed: false }
  | { allowed: true; speed: AnimationTier; colorful: boolean };

export type AnimationProbeState =
  | { phase: "indisponible" }
  | { phase: "lecture" }
  | { phase: "erreur"; message: string }
  | { phase: "refuse"; message: string }
  | { phase: "autorise"; speed: AnimationTier; colorful: boolean };

export interface AnimationBindings {
  read(): Promise<unknown>;
  speed(tier: AnimationTier): Promise<unknown>;
  colorful(enabled: boolean): Promise<unknown>;
}

const MAX_MESSAGE = 200;

export const ANIMATION_REFUSED = msg(
  "Animation preview refused: the active effect is not Neon Stream or the animation byte is not recognized.",
);

const invalid: (reason: string) => never = (reason) => {
  throw new Error(`unexpected response: ${reason}`);
};

export function isAnimationTier(value: number): value is AnimationTier {
  return Number.isInteger(value) && value >= 1 && value <= 5;
}

/** Contrôle la forme de la réponse Go avant toute utilisation. */
export function parseAnimationSettings(payload: unknown): AnimationSettings {
  if (
    typeof payload !== "object" ||
    payload === null ||
    Array.isArray(payload)
  ) {
    invalid("expected object");
  }
  const { allowed, speed, colorful } = payload as Record<string, unknown>;
  if (typeof allowed !== "boolean") invalid("allowed must be a boolean");
  if (!allowed) return { allowed: false };
  if (typeof speed !== "number" || !isAnimationTier(speed)) {
    invalid("speed must be an integer from 1 to 5");
  }
  if (typeof colorful !== "boolean") invalid("colorful must be a boolean");
  return { allowed: true, speed, colorful };
}

interface WailsKeyboardBinding {
  ReadAnimation?: () => Promise<unknown>;
  PreviewSpeed?: (tier: number) => Promise<unknown>;
  PreviewColorful?: (enabled: boolean) => Promise<unknown>;
}

/**
 * Cherche les trois bindings d'animation de window.go.main.Keyboard. Si un seul
 * manque (ancien mock), il n'y a aucune passerelle : rien n'est activé.
 */
export function wailsAnimationBindings(): AnimationBindings | null {
  if (typeof window === "undefined") return null;
  const keyboard = (
    window as { go?: { main?: { Keyboard?: WailsKeyboardBinding } } }
  ).go?.main?.Keyboard;
  const read = keyboard?.ReadAnimation;
  const speed = keyboard?.PreviewSpeed;
  const colorful = keyboard?.PreviewColorful;
  if (
    typeof read !== "function" ||
    typeof speed !== "function" ||
    typeof colorful !== "function"
  ) {
    return null;
  }
  return {
    read: () => read.call(keyboard),
    speed: (tier) => speed.call(keyboard, tier),
    colorful: (enabled) => colorful.call(keyboard, enabled),
  };
}

const describeError = (error: unknown): string => {
  const raw = error instanceof Error ? error.message : String(error);
  return raw.length > MAX_MESSAGE ? `${raw.slice(0, MAX_MESSAGE)}…` : raw;
};

/** Lit l'éligibilité sans jamais écrire ; un bridge absent reste invisible. */
export async function probeAnimation(
  bindings: AnimationBindings | null = wailsAnimationBindings(),
): Promise<AnimationProbeState> {
  if (!bindings) return { phase: "indisponible" };
  try {
    const settings = parseAnimationSettings(await bindings.read());
    if (!settings.allowed) {
      return { phase: "refuse", message: t(ANIMATION_REFUSED) };
    }
    return {
      phase: "autorise",
      speed: settings.speed,
      colorful: settings.colorful,
    };
  } catch (error) {
    return { phase: "erreur", message: describeError(error) };
  }
}
