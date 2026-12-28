import { expect, test, type Page } from "@playwright/test";
import { openSection } from "./navigation";

test("per-key RGB stays in the offline draft and resets one key at a time", async ({
  page,
}) => {
  await page.goto("/");
  await openSection(page, "Lighting", "Custom");

  const draft = page.getByRole("region", { name: "Per-key RGB draft" });
  const select = draft.getByRole("combobox", { name: "Diagram key" });
  const color = draft.getByLabel("Draft color", { exact: true });
  const apply = draft.getByRole("button", { name: "Apply draft color" });
  const reset = draft.getByRole("button", { name: "Reset key color" });
  const keyA = draft.getByRole("button", { name: "Draft key A", exact: true });
  const keyZ = draft.getByRole("button", { name: "Draft key Z", exact: true });
  const fillA = keyA.locator("rect");
  const fillZ = keyZ.locator("rect");
  const status = draft.getByRole("status");

  await expect(color).toBeDisabled();
  await expect(apply).toBeDisabled();
  await expect(reset).toBeDisabled();

  await select.focus();
  await select.press("ArrowDown");
  await expect(color).toBeEnabled();
  await page.keyboard.press("Tab");
  await expect(color).toBeFocused();
  await keyA.focus();
  await keyA.press("Space");
  await expect(keyA).toHaveAttribute("aria-pressed", "true");
  await expect(select).toHaveValue("k-a");
  const defaultFill = await fillA.evaluate(
    (rect) => getComputedStyle(rect).fill,
  );

  await color.fill("#ff0000");
  await expect(fillA).toHaveCSS("fill", defaultFill);
  await apply.press("Enter");
  await expect(fillA).toHaveCSS("fill", "rgb(255, 0, 0)");
  await expect(fillZ).toHaveCSS("fill", defaultFill);
  await expect(status).toHaveText("A (k-a): #ff0000");

  await select.selectOption("k-z");
  await expect(keyZ).toHaveAttribute("aria-pressed", "true");
  await expect(color).toHaveValue("#ffffff");
  await color.fill("#0011ff");
  await apply.click();
  await expect(fillZ).toHaveCSS("fill", "rgb(0, 17, 255)");

  await keyA.click();
  await expect(color).toHaveValue("#ff0000");
  await reset.press("Enter");
  await expect(status).toHaveText("A (k-a): no draft color applied");
  await expect(fillA).toHaveCSS("fill", defaultFill);
  await expect(fillZ).toHaveCSS("fill", "rgb(0, 17, 255)");

  await page.reload();
  await openSection(page, "Lighting", "Custom");
  await expect(select).toHaveValue("");
  await expect(fillZ).toHaveCSS("fill", defaultFill);
});

function toolbox(page: Page) {
  const draft = page.getByRole("region", { name: "Per-key RGB draft" });
  const key = (id: string) => draft.locator(`[data-key-id="${id}"]`);
  const center = async (id: string) => {
    const box = (await key(id).boundingBox())!;
    return { x: box.x + box.width / 2, y: box.y + box.height / 2 };
  };
  return {
    draft,
    key,
    center,
    status: draft.getByRole("status").first(),
    tool: (name: string) => draft.getByRole("radio", { name }).check(),
    drag: async (from: string, to: string) => {
      const [start, end] = [await center(from), await center(to)];
      await page.mouse.move(start.x, start.y);
      await page.mouse.down();
      // A single move: keys in between are only seen by following the path.
      await page.mouse.move(end.x, end.y);
      await page.mouse.up();
    },
  };
}

test("a fast stroke paints then erases every key on its path", async ({
  page,
}) => {
  await page.goto("/");
  await openSection(page, "Lighting", "Custom");
  const { draft, key, status, tool, drag, center } = toolbox(page);

  await tool("Paint");
  await expect(key("k-a")).toHaveAccessibleName("Paint key A");
  await expect(key("k-a")).not.toHaveAttribute("aria-pressed");
  await draft.getByLabel("Draft color", { exact: true }).fill("#00ff00");
  await drag("k-kp-7", "k-kp-9");
  for (const id of ["k-kp-7", "k-kp-8", "k-kp-9"])
    await expect(key(id).locator("rect")).toHaveCSS("fill", "rgb(0, 255, 0)");
  await expect(status).toContainText("Colored keys: 3.");

  // No effect: no button, right button, stroke started outside the diagram.
  await key("k-a").hover();
  await key("k-z").click({ button: "right" });
  const [title, q] = [
    (await draft.getByRole("heading").boundingBox())!,
    await center("k-q"),
  ];
  await page.mouse.move(title.x + 5, title.y + 5);
  await page.mouse.down();
  await page.mouse.move(q.x, q.y, { steps: 10 });
  await page.mouse.up();
  await expect(status).toContainText("Colored keys: 3.");

  await key("k-kp-0").press("Enter");
  await expect(status).toContainText("Colored keys: 4.");

  await tool("Erase");
  await expect(key("k-a")).toHaveAccessibleName("Erase key A");
  await drag("k-kp-8", "k-kp-9");
  await expect(status).toContainText("Colored keys: 2.");

  await tool("One key");
  await key("k-kp-7").click();
  await expect(status).toHaveText("Num 7 (k-kp-7): #00ff00");
});

