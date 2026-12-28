import { expect, test, type Page } from "@playwright/test";
import { openSection } from "./navigation";

type EventInput = { code: number; action: number; delay_ms: number };
type Call = { reverse: boolean } | { events: EventInput[]; cycles: number };

async function installBinding(
  page: Page,
  kind: "valid" | "incomplete" | "invalid" | "storage",
): Promise<void> {
  await page.addInitScript((kind) => {
    const calls: Call[] = [];
    const storageCalls: string[] = [];
    const load = () => ({
      revision: localStorage.getItem("mock-macro-revision") ?? "",
      documents: JSON.parse(
        localStorage.getItem("mock-macro-documents") ?? "[]",
      ),
    });
    Object.assign(window, {
      inputPlanCalls: calls,
      macroStorageCalls: storageCalls,
      go: {
        main: {
          InputPlanner: {
            ...(kind === "storage" && {
              LoadMacroCollection: async () => {
                storageCalls.push("load");
                return load();
              },
              SaveMacroCollection: async (
                base: string,
                documents: string[],
              ) => {
                storageCalls.push("save");
                if (base !== load().revision)
                  throw "macro collection changed; reload before saving";
                const revision = (base === "a".repeat(64) ? "b" : "a").repeat(
                  64,
                );
                localStorage.setItem(
                  "mock-macro-documents",
                  JSON.stringify(documents),
                );
                localStorage.setItem("mock-macro-revision", revision);
                return revision;
              },
            }),
            NormalizeMacro: async (text: string) =>
              JSON.stringify(JSON.parse(text)),
            RemapDemo: async (reverse: boolean) => {
              calls.push({ reverse });
              if (kind === "invalid")
                return { scan_code: 0x70039, changes: [null, null] };
              return {
                scan_code: 0x70039,
                changes: ["main", "secondary"].map((id) => ({
                  interface: id,
                  before: reverse ? 63 : 58,
                  after: reverse ? 58 : 63,
                })),
              };
            },
            Macro:
              kind === "incomplete"
                ? undefined
                : async (events: EventInput[], cycles: number) => {
                    calls.push({ events, cycles });
                    if (events.length === 1) throw "Key still held.";
                    let at = 0;
                    const planned = Array.from({ length: cycles }, () => events)
                      .flat()
                      .map(({ code, action, delay_ms }) => ({
                        code,
                        action,
                        at_ms: (at += delay_ms),
                      }));
                    return {
                      events:
                        kind === "invalid"
                          ? planned.map((event) => ({ ...event, action: 2 }))
                          : planned,
                      duration_ms: at,
                    };
                  },
          },
        },
      },
    });
  }, kind);
}

const planner = (page: Page) =>
  page.getByRole("region", { name: "Offline macros" });
const remapping = (page: Page) =>
  page.getByRole("region", { name: "Offline remapping" });
const calculate = (page: Page) =>
  planner(page).getByRole("button", { name: "Calculate the macro plan" });
const calls = (page: Page) =>
  page.evaluate(
    () => (window as Window & { inputPlanCalls?: Call[] }).inputPlanCalls,
  );

test("hides the planner without a complete binding", async ({ page }) => {
  await page.goto("/");
  await openSection(page, "Macros");
  await expect(planner(page)).toHaveCount(0);
  await installBinding(page, "incomplete");
  await page.reload();
  await openSection(page, "Macros");
  await expect(planner(page)).toHaveCount(0);
  expect(await calls(page)).toEqual([]);
});

test("loads, edits, exports and previews a portable macro offline", async ({
  page,
}) => {
  await installBinding(page, "valid");
  await page.goto("/");
  await openSection(page, "Macros");
  const region = planner(page);
  const json = region.getByLabel("Macro JSON");
  const load = region.getByRole("button", { name: "Load macro JSON" });
  await json.fill(
    JSON.stringify({
      format: "keyz-macro-v1",
      id: "portable",
      name: "Portable macro",
      cycles: 2,
      events: [
        { code: 63, action: 1, delay_ms: 0 },
        { code: 63, action: 0, delay_ms: 25 },
      ],
    }),
  );
  await load.click();
  await expect(region.getByLabel("Macro name")).toHaveValue("Portable macro");
  await expect(region.getByLabel("Cycles")).toHaveValue("2");
  await json.fill("{}");
  await load.click();
  await expect(region.getByRole("alert")).toContainText(
    "invalid macro document response",
  );
  await expect(region.getByLabel("Macro name")).toHaveValue("Portable macro");
  await region.getByLabel("Delay 2 (ms)").fill("40");
  await region.getByRole("button", { name: "Export macro JSON" }).click();
  await expect(json).toHaveValue(/"delay_ms":40/);
  await calculate(page).click();
  await expect(region.getByText("Planned duration: 80 ms")).toBeVisible();
});

