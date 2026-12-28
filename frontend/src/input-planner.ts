import { t } from "./i18n.svelte";

export const MAX_EVENTS = 64;
export const MAX_CYCLES = 3;
export const MAX_DELAY = 1000;
export const MAX_DURATION = 5000;
export const MAX_CODE = 0xffff;

export type Action = 0 | 1;
export type MacroEvent = { code: number; action: Action; delay_ms: number };
type RemapChange = { interface: string; before: number; after: number };
export type RemapPlan = { scan_code: number; changes: RemapChange[] };
export type MacroPlan = {
  events: { code: number; action: Action; at_ms: number }[];
  duration_ms: number;
};
export interface InputPlanner {
  RemapDemo(reverse: boolean): Promise<unknown>;
  Macro(events: MacroEvent[], cycles: number): Promise<unknown>;
  NormalizeMacro?: (document: string) => Promise<unknown>;
  LoadMacroCollection?: () => Promise<unknown>;
  SaveMacroCollection?: (
    revision: string,
    documents: string[],
  ) => Promise<unknown>;
}

/** Returns the desktop planner, or nothing when the bridge is incomplete. */
export function wailsInputPlanner(): InputPlanner | undefined {
  const planner = (
    window as { go?: { main?: { InputPlanner?: Partial<InputPlanner> } } }
  ).go?.main?.InputPlanner;
  const remap = planner?.RemapDemo;
  const macro = planner?.Macro;
  const normalize = planner?.NormalizeMacro;
  const loadCollection = planner?.LoadMacroCollection;
  const saveCollection = planner?.SaveMacroCollection;
  if (typeof remap !== "function" || typeof macro !== "function")
    return undefined;
  return {
    RemapDemo: (reverse) => remap.call(planner, reverse),
    Macro: (events, count) => macro.call(planner, events, count),
    NormalizeMacro:
      typeof normalize === "function"
        ? (document) => normalize.call(planner, document)
        : undefined,
    LoadMacroCollection:
      typeof loadCollection === "function"
        ? () => loadCollection.call(planner)
        : undefined,
    SaveMacroCollection:
      typeof saveCollection === "function"
        ? (revision, documents) =>
            saveCollection.call(planner, revision, documents)
        : undefined,
  };
}

export function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

export function integer(
  value: unknown,
  min: number,
  max: number,
): value is number {
  return (
    typeof value === "number" &&
    Number.isInteger(value) &&
    value >= min &&
    value <= max
  );
}

export function isRemapPlan(value: unknown): value is RemapPlan {
  if (
    !isRecord(value) ||
    !integer(value.scan_code, 0, 0xffffffff) ||
    !Array.isArray(value.changes) ||
    value.changes.length !== 2
  )
    return false;
  const [first, second]: unknown[] = value.changes;
  return (
    isChange(first) && isChange(second) && first.interface !== second.interface
  );
}

function isChange(value: unknown): value is RemapChange {
  return (
    isRecord(value) &&
    typeof value.interface === "string" &&
    value.interface.trim().length > 0 &&
    integer(value.before, 1, MAX_CODE) &&
    integer(value.after, 1, MAX_CODE)
  );
}

export function isMacroPlan(value: unknown, count: number): value is MacroPlan {
  if (
    !isRecord(value) ||
    !integer(value.duration_ms, 0, MAX_DURATION) ||
    !Array.isArray(value.events) ||
    value.events.length !== count
  )
    return false;
  let previous = 0;
  for (const event of value.events as unknown[]) {
    if (
      !isRecord(event) ||
      !integer(event.code, 1, MAX_CODE) ||
      (event.action !== 0 && event.action !== 1) ||
      !integer(event.at_ms, previous, previous + MAX_DELAY)
    )
      return false;
    previous = event.at_ms;
  }
  return previous === value.duration_ms;
}

export function planFailure(error: unknown): string {
  const detail = error instanceof Error ? error.message : error;
  const text = typeof detail === "string" ? detail.trim().slice(0, 300) : "";
  return text ? t("Plan unavailable: {0}", text) : t("Plan unavailable.");
}
