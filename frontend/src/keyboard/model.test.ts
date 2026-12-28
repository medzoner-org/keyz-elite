import { describe, expect, test } from "vitest";
import markup from "./azerty.svg?raw";
import { COLUMNS, ROWS, UNIT, keys, knob, parseLayout, viewBox } from "./model";

const line = (
  id: string,
  row: number,
  w: number,
  h: number,
  x: number,
  label: string,
) =>
  `<g data-key-id="${id}" data-row="${row}" data-w="${w}" data-h="${h}" transform="translate(${x},${row * UNIT})"><rect width="16" height="16"/><text x="8" y="11" font-size="9">${label}</text></g>`;

describe("AZERTY model", () => {
  test("the diagram contains all the expected keys", () => {
    expect(keys).toHaveLength(98);
  });

  test("key ids are unique and stable", () => {
    const ids = keys.map((key) => key.id);
    expect(new Set(ids).size).toBe(ids.length);
    expect(ids).toContain("k-esc");
    expect(ids).toContain("k-enter");
    expect(ids).toContain("k-space");
    expect(ids).toContain("k-shift-left");
    expect(ids).toContain("k-shift-right");
    expect(keys.find((key) => key.id === "k-a")?.label).toBe("A");
    expect(keys.find((key) => key.id === "k-amp")?.label).toBe("&");
    expect(keys.find((key) => key.id === "k-lt")?.label).toBe("<");
  });

  test("a key carries no hardware mapping data", () => {
    expect(Object.keys(keys[0]).sort()).toEqual([
      "fontSize",
      "h",
      "id",
      "label",
      "name",
      "row",
      "w",
      "x",
      "y",
    ]);
  });

  test("every key stays inside the diagram frame", () => {
    for (const key of keys) {
      expect(key.x).toBeGreaterThanOrEqual(0);
      expect(key.x + key.w).toBeLessThanOrEqual(COLUMNS + 1e-9);
      expect(key.y).toBeGreaterThanOrEqual(0);
      expect(key.y + key.h).toBeLessThanOrEqual(ROWS);
      expect(key.row).toBe(Math.floor(key.y));
    }
  });

  test("keys do not overlap", () => {
    const overlaps = keys.flatMap((a, i) =>
      keys
        .slice(i + 1)
        .filter(
          (b) =>
            a.x < b.x + b.w &&
            b.x < a.x + a.w &&
            a.y < b.y + b.h &&
            b.y < a.y + a.h,
        )
        .map((b) => `${a.id}/${b.id}`),
    );
    expect(overlaps).toEqual([]);
  });

  test("the keypad has names distinct from the main block", () => {
    const keypad = keys.filter(({ id }) => /^k-(kp-|numlock)/.test(id));
    expect(keypad).toHaveLength(17);
    for (const { name } of keypad)
      expect(keys.filter((key) => key.name === name)).toHaveLength(1);
    expect(keys.find(({ id }) => id === "k-kp-1")).toMatchObject({
      label: "1",
      name: "Num 1",
    });
  });

  test("every diagram row is represented", () => {
    const rows = new Set(keys.map((key) => key.row));
    expect([...rows].sort()).toEqual([0, 1, 2, 3, 4, 5]);
    expect(keys.find((key) => key.id === "k-enter")?.h).toBe(2);
    expect(keys.find((key) => key.id === "k-space")?.w).toBe(6.25);
  });

  test("the knob sits alone in the top right corner", () => {
    expect(knob.cx + knob.r).toBe(COLUMNS * UNIT - 2);
    expect(knob.cy + knob.r).toBeLessThan(UNIT);
    const topRow = keys.filter(({ row }) => row === 0);
    for (const { x, w } of topRow)
      expect((x + w) * UNIT).toBeLessThan(knob.cx - knob.r);
  });

  test("the frame is read back from the model", () => {
    expect(viewBox).toBe("-4 -4 359 116");
  });

  test("the model file contains no script or inline handler", () => {
    expect(markup).not.toContain("<script");
    expect(markup).not.toMatch(/\son\w+\s*=/);
    expect(markup).not.toContain("javascript:");
    expect(markup).not.toMatch(/data-(hid|slot)/i);
  });
});

describe("model validation", () => {
  test("a duplicate id is refused", () => {
    const markup = [
      line("k-a", 0, 1, 1, 0, "A"),
      line("k-a", 0, 1, 1, 1, "B"),
    ].join("\n");
    // the validator messages are internal: they are never rendered in the UI
    expect(() => parseLayout(markup)).toThrow(/duplicate ID/);
  });

  test("an out-of-frame key is refused", () => {
    expect(() =>
      parseLayout(line("k-a", 0, 1, 1, COLUMNS * UNIT, "A")),
    ).toThrow(/invalid width/);
    expect(() => parseLayout(line("k-a", ROWS, 1, 1, 0, "A"))).toThrow(
      /invalid row/,
    );
    expect(() => parseLayout(line("k-a", 5, 1, 2, 0, "A"))).toThrow(
      /invalid height/,
    );
  });

  test("an empty model or a key without a label is refused", () => {
    expect(() => parseLayout("<svg></svg>")).toThrow(/no keys found/);
    expect(() => parseLayout(line("k-a", 0, 1, 1, 0, ""))).toThrow(
      /missing label/,
    );
  });
});
