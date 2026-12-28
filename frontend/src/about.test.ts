import { expect, test } from "vitest";
import { formatDetails, parseDetails } from "./about";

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

test("an unexpected answer is refused", () => {
  expect(() => parseDetails(null)).toThrow();
  expect(() => parseDetails({})).toThrow();
});
