<script lang="ts">
  import { msg, t } from "../i18n.svelte";
  import { keys, knob, UNIT, viewBox, type Key } from "./model";

  interface Props {
    /** Luminosité du brouillon, en pourcentage, pour le rendu simulé. */
    level?: number;
    /** Vrai pendant un aperçu : le schéma montre l'animation de l'effet. */
    previewing?: boolean;
    selectedId?: Key["id"] | null;
    onselect?: (id: Key["id"]) => void;
    /** Remplace la sélection : appelé pour chaque touche du geste, ou au clavier. */
    onpaint?: (id: Key["id"]) => void;
    /** Ni sélection ni peinture, par exemple pendant un envoi. */
    disabled?: boolean;
    keyColors?: ReadonlyMap<Key["id"], `#${string}`>;
    /** Couleur des touches absentes de keyColors. */
    baseColor?: `#${string}`;
    keyLabelPrefix?: string;
  }

  let {
    level = 80,
    previewing = false,
    selectedId = null,
    onselect,
    onpaint,
    disabled = false,
    keyColors,
    baseColor,
    keyLabelPrefix = msg("Key"),
  }: Props = $props();

  const glow = $derived(`color-mix(in srgb, #fdc60a ${level}%, #8b8b90)`);

  function choose(key: Key) {
    if (!disabled) (onpaint ?? onselect)?.(key.id);
  }

  const SAMPLE_PX = 4;
  interface Stroke {
    pointerId: number;
    x: number;
    y: number;
  }
  let stroke: Stroke | undefined;

  // Un autre outil ou un schéma désactivé annule le geste en cours. La capture
  // reste active jusqu'au relâchement : il ne clique donc sur aucune touche.
  $effect(() => {
    void [onpaint, disabled];
    stroke = undefined;
  });

  function startStroke(event: PointerEvent & { currentTarget: SVGElement }) {
    if (!onpaint || disabled || stroke || event.button !== 0) return;
    const { pointerId, clientX: x, clientY: y } = event;
    if (!paintAt(event.currentTarget, x, y)) return;
    // La capture garde le geste hors du schéma et garantit sa fin.
    event.currentTarget.setPointerCapture(pointerId);
    stroke = { pointerId, x, y };
  }

  /** Suit le trajet entre deux mesures : un geste rapide ne saute aucune touche. */
  function continueStroke(event: PointerEvent & { currentTarget: SVGElement }) {
    if (stroke?.pointerId !== event.pointerId) return;
    if ((event.buttons & 1) === 0) {
      stroke = undefined;
      return;
    }
    const dx = event.clientX - stroke.x;
    const dy = event.clientY - stroke.y;
    const steps = Math.ceil(Math.hypot(dx, dy) / SAMPLE_PX);
    for (let step = 1; step <= steps; step++)
      paintAt(
        event.currentTarget,
        stroke.x + (dx * step) / steps,
        stroke.y + (dy * step) / steps,
      );
    stroke = { ...stroke, x: event.clientX, y: event.clientY };
  }

  function endStroke(event: PointerEvent) {
    if (stroke?.pointerId === event.pointerId) stroke = undefined;
  }

  function paintAt(svg: SVGElement, x: number, y: number): boolean {
    const touch = document.elementFromPoint(x, y)?.closest("[data-key-id]");
    const id = touch?.getAttribute("data-key-id");
    if (!touch || !id || !svg.contains(touch)) return false;
    onpaint?.(id);
    return true;
  }

  function handleClick(event: MouseEvent, key: Key) {
    // Le geste a déjà peint ; detail vaut 0 pour une aide technique.
    if (onpaint && event.detail > 0) return;
    choose(key);
  }

  function handleKeydown(event: KeyboardEvent, key: Key) {
    if (event.key !== "Enter" && event.key !== " ") return;
    event.preventDefault();
    choose(key);
  }
</script>

<svg
  class={[
    "kb mx-auto block w-full max-w-5xl",
    {
      "is-previewing": previewing,
      "is-painting": onpaint,
      "is-disabled": disabled,
    },
  ]}
  style:--legend={glow}
  {viewBox}
  role="group"
  onpointerdown={startStroke}
  onpointermove={continueStroke}
  onlostpointercapture={endStroke}
  aria-label={t("AZERTY keyboard diagram")}
>
  {#each keys as key (key.id)}
    {const color = $derived(keyColors?.get(key.id) ?? baseColor)}
    <g
      class={[
        "touch",
        { "is-selected": selectedId === key.id, "has-color": color },
      ]}
      style:--draft-key-fill={color}
      transform={`translate(${key.x * UNIT},${key.y * UNIT})`}
      data-key-id={key.id}
      role="button"
      tabindex="0"
      aria-disabled={disabled}
      aria-pressed={onpaint ? undefined : selectedId === key.id}
      aria-label={`${t(keyLabelPrefix)} ${key.name}`}
      onclick={(event) => handleClick(event, key)}
      onkeydown={(event) => handleKeydown(event, key)}
    >
      <rect width={key.w * UNIT - 2} height={key.h * UNIT - 2} rx="2" />
      <!-- prettier-ignore -->
      <text x={(key.w * UNIT) / 2 - 1} y={(key.h * UNIT) / 2 - 1 + key.fontSize * 0.35} font-size={key.fontSize} text-anchor="middle">{key.label}</text>
    </g>
  {/each}
  <circle class="knob" {...knob} aria-hidden="true" />
</svg>

<style>
  .kb {
    border: 1px solid #5b5b5f;
    border-radius: 0.75rem;
    background: #3a3a3c;
  }

  .touch {
    cursor: pointer;
  }

  .is-painting {
    touch-action: none;
    user-select: none;
  }

  .is-painting .touch {
    cursor: crosshair;
  }

  .is-disabled .touch {
    cursor: not-allowed;
  }

  .touch rect {
    fill: var(--draft-key-fill, #161617);
    stroke: #3f3f46;
    transition: fill 150ms ease;
  }

  .knob {
    fill: #161617;
    stroke: #6b6b70;
    stroke-width: 1.5;
  }

  .touch text {
    fill: var(--legend);
    font-family: ui-sans-serif, system-ui, sans-serif;
  }

  .touch.has-color text {
    fill: #fff;
    stroke: #18181b;
    stroke-width: 1;
    stroke-linejoin: round;
    paint-order: stroke;
  }

  .touch:hover rect {
    stroke: #fde68a;
  }

  .touch.is-selected rect,
  .touch:focus-visible rect {
    stroke: #fdc60a;
    stroke-width: 1.5;
  }

  .touch:focus-visible {
    outline: none;
  }

  .kb.is-previewing .touch rect {
    animation: breathe 1.6s ease-in-out infinite;
  }

  @keyframes breathe {
    50% {
      fill: hsl(46 90% 45% / 0.85);
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .kb.is-previewing .touch rect {
      animation: none;
    }
  }
</style>
