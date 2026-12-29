import { expect, test, type Page } from "@playwright/test";
import { openItem, openSection } from "./navigation";

async function installProfiles(page: Page): Promise<void> {
  await page.addInitScript(() => {
    type Draft = { name: string; effect: string; level: number };
    type Revision = Draft & { revision: string };
    const profiles = new Map<string, Revision[]>();
    const calls = {
      hardware: 0,
      imports: 0,
      chosen: null as string | null,
      exports: [] as Draft[],
    };
    let next = 0;
    function history(id: string) {
      const revisions = profiles.get(id);
      if (!revisions) throw new Error("unknown local profile");
      return revisions;
    }
    function current(id: string, base: string) {
      const profile = history(id)[0];
      if (profile.revision !== base) throw new Error("local profile changed");
      return profile;
    }
    function append(id: string, { name, effect, level }: Draft) {
      const revisions = history(id);
      const revision = String(revisions.length + 1).padStart(10, "0");
      const profile = { name, effect, level, revision };
      revisions.unshift(profile);
      return { id, ...profile };
    }
    function create(draft: Draft) {
      const id = String.fromCharCode(65 + next++).repeat(26);
      profiles.set(id, []);
      return append(id, draft);
    }
    const hardwareWrite = async () => {
      calls.hardware++;
      throw new Error("unexpected hardware write");
    };
    Object.assign(window, {
      profileCalls: calls,
      go: {
        main: {
          Keyboard: {
            CanApplyEffect: async () => true,
            CanPreview: async () => true,
            ApplyEffect: hardwareWrite,
            UndoEffect: hardwareWrite,
            PreviewEffect: hardwareWrite,
            CancelPreview: hardwareWrite,
          },
          LocalProfiles: {
            List: async () =>
              Array.from(profiles, ([id, [latest]]) => ({ id, ...latest })),
            Create: async (name: string, effect: string, level: number) =>
              create({ name, effect, level }),
            Save: async (
              id: string,
              base: string,
              effect: string,
              level: number,
            ) => append(id, { ...current(id, base), effect, level }),
            Rename: async (id: string, base: string, name: string) =>
              append(id, { ...current(id, base), name }),
            Duplicate: async (id: string, base: string, name: string) =>
              create({ ...current(id, base), name }),
            Delete: async (id: string, base: string) => {
              current(id, base);
              profiles.delete(id);
            },
            History: async (id: string) => history(id),
            Restore: async (id: string, base: string, target: string) => {
              current(id, base);
              const prior = history(id).find(
                ({ revision }) => revision === target,
              );
              if (!prior) throw new Error("unknown local profile revision");
              return append(id, prior);
            },
            Import: async () => {
              calls.imports++;
              if (calls.chosen === null) return null;
              const document = JSON.parse(calls.chosen);
              if (document.format !== "keyz-local-profile-v1")
                throw new Error("a hardware backup is not a local profile");
              return create(document);
            },
            Export: async (id: string, base: string) => {
              const { name, effect, level } = current(id, base);
              calls.exports.push({ name, effect, level });
              return true;
            },
          },
        },
      },
    });
  });
}

const feedback = (page: Page) =>
  page.getByRole("status", { name: "Local profile feedback" });

function bridgeCalls(page: Page) {
  return page.evaluate(
    () =>
      (
        window as unknown as {
          profileCalls: {
            hardware: number;
            imports: number;
            chosen: string | null;
            exports: unknown[];
          };
        }
      ).profileCalls,
  );
}

