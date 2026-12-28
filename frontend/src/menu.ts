import { EFFECTS, type Effect } from "./keyboard/engine";

export type SectionId = "settings" | "keys" | "lighting" | "audio" | "macros";

/** `id` is also the DOM id of the panel the entry reveals, except for effects. */
export interface MenuItem {
  id: string;
  label: string;
  effect?: Effect;
}

export interface Section {
  id: SectionId;
  label: string;
  title: string;
  /** Stroke path of a 24 × 24 icon. */
  icon: string;
  items: readonly MenuItem[];
}

export function effectLabel(effect: Effect): string {
  const words = effect.replaceAll("-", " ");
  return words.charAt(0).toUpperCase() + words.slice(1);
}

export const SECTIONS: readonly Section[] = [
  {
    id: "settings",
    label: "Settings",
    title: "Global settings",
    icon: "M2 6h4M10 6h12M2 12h12M18 12h4M2 18h5M11 18h11M6 6a2 2 0 1 0 4 0a2 2 0 1 0-4 0M14 12a2 2 0 1 0 4 0a2 2 0 1 0-4 0M7 18a2 2 0 1 0 4 0a2 2 0 1 0-4 0",
    items: [
      { id: "device", label: "Device information" },
      { id: "receiver", label: "2.4 GHz receiver" },
      { id: "about", label: "About" },
    ],
  },
  {
    id: "keys",
    label: "Keys",
    title: "Key assignment",
    icon: "M3 5h18a1 1 0 0 1 1 1v12a1 1 0 0 1-1 1H3a1 1 0 0 1-1-1V6a1 1 0 0 1 1-1zM5.5 9h1M9 9h1M12.5 9h1M16 9h2.5M5.5 12h1M9 12h1M12.5 12h1M16 12h2.5M7 15.5h10",
    items: [
      { id: "diagram", label: "Keyboard diagram" },
      { id: "stored-keys", label: "Keys in the keyboard" },
      { id: "remap", label: "Remapping plan" },
    ],
  },
  {
    id: "lighting",
    label: "Lighting",
    title: "Lighting effects",
    icon: "M9 18h6M10 21h4M9 18c0-3-3-4-3-8a6 6 0 0 1 12 0c0 4-3 5-3 8M12 1v1M3.5 4.5l1 1M20.5 4.5l-1 1M1.5 11h1.5M21 11h1.5",
    items: [
      ...EFFECTS.map((effect) => ({
        id: effect,
        label: effectLabel(effect),
        effect,
      })),
      { id: "per-key", label: "Custom" },
      { id: "steam-games", label: "Steam games" },
      { id: "local-profiles", label: "Local profiles" },
    ],
  },
  {
    id: "audio",
    label: "Audio",
    title: "Audio lighting",
    icon: "M14 3.2A9 9 0 1 0 21 12M14 15V3c1 3 5 3 6 6M8 15a3 3 0 1 0 6 0a3 3 0 1 0-6 0",
    items: [{ id: "audio", label: "Synthetic demo" }],
  },
  {
    id: "macros",
    label: "Macros",
    title: "Macros",
    icon: "M3 3h18a1 1 0 0 1 1 1v16a1 1 0 0 1-1 1H3a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1zM2 7.5h20M8.5 11L6 14l2.5 3M15.5 11l2.5 3l-2.5 3M13 10.5l-2 7",
    items: [
      { id: "macro-sequence", label: "Sequence" },
      { id: "macro-trigger", label: "Trigger key" },
      { id: "macro-document", label: "JSON document" },
      { id: "macro-collection", label: "Collection" },
    ],
  },
];
