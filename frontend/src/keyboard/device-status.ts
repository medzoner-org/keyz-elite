// Lecture du clavier via le binding Wails, en lecture seule : aucune
// écriture, aucun chemin de sauvegarde, aucun accès matériel côté tests
// (la passerelle est injectée). Hors Wails, la simulation reste utilisable.

export interface DeviceStatus {
  effect: number;
  name: string;
  brightness: number;
}

export type StatusRead =
  { connected: false } | { connected: true; status: DeviceStatus };

export type ProbePhase =
  "indisponible" | "inactif" | "lecture" | "deconnecte" | "connecte" | "erreur";

export type ProbeState =
  | { phase: "indisponible" }
  | { phase: "inactif" }
  | { phase: "lecture" }
  | { phase: "deconnecte" }
  | { phase: "connecte"; status: DeviceStatus }
  | { phase: "erreur"; message: string };

export interface StatusGateway {
  read(): Promise<unknown>;
}

const MAX_NAME = 64;
const MAX_MESSAGE = 200;

const invalid: (reason: string) => never = (reason) => {
  throw new Error(`unexpected response: ${reason}`);
};

/** Contrôle la forme de la réponse Go avant toute utilisation dans l'interface. */
export function parseStatusRead(payload: unknown): StatusRead {
  if (
    typeof payload !== "object" ||
    payload === null ||
    Array.isArray(payload)
  ) {
    invalid("expected object");
  }
  const { connected, status } = payload as Record<string, unknown>;
  if (typeof connected !== "boolean") invalid("connected must be a boolean");
  if (!connected) return { connected: false };

  if (typeof status !== "object" || status === null || Array.isArray(status)) {
    invalid("status missing");
  }
  const { effect, name, brightness } = status as Record<string, unknown>;
  if (
    typeof effect !== "number" ||
    !Number.isInteger(effect) ||
    effect < 0 ||
    effect > 255
  ) {
    invalid("effect out of range");
  }
  if (typeof name !== "string" || name.length === 0 || name.length > MAX_NAME) {
    invalid("invalid name");
  }
  if (
    typeof brightness !== "number" ||
    !Number.isInteger(brightness) ||
    brightness < 0 ||
    brightness > 100
  ) {
    invalid("brightness out of range");
  }
  return { connected: true, status: { effect, name, brightness } };
}

interface WailsKeyboardBinding {
  ReadStatus?: () => Promise<unknown>;
  ReadReceiverStatus?: () => Promise<unknown>;
}

/** Cherche window.go.main.Keyboard.ReadStatus, absent hors fenêtre Wails. */
export function wailsGateway(
  method: keyof WailsKeyboardBinding = "ReadStatus",
): StatusGateway | null {
  if (typeof window === "undefined") return null;
  const keyboard = (
    window as { go?: { main?: { Keyboard?: WailsKeyboardBinding } } }
  ).go?.main?.Keyboard;
  const read = keyboard?.[method];
  if (typeof read !== "function") return null;
  return { read: () => read.call(keyboard) };
}

const describeError = (error: unknown): string => {
  const raw = error instanceof Error ? error.message : String(error);
  return raw.length > MAX_MESSAGE ? `${raw.slice(0, MAX_MESSAGE)}…` : raw;
};

const toProbeState = (read: StatusRead): ProbeState =>
  read.connected
    ? { phase: "connecte", status: read.status }
    : { phase: "deconnecte" };

/**
 * État de la lecture matérielle. Une seule requête peut être en vol :
 * les appels simultanés partagent la même promesse.
 */
export class StatusProbe {
  readonly #manual: boolean;
  readonly #gateway: StatusGateway | null | (() => StatusGateway | null);
  #pending: Promise<ProbeState> | null = null;
  #state: ProbeState;

  constructor(gateway?: StatusGateway | null | (() => StatusGateway | null)) {
    this.#manual = gateway !== undefined;
    this.#gateway = gateway ?? null;
    this.#state = this.#current()
      ? { phase: "inactif" }
      : { phase: "indisponible" };
  }

  get state(): ProbeState {
    return this.#state;
  }

  read(): Promise<ProbeState> {
    if (this.#pending) return this.#pending;
    const gateway = this.#current();
    if (!gateway) {
      this.#state = { phase: "indisponible" };
      return Promise.resolve(this.#state);
    }
    this.#state = { phase: "lecture" };
    const pending = this.#request(gateway).finally(() => {
      this.#pending = null;
    });
    this.#pending = pending;
    return pending;
  }

  #current(): StatusGateway | null {
    // hors mode manuel, la fenêtre Wails peut apparaître après le chargement
    if (typeof this.#gateway === "function") return this.#gateway();
    return this.#manual ? this.#gateway : wailsGateway();
  }

  async #request(gateway: StatusGateway): Promise<ProbeState> {
    try {
      this.#state = toProbeState(parseStatusRead(await gateway.read()));
    } catch (error) {
      this.#state = { phase: "erreur", message: describeError(error) };
    }
    return this.#state;
  }
}
