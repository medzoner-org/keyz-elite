import { expect, test, type Page } from "@playwright/test";
import { openSection } from "./navigation";

async function install(page: Page, fake = {}): Promise<void> {
  await page.addInitScript((fake) => {
    const state = {
      revision: "",
      document: '{"format":"keyz-games-v1","games":{}}',
      installed: [
        { id: 1091500, name: "Cyberpunk 2077" },
        { id: 70, name: "<b>Half-Life</b>" },
      ],
      error: "",
      service: { installed: true, enabled: false, active: false, error: "" },
      blocked: false,
      saveError: "",
      ...fake,
    };
    Object.assign(window, {
      go: {
        main: {
          Games: {
            LoadGames: async () => ({ ...state }),
            SaveGames: async (revision: string, document: string) => {
              if (state.saveError) throw state.saveError;
              if (revision !== state.revision) throw "stale";
              Object.assign(state, { revision: `${revision}+`, document });
              return { ...state };
            },
            SetGamesService: async (enabled: boolean) => {
              state.service = {
                ...state.service,
                enabled,
                active: enabled,
              };
              return { ...state };
            },
          },
        },
      },
    });
  }, fake);
  await page.goto("/");
  await openSection(page, "Lighting", "Steam games");
}

test("a game gets a setting, then game lighting is turned on", async ({
  page,
}) => {
  await install(page);
  const toggle = page.getByRole("switch");
  const save = page.getByRole("button", { name: "Save games" });
  const game = page.getByLabel("Cyberpunk 2077");
  await expect(toggle).toBeDisabled();
  await expect(save).toBeDisabled();
  await game.selectOption("breathe");
  await page.getByLabel("<b>Half-Life</b>").selectOption("40");
  await save.click();
  await expect(page.getByLabel("Steam games feedback")).toHaveText(
    "Games saved.",
  );
  await expect(game).toHaveValue("breathe");
  await expect(save).toBeDisabled();

  await game.selectOption("static");
  await toggle.click();
  await expect(toggle).toBeChecked();
  await expect(game).toHaveValue("static"); // The switch keeps the draft.
  await page.getByRole("button", { name: "Discard changes" }).click();
  await expect(game).toHaveValue("breathe");
  await toggle.click();
  await expect(toggle).not.toBeChecked();
});

test("a failed save keeps the draft", async ({ page }) => {
  await install(page, { saveError: "changed elsewhere" });
  const game = page.getByLabel("Cyberpunk 2077");
  await game.selectOption("60");
  await page.getByRole("button", { name: "Save games" }).click();
  await expect(page.getByLabel("Steam games feedback")).toHaveText(
    "Failed: changed elsewhere",
  );
  await expect(game).toHaveValue("60");
  await expect(page.getByRole("button", { name: "Save games" })).toBeEnabled();
});

test("rules changed elsewhere are never overwritten by an old draft", async ({
  page,
}) => {
  await install(page, { revision: "r" });
  await page.getByLabel("Cyberpunk 2077").selectOption("static");
  await page.evaluate(() => {
    const { Games } = (
      window as unknown as {
        go: {
          main: { Games: { SaveGames(r: string, d: string): Promise<void> } };
        };
      }
    ).go.main;
    return Games.SaveGames(
      "r",
      '{"format":"keyz-games-v1","games":{"70":"breathe"}}',
    );
  });
  await page.getByRole("switch").click();
  await page.getByRole("button", { name: "Save games" }).click();
  await expect(page.getByLabel("Steam games feedback")).toHaveText(
    "Failed: stale",
  );
  await page.getByRole("button", { name: "Discard changes" }).click();
  await expect(page.getByLabel("<b>Half-Life</b>")).toHaveValue("breathe");
});

test("a damaged file blocks a restart, not turning the service off", async ({
  page,
}) => {
  await install(page, {
    error: "damaged",
    service: { installed: true, enabled: true, active: false, error: "" },
  });
  await expect(page.getByText("left as it is: damaged")).toBeVisible();
  await expect(page.getByRole("button", { name: "Save games" })).toHaveCount(0);
  await expect(
    page.getByRole("button", { name: "Start again" }),
  ).toBeDisabled();
  await page.getByRole("switch", { name: "Game lighting" }).click();
  await expect(page.getByRole("switch")).not.toBeChecked();
});

test("a pending recovery and a missing service are explained", async ({
  page,
}) => {
  await install(page, {
    blocked: true,
    revision: "r",
    service: { installed: false, enabled: false, active: false, error: "" },
  });
  await expect(page.getByText("still pending")).toBeVisible();
  await expect(page.getByRole("switch")).toBeDisabled();
  await expect(page.getByText("install the Debian package")).toBeVisible();
});

test("keeping the lighting unblocks games and other changes", async ({
  page,
}) => {
  await page.addInitScript(() => {
    let pending = false;
    let keyboard = false;
    Object.assign(window, {
      connect: () => (keyboard = true),
      go: {
        main: {
          Keyboard: {
            CanApplyEffect: async () => true,
            ApplyEffect: async () => {
              if (pending) throw "lighting-recovery-pending";
              pending = true;
              return true;
            },
            UndoEffect: async () => true,
            KeepLighting: async () => {
              if (!keyboard) throw "lighting-not-kept";
              pending = false;
              return true;
            },
          },
          Games: {
            LoadGames: async () => ({
              revision: "r",
              document: '{"format":"keyz-games-v1","games":{}}',
              installed: [{ id: 70, name: "Half-Life" }],
              error: "",
              service: {
                installed: true,
                enabled: true,
                active: true,
                error: "",
              },
              blocked: pending,
            }),
            SaveGames: async () => ({}),
            SetGamesService: async () => ({}),
          },
        },
      },
    });
  });
  await page.goto("/");
  await openSection(page, "Lighting", "Steam games");
  const keep = page
    .getByRole("button", { name: "Keep the current lighting" })
    .filter({ visible: true });
  await expect(keep).toHaveCount(0);
  await page.getByLabel("Half-Life").selectOption("static");

  await openSection(page, "Lighting", "Breathe");
  const apply = page.getByRole("button", {
    name: "Apply an effect to the keyboard",
  });
  await apply.click();
  await page.getByRole("button", { name: "Confirm permanent apply" }).click();
  await expect(keep).toBeVisible();

  // The games panel notices the change without losing its draft.
  await openSection(page, "Lighting", "Steam games");
  await expect(page.getByText("still pending")).toBeVisible();
  await expect(page.getByLabel("Half-Life")).toHaveValue("static");
  await keep.click();
  await expect(page.getByRole("alert")).toContainText("Nothing changed");
  await page.evaluate(() =>
    (window as unknown as { connect: () => void }).connect(),
  );
  await keep.click();
  await expect(page.getByText("still pending")).toHaveCount(0);
  await expect(page.getByLabel("Half-Life")).toHaveValue("static");

  await openSection(page, "Lighting", "Breathe");
  await expect(apply).toBeEnabled();
  await expect(
    page.getByRole("button", { name: "Restore the original profile" }),
  ).toHaveCount(0);
});
