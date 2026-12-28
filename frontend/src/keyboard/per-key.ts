import { keys, type Key } from "./model";

export type Color = `#${string}`;

export interface Drawing {
  background: Color;
  keys: Record<Key["id"], Color>;
}

export interface SentDrawing {
  sentAt: string;
  drawing: Drawing;
}

export interface PerKeyBinding {
  CanReplaceStored(): Promise<unknown>;
  ApplyPerKey(drawing: Drawing): Promise<unknown>;
  SentDrawings(): Promise<unknown>;
  UndoEffect(): Promise<unknown>;
}

const keyIds = new Set(keys.map(({ id }) => id));

export const isColor = (value: unknown): value is Color =>
  typeof value === "string" && /^#[0-9a-f]{6}$/i.test(value);

const isRecord = (value: unknown): value is Record<string, unknown> =>
  typeof value === "object" && value !== null && !Array.isArray(value);

function isDrawing(value: unknown): value is Drawing {
  return (
    isRecord(value) &&
    isColor(value.background) &&
    isRecord(value.keys) &&
    Object.entries(value.keys).every(([id, c]) => keyIds.has(id) && isColor(c))
  );
}

/** Contrôle l'historique renvoyé par Go avant de le charger dans le dessin. */
export function parseSentDrawings(payload: unknown): SentDrawing[] {
  if (!Array.isArray(payload)) throw new Error("unexpected drawing history");
  return payload.map((entry: unknown) => {
    if (
      !isRecord(entry) ||
      typeof entry.sent_at !== "string" ||
      Number.isNaN(Date.parse(entry.sent_at)) ||
      !isDrawing(entry.drawing)
    )
      throw new Error("unexpected drawing history");
    return { sentAt: entry.sent_at, drawing: entry.drawing };
  });
}

/** Retourne le pont seulement si toutes ses méthodes existent et sont autorisées. */
export async function connectPerKey(): Promise<PerKeyBinding | undefined> {
  const keyboard = (
    window as { go?: { main?: { Keyboard?: Partial<PerKeyBinding> } } }
  ).go?.main?.Keyboard;
  if (
    typeof keyboard?.CanReplaceStored !== "function" ||
    typeof keyboard.ApplyPerKey !== "function" ||
    typeof keyboard.SentDrawings !== "function" ||
    typeof keyboard.UndoEffect !== "function"
  )
    return undefined;
  const complete = keyboard as PerKeyBinding;
  try {
    return (await complete.CanReplaceStored()) === true ? complete : undefined;
  } catch {
    return undefined;
  }
}
