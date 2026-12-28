import { describe, expect, test } from "vitest";
import {
  HardwarePreview,
  flashes,
  parseCanPreview,
  parsePreviewOutcome,
  targetLabel,
  wailsPreviewGateway,
  type PreviewGateway,
} from "./hardware-preview";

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

interface FakeBinding {
  calls: { can: number; preview: number; cancel: number };
  names: string[];
  gateway: PreviewGateway;
}

/** Controllable fake binding: no hardware write is possible. */
function fakeBinding(
  options: {
    canPreview?: unknown;
    canFailure?: string;
    previewFailure?: string;
    outcome?: "restored" | "cancelled";
    manualCan?: boolean;
    manualPreview?: boolean;
    cancelResult?: unknown;
    cancelFailure?: string;
  } = {},
): FakeBinding & {
  settle: (outcome?: "restored" | "cancelled") => void;
  fail: (reason: string) => void;
  releaseCan: (value: unknown) => void;
} {
  const calls = { can: 0, preview: 0, cancel: 0 };
  const names: string[] = [];
  let settle: ((outcome?: "restored" | "cancelled") => void) | null = null;
  let fail: ((reason: string) => void) | null = null;
  let releaseCan: ((value: unknown) => void) | null = null;

  const gateway: PreviewGateway = {
    canPreview: () => {
      calls.can += 1;
      if (options.manualCan)
        return new Promise<unknown>((resolve) => {
          releaseCan = resolve;
        });
      if (options.canFailure)
        return Promise.reject(new Error(options.canFailure));
      return Promise.resolve(options.canPreview);
    },
    preview: (target) => {
      calls.preview += 1;
      names.push(targetLabel(target));
      if (options.previewFailure)
        return Promise.reject(new Error(options.previewFailure));
      if (options.manualPreview)
        return new Promise<unknown>((resolve, reject) => {
          settle = (outcome = options.outcome ?? "restored") =>
            resolve(outcome);
          fail = (reason) => reject(new Error(reason));
        });
      return Promise.resolve(options.outcome ?? "restored");
    },
    cancel: () => {
      calls.cancel += 1;
      if (options.cancelFailure)
        return Promise.reject(new Error(options.cancelFailure));
      return Promise.resolve(
        options.cancelResult === undefined ? true : options.cancelResult,
      );
    },
  };

  return {
    calls,
    names,
    gateway,
    settle: (outcome) => settle?.(outcome),
    fail: (reason) => fail?.(reason),
    releaseCan: (value) => releaseCan?.(value),
  };
}

describe("Go response validation", () => {
  test("CanPreview accepts only a boolean", () => {
    expect(parseCanPreview(true)).toBe(true);
    expect(parseCanPreview(false)).toBe(false);
    expect(() => parseCanPreview("true")).toThrow(/boolean/);
    expect(() => parseCanPreview(null)).toThrow(/boolean/);
    expect(() => parseCanPreview(1)).toThrow(/boolean/);
  });

  test("PreviewEffect accepts only the two expected outcomes", () => {
    expect(parsePreviewOutcome("restored")).toBe("restored");
    expect(parsePreviewOutcome("cancelled")).toBe("cancelled");
    expect(() => parsePreviewOutcome("ok")).toThrow(/restored/);
    expect(() => parsePreviewOutcome(null)).toThrow(/restored/);
    expect(() => parsePreviewOutcome(true)).toThrow(/restored/);
  });

  test("flashing effects are reported explicitly", () => {
    expect(flashes("flash-away")).toBe(true);
    expect(flashes("stars")).toBe(true);
    expect(flashes("static")).toBe(false);
    expect(flashes("breathe")).toBe(false);
  });
});

describe("Wails binding detector", () => {
  test("without a window there is no gateway", () => {
    expect(wailsPreviewGateway()).toBeNull();
  });

  test("if even one of the three bindings is missing there is no gateway", async () => {
    const complete = {
      CanPreview: async () => true,
      PreviewEffect: async () => "restored",
      CancelPreview: async () => true,
    };
    for (const missing of ["CanPreview", "PreviewEffect", "CancelPreview"]) {
      const keyboard: Record<string, unknown> = { ...complete };
      delete keyboard[missing];
      await withWindow({ go: { main: { Keyboard: keyboard } } }, () => {
        expect(wailsPreviewGateway()).toBeNull();
      });
    }
    await withWindow({ go: { main: { Keyboard: {} } } }, () => {
      expect(wailsPreviewGateway()).toBeNull();
    });
    await withWindow(
      { go: { main: { Keyboard: { ...complete, CanPreview: "yes" } } } },
      () => {
        expect(wailsPreviewGateway()).toBeNull();
      },
    );
    await withWindow({}, () => {
      expect(wailsPreviewGateway()).toBeNull();
    });
  });

  test("the three complete bindings give a working gateway", async () => {
    await withWindow(
      {
        go: {
          main: {
            Keyboard: {
              CanPreview: async () => true,
              PreviewEffect: async (name: string) => `seen:${name}`,
              CancelPreview: async () => false,
            },
          },
        },
      },
      async () => {
        const gateway = wailsPreviewGateway();
        expect(gateway).not.toBeNull();
        expect(await gateway?.canPreview()).toBe(true);
        expect(
          await gateway?.preview({ kind: "effect", effect: "breathe" }),
        ).toBe("seen:breathe");
        expect(await gateway?.cancel()).toBe(false);
      },
    );
  });
});