test("assigns a macro snapshot to a diagram key without binding real keystrokes", async ({
  page,
}) => {
  await installBinding(page, "valid");
  await page.goto("/");
  await openSection(page, "Macros");
  const region = planner(page);
  const assign = region.getByRole("button", { name: "Assign draft" });
  const preview = region.getByRole("button", {
    name: "Preview assigned macro",
  });
  await expect(assign).toBeDisabled();
  await region.getByLabel("Diagram trigger key").selectOption("k-a");
  await assign.click();
  await expect(
    region.getByText("Assigned diagram key: A (k-a)."),
  ).toBeVisible();
  await region.getByLabel("Delay 2 (ms)").fill("250");
  await page.keyboard.press("a");
  await expect(
    region.getByText("Simulated trigger:", { exact: false }),
  ).toHaveCount(0);
  await preview.click();
  await expect(region.getByText("Simulated trigger: A (k-a).")).toBeVisible();
  await expect(region.getByText("Planned duration: 100 ms")).toBeVisible();
  expect(await calls(page)).toHaveLength(1);
  await region.getByLabel("Delay 2 (ms)").fill("1001");
  await assign.click();
  await expect(region.getByRole("alert")).toContainText(
    "invalid code or delay",
  );
  await expect(
    region.getByText("Assigned diagram key: A (k-a)."),
  ).toBeVisible();
  await region.getByRole("button", { name: "Clear assignment" }).click();
  await expect(preview).toHaveCount(0);
  await page.reload();
  await openSection(page, "Macros");
  await expect(preview).toHaveCount(0);
});

test("keeps distinct validated macro snapshots for the session only", async ({
  page,
}) => {
  await installBinding(page, "valid");
  await page.goto("/");
  await openSection(page, "Macros");
  const region = planner(page);
  const add = region.getByRole("button", { name: "Add draft to collection" });
  const load = region.getByRole("button", { name: "Load saved macro" });
  const remove = region.getByRole("button", { name: "Remove saved macro" });
  const selected = region.getByLabel("Saved macro");
  const id = region.getByLabel("Macro ID");
  const delay = region.getByLabel("Delay 2 (ms)");

  await expect(load).toBeDisabled();
  await add.click();
  await expect(selected).toHaveValue("demo-f5");
  await delay.fill("40");
  await add.click();
  await expect(region.getByRole("alert")).toContainText(
    "already in the collection",
  );
  await id.fill("second");
  await delay.fill("1001");
  await add.click();
  await expect(region.getByRole("alert")).toContainText(
    "invalid macro event response",
  );
  await expect(selected.getByRole("option")).toHaveCount(2);
  await delay.fill("40");
  await add.click();
  await expect(selected).toHaveValue("second");
  await selected.selectOption("demo-f5");
  await load.click();
  await expect(id).toHaveValue("demo-f5");
  await expect(delay).toHaveValue("100");
  await remove.click();
  await expect(id).toHaveValue("demo-f5");
  await expect(selected.getByRole("option")).toHaveCount(2);
  await page.reload();
  await openSection(page, "Macros");
  await expect(selected.getByRole("option")).toHaveCount(1);
});

