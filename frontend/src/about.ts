import { msg } from "./i18n.svelte";
import { isRecord } from "./input-planner";

const REPOSITORY = "https://github.com/medzoner-org/keyz-elite";

export const LINKS = [
  { label: msg("Source code"), url: REPOSITORY },
  { label: msg("Releases"), url: `${REPOSITORY}/releases` },
  { label: msg("Documentation"), url: `${REPOSITORY}#readme` },
  { label: msg("Report a problem"), url: `${REPOSITORY}/issues` },
] as const;

/** One line of the details, in display order. */
export interface Detail {
  label: string;
  value: string;
}

interface Runtime {
  BrowserOpenURL(url: string): void;
  ClipboardSetText(text: string): Promise<boolean>;
}

const text = (value: unknown): string =>
  typeof value === "string" ? value : "";

export function parseDetails(payload: unknown): Detail[] {
  if (!isRecord(payload) || !isRecord(payload.build))
    throw new Error("unexpected details");
  const { build } = payload;
  const commit = text(build.commit);
  const details = [
    { label: msg("Version"), value: text(build.version) },
    {
      label: msg("Commit"),
      value: commit && build.modified === true ? `${commit}, modified` : commit,
    },
    { label: msg("Commit date"), value: text(build.date).slice(0, 10) },
    { label: msg("Platform"), value: text(build.platform) },
    { label: msg("System"), value: text(payload.system) },
    { label: msg("Kernel"), value: text(payload.kernel) },
    { label: msg("Desktop"), value: text(payload.desktop) },
    { label: msg("Session"), value: text(payload.session) },
    { label: "Go", value: text(build.go) },
    { label: "Wails", value: text(build.wails) },
    { label: "KEYZ_HID_MODE", value: text(payload.hid_mode) || "not set" },
    { label: msg("Settings"), value: text(payload.config_dir) },
    { label: msg("Saved data"), value: text(payload.state_dir) },
  ];
  return details.filter(({ value }) => value !== "");
}

/** The Windows and macOS versions are not stable yet. */
export const isExperimental = (details: readonly Detail[]): boolean =>
  details.some(
    ({ label, value }) =>
      label === "Platform" && /^(windows|darwin)\//.test(value),
  );

export function formatDetails(details: readonly Detail[]): string {
  return [
    "KEYZ Elite 400",
    ...details.map(({ label, value }) => `${label}: ${value}`),
  ].join("\n");
}

export async function loadDetails(): Promise<Detail[] | undefined> {
  const about = (
    window as {
      go?: { main?: { About?: { Details?: () => Promise<unknown> } } };
    }
  ).go?.main?.About;
  if (typeof about?.Details !== "function") return undefined;
  return parseDetails(await about.Details());
}

/** The webview neither opens links nor always allows clipboard access. */
export const wailsRuntime = (): Partial<Runtime> | undefined =>
  (window as { runtime?: Partial<Runtime> }).runtime;