describe("opt-in confirmed by CanPreview", () => {
  test("without a binding the mode is unavailable", async () => {
    const preview = new HardwarePreview(null);
    await expect(preview.init()).resolves.toMatchObject({
      phase: "indisponible",
      reason: "binding",
    });
  });

  test("CanPreview at false leaves the mode unavailable", async () => {
    const { gateway } = fakeBinding({ canPreview: false });
    const preview = new HardwarePreview(gateway);
    const state = await preview.init();
    expect(state).toMatchObject({ phase: "indisponible", reason: "optin" });
    expect(state.message).toContain("opt-in");
    expect(preview.request("static").phase).toBe("indisponible");
  });

  test("an invalid reply or a denial makes the mode unavailable", async () => {
    const invalidReply = new HardwarePreview(
      fakeBinding({ canPreview: "yes" }).gateway,
    );
    expect(await invalidReply.init()).toMatchObject({
      phase: "indisponible",
      reason: "erreur",
    });

    const rejected = new HardwarePreview(
      fakeBinding({ canFailure: "permission denied" }).gateway,
    );
    const state = await rejected.init();
    expect(state).toMatchObject({ phase: "indisponible", reason: "erreur" });
    expect(state.message).toContain("permission denied");
  });

  test("no control is exposed before confirmation", async () => {
    const fake = fakeBinding({ manualCan: true });
    const preview = new HardwarePreview(fake.gateway);
    const pending = preview.init();
    expect(preview.state.phase).toBe("indisponible");
    expect(fake.calls.can).toBe(1);
    fake.releaseCan(true);
    await pending;
    expect(preview.state.phase).toBe("inactif");
  });

  test("a confirmed opt-in opens the explicit confirmation", async () => {
    const fake = fakeBinding({ canPreview: true });
    const preview = new HardwarePreview(fake.gateway);
    await preview.init();
    const state = preview.request("flash-away");
    expect(state).toMatchObject({
      phase: "confirmation",
      target: { kind: "effect", effect: "flash-away" },
    });
    expect(fake.calls.preview).toBe(0);
  });
});

describe("double start blocked", () => {
  test("a second request during confirmation changes nothing", async () => {
    const fake = fakeBinding({ canPreview: true });
    const preview = new HardwarePreview(fake.gateway);
    await preview.init();
    preview.request("breathe");
    const again = preview.request("stars");
    expect(again).toMatchObject({
      phase: "confirmation",
      target: { kind: "effect", effect: "breathe" },
    });
    expect(fake.calls.preview).toBe(0);
  });

  test("a second request during the preview starts nothing", async () => {
    const fake = fakeBinding({ canPreview: true, manualPreview: true });
    const preview = new HardwarePreview(fake.gateway);
    await preview.init();
    preview.request("breathe");
    const running = preview.confirm();
    expect(preview.state.phase).toBe("preview");

    expect(preview.request("stars").phase).toBe("preview");
    const second = await preview.confirm();
    expect(second.phase).toBe("preview");
    expect(fake.calls.preview).toBe(1);
    expect(fake.names).toEqual(["breathe"]);

    fake.settle("restored");
    await running;
    expect(fake.calls.preview).toBe(1);
  });

  test("confirming outside the confirmation starts nothing", async () => {
    const fake = fakeBinding({ canPreview: true });
    const preview = new HardwarePreview(fake.gateway);
    await expect(preview.confirm()).resolves.toMatchObject({
      phase: "indisponible",
    });
    expect(fake.calls.preview).toBe(0);
  });
});