test("saves and reloads only on demand and refuses stale saves", async ({
  page,
}) => {
  await installBinding(page, "storage");
  await page.goto("/");
  await openSection(page, "Macros");
  const region = planner(page);
  const add = region.getByRole("button", { name: "Add draft to collection" });
  const save = region.getByRole("button", { name: "Save collection to disk" });
  const selected = region.getByLabel("Saved macro");
  const id = region.getByLabel("Macro ID");
  await expect(save).toBeDisabled();
  await add.click();
  await save.click();
  await expect(
    region.getByText("Collection saved on this computer."),
  ).toBeVisible();

  await page.reload();
  await openSection(page, "Macros");
  await expect(selected.getByRole("option")).toHaveCount(1);
  await id.fill("unsaved-edit");
  await add.click();
  await save.click();
  await expect(region.getByRole("alert")).toContainText(
    "macro collection changed",
  );
  await expect(selected).toHaveValue("unsaved-edit");
  await region
    .getByRole("button", { name: "Replace session with collection from disk" })
    .click();
  await expect(
    region.getByText("Saved collection loaded into the session."),
  ).toBeVisible();
  await expect(
    selected.getByRole("option", { name: "Demo F5 (demo-f5)" }),
  ).toHaveCount(1);
  await expect(
    selected.getByRole("option", { name: /unsaved-edit/ }),
  ).toHaveCount(0);
  await expect(id).toHaveValue("unsaved-edit");
  await selected.selectOption("demo-f5");
  await region.getByRole("button", { name: "Remove saved macro" }).click();
  await save.click();
  await expect(
    region.getByText("Collection saved on this computer."),
  ).toBeVisible();
  await region
    .getByRole("button", { name: "Load collection from disk" })
    .click();
  await expect(
    region.getByText("Saved collection loaded into the session."),
  ).toBeVisible();
  await expect(selected.getByRole("option")).toHaveCount(1);
  expect(await calls(page)).toEqual([]);
});

test("rejects an outdated loaded revision across desktop sessions", async ({
  page,
  context,
}) => {
  const other = await context.newPage();
  await installBinding(page, "storage");
  await installBinding(other, "storage");
  await page.goto("/");
  await openSection(page, "Macros");

  const add = (tab: Page) =>
    planner(tab).getByRole("button", { name: "Add draft to collection" });
  const save = (tab: Page) =>
    planner(tab).getByRole("button", { name: "Save collection to disk" });
  const selected = (tab: Page) => planner(tab).getByLabel("Saved macro");
  const trace = (tab: Page) =>
    tab.evaluate(
      () =>
        (window as Window & { macroStorageCalls?: string[] }).macroStorageCalls,
    );
  await add(page).click();
  await expect(selected(page)).toHaveValue("demo-f5");
  expect(await trace(page)).toEqual([]);
  await save(page).click();
  await expect(
    planner(page).getByText("Collection saved on this computer."),
  ).toBeVisible();

  await page.reload();
  await openSection(page, "Macros");
  await other.goto("/");
  await openSection(other, "Macros");
  for (const tab of [page, other]) {
    const load = planner(tab).getByRole("button", {
      name: "Load collection from disk",
    });
    await expect(load).toBeVisible();
    expect(await trace(tab)).toEqual([]);
    await load.click();
    await expect(selected(tab).getByRole("option")).toHaveCount(2);
  }
  await planner(page).getByLabel("Macro ID").fill("winner");
  await add(page).click();
  await expect(selected(page)).toHaveValue("winner");
  expect(await trace(page)).toEqual(["load"]);
  await save(page).click();
  await expect(
    planner(page).getByText("Collection saved on this computer."),
  ).toBeVisible();

  await planner(other).getByLabel("Macro ID").fill("loser");
  await add(other).click();
  await expect(selected(other)).toHaveValue("loser");
  expect(await trace(other)).toEqual(["load"]);
  await save(other).click();
  await expect(planner(other).getByRole("alert")).toContainText(
    "macro collection changed",
  );
  await expect(selected(other)).toHaveValue("loser");
  await planner(other)
    .getByRole("button", { name: "Replace session with collection from disk" })
    .click();
  await expect(
    selected(other).getByRole("option", { name: /winner/ }),
  ).toHaveCount(1);
  await expect(
    selected(other).getByRole("option", { name: /loser/ }),
  ).toHaveCount(0);
  expect(await trace(other)).toEqual(["load", "save", "load"]);
});

test("refuses a seventeenth macro until a collection slot is freed", async ({
  page,
}) => {
  await installBinding(page, "valid");
  await page.goto("/");
  await openSection(page, "Macros");
  const region = planner(page);
  const add = region.getByRole("button", { name: "Add draft to collection" });
  const selected = region.getByLabel("Saved macro");
  const id = region.getByLabel("Macro ID");

  for (let i = 1; i <= 16; i++) {
    const next = `macro-${i}`;
    await id.fill(next);
    await add.click();
    await expect(selected).toHaveValue(next);
  }
  await id.fill("macro-17");
  await add.click();
  await expect(region.getByRole("alert")).toContainText("limited to 16 macros");
  await expect(selected).toHaveValue("macro-16");
  await expect(selected.getByRole("option")).toHaveCount(17);
  await region.getByRole("button", { name: "Remove saved macro" }).click();
  await add.click();
  await expect(selected).toHaveValue("macro-17");
  await expect(selected.getByRole("option")).toHaveCount(17);
});

