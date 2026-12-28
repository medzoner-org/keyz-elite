import { expect, test } from "@playwright/test";
import { openItem, openSection } from "./navigation";

test("AZERTY: keyboard selection and automatically restored preview", async ({
  page,
}) => {
  await page.clock.install();
  await page.goto("/");

  const key = page.getByRole("button", { name: "Key A", exact: true });
  await key.focus();
  await key.press("Enter");
  await expect(key).toHaveAttribute("aria-pressed", "true");
  await expect(page.getByText("k-a", { exact: true })).toBeVisible();

  await page
    .getByRole("slider", { name: /Simulated brightness/ })
    .press("Home");
  await openItem(page, "Breathe");
  await page.getByRole("button", { name: "Preview 5 s" }).click();
  const simulated = page.getByRole("region", {
    name: "Simulated keyboard state",
  });
  const feedback = page.getByRole("status", {
    name: "Simulation feedback",
  });
  await expect(simulated.getByText("breathe", { exact: true })).toBeVisible();
  await expect(simulated.getByText("0 %", { exact: true })).toBeVisible();
  await expect(feedback).toContainText("Preview for 5 s");

  await page.clock.fastForward(5_001);
  await expect(simulated.getByText("static", { exact: true })).toBeVisible();
  await expect(simulated.getByText("80 %", { exact: true })).toBeVisible();
  await expect(feedback).toContainText("Preview finished");
});

test("simulated apply and undo without Wails", async ({ page }) => {
  await page.goto("/");
  const feedback = page.getByRole("status", {
    name: "Simulation feedback",
  });
  await openItem(page, "Stars");
  await page.getByRole("button", { name: "Apply to the simulation" }).click();
  await expect(feedback).toContainText("Setting applied");
  await page.getByRole("button", { name: "Cancel" }).click();
  await expect(feedback).toContainText("previous state restored");
  await openSection(page, "Settings");
  await page.getByRole("button", { name: "Read status" }).click();
  await expect(
    page.getByRole("status", { name: "Hardware read feedback" }),
  ).toContainText("No Wails environment");
});

for (const scenario of [
  {
    reply: {
      connected: true,
      status: { effect: 1, name: "static", brightness: 60 },
    },
    failure: "",
    expected: "Keyboard detected: static (effect 1), 60 %",
  },
  {
    reply: { connected: false },
    failure: "",
    expected: "No KEYZ keyboard detected",
  },
  {
    reply: null,
    failure: "access denied",
    expected: "Read failed: access denied",
  },
]) {
  test(`simulated Wails bridge: ${scenario.expected}`, async ({ page }) => {
    await page.addInitScript(
      ({ reply, failure }) => {
        Object.assign(window, {
          go: {
            main: {
              Keyboard: {
                ReadStatus: async () => {
                  if (failure) throw new Error(failure);
                  return reply;
                },
              },
            },
          },
        });
      },
      { reply: scenario.reply, failure: scenario.failure },
    );
    await page.goto("/");
    await openSection(page, "Settings");
    await page.getByRole("button", { name: "Read status" }).click();
    await expect(
      page.getByRole("status", { name: "Hardware read feedback" }),
    ).toContainText(scenario.expected);
  });
}
