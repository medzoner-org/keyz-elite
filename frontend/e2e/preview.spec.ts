import { expect, test, type Page } from "@playwright/test";
import { openItem } from "./navigation";

type Outcome = "restored" | "cancelled";

interface AnimationOptions {
  allowed: boolean;
  speed?: number;
  colorful?: boolean;
}

interface FakeOptions {
  canPreview?: boolean;
  canManual?: boolean;
  canFailure?: string;
  previewManual?: boolean;
  previewFailure?: string;
  outcome?: Outcome;
  cancelResult?: boolean;
  /** null simule un ancien mock sans les trois bindings d'animation. */
  animation?: AnimationOptions | null;
}

interface FakeCounters {
  can: number;
  preview: number;
  cancel: number;
  read: number;
  speed: number;
  colorful: number;
  names: string[];
  tiers: number[];
  flags: boolean[];
}

/** Simulated Wails bridge: the three bindings exist and are driven by the test. */
async function installFake(page: Page, options: FakeOptions): Promise<void> {
  await page.addInitScript((options) => {
    const state = {
      can: 0,
      preview: 0,
      cancel: 0,
      read: 0,
      speed: 0,
      colorful: 0,
      names: [] as string[],
      tiers: [] as number[],
      flags: [] as boolean[],
      settle: null as null | ((outcome?: string) => void),
      releaseCan: null as null | ((value: unknown) => void),
    };
    const run = (): Promise<unknown> => {
      if (options.previewFailure)
        return Promise.reject(new Error(options.previewFailure));
      if (options.previewManual)
        return new Promise((resolve) => {
          state.settle = (outcome = options.outcome ?? "restored") =>
            resolve(outcome);
        });
      return Promise.resolve(options.outcome ?? "restored");
    };
    const animation = options.animation ?? { allowed: false };
    const Keyboard = {
      CanPreview: async (): Promise<unknown> => {
        state.can += 1;
        if (options.canManual)
          return new Promise((resolve) => {
            state.releaseCan = resolve;
          });
        if (options.canFailure) throw new Error(options.canFailure);
        return options.canPreview ?? true;
      },
      PreviewEffect: (name: string): Promise<unknown> => {
        state.preview += 1;
        state.names.push(name);
        return run();
      },
      CancelPreview: async (): Promise<boolean> => {
        state.cancel += 1;
        return options.cancelResult ?? true;
      },
      ...(options.animation === null
        ? {}
        : {
            ReadAnimation: async (): Promise<unknown> => {
              state.read += 1;
              return {
                allowed: animation.allowed,
                speed: animation.speed ?? 0,
                colorful: animation.colorful ?? false,
              };
            },
            PreviewSpeed: (tier: number): Promise<unknown> => {
              state.speed += 1;
              state.tiers.push(tier);
              return run();
            },
            PreviewColorful: (enabled: boolean): Promise<unknown> => {
              state.colorful += 1;
              state.flags.push(enabled);
              return run();
            },
          }),
    };
    Object.assign(window, { go: { main: { Keyboard } } });
    (window as unknown as { __fake: typeof state }).__fake = state;
  }, options);
}

function fakeCounters(page: Page): Promise<FakeCounters> {
  return page.evaluate(() => {
    const fake = (
      window as unknown as {
        __fake: {
          can: number;
          preview: number;
          cancel: number;
          read: number;
          speed: number;
          colorful: number;
          names: string[];
          tiers: number[];
          flags: boolean[];
        };
      }
    ).__fake;
    return {
      ...fake,
      names: [...fake.names],
      tiers: [...fake.tiers],
      flags: [...fake.flags],
    };
  });
}

function settlePreview(page: Page, outcome: Outcome): Promise<void> {
  return page.evaluate((value) => {
    const fake = (
      window as unknown as { __fake: { settle?: (outcome?: string) => void } }
    ).__fake;
    fake.settle?.(value);
  }, outcome);
}

function releaseOptIn(page: Page, value: boolean): Promise<void> {
  return page.evaluate((allowed) => {
    const fake = (
      window as unknown as { __fake: { releaseCan?: (value: unknown) => void } }
    ).__fake;
    fake.releaseCan?.(allowed);
  }, value);
}

const status = (page: Page) =>
  page.getByRole("status", { name: "Hardware preview feedback" });
const start = (page: Page) =>
  page.getByRole("button", { name: "Hardware preview", exact: true });
