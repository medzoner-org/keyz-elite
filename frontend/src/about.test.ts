import { expect, test } from "vitest";
import { formatDetails, isExperimental, parseDetails } from "./about";

const build = {
  version: "0.6.0",
  commit: "0123456789ab",
  date: "2026-12-27T12:00:00Z",
  modified: true,
  go: "go1.27.1",
  wails: "",
  platform: "linux/amd64",
};

test("details are ordered and unknown values are left out", () => {
  const report = formatDetails(parseDetails({ build, system: "Ubuntu" }));
  expect(report).toContain("Version: 0.6.0\nCommit: 0123456789ab, modified");
  expect(report).toContain("Commit date: 2026-12-27\n");
  expect(report).toContain("KEYZ_HID_MODE: not set");
  expect(report).not.toContain("Wails");
});

test.each([
  ["linux/amd64", false],
  ["windows/amd64", true],
  ["darwin/arm64", true],
  ["unknown", false],
  ["", false],
])("platform %j is experimental: %j", (platform, expected) => {
  const details = parseDetails({ build: { ...build, platform } });
  expect(isExperimental(details)).toBe(expected);
});

test("an unexpected answer is refused", () => {
  expect(() => parseDetails(null)).toThrow();
  expect(() => parseDetails({})).toThrow();
});
