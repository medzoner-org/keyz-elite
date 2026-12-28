import { describe, expect, test } from "vitest";
import {
  StatusProbe,
  parseStatusRead,
  wailsGateway,
  type StatusGateway,
} from "./device-status";

const CONNECTED = {
  connected: true,
  status: { effect: 11, name: "neon-stream", brightness: 100 },
};

function deferredGateway() {
  let calls = 0;
  const holder: {
    settle?: (value: unknown) => void;
    fail?: (reason: unknown) => void;
  } = {};
  const gateway: StatusGateway = {
    read: () => {
      calls += 1;
      return new Promise<unknown>((resolve, reject) => {
        holder.settle = resolve;
        holder.fail = reject;
      });
    },
  };
  return {
    gateway,
    settle: (value: unknown) => holder.settle?.(value),
    fail: (reason: unknown) => holder.fail?.(reason),
    get calls() {
      return calls;
    },
  };
}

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
  test("a missing keyboard is accepted", () => {
    expect(parseStatusRead({ connected: false })).toEqual({ connected: false });
  });

  test("a complete status is accepted", () => {
    expect(parseStatusRead(CONNECTED)).toEqual(CONNECTED);
  });

  test("unexpected response shapes are refused", () => {
    expect(() => parseStatusRead(null)).toThrow(/expected object/);
    expect(() => parseStatusRead([])).toThrow(/expected object/);
    expect(() => parseStatusRead("ok")).toThrow(/expected object/);
    expect(() => parseStatusRead({ connected: "true" })).toThrow(/connected/);
    expect(() => parseStatusRead({ connected: true })).toThrow(
      /status missing/,
    );
    expect(() => parseStatusRead({ connected: true, status: [] })).toThrow(
      /status missing/,
    );
  });

  test("out-of-range fields are refused", () => {
    const status = CONNECTED.status;
    expect(() =>
      parseStatusRead({ connected: true, status: { ...status, effect: 1.5 } }),
    ).toThrow(/effect/);
    expect(() =>
      parseStatusRead({ connected: true, status: { ...status, effect: 256 } }),
    ).toThrow(/effect/);
    expect(() =>
      parseStatusRead({ connected: true, status: { ...status, effect: "11" } }),
    ).toThrow(/effect/);
    expect(() =>
      parseStatusRead({ connected: true, status: { ...status, name: "" } }),
    ).toThrow(/name/);
    expect(() =>
      parseStatusRead({
        connected: true,
        status: { ...status, name: "x".repeat(65) },
      }),
    ).toThrow(/name/);
    expect(() =>
      parseStatusRead({
        connected: true,
        status: { ...status, brightness: 101 },
      }),
    ).toThrow(/brightness/);
    expect(() =>
      parseStatusRead({
        connected: true,
        status: { ...status, brightness: "60" },
      }),
    ).toThrow(/brightness/);
  });
});

describe("Wails binding detector", () => {
  test("without a window there is no gateway", () => {
    expect(wailsGateway()).toBeNull();
  });

  test("without a binding, or with an incomplete one, there is no gateway", async () => {
    await withWindow({}, () => {
      expect(wailsGateway()).toBeNull();
    });
    await withWindow({ go: { main: { Keyboard: {} } } }, () => {
      expect(wailsGateway()).toBeNull();
    });
    await withWindow(
      { go: { main: { Keyboard: { ReadStatus: "no" } } } },
      () => {
        expect(wailsGateway()).toBeNull();
      },
    );
  });

  test("the binding exposes a single promise-based read", async () => {
    let calls = 0;
    await withWindow(
      {
        go: {
          main: {
            Keyboard: {
              ReadStatus: () => {
                calls += 1;
                return Promise.resolve(CONNECTED);
              },
            },
          },
        },
      },
      async () => {
        const gateway = wailsGateway();
        expect(gateway).not.toBeNull();
        expect(await gateway?.read()).toEqual(CONNECTED);
        expect(calls).toBe(1);

        const probe = new StatusProbe();
        expect(probe.state.phase).toBe("inactif");
        await probe.read();
        expect(probe.state).toEqual({
          phase: "connecte",
          status: CONNECTED.status,
        });
        expect(calls).toBe(2);
      },
    );
  });
});

describe("read cycle", () => {
  test("outside Wails the simulation stays without hardware read", async () => {
    const probe = new StatusProbe(null);
    expect(probe.state).toEqual({ phase: "indisponible" });
    await expect(probe.read()).resolves.toEqual({ phase: "indisponible" });
    expect(probe.state.phase).toBe("indisponible");
  });

  test("a successful read returns the validated status", async () => {
    const { gateway, settle } = deferredGateway();
    const probe = new StatusProbe(gateway);
    expect(probe.state).toEqual({ phase: "inactif" });

    const pending = probe.read();
    expect(probe.state).toEqual({ phase: "lecture" });
    settle(CONNECTED);
    await pending;
    expect(probe.state).toEqual({
      phase: "connecte",
      status: CONNECTED.status,
    });
  });

  test("a disconnected keyboard is told apart from an error", async () => {
    const probe = new StatusProbe({
      read: () => Promise.resolve({ connected: false }),
    });
    await probe.read();
    expect(probe.state).toEqual({ phase: "deconnecte" });
  });

  test("a permission denial becomes a readable error state", async () => {
    const probe = new StatusProbe({
      read: () => Promise.reject(new Error("permission denied")),
    });
    await probe.read();
    expect(probe.state).toEqual({
      phase: "erreur",
      message: "permission denied",
    });
  });

  test("an invalid response becomes an error state", async () => {
    const probe = new StatusProbe({
      read: () => Promise.resolve({ connected: "yes" }),
    });
    await probe.read();
    expect(probe.state.phase).toBe("erreur");
    expect(probe.state).toMatchObject({ phase: "erreur" });
  });

  test("the error message stays bounded", async () => {
    const probe = new StatusProbe({
      read: () => Promise.reject(new Error("x".repeat(500))),
    });
    await probe.read();
    if (probe.state.phase !== "erreur")
      throw new Error("expected an error state");
    expect(probe.state.message.length).toBeLessThanOrEqual(201);
    expect(probe.state.message.endsWith("…")).toBe(true);
  });

  test("only one request is in flight at a time", async () => {
    const clock = deferredGateway();
    const probe = new StatusProbe(clock.gateway);

    const first = probe.read();
    const second = probe.read();
    expect(second).toBe(first);
    expect(clock.calls).toBe(1);
    expect(probe.state).toEqual({ phase: "lecture" });

    clock.settle(CONNECTED);
    await expect(first).resolves.toEqual({
      phase: "connecte",
      status: CONNECTED.status,
    });

    const retry = probe.read();
    expect(clock.calls).toBe(2);
    clock.settle(CONNECTED);
    await expect(retry).resolves.toEqual({
      phase: "connecte",
      status: CONNECTED.status,
    });
  });

  test("a failed read releases the next request", async () => {
    const clock = deferredGateway();
    const probe = new StatusProbe(clock.gateway);

    const pending = probe.read();
    clock.fail(new Error("detach"));
    await pending;
    expect(probe.state.phase).toBe("erreur");

    const retry = probe.read();
    expect(clock.calls).toBe(2);
    clock.settle(CONNECTED);
    await retry;
    expect(probe.state.phase).toBe("connecte");
  });
});