const confirm = (page: Page) =>
  page.getByRole("button", { name: "Confirm hardware preview" });
const cancel = (page: Page) =>
  page.getByRole("button", { name: "Cancel hardware preview" });

test("opt-in refused by CanPreview: no preview control at all", async ({
  page,
}) => {
  await installFake(page, { canPreview: false });
  await page.goto("/");
  await expect(status(page)).toContainText(
    "CanPreview does not confirm the opt-in",
  );
  await expect(start(page)).toHaveCount(0);
  await expect(confirm(page)).toHaveCount(0);
  await expect(cancel(page)).toHaveCount(0);
  expect((await fakeCounters(page)).can).toBe(1);
});

test("incomplete binding: nothing is enabled", async ({ page }) => {
  await page.addInitScript(() => {
    Object.assign(window, {
      go: {
        main: { Keyboard: { ReadStatus: async () => ({ connected: false }) } },
      },
    });
  });
  await page.goto("/");
  await expect(status(page)).toContainText("incomplete Wails binding");
  await expect(start(page)).toHaveCount(0);
  await expect(cancel(page)).toHaveCount(0);
});

test("nothing is exposed before the opt-in is confirmed", async ({ page }) => {
  await installFake(page, { canManual: true });
  await page.goto("/");
  await expect(start(page)).toHaveCount(0);
  await releaseOptIn(page, true);
  await expect(start(page)).toBeVisible();
});

test("explicit confirmation, preview cancelled during the operation", async ({
  page,
}) => {
  await installFake(page, { previewManual: true, outcome: "cancelled" });
  await page.goto("/");
  await openItem(page, "Flash away");

  await start(page).click();
  await expect(page.getByText(/photosensitivity/)).toBeVisible();
  await expect(page.getByText(/flashes\s+the\s+keys/)).toBeVisible();
  await expect(status(page)).toContainText("Explicit confirmation required");
  // nothing is written before the confirmation
  expect((await fakeCounters(page)).preview).toBe(0);

  await confirm(page).click();
  await expect(status(page)).toContainText(
    "Hardware preview of flash-away running",
  );
  await expect(cancel(page)).toBeEnabled();
  const running = await fakeCounters(page);
  expect(running.preview).toBe(1);
  expect(running.names).toEqual(["flash-away"]);

  await cancel(page).click();
  await expect(status(page)).toContainText("Cancellation requested");
  expect((await fakeCounters(page)).cancel).toBe(1);

  await settlePreview(page, "cancelled");
  await expect(status(page)).toContainText("Hardware preview cancelled");
  await expect(start(page)).toBeVisible();
});

test("double start blocked, cancellation reachable during the preview", async ({
  page,
}) => {
  await installFake(page, { previewManual: true });
  await page.goto("/");
  await start(page).click();
  await confirm(page).click();
  await expect(status(page)).toContainText("running");

  await expect(start(page)).toHaveCount(0);
  await expect(confirm(page)).toHaveCount(0);
  await expect(cancel(page)).toBeEnabled();
  expect((await fakeCounters(page)).preview).toBe(1);
  expect((await fakeCounters(page)).cancel).toBe(0);

  await settlePreview(page, "restored");
  await expect(status(page)).toContainText("Hardware preview finished");
  await expect(start(page)).toBeVisible();
});

test("backend denial: back to the available state with the reason", async ({
  page,
}) => {
  await installFake(page, {
    previewFailure: "hardware preview disabled: KEYZ_DESKTOP_PREVIEW=1",
  });
  await page.goto("/");
  await start(page).click();
  await confirm(page).click();
  await expect(status(page)).toContainText("Hardware preview failed");
  await expect(status(page)).toContainText("KEYZ_DESKTOP_PREVIEW=1");
  await expect(start(page)).toBeVisible();
});

test("preview confirmed then restored by the backend", async ({ page }) => {
  await installFake(page, { outcome: "restored" });
  await page.goto("/");
  await openItem(page, "Breathe");
  await start(page).click();
  await confirm(page).click();
  await expect(status(page)).toContainText("Hardware preview finished");
  await expect(status(page)).toContainText("original profile restored");
  expect((await fakeCounters(page)).names).toEqual(["breathe"]);
  expect((await fakeCounters(page)).cancel).toBe(0);
});

const animationHeading = (page: Page) =>
  page.getByRole("heading", { name: "Neon Stream animation preview" });
const animationStatus = (page: Page) =>
  page.getByRole("status", { name: "Animation preview feedback" });
