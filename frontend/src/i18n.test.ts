import { afterEach, describe, expect, it } from "vitest";
import french from "./fr.json";
import { locale, setLocale, t } from "./i18n.svelte";
import { effectLabel } from "./menu";
import { EFFECTS } from "./keyboard/engine";

const sources = import.meta.glob<string>(
  ["./**/*.{svelte,ts}", "!./**/*.test.ts"],
  {
    eager: true,
    query: "?raw",
    import: "default",
  },
);

/** Every text given as a literal to t or msg. */
const used = new Set([
  ...EFFECTS.map(effectLabel),
  ...Object.values(sources).flatMap((source) =>
    Array.from(
      source.matchAll(/(?<![\w.])(?:t|msg)\(\s*("(?:[^"\\]|\\.)*")/g),
      ([, literal]) => JSON.parse(literal) as string,
    ),
  ),
]);

const placeholders = (text: string): string[] =>
  Array.from(text.matchAll(/\{\d+\}/g), ([match]) => match).sort();

afterEach(() => setLocale("en"));

describe("French catalog", () => {
  it("translates every text, and nothing else", () => {
    expect(used.size).toBeGreaterThan(300);
    expect(Object.keys(french).sort()).toEqual([...used].sort());
  });

  it("keeps the placeholders of each text", () => {
    for (const [text, translation] of Object.entries(french))
      expect(placeholders(translation), text).toEqual(placeholders(text));
  });
});

describe("t", () => {
  it("falls back to English", () => {
    setLocale("fr");
    expect(t("not a known text {0}", 1)).toBe("not a known text 1");
    expect(t("toString")).toBe("toString");
  });

  it("inserts values as they are, even if they look like a placeholder", () => {
    expect(t("{0} then {1}", "{1}", "$&")).toBe("{1} then $&");
  });

  it("ignores an unknown language", () => {
    setLocale("fr");
    setLocale("toString");
    expect(locale()).toBe("fr");
    expect(t("Cancel")).toBe("Annuler");
  });
});
