import { memo, useCallback, useEffect, useMemo, useRef, useState, type PointerEvent, type WheelEvent } from "react";
import { palette } from "../../lib/colors";
import type { CombatResult, MapTerritory, TerritoryState, WorldMap } from "../../types";

export type HighlightKind = "attack" | "fortify" | "adjacent";

export interface BoardProps {
  map: WorldMap;
  territories: Record<string, TerritoryState>;
  /** player id -> colour id */
  colors: Record<string, string>;
  me?: string | null;
  selected?: string | null;
  highlighted?: Set<string>;
  highlightKind?: HighlightKind;
  /** Territories that can be clicked right now (others are dimmed when a selection is active). */
  interactive?: Set<string>;
  combat?: CombatResult | null;
  onTerritoryClick?: (id: string) => void;
  onHover?: (id: string | null) => void;
}

interface ViewBox {
  x: number;
  y: number;
  w: number;
  h: number;
}

const ZOOM_MAX = 3.5;

function Board({
  map,
  territories,
  colors,
  me,
  selected,
  highlighted,
  highlightKind = "adjacent",
  interactive,
  combat,
  onTerritoryClick,
  onHover,
}: BoardProps) {
  const full: ViewBox = useMemo(() => ({ x: 0, y: 0, w: map.width, h: map.height }), [map]);
  const [vb, setVb] = useState<ViewBox>(full);
  const [hovered, setHovered] = useState<string | null>(null);
  const svgRef = useRef<SVGSVGElement>(null);
  const drag = useRef<{ x: number; y: number; vb: ViewBox; moved: boolean; id: number } | null>(null);
  const suppressClick = useRef(false);

  const clampVb = useCallback(
    (v: ViewBox): ViewBox => {
      const w = Math.min(full.w, Math.max(full.w / ZOOM_MAX, v.w));
      const h = (w / full.w) * full.h;
      return { w, h, x: Math.min(full.w - w, Math.max(0, v.x)), y: Math.min(full.h - h, Math.max(0, v.y)) };
    },
    [full],
  );

  const zoomAt = useCallback(
    (factor: number, cx?: number, cy?: number) => {
      setVb((v) => {
        const px = cx ?? v.x + v.w / 2;
        const py = cy ?? v.y + v.h / 2;
        const w = v.w / factor;
        const h = v.h / factor;
        return clampVb({ x: px - ((px - v.x) / v.w) * w, y: py - ((py - v.y) / v.h) * h, w, h });
      });
    },
    [clampVb],
  );

  const toSvg = (clientX: number, clientY: number) => {
    const svg = svgRef.current;
    if (!svg) return { x: 0, y: 0 };
    const r = svg.getBoundingClientRect();
    // preserveAspectRatio="xMidYMid meet": compute the rendered scale.
    const scale = Math.min(r.width / vb.w, r.height / vb.h);
    const ox = (r.width - vb.w * scale) / 2;
    const oy = (r.height - vb.h * scale) / 2;
    return { x: vb.x + (clientX - r.left - ox) / scale, y: vb.y + (clientY - r.top - oy) / scale };
  };

  const onWheel = (e: WheelEvent<SVGSVGElement>) => {
    const p = toSvg(e.clientX, e.clientY);
    zoomAt(e.deltaY < 0 ? 1.15 : 1 / 1.15, p.x, p.y);
  };

  const onPointerDown = (e: PointerEvent<SVGSVGElement>) => {
    if (e.button !== 0 || vb.w >= full.w) return;
    drag.current = { x: e.clientX, y: e.clientY, vb, moved: false, id: e.pointerId };
  };
  const onPointerMove = (e: PointerEvent<SVGSVGElement>) => {
    const d = drag.current;
    if (!d || d.id !== e.pointerId) return;
    const dx = e.clientX - d.x;
    const dy = e.clientY - d.y;
    if (!d.moved && Math.hypot(dx, dy) < 6) return;
    if (!d.moved) svgRef.current?.setPointerCapture(e.pointerId);
    d.moved = true;
    const r = svgRef.current!.getBoundingClientRect();
    const scale = Math.min(r.width / d.vb.w, r.height / d.vb.h);
    setVb(clampVb({ ...d.vb, x: d.vb.x - dx / scale, y: d.vb.y - dy / scale }));
  };
  const onPointerUp = () => {
    if (drag.current?.moved) suppressClick.current = true;
    drag.current = null;
  };

  // Prevent the page from scrolling while zooming the board.
  useEffect(() => {
    const svg = svgRef.current;
    if (!svg) return;
    const prevent = (e: globalThis.WheelEvent) => e.preventDefault();
    svg.addEventListener("wheel", prevent, { passive: false });
    return () => svg.removeEventListener("wheel", prevent);
  }, []);

  const hover = (id: string | null) => {
    setHovered(id);
    onHover?.(id);
  };

  const click = (id: string) => {
    if (suppressClick.current) {
      suppressClick.current = false;
      return;
    }
    onTerritoryClick?.(id);
  };

  const byId = useMemo(() => new Map(map.territories.map((t) => [t.id, t])), [map]);
  const usedColors = useMemo(() => [...new Set(Object.values(colors))], [colors]);
  const dimming = !!selected && !!interactive;

  const combatLine = combat ? { a: byId.get(combat.from), b: byId.get(combat.to) } : null;

  return (
    <div className="relative h-full w-full select-none">
      <svg
        ref={svgRef}
        viewBox={`${vb.x} ${vb.y} ${vb.w} ${vb.h}`}
        preserveAspectRatio="xMidYMid meet"
        className={`h-full w-full touch-none ${vb.w < full.w ? "cursor-grab active:cursor-grabbing" : ""}`}
        onWheel={onWheel}
        onPointerDown={onPointerDown}
        onPointerMove={onPointerMove}
        onPointerUp={onPointerUp}
        onPointerCancel={onPointerUp}
        role="img"
        aria-label={`Map of ${map.name}`}
      >
        <defs>
          <radialGradient id="ocean" cx="50%" cy="45%" r="75%">
            <stop offset="0" stopColor="#14324a" />
            <stop offset="0.6" stopColor="#0d2133" />
            <stop offset="1" stopColor="#07121c" />
          </radialGradient>
          <pattern id="waves" width="46" height="22" patternUnits="userSpaceOnUse">
            <path d="M0 11 Q 11.5 4 23 11 T 46 11" fill="none" stroke="#9ed0ff" strokeOpacity="0.05" strokeWidth="1.2" />
          </pattern>
          <filter id="land-noise" x="0" y="0" width="100%" height="100%">
            <feTurbulence type="fractalNoise" baseFrequency="0.035" numOctaves="4" seed="7" result="n" />
            <feColorMatrix
              in="n"
              values="0 0 0 0 1  0 0 0 0 1  0 0 0 0 1  0 0 0 0.9 -0.35"
              result="a"
            />
            <feComposite in="a" in2="SourceGraphic" operator="in" />
          </filter>
          <filter id="coast-glow" x="-10%" y="-10%" width="120%" height="120%">
            <feMorphology operator="dilate" radius="5" in="SourceAlpha" result="d" />
            <feGaussianBlur in="d" stdDeviation="7" result="b" />
            <feFlood floodColor="#5fb3d9" floodOpacity="0.28" />
            <feComposite in2="b" operator="in" />
          </filter>
          <filter id="land-shadow" x="-10%" y="-10%" width="120%" height="120%">
            <feDropShadow dx="0" dy="6" stdDeviation="6" floodColor="#000" floodOpacity="0.6" />
          </filter>
          <filter id="glow" x="-50%" y="-50%" width="200%" height="200%">
            <feGaussianBlur stdDeviation="3.5" result="b" />
            <feMerge>
              <feMergeNode in="b" />
              <feMergeNode in="SourceGraphic" />
            </feMerge>
          </filter>
          {usedColors.map((c) => {
            const p = palette(c);
            return (
              <linearGradient key={c} id={`fill-${c}`} x1="0" y1="0" x2="0.4" y2="1">
                <stop offset="0" stopColor={p.base} />
                <stop offset="1" stopColor={p.dark} />
              </linearGradient>
            );
          })}
          <marker id="arrow" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="5" markerHeight="5" orient="auto-start-reverse">
            <path d="M0 0 L10 5 L0 10 z" fill="#f6e2b0" />
          </marker>
        </defs>

        {/* Ocean */}
        <rect x="0" y="0" width={map.width} height={map.height} fill="url(#ocean)" />
        <rect x="0" y="0" width={map.width} height={map.height} fill="url(#waves)" />

        {/* Coast glow and shadows */}
        <g filter="url(#coast-glow)" aria-hidden>
          {map.continents.map((c) => (
            <path key={c.id} d={c.path} fill="#000" />
          ))}
        </g>
        <g filter="url(#land-shadow)" aria-hidden>
          {map.continents.map((c) => (
            <path key={c.id} d={c.path} fill="#1d2128" />
          ))}
        </g>

        {/* Sea lanes */}
        <g aria-hidden>
          {map.seaRoutes.map((r) => {
            const lit = selected && (r.a === selected || r.b === selected);
            return (
              <line
                key={`${r.a}-${r.b}`}
                x1={r.x1}
                y1={r.y1}
                x2={r.x2}
                y2={r.y2}
                stroke={lit ? "#f0cf85" : "#cfe6f5"}
                strokeOpacity={lit ? 0.9 : 0.45}
                strokeWidth={lit ? 2.5 : 1.8}
                strokeDasharray="7 6"
                strokeLinecap="round"
              />
            );
          })}
        </g>

        {/* Territories */}
        <g>
          {map.territories.map((t) => (
            <TerritoryShape
              key={t.id}
              t={t}
              state={territories[t.id]}
              color={territories[t.id] ? colors[territories[t.id]!.owner] : undefined}
              mine={!!me && territories[t.id]?.owner === me}
              selected={selected === t.id}
              hovered={hovered === t.id}
              highlighted={highlighted?.has(t.id) ?? false}
              highlightKind={highlightKind}
              dimmed={dimming && selected !== t.id && !(highlighted?.has(t.id) ?? false)}
              interactive={interactive ? interactive.has(t.id) : !!onTerritoryClick}
              onClick={click}
              onHover={hover}
            />
          ))}
        </g>

        {/* Terrain texture over the land */}
        <g filter="url(#land-noise)" pointerEvents="none" opacity="0.22" aria-hidden>
          {map.continents.map((c) => (
            <path key={c.id} d={c.path} fill="#fff" />
          ))}
        </g>

        {/* Continent outlines */}
        <g pointerEvents="none" aria-hidden>
          {map.continents.map((c) => (
            <path key={c.id} d={c.path} fill="none" stroke="#e9dcc0" strokeOpacity="0.35" strokeWidth="1.6" />
          ))}
        </g>

        {/* Selection outlines (drawn above neighbours) */}
        <g pointerEvents="none" aria-hidden>
          {highlighted &&
            [...highlighted].map((id) => {
              const t = byId.get(id);
              if (!t) return null;
              const stroke = highlightKind === "attack" ? "#ff6b6b" : highlightKind === "fortify" ? "#7ee0a6" : "#e9dcc0";
              return (
                <path
                  key={`hl-${id}`}
                  d={t.path}
                  fill="none"
                  stroke={stroke}
                  strokeWidth={highlightKind === "adjacent" ? 1.6 : 3}
                  strokeDasharray={highlightKind === "adjacent" ? "4 4" : undefined}
                  className={highlightKind === "adjacent" ? undefined : "animate-pulse-ring"}
                />
              );
            })}
          {selected && byId.get(selected) && (
            <path d={byId.get(selected)!.path} fill="none" stroke="#f6e2b0" strokeWidth="3.5" filter="url(#glow)" />
          )}
          {hovered && hovered !== selected && byId.get(hovered) && (
            <path d={byId.get(hovered)!.path} fill="none" stroke="#fff" strokeOpacity="0.7" strokeWidth="2" />
          )}
        </g>

        {/* Last combat */}
        {combatLine?.a && combatLine.b && (
          <g key={combat!.id} pointerEvents="none" aria-hidden>
            <line
              x1={combatLine.a.label.x}
              y1={combatLine.a.label.y}
              x2={combatLine.b.label.x}
              y2={combatLine.b.label.y}
              stroke="#f6e2b0"
              strokeWidth="3"
              strokeDasharray="10 6"
              markerEnd="url(#arrow)"
              opacity="0.9"
            >
              <animate attributeName="stroke-dashoffset" from="32" to="0" dur="0.8s" repeatCount="indefinite" />
            </line>
            <circle cx={combatLine.b.label.x} cy={combatLine.b.label.y} r="26" fill="none" stroke="#ff8a6b" strokeWidth="2">
              <animate attributeName="r" from="14" to="34" dur="1.2s" repeatCount="3" />
              <animate attributeName="opacity" from="1" to="0" dur="1.2s" repeatCount="3" fill="freeze" />
            </circle>
          </g>
        )}

        {/* Army badges and names */}
        <g pointerEvents="none">
          {map.territories.map((t) => (
            <ArmyBadge
              key={t.id}
              t={t}
              state={territories[t.id]}
              color={territories[t.id] ? colors[territories[t.id]!.owner] : undefined}
              emphasise={selected === t.id || hovered === t.id || (highlighted?.has(t.id) ?? false)}
            />
          ))}
        </g>
      </svg>

      <div className="absolute right-2 bottom-2 flex flex-col gap-1">
        <ZoomButton label="Zoom in" onClick={() => zoomAt(1.4)}>
          +
        </ZoomButton>
        <ZoomButton label="Zoom out" onClick={() => zoomAt(1 / 1.4)}>
          −
        </ZoomButton>
        <ZoomButton label="Reset view" onClick={() => setVb(full)}>
          ⤢
        </ZoomButton>
      </div>
    </div>
  );
}

