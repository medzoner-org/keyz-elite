import { describe, expect, test } from "vitest";
import {
  ANIMATION_REFUSED,
  isAnimationTier,
  parseAnimationSettings,
  probeAnimation,
  wailsAnimationBindings,
} from "./hardware-animation";

function withWindow(
  value: unknown,
  run: () => void | Promise<void>,
): Promise<void> {
  Object.defineProperty(globalThis, "window", {
    value,
    configurable: true,
    writable: true,
  });
  return Promise.resolve()
    .then(run)
    .finally(() => {
      delete (globalThis as { window?: unknown }).window;
    });
}

describe("Go response validation", () => {
  test("an allowed payload carries a typed tier and flag", () => {
    expect(
      parseAnimationSettings({ allowed: true, speed: 3, colorful: true }),
    ).toEqual({
      allowed: true,
      speed: 3,
      colorful: true,
    });
  });

  test("a refused payload needs no other field", () => {
    expect(
      parseAnimationSettings({ allowed: false, speed: 0, colorful: false }),
    ).toEqual({
      allowed: false,
    });
    expect(parseAnimationSettings({ allowed: false })).toEqual({
      allowed: false,
    });
  });

  test("malformed payloads are rejected before use", () => {
    for (const payload of [
      null,
      [],
      {},
      { allowed: "yes" },
      { allowed: true, speed: 0, colorful: false },
      { allowed: true, speed: 6, colorful: false },
      { allowed: true, speed: 2.5, colorful: false },
      { allowed: true, speed: "3", colorful: false },
      { allowed: true, speed: 3, colorful: "on" },
    ]) {
      expect(() => parseAnimationSettings(payload)).toThrow(
        /unexpected response/,
      );
    }
  });

  test("the tier guard only accepts the five integers", () => {
    expect(isAnimationTier(1)).toBe(true);
    expect(isAnimationTier(5)).toBe(true);
    for (const value of [0, 6, 1.5, NaN, "3" as unknown as number]) {
      expect(isAnimationTier(value)).toBe(false);
    }
  });
});

describe("Wails binding detector", () => {
  const complete = {
    ReadAnimation: async () => ({ allowed: true, speed: 2, colorful: false }),
    PreviewSpeed: async (tier: number) => `speed:${tier}`,
    PreviewColorful: async (enabled: boolean) => `colorful:${enabled}`,
  };

  test("without a window there are no bindings", () => {
    expect(wailsAnimationBindings()).toBeNull();
  });

  test("if even one of the three bindings is missing there are none", async () => {
    for (const missing of [
      "ReadAnimation",
      "PreviewSpeed",
      "PreviewColorful",
    ]) {
      const keyboard: Record<string, unknown> = { ...complete };
      delete keyboard[missing];
      await withWindow({ go: { main: { Keyboard: keyboard } } }, () => {
        expect(wailsAnimationBindings()).toBeNull();
      });
    }
    await withWindow({ go: { main: { Keyboard: {} } } }, () => {
      expect(wailsAnimationBindings()).toBeNull();
    });
    await withWindow(
      { go: { main: { Keyboard: { ...complete, PreviewSpeed: "yes" } } } },
      () => {
        expect(wailsAnimationBindings()).toBeNull();
      },
    );
    await withWindow({}, () => {
      expect(wailsAnimationBindings()).toBeNull();
    });
  });

  test("the three complete bindings give a working bundle", async () => {
    await withWindow({ go: { main: { Keyboard: complete } } }, async () => {
      const bindings = wailsAnimationBindings();
      expect(bindings).not.toBeNull();
      expect(await bindings?.speed(4)).toBe("speed:4");
      expect(await bindings?.colorful(true)).toBe("colorful:true");
    });
  });
});

describe("eligibility probe", () => {
  const bindingsFor = (read: () => Promise<unknown>) => ({
    read,
    speed: async () => "unused",
    colorful: async () => "unused",
  });

  test("an older bridge stays invisible", async () => {
    await expect(probeAnimation(null)).resolves.toEqual({
      phase: "indisponible",
    });
    await expect(probeAnimation()).resolves.toEqual({ phase: "indisponible" });
  });

  test("a recognized Neon Stream byte is authorized with its settings", async () => {
    const state = await probeAnimation(
      bindingsFor(async () => ({ allowed: true, speed: 5, colorful: true })),
    );
    expect(state).toEqual({ phase: "autorise", speed: 5, colorful: true });
  });

  test("a non-Neon effect or an unrecognized byte is refused explicitly", async () => {
    const state = await probeAnimation(
      bindingsFor(async () => ({ allowed: false, speed: 0, colorful: false })),
    );
    expect(state).toEqual({ phase: "refuse", message: ANIMATION_REFUSED });
    if (state.phase !== "refuse") throw new Error("unreachable");
    expect(state.message).toContain("not Neon Stream");
  });

  test("a failing read becomes a bounded explicit error", async () => {
    const state = await probeAnimation(
      bindingsFor(async () => {
        throw new Error("x".repeat(500));
      }),
    );
    expect(state.phase).toBe("erreur");
    if (state.phase !== "erreur") throw new Error("unreachable");
    expect(state.message.length).toBeLessThanOrEqual(201);
    expect(state.message.startsWith("unexpected")).toBe(false);
  });

  test("an invalid reply becomes a readable failure", async () => {
    const state = await probeAnimation(
      bindingsFor(async () => ({ allowed: "yes" })),
    );
    expect(state.phase).toBe("erreur");
    if (state.phase !== "erreur") throw new Error("unreachable");
    expect(state.message).toContain("allowed must be a boolean");
  });
});
