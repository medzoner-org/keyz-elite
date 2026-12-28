import { expect, test } from "@playwright/test";
import { openSection } from "./navigation";

test("receiver status is explicit and independent of wired USB", async ({
  page,
}) => {
  await page.addInitScript(() => {
    Object.assign(window, {
      go: {
        main: {
          Keyboard: {
            ReadStatus: async () => ({ connected: false }),
            ReadReceiverStatus: async () => ({
              connected: true,
              status: { name: "neon-stream", effect: 11, brightness: 100 },
            }),
          },
        },
      },
    });
  });
  await page.goto("/");
  await openSection(page, "Settings", "2.4 GHz receiver");
  const receiver = page.getByRole("status", {
    name: "Receiver status feedback",
  });
  await expect(receiver).toHaveText("No read performed yet.");
  await page.getByRole("button", { name: "Read receiver status" }).click();
  await expect(receiver).toHaveText(/neon-stream.*100 %/);
  await expect(
    page.getByRole("status", { name: "Hardware read feedback" }),
  ).toHaveText("No read performed yet.");
});
