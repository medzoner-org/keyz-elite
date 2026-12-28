import { render } from "svelte/server";
import { expect, test } from "vitest";
import App from "./App.svelte";

const body = render(App).body.replace(/\s+/g, " ");

test("the demo explicitly reports the missing hardware connection", () => {
  expect(body).toContain("Offline demo");
  expect(body).toContain("Simulated brightness");
  expect(body).toContain('step="20"');
  expect(body).toContain("Offline simulation");
});

test("the interface exposes the six brightness levels", () => {
  for (const level of [0, 20, 40, 60, 80, 100]) {
    expect(body).toContain(`>${level}<`);
  }
});

test("the AZERTY keyboard is rendered with its diagram ids", () => {
  expect(body).toContain('aria-label="AZERTY keyboard diagram"');
  expect(body).toContain('data-key-id="k-a"');
  expect(body).toContain('data-key-id="k-space"');
  expect(body).toContain('data-key-id="k-enter"');
  expect(body).toContain('role="button"');
  expect(body).toContain('aria-pressed="false"');
});

test("key ids are never presented as any HID data", () => {
  expect(body).toContain("not raw hardware numbers");
  expect(body).not.toMatch(/data-(hid|slot)=/i);
});

test("the simulation controls are present and coherent at startup", () => {
  expect(body).toContain("Preview 5 s");
  expect(body).toContain("Apply");
  expect(body).toContain("Cancel");
  expect(body).toContain('role="status"');
  expect(body).toContain("Simulation");
  // nothing to cancel at startup: the control is disabled
  expect(body).toMatch(/<button[^>]*disabled/);
  expect(body).not.toContain("Preview in progress");
});

test("the diagram documents its geometry limits", () => {
  expect(body).toContain("the knob is decorative");
  expect(body).toMatch(/no\s+per-key\s+remapping/);
});

test("the Wails read is offered read-only", () => {
  expect(body).toContain("Read from the connected keyboard");
  expect(body).toContain("Wired USB only");
  expect(body).toContain("Read status");
  expect(body).toContain("Read-only · Wails");
  expect(body).not.toMatch(/backup|restore/i);
});

test("without Wails the interface stays in simulation and the feedback is explicit", () => {
  expect(body).toContain("No Wails environment");
  expect(body).toContain('aria-label="Hardware read feedback"');
  expect(body).toContain('aria-label="Simulation feedback"');
  expect(body).toContain("Simulated brightness");
});

test("the Wails hardware preview is described but inactive outside the native window", () => {
  expect(body).toContain("Hardware preview of the selected effect");
  expect(body).toContain("Keyboard.PreviewEffect");
  expect(body).toContain("no hardware brightness and no permanent apply");
  expect(body).toContain('aria-label="Hardware preview feedback"');
  expect(body).toContain(
    "Hardware preview unavailable: incomplete Wails binding.",
  );
});

test("no hardware preview control is active without a confirmed opt-in", () => {
  expect(body).not.toMatch(/<button[^>]*>[^<]*Hardware preview/);
  expect(body).not.toContain("Confirm hardware preview");
  expect(body).not.toContain("Cancel hardware preview");
  // the fake engine, on the other hand, stays fully usable
  expect(body).toContain("Preview 5 s");
  expect(body).toContain("Apply");
});

test("the animation preview stays hidden without the native bindings", () => {
  expect(body).not.toContain("Neon Stream animation preview");
  expect(body).not.toContain("Keyboard.PreviewSpeed");
  expect(body).not.toContain("Animation preview feedback");
  expect(body).not.toContain("Preview the speed tier");
});
