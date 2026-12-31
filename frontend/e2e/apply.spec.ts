import { expect, test, type Page } from "@playwright/test";
import { openItem } from "./navigation";

async function installBinding(
  page: Page,
  kind:
    | "disabled"
    | "incomplete"
    | "enabled"
    | "undo-refused"
    | "brightness"
    | "adjust-brightness",
  brightnessError?: string,
): Promise<void> {
  await page.addInitScript(
    ({ kind, brightnessError }) => {
      const calls: string[] = [];
      let level = 100;
      Object.assign(window, {
        effectCalls: calls,
        go: {
          main: {
            Keyboard: {
              CanApplyEffect: async () => kind !== "disabled",
              ReadStatus:
                kind === "brightness" || kind === "adjust-brightness"
                  ? async () => {
                      calls.push("read");
                      return {
                        connected: true,
                        status: {
                          name: "neon-stream",
                          effect: 11,
                          brightness: level,
                        },
                      };
                    }
                  : undefined,
              ApplyBrightness:
                kind === "brightness" ||
                kind === "adjust-brightness" ||
                kind === "disabled"
                  ? async (next: number) => {
                      calls.push(`brightness:${next}`);
                      if (brightnessError) throw brightnessError;
                      level = next;
                      return true;
                    }
                  : undefined,
              AdjustBrightness:
                kind === "adjust-brightness"
                  ? async (next: number) => {
                      calls.push(`adjust:${next}`);
                      const changed = level !== next;
                      level = next;
                      return changed;
                    }
                  : undefined,
              ApplyEffect: async (target: string) => {
                calls.push(target);
                return true;
              },
              UndoEffect:
                kind === "incomplete"
                  ? undefined
                  : async () => {
                      if (kind === "undo-refused") throw new Error();
                      calls.push("undo");
                      level = 100;
                      return true;
                    },
            },
          },
        },
      });
    },
    { kind, brightnessError },
  );
}

const start = (page: Page) =>
  page.getByRole("button", { name: "Apply an effect to the keyboard" });
const brightness = (page: Page) =>
  page.getByRole("button", { name: "Apply brightness to the keyboard" });
const confirm = (page: Page) =>
  page.getByRole("button", { name: "Confirm permanent apply" });
const undo = (page: Page) =>
  page.getByRole("button", { name: "Restore the original profile" });
const status = (page: Page) =>
  page.getByRole("status", { name: "Hardware apply feedback" });
const calls = (page: Page) =>
  page.evaluate(
    () => (window as unknown as { effectCalls: string[] }).effectCalls,
  );

for (const kind of ["disabled", "incomplete"] as const) {
  test(`apply unavailable: ${kind}`, async ({ page }) => {
    await installBinding(page, kind);
    await page.goto("/");
    await expect(start(page)).toHaveCount(0);
    await expect(brightness(page)).toHaveCount(0);
    expect(await calls(page)).toEqual([]);
  });
}

test("the confirmed effect is applied then restored", async ({ page }) => {
  await installBinding(page, "enabled");
  await page.goto("/");
  await expect(brightness(page)).toHaveCount(0);
  await openItem(page, "Breathe");
  await start(page).click();
  await expect(page.getByText("Save breathe", { exact: false })).toBeVisible();
  expect(await calls(page)).toEqual([]);

  await openItem(page, "Static");
  await confirm(page).click();
  await expect(status(page)).toContainText("Effect applied and verified");
  await undo(page).click();
  await expect(status(page)).toContainText(
    "Original profile restored and verified",
  );
  expect(await calls(page)).toEqual(["breathe", "undo"]);
});

test("hardware brightness is separate from simulation and requires confirmation", async ({
  page,
}) => {
  await installBinding(page, "brightness");
  await page.goto("/");
  const level = page.getByRole("combobox", { name: "Hardware brightness" });
  await expect(brightness(page)).toBeDisabled();
  await expect(
    page.getByText("Last hardware brightness reading: not available"),
  ).toBeVisible();
  expect(await calls(page)).toEqual([]);
  await page.getByRole("button", { name: "Read hardware brightness" }).click();
  await expect(
    page.getByText("Last hardware brightness reading: 100%"),
  ).toBeVisible();
  await level.selectOption({ label: "60%" });
  await brightness(page).click();
  await expect(
    page.getByText("Set the active effect’s hardware brightness to 60%?"),
  ).toBeVisible();
  await page.getByRole("button", { name: "Back", exact: true }).click();
  expect(await calls(page)).toEqual(["read"]);
  await level.selectOption({ label: "0%" });
  await brightness(page).click();
  await confirm(page).click();
  await expect(status(page)).toContainText("Brightness applied and verified");
  await expect(
    page.getByText("Last hardware brightness reading: 0%"),
  ).toBeVisible();
  await expect(level).toHaveCount(0);
  await expect(brightness(page)).toHaveCount(0);
  await expect(undo(page)).toBeEnabled();
  await undo(page).click();
  await expect(status(page)).toContainText(
    "Original profile restored and verified",
  );
  await expect(
    page.getByText("Last hardware brightness reading: 100%"),
  ).toBeVisible();
  expect(await calls(page)).toEqual([
    "read",
    "brightness:0",
    "read",
    "undo",
    "read",
  ]);
});

