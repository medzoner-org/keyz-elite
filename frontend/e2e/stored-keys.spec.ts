import { expect, test, type Page } from "@playwright/test";
import { openSection } from "./navigation";

const macro = {
  format: "keyz-macro-v1",
  id: "hello",
  name: "Hello",
  cycles: 1,
  events: [
    { code: 35, action: 1, delay_ms: 0 },
    { code: 35, action: 0, delay_ms: 20 },
  ],
};

async function install(
  page: Page,
  { allowed = true, writable = true, error = "", document = "" } = {},
): Promise<void> {
  await page.addInitScript(
    ({ allowed, writable, error, document, macro }) => {
      const sent: string[] = [];
      Object.assign(window, {
        sentKeys: sent,
        go: {
          main: {
            InputPlanner: {
              RemapDemo: async () => ({}),
              Macro: async () => ({}),
              LoadMacroCollection: async () => ({
                revision: "a".repeat(64),
                documents: [JSON.stringify(macro)],
              }),
            },
            Keyboard: {
              CanReplaceStored: async () => allowed,
              AllowReplace: async () => (allowed = writable),
              ApplyPerKey: async () => ({ undoable: false }),
              SentDrawings: async () => [],
              UndoEffect: async () => true,
              KeysConfiguration: async () => ({
                document,
                choices: [
                  { id: "k-caps", code: 58, assignable: true },
                  { id: "k-f5", code: 63, assignable: true },
                  { id: "k-f9", code: 67, assignable: true },
                  { id: "k-enter", code: 28, assignable: false },
                ],
              }),
              ApplyKeys: async (document: string) => {
                sent.push(document);
                if (error) throw error;
                return true;
              },
            },
          },
        },
      });
    },
    { allowed, writable, error, document, macro },
  );
  await page.goto("/");
  await openSection(page, "Keys");
}

const sent = async (page: Page): Promise<unknown[]> =>
  (
    await page.evaluate(
      () => (window as unknown as { sentKeys: string[] }).sentKeys,
    )
  ).map((document) => JSON.parse(document));

const select = (page: Page, id: string): Promise<void> =>
  page.locator(`#diagram [data-key-id="${id}"]`).click();

test("keys and macros are sent only after confirmation, then reset", async ({
  page,
}) => {
  await install(page);
  const panel = page.getByRole("region", { name: "Keys in the keyboard" });
  const action = panel.getByLabel("Action of");
  const feedback = panel.getByRole("status", { name: "Stored keys feedback" });
  const replace = panel.getByRole("button", {
    name: "Replace the keyboard keys",
  });

  await select(page, "k-enter");
  await expect(panel).toContainText("cannot be changed");
  await select(page, "k-caps");
  await action.selectOption("key:63");
  await select(page, "k-f9");
  await action.selectOption({ label: "Hello" });
  await expect(panel.getByRole("list", { name: "Changed keys" })).toContainText(
    "macro Hello",
  );

  const send = panel.getByRole("button", { name: "Send keys to the keyboard" });
  await send.click();
  await expect(panel).toContainText("replaces every assignment");
  await panel.getByRole("button", { name: "Back" }).click();
  expect(await sent(page)).toEqual([]);

  await send.click();
  await replace.click();
  await expect(feedback).toContainText("readable part was verified");
  const stored = {
    format: "keyz-keys-v1",
    keys: { "k-caps": { key: 63 }, "k-f9": { macro: "hello" } },
    macros: [macro],
  };
  expect(await sent(page)).toEqual([stored]);

  await panel.getByRole("button", { name: "Restore factory keys" }).click();
  await replace.click();
  await expect(feedback).toContainText("Factory keys sent");
  await expect(panel.getByRole("list", { name: "Changed keys" })).toHaveCount(
    0,
  );
  expect(await sent(page)).toEqual([
    stored,
    { format: "keyz-keys-v1", keys: {}, macros: [] },
  ]);
});

