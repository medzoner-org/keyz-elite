import { t } from "./i18n.svelte";
import { isRecord } from "./input-planner";
import { EFFECTS, LEVELS } from "./keyboard/engine";

const FORMAT = "keyz-games-v1";

export interface Service {
  installed: boolean;
  enabled: boolean;
  active: boolean;
  error: string;
}
/** Steam number of a game, as written in the games file. */
export type GameId = string;
/** An effect name or a brightness. */
export type Setting = string | number;

export interface Game {
  id: GameId;
  name: string;
}

export interface Snapshot {
  revision: string;
  /** Why the games file cannot be used; empty if it can. */
  error: string;
  games: Game[];
  settings: Map<GameId, Setting>;
  service: Service;
  blocked: boolean;
}

export interface SteamGamesBinding {
  LoadGames(): Promise<unknown>;
  SaveGames(revision: string, document: string): Promise<unknown>;
  SetGamesService(enabled: boolean): Promise<unknown>;
}

function fail(): never {
  throw new Error(t("unexpected games"));
}

function parseService(value: unknown): Service {
  if (
    !isRecord(value) ||
    typeof value.installed !== "boolean" ||
    typeof value.enabled !== "boolean" ||
    typeof value.active !== "boolean" ||
    typeof value.error !== "string"
  )
    return fail();
  const { installed, enabled, active, error } = value;
  return { installed, enabled, active, error };
}

const isSetting = (value: unknown): value is Setting =>
  [...EFFECTS, ...LEVELS].some((known) => known === value);

function parseGame(value: unknown): Game {
  if (
    !isRecord(value) ||
    typeof value.id !== "number" ||
    typeof value.name !== "string"
  )
    return fail();
  return { id: String(value.id), name: value.name };
}

function parseSettings(document: string): Map<GameId, Setting> {
  const parsed: unknown = JSON.parse(document);
  if (!isRecord(parsed) || parsed.format !== FORMAT || !isRecord(parsed.games))
    return fail();
  return new Map(
    Object.entries(parsed.games).map(([id, setting]) =>
      isSetting(setting) ? [id, setting] : fail(),
    ),
  );
}

export function parseSnapshot(payload: unknown): Snapshot {
  if (
    !isRecord(payload) ||
    typeof payload.revision !== "string" ||
    typeof payload.document !== "string" ||
    !Array.isArray(payload.installed) ||
    typeof payload.error !== "string" ||
    typeof payload.blocked !== "boolean"
  )
    return fail();
  const settings = payload.error
    ? new Map<GameId, Setting>()
    : parseSettings(payload.document);
  const installed = payload.installed.map(parseGame);
  const known = new Set(installed.map(({ id }) => id));
  const others = [...settings.keys()]
    .filter((id) => !known.has(id))
    .map((id) => ({ id, name: t("Steam game {0} (not found)", id) }));
  return {
    revision: payload.revision,
    error: payload.error,
    games: [...installed, ...others],
    settings,
    service: parseService(payload.service),
    blocked: payload.blocked,
  };
}

export function encodeSettings(settings: Iterable<[GameId, Setting]>): string {
  return JSON.stringify({
    format: FORMAT,
    games: Object.fromEntries(settings),
  });
}

/** A select option value: brightness levels are the only digits. */
export function settingOf(option: string): Setting {
  return /^\d+$/.test(option) ? Number(option) : option;
}

export function steamGames(): SteamGamesBinding | undefined {
  const games = (
    window as { go?: { main?: { Games?: Partial<SteamGamesBinding> } } }
  ).go?.main?.Games;
  if (
    typeof games?.LoadGames !== "function" ||
    typeof games.SaveGames !== "function" ||
    typeof games.SetGamesService !== "function"
  )
    return undefined;
  return games as SteamGamesBinding;
}
