import { expect, test } from "@playwright/test";
import { openItem, openSection } from "./navigation";

test("the menu shows one section at a time and marks the active entry", async ({
  page,
}) => {
  await page.goto("/");
  const diagram = page.getByRole("region", { name: "AZERTY keyboard diagram" });
  const simulated = page.getByRole("region", { name: "Simulated settings" });
  const lighting = page.getByRole("navigation", { name: "Lighting effects" });
  await expect(diagram).toBeVisible();
  await expect(simulated).toBeVisible();

  await openItem(page, "Neon stream");
  await expect(
    lighting.getByRole("button", { name: "Neon stream" }),
  ).toHaveAttribute("aria-current", "true");
  await expect(simulated).toContainText("Neon stream");

  await openSection(page, "Settings");
  await expect(lighting).toHaveCount(0);
  await expect(diagram).toBeHidden();
  await expect(simulated).toBeHidden();
  await expect(
    page.getByRole("button", { name: "2.4 GHz receiver" }),
  ).toHaveCount(0);

  await openSection(page, "Macros");
  await expect(
    page.getByText("Macro planning requires the desktop app."),
  ).toBeVisible();

  await openSection(page, "Lighting");
  await expect(simulated).toContainText("Neon stream");
});

test("navigation keeps an unsent per-key draft", async ({ page }) => {
  await page.goto("/");
  await openItem(page, "Custom");
  const draft = page.getByRole("region", { name: "Per-key RGB draft" });
  const keyA = draft.getByRole("button", { name: "Draft key A", exact: true });
  await keyA.click();
  await draft.getByLabel("Draft color", { exact: true }).fill("#ff0000");
  await draft.getByRole("button", { name: "Apply draft color" }).click();
  await openSection(page, "Audio");
  await expect(draft).toBeHidden();
  await openSection(page, "Lighting", "Custom");
  await expect(keyA.locator("rect")).toHaveCSS("fill", "rgb(255, 0, 0)");
});

test("the menu collapses and any section icon reopens it", async ({ page }) => {
  await page.setViewportSize({ width: 480, height: 420 });
  await page.goto("/");
  const collapse = page.getByRole("button", { name: "Collapse menu" });
  await collapse.press("Enter");
  await expect(page.getByRole("button", { name: "Rainbow" })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Expand menu" })).toBeVisible();
  await openSection(page, "Lighting", "Rainbow");
  await expect(collapse).toBeVisible();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBe(true);
});

test("a desktop app with fewer features hides their entries", async ({
  page,
}) => {
  await page.addInitScript(() => {
    Object.assign(window, {
      go: {
        main: {
          InputPlanner: {
            RemapDemo: async () => ({}),
            Macro: async () => ({}),
            NormalizeMacro: async (document: string) => document,
          },
        },
      },
    });
  });
  await page.goto("/");
  const lighting = page.getByRole("navigation", { name: "Lighting effects" });
  await expect(lighting.getByRole("button", { name: "Custom" })).toBeVisible();
  for (const name of ["Local profiles", "Steam games"])
    await expect(lighting.getByRole("button", { name })).toHaveCount(0);

  await openSection(page, "Macros", "JSON document");
  const macros = page.getByRole("navigation", { name: "Macros" });
  await expect(macros.getByRole("button", { name: "Sequence" })).toBeVisible();
  await expect(macros.getByRole("button", { name: "Collection" })).toHaveCount(
    0,
  );
});
