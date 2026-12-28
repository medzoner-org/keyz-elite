import { expect, test, type Page } from "@playwright/test";

test.describe("French system", () => {
  test.use({ locale: "fr-FR" });

  test("the interface starts in French", async ({ page }) => {
    await page.goto("/");
    await expect(page.locator("html")).toHaveAttribute("lang", "fr");
    await expect(
      page.getByRole("heading", { name: "Réglages simulés" }),
    ).toBeVisible();
    await page.getByRole("button", { name: "Arc-en-ciel" }).click();
    await expect(page.getByLabel("Résultat de la simulation")).toHaveText(
      "Effet du brouillon : rainbow.",
    );
  });
});

const feedback = "Résultat de la simulation";

async function chooseLanguage(
  page: Page,
  settings: string,
  label: string,
  locale: string,
): Promise<void> {
  await page.getByRole("button", { name: settings, exact: true }).click();
  await page.getByRole("combobox", { name: label }).selectOption(locale);
}

test("a chosen language keeps the unapplied draft and survives a reload", async ({
  page,
}) => {
  await page.goto("/");
  await expect(page.locator("html")).toHaveAttribute("lang", "en");
  await page.getByLabel("Simulated brightness").fill("40");
  await chooseLanguage(page, "Settings", "Language", "fr");
  await page.getByRole("button", { name: "Éclairage", exact: true }).click();
  await expect(page.getByLabel("Luminosité simulée")).toHaveValue("40");

  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", "fr");
  await expect(
    page.getByRole("button", { name: "Annuler", exact: true }),
  ).toBeVisible();
});

test("fixed messages follow the language in both directions", async ({
  page,
}) => {
  await page.goto("/");
  await page.getByRole("button", { name: "Apply to the simulation" }).click();
  await chooseLanguage(page, "Settings", "Language", "fr");
  await page.getByRole("button", { name: "Audio", exact: true }).click();
  await expect(page.getByText("Prêt.", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Éclairage", exact: true }).click();
  await expect(page.getByLabel(feedback)).toHaveText(
    "Réglage appliqué à la simulation.",
  );
  await expect(
    page.getByLabel("Résultat de l’aperçu sur le clavier"),
  ).toHaveText("Aperçu sur le clavier indisponible : pont Wails incomplet.");
  await page.getByRole("button", { name: "Annuler", exact: true }).click();
  await expect(page.getByLabel(feedback)).toHaveText(
    "Changement annulé, état précédent restauré.",
  );
  await page.getByRole("button", { name: "Profils locaux" }).click();
  await expect(page.getByLabel("Résultat des profils locaux")).toContainText(
    "nécessitent l’application de bureau",
  );

  await chooseLanguage(page, "Réglages", "Langue", "en");
  await page.getByRole("button", { name: "Lighting", exact: true }).click();
  await expect(page.getByLabel("Simulation feedback")).toHaveText(
    "Change cancelled, previous state restored.",
  );
});
