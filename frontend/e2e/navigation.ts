import type { Page } from "@playwright/test";

type SectionLabel = "Settings" | "Keys" | "Lighting" | "Audio" | "Macros";

/** Opens a section from the icon rail, then optionally one of its entries. */
export async function openSection(
  page: Page,
  section: SectionLabel,
  item?: string,
): Promise<void> {
  await page
    .getByRole("navigation", { name: "Sections" })
    .getByRole("button", { name: section, exact: true })
    .click();
  if (item) await openItem(page, item);
}

/** Opens an entry of the current section, e.g. a lighting effect. */
export async function openItem(page: Page, item: string): Promise<void> {
  await page
    .getByRole("navigation")
    .getByRole("button", { name: item, exact: true })
    .click();
}
