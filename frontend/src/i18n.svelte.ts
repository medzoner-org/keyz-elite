import french from "./fr.json";

/** English is the source: its texts are the keys of the other catalogs. */
export const LOCALES = { en: "English", fr: "Français" } as const;
export type Locale = keyof typeof LOCALES;

const CATALOGS: Partial<Record<Locale, Readonly<Record<string, string>>>> = {
  fr: french,
};
const STORAGE_KEY = "locale";

const isLocale = (value: unknown): value is Locale =>
  typeof value === "string" && Object.hasOwn(LOCALES, value);

/** The saved choice, or the language of the system. Storage can be blocked. */
function initialLocale(): Locale {
  if (typeof window === "undefined") return "en";
  try {
    const saved = localStorage.getItem(STORAGE_KEY);
    if (isLocale(saved)) return saved;
  } catch {
    // Fall through to the language of the system.
  }
  const system = navigator.language.slice(0, 2);
  return isLocale(system) ? system : "en";
}

let current = $state<Locale>(initialLocale());

export const locale = (): Locale => current;

export function setLocale(next: string): void {
  if (!isLocale(next)) return;
  current = next;
  try {
    localStorage.setItem(STORAGE_KEY, next);
  } catch {
    // The choice then lasts until the app closes.
  }
}

/** Marks a text for the catalogs where it is declared; t translates it later. */
export const msg = <T extends string>(text: T): T => text;

/** Translates an English text, then fills its {0}, {1}… placeholders. */
export function t(text: string, ...values: readonly unknown[]): string {
  const catalog = CATALOGS[current] ?? {};
  // The text can be a raw error: never read an inherited property.
  const template = Object.hasOwn(catalog, text) ? catalog[text] : text;
  return template.replace(/\{(\d+)\}/g, (match, index) =>
    Number(index) < values.length ? String(values[Number(index)]) : match,
  );
}
