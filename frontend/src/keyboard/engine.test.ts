import { describe, expect, test } from "vitest";
import {
  EFFECTS,
  FakeEngine,
  LEVELS,
  PREVIEW_MS,
  snapLevel,
  type Scheduler,
} from "./engine";

function manualScheduler() {
  const pending = new Map<number, { task: () => void; delayMs: number }>();
  let next = 0;
  const scheduler: Scheduler = {
    schedule(task, delayMs) {
      const handle = ++next;
      pending.set(handle, { task, delayMs });
      return handle;
    },
    cancel(handle) {
      pending.delete(handle as number);
    },
  };
  return {
    scheduler,
    get scheduled() {
      return [...pending.values()];
    },
    run() {
      const tasks = [...pending.values()];
      pending.clear();
      for (const { task } of tasks) task();
    },
  };
}

function engineWithClock() {
  const clock = manualScheduler();
  return { engine: new FakeEngine(clock.scheduler), clock };
}

describe("brightness levels", () => {
  test("the six levels are the ones from the CLI", () => {
    expect([...LEVELS]).toEqual([0, 20, 40, 60, 80, 100]);
    expect(LEVELS).toHaveLength(6);
  });

  test("a value is snapped to the closest level", () => {
    expect(snapLevel(0)).toBe(0);
    expect(snapLevel(55)).toBe(60);
    expect(snapLevel(49)).toBe(40);
    expect(snapLevel(80)).toBe(80);
  });

  test("bounds are locked to 0 and 100", () => {
    expect(snapLevel(-40)).toBe(0);
    expect(snapLevel(250)).toBe(100);
    expect(snapLevel(100)).toBe(100);
  });

  test("a non-finite value is refused", () => {
    expect(() => snapLevel(Number.NaN)).toThrow(RangeError);
    expect(() => snapLevel(Number.POSITIVE_INFINITY)).toThrow(RangeError);
  });
});

describe("simulation / preview / apply / undo cycle", () => {
  test("the initial state is an offline simulation with no undo available", () => {
    const { engine } = engineWithClock();
    const view = engine.view();
    expect(view.phase).toBe("simulation");
    expect(view.device).toEqual({ level: 80, effect: "static" });
    expect(view.draft).toEqual(view.device);
    expect(view.canCancel).toBe(false);
    expect(view.message).toContain("Offline simulation");
  });

  test("the draft does not touch the simulated keyboard", () => {
    const { engine } = engineWithClock();
    engine.setLevel(20);
    engine.setEffect("breathe");
    const view = engine.view();
    expect(view.draft).toEqual({ level: 20, effect: "breathe" });
    expect(view.device).toEqual({ level: 80, effect: "static" });
  });

  test("loading a saved profile changes only the draft, even during preview", () => {
    const { engine, clock } = engineWithClock();
    engine.setLevel(60);
    engine.preview();
    engine.loadDraft({ effect: "breathe", level: 0 });
    expect(engine.view()).toMatchObject({
      phase: "apercu",
      canCancel: true,
      draft: { effect: "breathe", level: 0 },
      device: { effect: "static", level: 60 },
    });
    clock.run();
    expect(engine.view()).toMatchObject({
      phase: "simulation",
      draft: { effect: "breathe", level: 0 },
      device: { effect: "static", level: 80 },
    });
  });

  test("the preview applies the draft then restores after five seconds", () => {
    const { engine, clock } = engineWithClock();
    engine.setLevel(40);
    engine.preview();

    let view = engine.view();
    expect(view.phase).toBe("apercu");
    expect(view.device.level).toBe(40);
    expect(view.canCancel).toBe(true);
    expect(clock.scheduled).toHaveLength(1);
    expect(clock.scheduled[0].delayMs).toBe(PREVIEW_MS);
    expect(PREVIEW_MS).toBe(5000);

    clock.run();
    view = engine.view();
    expect(view.phase).toBe("simulation");
    expect(view.device).toEqual({ level: 80, effect: "static" });
    expect(view.draft.level).toBe(40);
    expect(view.canCancel).toBe(false);
    expect(view.message).toContain("Preview finished");
    expect(clock.scheduled).toHaveLength(0);
  });

  test("a second preview is refused while one is running", () => {
    const { engine, clock } = engineWithClock();
    engine.setLevel(60);
    engine.preview();
    engine.setLevel(20);
    engine.preview();

    const view = engine.view();
    expect(view.phase).toBe("apercu");
    expect(view.device.level).toBe(60);
    expect(view.message).toContain("already running");
    expect(clock.scheduled).toHaveLength(1);
  });

  test("applying during a preview is refused", () => {
    const { engine, clock } = engineWithClock();
    engine.setLevel(0);
    engine.preview();
    engine.apply();

    const view = engine.view();
    expect(view.phase).toBe("apercu");
    expect(view.device.level).toBe(0);
    expect(view.message).toContain("preview");
    expect(clock.scheduled).toHaveLength(1);
  });

  test("applying makes the draft permanent and allows undo", () => {
    const { engine, clock } = engineWithClock();
    engine.setLevel(100);
    engine.setEffect("rainbow");
    engine.apply();

    let view = engine.view();
    expect(view.phase).toBe("application");
    expect(view.device).toEqual({ level: 100, effect: "rainbow" });
    expect(view.canCancel).toBe(true);
    expect(clock.scheduled).toHaveLength(0);

    engine.cancel();
    view = engine.view();
    expect(view.phase).toBe("simulation");
    expect(view.device).toEqual({ level: 80, effect: "static" });
    expect(view.canCancel).toBe(false);
    expect(clock.scheduled).toHaveLength(0);
  });

  test("undoing during a preview restores immediately and drops the timer", () => {
    const { engine, clock } = engineWithClock();
    engine.setLevel(20);
    engine.preview();
    engine.cancel();

    const view = engine.view();
    expect(view.phase).toBe("simulation");
    expect(view.device.level).toBe(80);
    expect(view.canCancel).toBe(false);
    expect(clock.scheduled).toHaveLength(0);

    clock.run();
    expect(engine.view().device.level).toBe(80);
  });

  test("undoing without changes reports there is nothing to undo", () => {
    const { engine } = engineWithClock();
    engine.cancel();
    const view = engine.view();
    expect(view.message).toContain("Nothing to undo");
    expect(view.device.level).toBe(80);
    expect(view.canCancel).toBe(false);

    engine.cancel();
    expect(engine.view().message).toContain("Nothing to undo");
  });

  test("after a finished preview the draft stays editable", () => {
    const { engine, clock } = engineWithClock();
    engine.setLevel(0);
    engine.preview();
    clock.run();

    engine.setLevel(100);
    engine.apply();
    const view = engine.view();
    expect(view.device.level).toBe(100);
    expect(view.phase).toBe("application");
  });

  test("the effect list stays the fifteen ordinary effects", () => {
    expect(EFFECTS).toHaveLength(15);
    expect(EFFECTS[0]).toBe("static");
    expect(EFFECTS).not.toContain("off");
  });
});