test("a stroke ends with the primary button or when the tool changes", async ({
  page,
}) => {
  await page.goto("/");
  await openSection(page, "Lighting", "Custom");
  const { draft, status, tool, center } = toolbox(page);
  await tool("Paint");
  const [a, e, t] = [
    await center("k-a"),
    await center("k-e"),
    await center("k-t"),
  ];

  await page.mouse.move(a.x, a.y);
  await page.mouse.down();
  await page.mouse.down({ button: "right" });
  await page.mouse.up();
  await page.mouse.move(e.x, e.y);
  await page.mouse.up({ button: "right" });
  await expect(status).toContainText("Colored keys: 1.");

  await page.mouse.move(a.x, a.y);
  await page.mouse.down();
  await page.mouse.move(e.x, e.y);
  await expect(status).toContainText("Colored keys: 3.");
  // Keyboard change while the button is still held.
  await draft.getByRole("radio", { name: "Paint" }).press("ArrowRight");
  await expect(draft.getByRole("radio", { name: "Erase" })).toBeChecked();
  await page.mouse.move(t.x, t.y);
  // Released on a colored key: the new tool must not receive a click.
  await page.mouse.move(a.x, a.y);
  await page.mouse.up();
  await expect(status).toContainText("Colored keys: 3.");

  // Coming back to the first tool without moving does not resume the stroke.
  await tool("Paint");
  await page.mouse.move(a.x, a.y);
  await page.mouse.down();
  await draft.getByRole("radio", { name: "Paint" }).press("ArrowRight");
  await draft.getByRole("radio", { name: "Erase" }).press("ArrowLeft");
  await expect(draft.getByRole("radio", { name: "Paint" })).toBeChecked();
  await page.mouse.move(t.x, t.y);
  await page.mouse.up();
  await expect(status).toContainText("Colored keys: 3.");
});

test("a touch stroke paints every key on its path", async ({ page }) => {
  await page.goto("/");
  await openSection(page, "Lighting", "Custom");
  const { status, tool, center } = toolbox(page);
  await tool("Paint");
  const [start, end] = [await center("k-a"), await center("k-e")];
  const client = await page.context().newCDPSession(page);
  const touch = (type: string, touchPoints: { x: number; y: number }[]) =>
    client.send("Input.dispatchTouchEvent", {
      type: type as "touchStart",
      touchPoints,
    });
  await touch("touchStart", [start]);
  await touch("touchMove", [end]);
  await touch("touchEnd", []);
  await expect(status).toContainText("Colored keys: 3.");
});

test("the draft is frozen while it is being sent", async ({ page }) => {
  await installBinding(page, { deferred: true });
  await page.goto("/");
  await openSection(page, "Lighting", "Custom");
  const { draft, key, status, tool, drag, center } = toolbox(page);
  const background = draft.getByLabel("Uncolored keys");
  await background.fill("#0000ff");
  await tool("Paint");
  await drag("k-a", "k-e");
  await tool("Erase");
  await key("k-z").click();
  await expect(key("k-z").locator("rect")).toHaveCSS("fill", "rgb(0, 0, 255)");
  await expect(status).toContainText("Colored keys: 2.");

  await draft
    .getByRole("button", { name: "Send drawing to the keyboard" })
    .click();
  await draft
    .getByRole("button", { name: "Replace the keyboard colors" })
    .click();
  await expect(background).toBeDisabled();
  await expect(key("k-a")).toBeDisabled();
  await expect(draft.getByRole("radio", { name: "Paint" })).toBeDisabled();
  await drag("k-a", "k-e");
  await expect(status).toContainText("Colored keys: 2.");
  // A stroke started while sending does not resume afterwards.
  const [a, e] = [await center("k-a"), await center("k-e")];
  await page.mouse.move(a.x, a.y);
  await page.mouse.down();
  await page.evaluate(() =>
    (window as unknown as { finishSending: () => void }).finishSending(),
  );
  await expect(background).toBeEnabled();
  await page.mouse.move(e.x, e.y);
  await page.mouse.up();
  await expect(status).toContainText("Colored keys: 2.");
  await drag("k-a", "k-e");
  await expect(status).toContainText("Colored keys: 0.");
});