test("a refused undo does not hide the backup", async ({ page }) => {
  await installBinding(page, "undo-refused");
  await page.goto("/");
  await start(page).click();
  await confirm(page).click();
  await undo(page).click();
  await expect(status(page)).toContainText("Keep the backup");
  await expect(start(page)).toHaveCount(0);
});

test("successive brightness adjustments keep a single undo action", async ({
  page,
}) => {
  await installBinding(page, "adjust-brightness");
  await page.goto("/");
  const level = page.getByRole("combobox", { name: "Hardware brightness" });
  await level.selectOption({ label: "60%" });
  await brightness(page).click();
  await confirm(page).click();
  await expect(
    page.getByText("Last hardware brightness reading: 60%"),
  ).toBeVisible();
  await expect(start(page)).toHaveCount(0);
  await level.selectOption({ label: "40%" });
  await brightness(page).click();
  await confirm(page).click();
  await expect(
    page.getByText("Last hardware brightness reading: 40%"),
  ).toBeVisible();
  await brightness(page).click();
  await confirm(page).click();
  await expect(status(page)).toContainText("Brightness already matches");
  await undo(page).click();
  await expect(
    page.getByText("Last hardware brightness reading: 100%"),
  ).toBeVisible();
  expect(await calls(page)).toEqual([
    "brightness:60",
    "read",
    "adjust:40",
    "read",
    "adjust:40",
    "read",
    "undo",
    "read",
  ]);
});

for (const [code, message] of [
  ["lighting-access-denied", "The system denied access"],
  ["lighting-no-wired-keyboard", "No wired KEYZ detected"],
  ["lighting-recovery-pending", "A recovery backup exists or is inaccessible"],
  ["unrecognised failure /dev/hidraw7", "Apply not confirmed"],
] as const) {
  test(`brightness gives safe feedback for ${code}`, async ({ page }) => {
    await installBinding(page, "brightness", code);
    await page.goto("/");
    await page
      .getByRole("combobox", { name: "Hardware brightness" })
      .selectOption({ label: "60%" });
    await brightness(page).click();
    await confirm(page).click();
    await expect(status(page)).toContainText(message);
    await expect(status(page)).not.toContainText("/dev/hidraw7");
    await expect(undo(page)).toHaveCount(0);
    expect(await calls(page)).toEqual(["brightness:60"]);
  });
}

test("undoing a change also unblocks the per-key panel", async ({ page }) => {
  await page.addInitScript(() => {
    let pending = false;
    Object.assign(window, {
      go: {
        main: {
          Keyboard: {
            CanApplyEffect: async () => true,
            CanReplaceStored: async () => true,
            SentDrawings: async () => [],
            KeepLighting: async () => true,
            ApplyEffect: async () => (pending = true),
            UndoEffect: async () => {
              pending = false;
              return true;
            },
            ApplyPerKey: async () => {
              if (pending) throw "lighting-recovery-pending";
              return { undoable: false };
            },
          },
        },
      },
    });
  });
  await page.goto("/");
  const keep = page
    .getByRole("button", { name: "Keep the current lighting" })
    .filter({ visible: true });
  await start(page).click();
  await confirm(page).click();
  await openItem(page, "Custom");
  await page
    .getByRole("button", { name: "Send drawing to the keyboard" })
    .click();
  await page
    .getByRole("button", { name: "Replace the keyboard colors" })
    .click();
  await expect(keep).toBeVisible();
  await openItem(page, "Static");
  await undo(page).click();
  await expect(status(page)).toContainText("Original profile restored");
  await expect(keep).toHaveCount(0);
  await openItem(page, "Custom");
  await expect(keep).toHaveCount(0);
});
