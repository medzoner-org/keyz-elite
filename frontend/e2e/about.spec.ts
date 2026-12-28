import { expect, test } from "@playwright/test";
import { openSection } from "./navigation";

test("the version details can be copied and links open in the browser", async ({
  page,
}) => {
  await page.addInitScript(() => {
    const calls: string[] = [];
    Object.assign(window, {
      calls,
      runtime: {
        BrowserOpenURL: (url: string) => calls.push(url),
        ClipboardSetText: async (text: string) => calls.push(text) > 0,
      },
      go: {
        main: {
          About: {
            Details: async () => ({
              build: { version: "0.6.0", commit: "0123456789ab" },
              system: "Ubuntu 26.04 LTS",
            }),
          },
        },
      },
    });
  });
  await page.goto("/");
  await openSection(page, "Settings", "About");
  const about = page.getByRole("region", { name: "About" });
  await expect(about.getByText("0.6.0", { exact: true })).toBeVisible();
  await about.getByRole("button", { name: "Copy details" }).click();
  await expect(page.getByLabel("About feedback")).toHaveText("Details copied.");
  await about.getByRole("link", { name: "Releases" }).click();
  const calls = await page.evaluate(
    () => (window as unknown as { calls: string[] }).calls,
  );
  expect(calls[0]).toContain("System: Ubuntu 26.04 LTS");
  expect(calls[1]).toMatch(/\/releases$/);
});

test("without the desktop app the section keeps its text and links", async ({
  page,
}) => {
  await page.goto("/");
  await openSection(page, "Settings", "About");
  await expect(page.getByText("Apache License 2.0")).toBeVisible();
  await expect(page.getByRole("button", { name: "Copy details" })).toHaveCount(
    0,
  );
});
