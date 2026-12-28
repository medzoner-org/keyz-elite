import { expect, test } from "vitest";
import {
  MAX_PROFILE_BYTES,
  parseExport,
  parseHistory,
  parseProfile,
  parseProfiles,
  readProfileFile,
} from "./local-profiles";

const profile = {
  id: "A".repeat(26),
  revision: "0000000002",
  name: "<Bureau>",
  effect: "breathe",
  level: 0,
};

test("the bridge accepts canonical identifiers and the supported zero brightness", () => {
  expect(parseProfiles([profile])).toEqual([profile]);
  expect(parseExport(false)).toBe(false);
  expect(() => parseExport("true")).toThrow();
});

test.each([
  { id: "../another" },
  { id: `${"A".repeat(25)}\n` },
  { revision: "0000000000" },
  { name: "é".repeat(17) },
  { effect: "unknown" },
  { level: 21 },
  { level: "0" },
])("rejects malformed profile data: %o", (override) => {
  expect(() => parseProfile({ ...profile, ...override })).toThrow();
});

test("lists and histories are bounded and have stable unique keys", () => {
  expect(parseProfiles([])).toEqual([]);
  expect(() => parseProfiles([profile, profile])).toThrow();
  expect(() => parseProfiles(Array(33).fill(profile))).toThrow();
  const { id: _id, ...current } = profile;
  const old = { ...current, revision: "0000000001", effect: "static" };
  expect(parseHistory([current, old])).toEqual([current, old]);
  expect(() => parseHistory([old, current])).toThrow();
  expect(() => parseHistory([current, current])).toThrow();
  expect(() => parseHistory(Array(65).fill(current))).toThrow();
});

test("file input is byte-bounded and does not rewrite the v1 JSON", async () => {
  await expect(readProfileFile(new Blob())).rejects.toThrow("1024 bytes");
  await expect(
    readProfileFile(new Blob(["é".repeat(MAX_PROFILE_BYTES / 2 + 1)])),
  ).rejects.toThrow("1024 bytes");
  await expect(
    readProfileFile(new Blob([new Uint8Array([0xff])])),
  ).rejects.toThrow();
  const raw = '\ufeff{"name":"Éclairage"}';
  await expect(readProfileFile(new Blob([raw]))).resolves.toBe(raw);
});