describe("preview outcomes", () => {
  test('"restored" closes the preview with the original profile', async () => {
    const fake = fakeBinding({ canPreview: true, outcome: "restored" });
    const preview = new HardwarePreview(fake.gateway);
    await preview.init();
    preview.request("neon-stream");
    const state = await preview.confirm();
    expect(fake.names).toEqual(["neon-stream"]);
    expect(state).toMatchObject({ phase: "inactif" });
    expect(state.message).toContain("finished");
    expect(state.message).toContain("restored");
  });

  test('"cancelled" reports the backend cancellation', async () => {
    const fake = fakeBinding({ canPreview: true, outcome: "cancelled" });
    const preview = new HardwarePreview(fake.gateway);
    await preview.init();
    preview.request("static");
    const state = await preview.confirm();
    expect(state).toMatchObject({ phase: "inactif" });
    expect(state.message).toContain("cancelled");
  });

  test("a backend denial returns to the available state with the reason", async () => {
    const fake = fakeBinding({
      canPreview: true,
      previewFailure: "hardware preview disabled",
    });
    const preview = new HardwarePreview(fake.gateway);
    await preview.init();
    preview.request("static");
    const state = await preview.confirm();
    expect(state).toMatchObject({ phase: "inactif" });
    expect(state.message).toContain("Hardware preview failed");
    expect(state.message).toContain("hardware preview disabled");
    // the preview can be started again after a denial
    expect(preview.request("static").phase).toBe("confirmation");
  });

  test("an unexpected outcome becomes a readable failure", async () => {
    const fake = fakeBinding({ canPreview: true, outcome: "ok" as never });
    const preview = new HardwarePreview(fake.gateway);
    await preview.init();
    preview.request("static");
    const state = await preview.confirm();
    expect(state).toMatchObject({ phase: "inactif" });
    expect(state.message).toContain("Hardware preview failed");
  });
});

describe("cancellation during the operation", () => {
  test("the confirmation closes without a native call", async () => {
    const fake = fakeBinding({ canPreview: true });
    const preview = new HardwarePreview(fake.gateway);
    await preview.init();
    preview.request("stars");
    const state = await preview.cancel();
    expect(state).toMatchObject({ phase: "inactif" });
    expect(state.message).toContain("nothing was written");
    expect(fake.calls.cancel).toBe(0);
    expect(fake.calls.preview).toBe(0);
  });

  test("cancellation stays possible while the preview is in flight", async () => {
    const fake = fakeBinding({ canPreview: true, manualPreview: true });
    const preview = new HardwarePreview(fake.gateway);
    await preview.init();
    preview.request("flash-away");
    const running = preview.confirm();

    const state = await preview.cancel();
    expect(fake.calls.cancel).toBe(1);
    expect(state.phase).toBe("preview");
    expect(state.message).toContain("is being restored");

    fake.settle("cancelled");
    const settled = await running;
    expect(settled).toMatchObject({ phase: "inactif" });
    expect(settled.message).toContain("cancelled");
  });

  test("a CancelPreview at false stays readable without breaking the preview", async () => {
    const fake = fakeBinding({
      canPreview: true,
      manualPreview: true,
      cancelResult: false,
    });
    const preview = new HardwarePreview(fake.gateway);
    await preview.init();
    preview.request("static");
    const running = preview.confirm();
    const state = await preview.cancel();
    expect(state.phase).toBe("preview");
    expect(state.message).toContain("No hardware preview to cancel");
    fake.settle("restored");
    await running;
    expect(preview.state.phase).toBe("inactif");
  });

  test("a failing cancellation stays in the preview, message bounded", async () => {
    const fake = fakeBinding({
      canPreview: true,
      manualPreview: true,
      cancelFailure: "x".repeat(500),
    });
    const preview = new HardwarePreview(fake.gateway);
    await preview.init();
    preview.request("static");
    const running = preview.confirm();
    const state = await preview.cancel();
    expect(state.phase).toBe("preview");
    expect(state.message.startsWith("Cancellation failed")).toBe(true);
    expect(state.message.length).toBeLessThanOrEqual(201);
    fake.settle("restored");
    await running;
    expect(preview.state.phase).toBe("inactif");
  });

  test("a non-boolean cancellation result becomes a readable failure", async () => {
    const fake = fakeBinding({
      canPreview: true,
      manualPreview: true,
      cancelResult: "yes",
    });
    const preview = new HardwarePreview(fake.gateway);
    await preview.init();
    preview.request("static");
    const running = preview.confirm();
    const state = await preview.cancel();
    expect(state.phase).toBe("preview");
    expect(state.message).toContain("Cancellation failed");
    fake.settle("restored");
    await running;
    expect(preview.state.phase).toBe("inactif");
  });

  test("cancelling with no preview running triggers no call", async () => {
    const fake = fakeBinding({ canPreview: true });
    const preview = new HardwarePreview(fake.gateway);
    await preview.init();
    const state = await preview.cancel();
    expect(state.phase).toBe("inactif");
    expect(fake.calls.cancel).toBe(0);
  });
});