test("a sent macro keeps its content until an explicit reload", async ({
  page,
}) => {
  const previous = { ...macro, name: "Old hello" };
  await install(page, {
    document: JSON.stringify({
      format: "keyz-keys-v1",
      keys: { "k-f9": { macro: "hello" }, "k-f5": { macro: "kept" } },
      macros: [
        previous,
        { ...macro, id: "kept", name: "Kept" },
        { ...macro, id: "gone", name: "Gone" },
      ],
    }),
  });
  const panel = page.getByRole("region", { name: "Keys in the keyboard" });
  const changed = panel.getByRole("list", { name: "Changed keys" });
  const send = panel.getByRole("button", { name: "Send keys to the keyboard" });
  await expect(changed).toContainText("macro Old hello");
  await select(page, "k-caps");
  const gone = panel.getByRole("option", { name: "Gone" });
  await expect(gone).toHaveCount(1);
  await send.click();
  await panel.getByRole("button", { name: "Reload saved macros" }).click();
  await expect(changed).toContainText("macro Hello");
  await expect(changed).toContainText("macro Kept");
  await expect(gone).toHaveCount(0);
  // The confirmation prepared with the old content is gone.
  await expect(send).toBeVisible();
  expect(await sent(page)).toEqual([]);
});

test("a failed write keeps the draft and explains the recovery", async ({
  page,
}) => {
  await install(page, { error: "keys-not-restored" });
  const panel = page.getByRole("region", { name: "Keys in the keyboard" });
  await select(page, "k-caps");
  await panel.getByLabel("Action of").selectOption("key:63");
  await panel
    .getByRole("button", { name: "Send keys to the keyboard" })
    .click();
  await panel
    .getByRole("button", { name: "Replace the keyboard keys" })
    .click();
  await expect(
    panel.getByRole("status", { name: "Stored keys feedback" }),
  ).toContainText("use Restore factory keys");
  await expect(panel.getByRole("list", { name: "Changed keys" })).toBeVisible();
});

const allow = (page: Page) =>
  page
    .getByRole("button", { name: "Allow until the app closes" })
    .filter({ visible: true });

test("one consent unlocks the keys and the per-key colors", async ({
  page,
}) => {
  await install(page, { allowed: false });
  const panel = page.getByRole("region", { name: "Keys in the keyboard" });
  const send = panel.getByRole("button", { name: "Send keys to the keyboard" });
  await expect(panel).toContainText("KEYZ cannot back them up");
  await expect(send).toHaveCount(0);
  await allow(page).click();
  await expect(send).toBeVisible();
  expect(await sent(page)).toEqual([]);

  await openSection(page, "Lighting", "Custom");
  await expect(
    page.getByRole("button", { name: "Send drawing to the keyboard" }),
  ).toBeVisible();
  await expect(allow(page)).toHaveCount(0);
});

test("a consent has no effect while hardware writes are disabled", async ({
  page,
}) => {
  await install(page, { allowed: false, writable: false });
  const panel = page.getByRole("region", { name: "Keys in the keyboard" });
  await allow(page).click();
  await expect(panel).toContainText("Hardware writes are disabled");
  await expect(
    panel.getByRole("button", { name: "Send keys to the keyboard" }),
  ).toHaveCount(0);
});

test("a late first answer does not take back the consent", async ({ page }) => {
  await install(page, { allowed: false });
  await page.addInitScript(() => {
    const { Keyboard } = (
      window as unknown as { go: { main: { Keyboard: object } } }
    ).go.main;
    Object.assign(Keyboard, {
      CanReplaceStored: () =>
        new Promise((answer) =>
          Object.assign(window, { answerLate: () => answer(false) }),
        ),
    });
  });
  await page.reload();
  await openSection(page, "Keys");
  await allow(page).click();
  const send = page.getByRole("button", { name: "Send keys to the keyboard" });
  await expect(send).toBeVisible();
  await page.evaluate(async () => {
    (window as unknown as { answerLate: () => void }).answerLate();
    await new Promise(requestAnimationFrame);
  });
  await expect(send).toBeVisible();
});
