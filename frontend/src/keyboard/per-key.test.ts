import { expect, test } from "vitest";
import { parseSentDrawings } from "./per-key";

const entry = {
  sent_at: "2026-12-25T14:00:00Z",
  drawing: { background: "#0000ff", keys: { "k-a": "#ff8000" } },
};

test("a valid history is kept in order", () => {
  expect(parseSentDrawings([entry])).toEqual([
    { sentAt: entry.sent_at, drawing: entry.drawing },
  ]);
  expect(parseSentDrawings([])).toEqual([]);
});

test.each([
  null,
  {},
  [null],
  [{ ...entry, sent_at: "hier" }],
  [{ ...entry, drawing: { background: "red", keys: {} } }],
  [
    {
      ...entry,
      drawing: { background: "#0000ff", keys: { "k-x1": "#000000" } },
    },
  ],
  [{ ...entry, drawing: { background: "#0000ff", keys: { "k-a": "url(x)" } } }],
])("an unexpected history is refused: %j", (payload) => {
  expect(() => parseSentDrawings(payload)).toThrow();
});
