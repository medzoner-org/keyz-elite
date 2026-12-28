// Modèle de clavier : le fichier SVG est la source unique de la géométrie.
// Il est relu et validé une fois au chargement, puis rendu par Keyboard.svelte
// avec les états de l'interface (sélection, aperçu) : aucun SVG brut injecté.
import source from "./azerty.svg?raw";

/** Pixels par unité de touche dans le modèle. */
export const UNIT = 18;
/** Largeur du schéma en unités. */
export const COLUMNS = 19.5;
/** Rangées du schéma. */
export const ROWS = 6;

/** Une touche du schéma. `id` est un nom stable, pas un numéro matériel ; Go l’associe à la touche. */
export interface Key {
  id: string;
  row: number;
  label: string;
  /** Nom sans ambiguïté, par exemple « Num 1 » ; la légende par défaut. */
  name: string;
  x: number;
  y: number;
  w: number;
  h: number;
  fontSize: number;
}

const KEY_LINE =
  /<g data-key-id="([^"]+)" data-row="(\d+)" data-w="([\d.]+)" data-h="([\d.]+)" transform="translate\((-?[\d.]+),(-?[\d.]+)\)"(?: data-name="([^"]+)")?>[^\n]*?<text[^>]*font-size="([\d.]+)"[^>]*>([^<]*)<\/text>/g;

const ENTITIES: Record<string, string> = {
  amp: "&",
  lt: "<",
  gt: ">",
  quot: '"',
};

const decode = (value: string): string =>
  value.replace(
    /&(amp|lt|gt|quot);/g,
    (match, name: string) => ENTITIES[name] ?? match,
  );

const fail = (reason: string): never => {
  throw new Error(`invalid AZERTY keyboard layout: ${reason}`);
};

/** Lit le modèle SVG et refuse toute géométrie incohérente ou tout id dupliqué. */
export function parseLayout(markup: string): Key[] {
  const keys: Key[] = [];
  for (const match of markup.matchAll(KEY_LINE)) {
    const [, id, row, w, h, x, y, name, fontSize, label] = match;
    const key: Key = {
      id,
      row: Number(row),
      label: decode(label),
      name: decode(name ?? label),
      x: Number(x) / UNIT,
      y: Number(y) / UNIT,
      w: Number(w),
      h: Number(h),
      fontSize: Number(fontSize),
    };
    if (!(key.w > 0) || !(key.h > 0) || !(key.fontSize > 0))
      fail(`invalid dimensions for ${key.id}`);
    if (key.row < 0 || key.row >= ROWS || key.y !== key.row)
      fail(`invalid row for ${key.id}`);
    if (key.x < 0 || key.x + key.w > COLUMNS + 1e-9)
      fail(`invalid width for ${key.id}`);
    if (key.y + key.h > ROWS) fail(`invalid height for ${key.id}`);
    if (key.label.length === 0) fail(`missing label for ${key.id}`);
    keys.push(key);
  }
  if (keys.length === 0) fail("no keys found");
  const ids = new Set<string>();
  for (const key of keys) {
    if (ids.has(key.id)) fail(`duplicate ID ${key.id}`);
    ids.add(key.id);
  }
  return keys;
}

export const keys: readonly Key[] = parseLayout(source);

const KNOB =
  /<circle data-knob="" cx="([\d.]+)" cy="([\d.]+)" r="([\d.]+)"/.exec(source);
if (KNOB === null) fail("missing knob");
/** Molette : simple repère visuel, ni sélectionnable ni réglable. */
export const knob = {
  cx: Number(KNOB?.[1]),
  cy: Number(KNOB?.[2]),
  r: Number(KNOB?.[3]),
};

const VIEW_BOX = /viewBox="([^"]+)"/.exec(source)?.[1];
if (VIEW_BOX === undefined) {
  throw new Error("invalid AZERTY keyboard layout: missing viewBox");
}
/** Cadre du schéma, relu dans le modèle pour éviter deux géométries divergentes. */
export const viewBox: string = VIEW_BOX;
