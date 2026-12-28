import { expect, test } from "vitest";
import { encodeSettings, parseSnapshot, settingOf } from "./steam-games";

const payload = {
  revision: "r",
  document: encodeSettings([
    ["70", "breathe"],
    ["999", 0],
  ]),
  installed: [{ id: 70, name: "Half-Life" }],
  error: "",
  service: { installed: true, enabled: true, active: true, error: "" },
  blocked: false,
};

test("installed games come first, then configured games which were not found", () => {
  const { games, settings } = parseSnapshot(payload);
  expect(games.map(({ id }) => id)).toEqual(["70", "999"]);
  expect(games[1].name).toContain("not found");
  expect(settings.get("999")).toBe(0);
  expect(encodeSettings(settings)).toBe(payload.document);
});

test.each([
  null,
  { ...payload, service: {} },
  { ...payload, installed: [{ id: "70", name: "x" }] },
  { ...payload, document: encodeSettings([["70", "disco"]]) },
  { ...payload, document: encodeSettings([["70", 50]]) },
  { ...payload, document: "{}" },
])("an unexpected answer is refused: %j", (value) => {
  expect(() => parseSnapshot(value)).toThrow();
});

test("an unusable games file still reports the service", () => {
  const value = { ...payload, revision: "", document: "", error: "damaged" };
  expect(parseSnapshot(value).error).toBe("damaged");
  expect(parseSnapshot(value).service.active).toBe(true);
});

test("select options map to settings", () => {
  expect(settingOf("40")).toBe(40);
  expect(settingOf("static")).toBe("static");
});