function ZoomButton({ children, label, onClick }: { children: string; label: string; onClick: () => void }) {
  return (
    <button
      onClick={onClick}
      aria-label={label}
      title={label}
      className="h-8 w-8 rounded-md bg-ink-900/80 text-base font-bold text-ink-200 ring-1 ring-white/10 backdrop-blur hover:bg-ink-700 hover:text-white"
    >
      {children}
    </button>
  );
}

interface ShapeProps {
  t: MapTerritory;
  state?: TerritoryState;
  color?: string;
  mine: boolean;
  selected: boolean;
  hovered: boolean;
  highlighted: boolean;
  highlightKind: HighlightKind;
  dimmed: boolean;
  interactive: boolean;
  onClick: (id: string) => void;
  onHover: (id: string | null) => void;
}

const TerritoryShape = memo(function TerritoryShape({
  t,
  state,
  color,
  mine,
  selected,
  hovered,
  highlighted,
  dimmed,
  interactive,
  onClick,
  onHover,
}: ShapeProps) {
  const fill = color ? `url(#fill-${color})` : "#3a3f48";
  return (
    <path
      d={t.path}
      fill={fill}
      stroke="#0b0d10"
      strokeOpacity="0.9"
      strokeWidth={mine ? 1.4 : 1.1}
      strokeLinejoin="round"
      data-territory={t.id}
      data-mine={mine || undefined}
      data-selected={selected || undefined}
      data-highlighted={highlighted || undefined}
      role="button"
      tabIndex={interactive ? 0 : -1}
      aria-label={`${t.name}${state ? `, ${state.armies} armies` : ""}`}
      style={{
        filter: hovered && interactive ? "brightness(1.22) saturate(1.1)" : dimmed ? "brightness(0.55) saturate(0.7)" : undefined,
        transition: "filter 160ms ease, fill 300ms ease",
        cursor: interactive ? "pointer" : "default",
      }}
      onClick={() => onClick(t.id)}
      onKeyDown={(e) => {
        if (e.key === "Enter" || e.key === " ") {
          e.preventDefault();
          onClick(t.id);
        }
      }}
      onPointerEnter={() => onHover(t.id)}
      onPointerLeave={() => onHover(null)}
    />
  );
});