async function installBinding(
  page: Page,
  options: { error?: string; deferred?: boolean } = {},
): Promise<void> {
  await page.addInitScript(({ error, deferred }) => {
    const calls: unknown[] = [];
    const history: unknown[] = [];
    Object.assign(window, {
      perKeyCalls: calls,
      go: {
        main: {
          Keyboard: {
            CanReplaceStored: async () => true,
            ApplyPerKey: async (drawing: unknown) => {
              calls.push(drawing);
              if (error) throw error;
              if (deferred)
                await new Promise<void>((finishSending) =>
                  Object.assign(window, { finishSending }),
                );
              history.unshift({ sent_at: "2026-12-25T14:00:00Z", drawing });
              return { undoable: true };
            },
            SentDrawings: async () => [...history],
            UndoEffect: async () => {
              calls.push("undo");
              return true;
            },
          },
        },
      },
    });
  }, options);
}

const calls = (page: Page): Promise<unknown[]> =>
  page.evaluate(
    () => (window as unknown as { perKeyCalls: unknown[] }).perKeyCalls,
  );

test("a drawing is sent only after confirmation and can be loaded again", async ({
  page,
}) => {
  await installBinding(page);
  await page.goto("/");
  await openSection(page, "Lighting", "Custom");
  const draft = page.getByRole("region", { name: "Per-key RGB draft" });
  const feedback = draft.getByRole("status", {
    name: "Per-key hardware feedback",
  });
  const send = draft.getByRole("button", {
    name: "Send drawing to the keyboard",
  });
  const replace = draft.getByRole("button", {
    name: "Replace the keyboard colors",
  });
  const keyA = draft.getByRole("button", { name: "Draft key A", exact: true });

  await keyA.click();
  await draft.getByLabel("Draft color", { exact: true }).fill("#ff8000");
  await draft.getByRole("button", { name: "Apply draft color" }).click();
  await draft.getByLabel("Uncolored keys").fill("#0000ff");
  await send.click();
  await expect(draft).toContainText("permanently replaces the per-key colors");
  await draft.getByRole("button", { name: "Back", exact: true }).click();
  expect(await calls(page)).toEqual([]);

  // Changing the drawing withdraws the confirmation of the previous one.
  await send.click();
  await draft.getByRole("radio", { name: "Paint" }).check();
  await draft.getByRole("button", { name: "Paint key Z", exact: true }).click();
  await expect(replace).toHaveCount(0);
  await draft.getByRole("radio", { name: "Erase" }).check();
  await draft.getByRole("button", { name: "Erase key Z", exact: true }).click();
  await draft.getByRole("radio", { name: "One key" }).check();
  expect(await calls(page)).toEqual([]);

  await send.click();
  await replace.click();
  await expect(feedback).toContainText("Drawing sent");
  const drawing = { background: "#0000ff", keys: { "k-a": "#ff8000" } };
  expect(await calls(page)).toEqual([drawing]);

  await draft.getByRole("button", { name: "Reset key color" }).click();
  await draft
    .getByRole("combobox", { name: "Sent drawings" })
    .selectOption({ index: 1 });
  await expect(keyA.locator("rect")).toHaveCSS("fill", "rgb(255, 128, 0)");
  expect(await calls(page)).toEqual([drawing]);

  const undo = draft.getByRole("button", {
    name: "Restore the previous lighting",
  });
  await undo.click();
  await expect(feedback).toContainText("Original lighting profile restored");
  await expect(undo).toHaveCount(0);
  expect(await calls(page)).toEqual([drawing, "undo"]);
});

test("a refused drawing explains that nothing was written", async ({
  page,
}) => {
  await installBinding(page, { error: "lighting-drawing-not-saved" });
  await page.goto("/");
  await openSection(page, "Lighting", "Custom");
  const draft = page.getByRole("region", { name: "Per-key RGB draft" });
  await draft
    .getByRole("button", { name: "Send drawing to the keyboard" })
    .click();
  await draft
    .getByRole("button", { name: "Replace the keyboard colors" })
    .click();
  await expect(
    draft.getByRole("status", { name: "Per-key hardware feedback" }),
  ).toContainText("could not be saved locally. No write performed.");
  await expect(
    draft.getByRole("button", { name: "Restore the previous lighting" }),
  ).toHaveCount(0);
});
