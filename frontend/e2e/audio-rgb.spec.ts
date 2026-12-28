import { expect, test } from "@playwright/test";
import { openSection } from "./navigation";

test("synthetic audio RGB preview is bounded and stoppable offline", async ({
  page,
}) => {
  await page.clock.install();
  await page.goto("/");
  await openSection(page, "Audio");
  const demo = page.getByRole("region", { name: "Audio-reactive RGB demo" });
  const play = demo.getByRole("button", { name: "Play synthetic sample" });
  const stop = demo.getByRole("button", { name: "Stop sample" });
  const bass = demo.getByLabel("Bass level");
  const status = demo.getByRole("status");
  await expect(stop).toBeDisabled();
  await play.click();
  await expect(bass).toHaveText("18 %");
  await page.clock.runFor(400);
  await expect(bass).toHaveText("74 %");
  await expect(play).toBeDisabled();
  await stop.click();
  await page.clock.runFor(3_000);
  await expect(bass).toHaveText("0 %");
  await expect(status).toHaveText("Sample stopped.");
  await play.click();
  await page.clock.runFor(3_000);
  await expect(bass).toHaveText("0 %");
  await expect(status).toHaveText("Sample finished.");
  await expect(play).toBeEnabled();
});