test("shows both remap directions without hardware", async ({ page }) => {
  await installBinding(page, "valid");
  await page.goto("/");
  await openSection(page, "Keys", "Remapping plan");
  const region = remapping(page);
  await expect(region).toContainText("No keyboard is required or queried");
  await region.getByRole("button", { name: "Plan Caps Lock → F5" }).click();
  await expect(region.getByRole("status")).toContainText("0x70039");
  await expect(
    region.getByRole("listitem").filter({ hasText: "Fictional interface" }),
  ).toHaveText([
    "Fictional interface main: 58 → 63",
    "Fictional interface secondary: 58 → 63",
  ]);
  await region
    .getByRole("button", { name: "Plan the reverse F5 → Caps Lock" })
    .click();
  await expect(
    region.getByText("Fictional interface secondary: 63 → 58"),
  ).toBeVisible();
  expect(await calls(page)).toEqual([{ reverse: false }, { reverse: true }]);
});

test("edits the sequence and shows the expanded plan with its delays", async ({
  page,
}) => {
  await installBinding(page, "valid");
  await page.goto("/");
  await openSection(page, "Macros");
  const region = planner(page);
  await region.getByLabel("Linux code 1").fill("58");
  await region.getByLabel("Linux code 2").fill("58");
  await region.getByLabel("Delay 1 (ms)").fill("25");
  await region.getByLabel("Cycles").fill("2");
  await region.getByRole("button", { name: "Add an event" }).click();
  await expect(region.getByLabel("Action 3")).toBeVisible();
  await region.getByRole("button", { name: "Remove event 3" }).click();
  await calculate(page).click();

  await expect(region.getByRole("status")).toHaveText(
    "Planned duration: 250 ms",
  );
  await expect(
    region.getByRole("list", { name: "Planned events" }).getByRole("listitem"),
  ).toHaveText([
    "25 ms — press, code 58",
    "125 ms — release, code 58",
    "150 ms — press, code 58",
    "250 ms — release, code 58",
  ]);
  expect(await calls(page)).toEqual([
    {
      events: [
        { code: 58, action: 1, delay_ms: 25 },
        { code: 58, action: 0, delay_ms: 100 },
      ],
      cycles: 2,
    },
  ]);
});

test("refuses out-of-range values and shows the planner refusal", async ({
  page,
}) => {
  await installBinding(page, "valid");
  await page.goto("/");
  await openSection(page, "Macros");
  const region = planner(page);
  const alert = region.getByRole("alert");
  await region.getByLabel("Cycles").fill("4");
  await calculate(page).click();
  await expect(alert).toContainText("between 1 and 3 cycles");
  await region.getByLabel("Cycles").fill("3");
  await region.getByLabel("Delay 1 (ms)").fill("1001");
  await calculate(page).click();
  await expect(alert).toContainText("invalid code or delay");
  await region.getByLabel("Delay 1 (ms)").fill("1000");
  await region.getByLabel("Delay 2 (ms)").fill("1000");
  await calculate(page).click();
  await expect(alert).toContainText("exceeds 5000 ms");
  expect(await calls(page)).toEqual([]);
  await region.getByRole("button", { name: "Remove event 2" }).click();
  await calculate(page).click();
  await expect(alert).toContainText("Key still held.");
  await expect(
    region.getByRole("list", { name: "Planned events" }),
  ).toHaveCount(0);
});

test("refuses incompatible responses before rendering", async ({ page }) => {
  await installBinding(page, "invalid");
  await page.goto("/");
  await openSection(page, "Macros");
  const region = planner(page);
  await openSection(page, "Keys", "Remapping plan");
  await remapping(page)
    .getByRole("button", { name: "Plan Caps Lock → F5" })
    .click();
  await expect(remapping(page).getByRole("alert")).toContainText(
    "invalid remap response",
  );
  await openSection(page, "Macros");
  await calculate(page).click();
  await expect(region.getByRole("alert")).toContainText(
    "invalid macro response",
  );
  await expect(region.getByRole("status")).toHaveCount(0);
});