const ArmyBadge = memo(function ArmyBadge({
  t,
  state,
  color,
  emphasise,
}: {
  t: MapTerritory;
  state?: TerritoryState;
  color?: string;
  emphasise: boolean;
}) {
  const p = palette(color);
  const armies = state?.armies ?? 0;
  const r = armies >= 100 ? 15 : armies >= 10 ? 13 : 11.5;
  return (
    <g transform={`translate(${t.label.x} ${t.label.y})`}>
      <circle r={r + 2.5} fill="#000" opacity="0.35" cy="1.5" />
      <circle r={r} fill="#14161a" stroke={p.light} strokeWidth={emphasise ? 3 : 2.2} />
      <text
        y="0.5"
        textAnchor="middle"
        dominantBaseline="central"
        fontSize={armies >= 100 ? 11 : 12.5}
        fontWeight="700"
        fill="#f6f1e6"
        fontFamily="Inter Variable, Inter, sans-serif"
        key={armies}
        className="animate-pop"
        style={{ transformBox: "fill-box", transformOrigin: "center" }}
      >
        {armies}
      </text>
      <text
        y={r + 11}
        textAnchor="middle"
        fontSize="9.5"
        fontWeight="600"
        fill="#f3ead6"
        fillOpacity={emphasise ? 1 : 0.8}
        stroke="#0b0d10"
        strokeOpacity="0.85"
        strokeWidth="3"
        paintOrder="stroke"
        fontFamily="Inter Variable, Inter, sans-serif"
        letterSpacing="0.02em"
      >
        {t.name}
      </text>
    </g>
  );
});

export default memo(Board);
