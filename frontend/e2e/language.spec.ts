import { expect, test } from "@playwright/test";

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

test("a chosen language keeps the draft and survives a reload", async ({
  page,
}) => {
  await page.goto("/");
  await expect(page.locator("html")).toHaveAttribute("lang", "en");
  await page.getByLabel("Simulated brightness").fill("40");
  await page.getByRole("button", { name: "Settings" }).click();
  await page.getByRole("combobox", { name: "Language" }).selectOption("fr");
  // These messages were set in English, before the change.
  await page.getByRole("button", { name: "Audio", exact: true }).click();
  await expect(page.getByText("Prêt.", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Éclairage", exact: true }).click();
  await expect(
    page.getByLabel("Résultat de l’aperçu sur le clavier"),
  ).toHaveText("Aperçu sur le clavier indisponible : pont Wails incomplet.");
  await page.getByRole("button", { name: "Profils locaux" }).click();
  await expect(page.getByLabel("Résultat des profils locaux")).toContainText(
    "nécessitent l’application de bureau",
  );
  await page.getByRole("button", { name: "Fixe", exact: true }).click();
  await expect(page.getByLabel("Luminosité simulée")).toHaveValue("40");

  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", "fr");
  await expect(
    page.getByRole("button", { name: "Annuler", exact: true }),
  ).toBeVisible();
});
