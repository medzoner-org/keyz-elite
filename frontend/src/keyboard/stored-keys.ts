import { t } from "../i18n.svelte";
import { isRecord } from "../input-planner";
import { applyFailure } from "./apply-failure";
import { keys, type Key } from "./model";

const FORMAT = "keyz-keys-v1";
/** The keyboard was changed, unlike every other failure before a write. */
export const KEYS_NOT_SAVED = "keys-not-saved";

export interface StoredMacro {
  id: string;
  name: string;
}

export type Target = { key: number } | { macro: StoredMacro["id"] };

export interface Choice {
  id: Key["id"];
  code: number;
  assignable: boolean;
}

export interface Configuration {
  choices: Choice[];
  targets: [Key["id"], Target][];
  macros: StoredMacro[];
}

export interface StoredKeysBinding {
  CanReplaceStored(): Promise<unknown>;
  KeysConfiguration(): Promise<unknown>;
  ApplyKeys(document: string): Promise<unknown>;
}

const keyIds = new Set(keys.map(({ id }) => id));

function fail(): never {
  throw new Error("unexpected key configuration");
}

/** Keeps the whole document: Go validates its events before any write. */
function parseMacro(value: unknown): StoredMacro {
  if (
    !isRecord(value) ||
    typeof value.id !== "string" ||
    typeof value.name !== "string"
  )
    return fail();
  return { ...value, id: value.id, name: value.name };
}

function parseTarget(value: unknown): Target {
  if (!isRecord(value)) return fail();
  if (typeof value.key === "number") return { key: value.key };
  if (typeof value.macro === "string") return { macro: value.macro };
  return fail();
}

function parseChoice(value: unknown): Choice {
  if (
    !isRecord(value) ||
    typeof value.id !== "string" ||
    !keyIds.has(value.id) ||
    typeof value.code !== "number" ||
    typeof value.assignable !== "boolean"
  )
    return fail();
  return { id: value.id, code: value.code, assignable: value.assignable };
}

export function parseConfiguration(payload: unknown): Configuration {
  if (
    !isRecord(payload) ||
    !Array.isArray(payload.choices) ||
    typeof payload.document !== "string"
  )
    return fail();
  const choices = payload.choices.map(parseChoice);
  if (payload.document === "") return { choices, targets: [], macros: [] };
  const document: unknown = JSON.parse(payload.document);
  if (
    !isRecord(document) ||
    document.format !== FORMAT ||
    !isRecord(document.keys) ||
    !Array.isArray(document.macros)
  )
    return fail();
  return {
    choices,
    targets: Object.entries(document.keys).map(([id, target]) => [
      id,
      parseTarget(target),
    ]),
    macros: document.macros.map(parseMacro),
  };
}

export function parseCollection(payload: unknown): StoredMacro[] {
  if (!isRecord(payload) || !Array.isArray(payload.documents)) return fail();
  return payload.documents.map((document: unknown) =>
    typeof document === "string" ? parseMacro(JSON.parse(document)) : fail(),
  );
}

/** Builds the complete keyboard state, with only the macros in use. */
export function encodeConfiguration(
  targets: Iterable<readonly [Key["id"], Target]>,
  macros: Iterable<StoredMacro>,
): string {
  const entries = [...targets];
  const used = new Set(
    entries.flatMap(([, target]) => ("macro" in target ? [target.macro] : [])),
  );
  return JSON.stringify({
    format: FORMAT,
    keys: Object.fromEntries(entries),
    macros: [...macros].filter(({ id }) => used.has(id)),
  });
}

export function keysFailure(error: unknown): string {
  const code = error instanceof Error ? error.message : error;
  switch (code) {
    case "lighting-access-denied":
    case "lighting-no-wired-keyboard":
      return applyFailure(code);
    case "keys-disabled":
      return t("Hardware writes are disabled. No write performed.");
    case "keys-invalid":
      return t(
        "This configuration is not supported or its macros are too long. No write performed.",
      );
    case "keys-not-written":
      return t(
        "The keyboard could not be read or is busy. No write performed.",
      );
    case KEYS_NOT_SAVED:
      return t(
        "Keys stored in the keyboard and read back, but this configuration could not be saved on this computer.",
      );
    case "keys-rolled-back":
      return t(
        "Keys not stored. The previous readable keys and macros were restored and verified.",
      );
    case "keys-lighting-changed":
      return t(
        "Keys not stored. The previous readable keys and macros were restored, but the lighting changed or could not be read. Check it and send your effect again if needed.",
      );
    case "keys-not-restored":
      return t(
        "The previous keys could not be restored. Reconnect the keyboard, then use Restore factory keys or run: keyz keys reset --accept-key-loss",
      );
    default:
      return t(
        "Result unknown. Test your keys and use Restore factory keys if one misbehaves.",
      );
  }
}

/** Returns the bridge only if it is complete and hardware writes are allowed. */
export async function connectStoredKeys(): Promise<
  StoredKeysBinding | undefined
> {
  const keyboard = (
    window as { go?: { main?: { Keyboard?: Partial<StoredKeysBinding> } } }
  ).go?.main?.Keyboard;
  if (
    typeof keyboard?.CanReplaceStored !== "function" ||
    typeof keyboard.KeysConfiguration !== "function" ||
    typeof keyboard.ApplyKeys !== "function"
  )
    return undefined;
  const complete = keyboard as StoredKeysBinding;
  try {
    return (await complete.CanReplaceStored()) === true ? complete : undefined;
  } catch {
    return undefined;
  }
}