const speedStart = (page: Page) =>
  page.getByRole("button", { name: "Preview the speed tier" });
const colorfulStart = (page: Page) =>
  page.getByRole("button", { name: "Preview multicolor" });
const confirmAnimation = (page: Page) =>
  page.getByRole("button", { name: "Confirm animation preview" });
const cancelAnimation = (page: Page) =>
  page.getByRole("button", { name: "Cancel animation preview" });
const tierSelect = (page: Page) =>
  page.getByRole("combobox", { name: "Speed tier" });
const multicolor = (page: Page) =>
  page.getByRole("checkbox", { name: "Multicolor" });

test("an older bridge without animation bindings keeps the preview hidden", async ({
  page,
}) => {
  await installFake(page, { animation: null });
  await page.goto("/");
  await expect(animationHeading(page)).toHaveCount(0);
  await expect(speedStart(page)).toHaveCount(0);
  await expect(colorfulStart(page)).toHaveCount(0);
  // the effect preview of the complete bindings stays usable
  await expect(start(page)).toBeVisible();
  expect((await fakeCounters(page)).read).toBe(0);
});

test("offline, without any bridge, the animation preview stays hidden", async ({
  page,
}) => {
  await page.goto("/");
  await expect(animationHeading(page)).toHaveCount(0);
  await expect(speedStart(page)).toHaveCount(0);
  await expect(page.getByText("Offline demo", { exact: true })).toBeVisible();
});

test("a non-Neon effect or an unrecognized byte refuses the animation preview", async ({
  page,
}) => {
  await installFake(page, { animation: { allowed: false } });
  await page.goto("/");
  await expect(animationHeading(page)).toBeVisible();
  await expect(animationStatus(page)).toContainText("not Neon Stream");
  await expect(speedStart(page)).toHaveCount(0);
  await expect(colorfulStart(page)).toHaveCount(0);
  await expect(multicolor(page)).toHaveCount(0);
  await expect(tierSelect(page)).toHaveCount(0);
  const counters = await fakeCounters(page);
  expect(counters.read).toBe(1);
  expect(counters.speed).toBe(0);
  expect(counters.colorful).toBe(0);
});

test("speed preview confirmed then cancelled during the operation", async ({
  page,
}) => {
  await installFake(page, {
    animation: { allowed: true, speed: 3, colorful: false },
    previewManual: true,
  });
  await page.goto("/");
  await expect(animationHeading(page)).toBeVisible();
  await expect(page.getByText(/Active on the keyboard: speed 3/)).toBeVisible();
  await tierSelect(page).selectOption("5");

  await speedStart(page).click();
  await expect(status(page)).toContainText(
    "Explicit confirmation required to preview speed tier 5",
  );
  await expect(speedStart(page)).toHaveCount(0);
  // nothing is written before the confirmation
  expect((await fakeCounters(page)).speed).toBe(0);
  expect((await fakeCounters(page)).preview).toBe(0);

  await confirmAnimation(page).click();
  await expect(status(page)).toContainText(
    "Hardware preview of speed tier 5 running",
  );
  await expect(cancelAnimation(page)).toBeEnabled();
  const running = await fakeCounters(page);
  expect(running.speed).toBe(1);
  expect(running.tiers).toEqual([5]);

  await cancelAnimation(page).click();
  await expect(status(page)).toContainText("Cancellation requested");
  expect((await fakeCounters(page)).cancel).toBe(1);

  await settlePreview(page, "cancelled");
  await expect(status(page)).toContainText("Hardware preview cancelled");
  await expect(speedStart(page)).toBeVisible();
});

test("multicolor preview sends the typed flag and finishes restored", async ({
  page,
}) => {
  await installFake(page, {
    animation: { allowed: true, speed: 5, colorful: true },
    outcome: "restored",
  });
  await page.goto("/");
  await expect(page.getByText(/multicolor\s+on/)).toBeVisible();
  await multicolor(page).uncheck();

  await colorfulStart(page).click();
  await expect(status(page)).toContainText(
    "Explicit confirmation required to preview multicolor off",
  );
  await confirmAnimation(page).click();
  await expect(status(page)).toContainText("Hardware preview finished");

  const counters = await fakeCounters(page);
  expect(counters.colorful).toBe(1);
  expect(counters.flags).toEqual([false]);
  expect(counters.speed).toBe(0);
  expect(counters.preview).toBe(0);
});