test("create, rename, save, duplicate, restore and delete an offline profile", async ({
  page,
}) => {
  await installProfiles(page);
  await page.goto("/");
  await openSection(page, "Lighting", "Local profiles");
  await expect(feedback(page)).toHaveText("No local profiles yet.");
  const name = page.getByRole("textbox", { name: "Profile name" });
  const saved = page.getByRole("combobox", { name: "Saved profile" });
  const draft = page.getByText("Current draft:");
  const brightness = page.getByRole("slider", { name: /Simulated brightness/ });
  await openItem(page, "Breathe");
  await brightness.press("Home");
  await openItem(page, "Local profiles");
  await name.fill("Evening");
  await page.getByRole("button", { name: "Create from draft" }).click();
  await expect(saved).toHaveValue("A".repeat(26));
  await name.fill("Renamed");
  await page.getByRole("button", { name: "Rename profile" }).click();
  await expect(feedback(page)).toHaveText("Profile renamed.");
  await openItem(page, "Stars");
  await brightness.press("End");
  await openItem(page, "Local profiles");
  await page.getByRole("button", { name: "Save draft to profile" }).click();
  await expect(feedback(page)).toContainText("draft saved");
  await name.fill("Copy");
  await page.getByRole("button", { name: "Duplicate profile" }).click();
  await expect(saved).toHaveValue("B".repeat(26));
  await saved.selectOption({ label: "Renamed — stars, 100 %" });
  await page.getByRole("button", { name: "Show history" }).click();
  await page
    .getByRole("combobox", { name: "Profile history" })
    .selectOption("0000000001");
  await page.getByRole("button", { name: "Restore revision" }).click();
  await expect(feedback(page)).toContainText("Simulation unchanged");
  await expect(draft).toHaveText("Current draft: stars, 100 %");
  await page.getByRole("button", { name: "Load into simulation" }).click();
  await expect(draft).toHaveText("Current draft: breathe, 0 %");
  await openSection(page, "Lighting");
  await expect(brightness).toHaveValue("0");
  const simulated = page.getByRole("region", {
    name: "Simulated keyboard state",
  });
  await expect(simulated.getByText("static", { exact: true })).toBeVisible();
  await expect(simulated.getByText("80 %", { exact: true })).toBeVisible();
  await openItem(page, "Local profiles");
  await page.getByRole("button", { name: "Delete profile" }).click();
  await page.getByRole("button", { name: "Keep profile" }).click();
  await expect(saved).toHaveValue("A".repeat(26));
  await page.getByRole("button", { name: "Delete profile" }).click();
  await page.getByRole("button", { name: "Confirm deletion" }).click();
  await expect(feedback(page)).toContainText("and its history deleted");
  await expect(saved.locator("option")).toHaveCount(2);
  await expect(saved.locator("option").last()).toHaveText(
    "Copy — stars, 100 %",
  );
  expect((await bridgeCalls(page)).hardware).toBe(0);
});

async function importProfile(page: Page, chosen: string | null) {
  await page.evaluate((document) => {
    (
      window as unknown as { profileCalls: { chosen: string | null } }
    ).profileCalls.chosen = document;
  }, chosen);
  await page.getByRole("button", { name: "Import JSON profile" }).click();
}

test("cancel an import, surface bridge rejection and export the selected JSON profile", async ({
  page,
}) => {
  await installProfiles(page);
  await page.goto("/");
  await openSection(page, "Lighting", "Local profiles");
  await expect(page.locator('input[type="file"]')).toHaveCount(0);
  await importProfile(page, null);
  await expect(feedback(page)).toHaveText("Import cancelled.");
  const hardware = '{"format":"keyz-filaire-profile-v1","profile_hex":"00"}';
  await importProfile(page, hardware);
  await expect(feedback(page)).toContainText(
    "a hardware backup is not a local profile",
  );
  const draft = { name: "<b>Offline</b>", effect: "rainbow", level: 60 };
  const local = JSON.stringify({
    format: "keyz-local-profile-v1",
    version: 1,
    ...draft,
  });
  await importProfile(page, local);
  await expect(feedback(page)).toContainText("JSON profile imported");
  const saved = page.getByRole("combobox", { name: "Saved profile" });
  await expect(saved.locator("option").last()).toHaveText(
    "<b>Offline</b> — rainbow, 60 %",
  );
  await expect(saved.locator("b")).toHaveCount(0);
  await page.getByRole("button", { name: "Export JSON" }).click();
  await expect(feedback(page)).toHaveText("JSON profile exported.");
  expect(await bridgeCalls(page)).toEqual({
    hardware: 0,
    imports: 3,
    chosen: local,
    exports: [draft],
  });
});

test("browser without the desktop bridge does not offer persistent profile operations", async ({
  page,
}) => {
  await page.goto("/");
  await openSection(page, "Lighting", "Local profiles");
  await expect(feedback(page)).toContainText("require the desktop app");
  await expect(
    page.getByRole("button", { name: "Create from draft" }),
  ).toHaveCount(0);
  await openSection(page, "Lighting");
  await expect(page.getByRole("button", { name: "Preview 5 s" })).toBeVisible();
});
