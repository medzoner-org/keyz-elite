import { isRecord } from "./input-planner";

const REPOSITORY = "https://github.com/medzoner-org/keyz-elite-400";

export const LINKS = [
  { label: "Source code", url: REPOSITORY },
  { label: "Releases", url: `${REPOSITORY}/releases` },
  { label: "Documentation", url: `${REPOSITORY}#readme` },
  { label: "Report a problem", url: `${REPOSITORY}/issues` },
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
    { label: "Version", value: text(build.version) },
    {
      label: "Commit",
      value: commit && build.modified === true ? `${commit}, modified` : commit,
    },
    { label: "Commit date", value: text(build.date).slice(0, 10) },
    { label: "Platform", value: text(build.platform) },
    { label: "System", value: text(payload.system) },
    { label: "Kernel", value: text(payload.kernel) },
    { label: "Desktop", value: text(payload.desktop) },
    { label: "Session", value: text(payload.session) },
    { label: "Go", value: text(build.go) },
    { label: "Wails", value: text(build.wails) },
    { label: "KEYZ_HID_MODE", value: text(payload.hid_mode) || "not set" },
    { label: "Settings", value: text(payload.config_dir) },
    { label: "Saved data", value: text(payload.state_dir) },
  ];
  return details.filter(({ value }) => value !== "");
}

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
