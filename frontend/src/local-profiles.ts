import { t } from "./i18n.svelte";
import { EFFECTS, LEVELS, type Settings } from "./keyboard/engine";

type ProfileID = string & { readonly profileID: unique symbol };
type RevisionID = string & { readonly revisionID: unique symbol };

export interface Revision extends Settings {
  revision: RevisionID;
  name: string;
}

export interface LocalProfile extends Revision {
  id: ProfileID;
}

// Wire bounds of internal/localprofile; Go remains authoritative.
export const MAX_PROFILE_BYTES = 1024;
const MAX_PROFILES = 32;
const MAX_REVISIONS = 64;

interface Binding {
  List(): Promise<unknown>;
  Create(
    name: string,
    effect: Settings["effect"],
    level: Settings["level"],
  ): Promise<unknown>;
  ImportJSON(raw: string): Promise<unknown>;
  Save(
    id: ProfileID,
    revision: RevisionID,
    effect: Settings["effect"],
    level: Settings["level"],
  ): Promise<unknown>;
  Rename(id: ProfileID, revision: RevisionID, name: string): Promise<unknown>;
  Duplicate(
    id: ProfileID,
    revision: RevisionID,
    name: string,
  ): Promise<unknown>;
  Delete(id: ProfileID, revision: RevisionID): Promise<unknown>;
  History(id: ProfileID): Promise<unknown>;
  Restore(
    id: ProfileID,
    revision: RevisionID,
    target: RevisionID,
  ): Promise<unknown>;
  Export(id: ProfileID, revision: RevisionID): Promise<unknown>;
}

export function wailsProfiles(): Binding | null {
  if (typeof window === "undefined") return null;
  const binding = (
    window as { go?: { main?: { LocalProfiles?: Partial<Binding> } } }
  ).go?.main?.LocalProfiles;
  if (
    typeof binding?.List !== "function" ||
    typeof binding.Create !== "function" ||
    typeof binding.ImportJSON !== "function" ||
    typeof binding.Save !== "function" ||
    typeof binding.Rename !== "function" ||
    typeof binding.Duplicate !== "function" ||
    typeof binding.Delete !== "function" ||
    typeof binding.History !== "function" ||
    typeof binding.Restore !== "function" ||
    typeof binding.Export !== "function"
  )
    return null;
  return binding as Binding;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function member<T>(values: readonly T[], candidate: unknown): candidate is T {
  return (values as readonly unknown[]).includes(candidate);
}

function isProfileID(value: unknown): value is ProfileID {
  return (
    typeof value === "string" &&
    value.length === 26 &&
    /^[A-Z2-7]+$/.test(value)
  );
}

function isRevisionID(value: unknown): value is RevisionID {
  return (
    typeof value === "string" &&
    value.length === 10 &&
    /^\d+$/.test(value) &&
    value !== "0000000000"
  );
}

function invalid(): never {
  throw new Error(t("Unexpected local profile response."));
}

export function parseRevision(value: unknown): Revision {
  if (!isRecord(value)) invalid();
  const { revision, name, effect, level } = value;
  if (
    !isRevisionID(revision) ||
    typeof name !== "string" ||
    name.length === 0 ||
    name.length > 32 ||
    new TextEncoder().encode(name).length > 32 ||
    !member(EFFECTS, effect) ||
    !member(LEVELS, level)
  )
    invalid();
  return { revision, name, effect, level };
}

export function parseProfile(value: unknown): LocalProfile {
  if (!isRecord(value) || !isProfileID(value.id)) invalid();
  return { id: value.id, ...parseRevision(value) };
}

export function parseProfiles(value: unknown): LocalProfile[] {
  if (!Array.isArray(value) || value.length > MAX_PROFILES) invalid();
  const entries = Array.from(value, parseProfile);
  if (new Set(entries.map(({ id }) => id)).size !== entries.length) invalid();
  return entries;
}

export function parseHistory(value: unknown): Revision[] {
  if (
    !Array.isArray(value) ||
    value.length === 0 ||
    value.length > MAX_REVISIONS
  )
    invalid();
  const history = Array.from(value, parseRevision);
  if (
    history.some(
      ({ revision }, i) => i > 0 && revision >= history[i - 1].revision,
    )
  )
    invalid();
  return history;
}

export function parseExport(value: unknown): boolean {
  if (typeof value !== "boolean") invalid();
  return value;
}

// File names and paths never enter the bridge. Decode the bounded contents
// without silently substituting invalid UTF-8 or stripping a BOM.
export async function readProfileFile(file: Blob): Promise<string> {
  if (file.size === 0 || file.size > MAX_PROFILE_BYTES) {
    throw new Error(
      t("Choose a JSON profile of 1–{0} bytes.", MAX_PROFILE_BYTES),
    );
  }
  return new TextDecoder("utf-8", { fatal: true, ignoreBOM: true }).decode(
    await file.arrayBuffer(),
  );
}
