import { expect, test } from "vitest";
import {
  encodeConfiguration,
  keysFailure,
  parseCollection,
  parseConfiguration,
} from "./stored-keys";

const choices = [{ id: "k-caps", code: 58, assignable: true }];
const macro = { format: "keyz-macro-v1", id: "m", name: "M", events: [1] };

test("a sent configuration can be loaded and encoded again", () => {
  const document = encodeConfiguration(
    [
      ["k-caps", { key: 63 }],
      ["k-f9", { macro: "m" }],
    ],
    [macro, { id: "unused", name: "Unused" }],
  );
  expect(JSON.parse(document).macros).toEqual([macro]);
  const loaded = parseConfiguration({ choices, document });
  expect(encodeConfiguration(loaded.targets, loaded.macros)).toBe(document);
  expect(parseConfiguration({ choices, document: "" }).targets).toEqual([]);
});

test.each([
  null,
  { choices, document: "{}" },
  { choices: [{ id: "k-unknown", code: 1, assignable: true }], document: "" },
  {
    choices,
    document: '{"format":"keyz-keys-v1","keys":{"k-a":{}},"macros":[]}',
  },
])("an unexpected configuration is refused: %j", (payload) => {
  expect(() => parseConfiguration(payload)).toThrow();
});

test("the saved macro collection is checked", () => {
  expect(parseCollection({ documents: [JSON.stringify(macro)] })).toEqual([
    macro,
  ]);
  expect(() => parseCollection({ documents: ["{}"] })).toThrow();
});

test("only failures before a write claim that nothing was written", () => {
  expect(keysFailure("keys-invalid")).toContain("No write performed");
  expect(keysFailure(new Error("other"))).not.toContain("No write performed");
  expect(keysFailure("keys-not-saved")).toContain("stored in the keyboard");
  expect(keysFailure("keys-lighting-changed")).toContain("lighting");
  expect(keysFailure("keys-not-restored")).toContain("Restore factory keys");
});