describe("animation preview targets", () => {
  test("a speed preview follows the same confirmation cycle", async () => {
    const fake = fakeBinding({ canPreview: true, outcome: "restored" });
    const preview = new HardwarePreview(fake.gateway);
    await preview.init();
    const opened = preview.requestSpeed(4);
    expect(opened).toMatchObject({
      phase: "confirmation",
      target: { kind: "speed", tier: 4 },
    });
    expect(opened.message).toContain("speed tier 4");
    expect(fake.calls.preview).toBe(0);
    const done = await preview.confirm();
    expect(fake.names).toEqual(["speed tier 4"]);
    expect(done.phase).toBe("inactif");
    expect(done.message).toContain("finished");
  });

  test("a multicolor preview reports its own label and outcome", async () => {
    const fake = fakeBinding({ canPreview: true, outcome: "cancelled" });
    const preview = new HardwarePreview(fake.gateway);
    await preview.init();
    const opened = preview.requestColorful(false);
    expect(opened).toMatchObject({
      target: { kind: "colorful", enabled: false },
    });
    const done = await preview.confirm();
    expect(fake.names).toEqual(["multicolor off"]);
    expect(done.message).toContain("cancelled");
  });

  test("cancellation stays reachable during a speed preview", async () => {
    const fake = fakeBinding({ canPreview: true, manualPreview: true });
    const preview = new HardwarePreview(fake.gateway);
    await preview.init();
    preview.requestSpeed(2);
    const running = preview.confirm();
    const state = await preview.cancel();
    expect(fake.calls.cancel).toBe(1);
    expect(state.phase).toBe("preview");
    fake.settle("cancelled");
    const settled = await running;
    expect(settled).toMatchObject({ phase: "inactif" });
    expect(settled.message).toContain("cancelled");
  });

  test("a running preview blocks any other request", async () => {
    const fake = fakeBinding({ canPreview: true, manualPreview: true });
    const preview = new HardwarePreview(fake.gateway);
    await preview.init();
    preview.request("breathe");
    const running = preview.confirm();
    expect(preview.requestSpeed(3).phase).toBe("preview");
    expect(preview.requestColorful(true).phase).toBe("preview");
    fake.settle("restored");
    await running;
  });

  test("target labels stay explicit", () => {
    expect(targetLabel({ kind: "effect", effect: "breathe" })).toBe("breathe");
    expect(targetLabel({ kind: "speed", tier: 5 })).toBe("speed tier 5");
    expect(targetLabel({ kind: "colorful", enabled: true })).toBe(
      "multicolor on",
    );
  });

  test("animation targets dispatch to the dedicated Wails bindings", async () => {
    await withWindow(
      {
        go: {
          main: {
            Keyboard: {
              CanPreview: async () => true,
              PreviewEffect: async (name: string) => `effect:${name}`,
              ReadAnimation: async () => ({
                allowed: true,
                speed: 3,
                colorful: false,
              }),
              PreviewSpeed: async (tier: number) => `speed:${tier}`,
              PreviewColorful: async (enabled: boolean) =>
                `colorful:${enabled}`,
              CancelPreview: async () => true,
            },
          },
        },
      },
      async () => {
        const gateway = wailsPreviewGateway();
        expect(await gateway?.preview({ kind: "speed", tier: 4 })).toBe(
          "speed:4",
        );
        expect(
          await gateway?.preview({ kind: "colorful", enabled: true }),
        ).toBe("colorful:true");
        expect(
          await gateway?.preview({ kind: "effect", effect: "breathe" }),
        ).toBe("effect:breathe");
      },
    );
  });

  test("animation targets without their bindings are refused", async () => {
    await withWindow(
      {
        go: {
          main: {
            Keyboard: {
              CanPreview: async () => true,
              PreviewEffect: async () => "restored",
              CancelPreview: async () => true,
            },
          },
        },
      },
      async () => {
        const gateway = wailsPreviewGateway();
        await expect(
          gateway?.preview({ kind: "speed", tier: 3 }),
        ).rejects.toThrow(/incomplete Wails binding/);
        await expect(
          gateway?.preview({ kind: "colorful", enabled: false }),
        ).rejects.toThrow(/incomplete Wails binding/);
      },
    );
  });
});
