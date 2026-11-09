const PIPS: Record<number, [number, number][]> = {
  1: [[50, 50]],
  2: [[28, 28], [72, 72]],
  3: [[28, 28], [50, 50], [72, 72]],
  4: [[28, 28], [72, 28], [28, 72], [72, 72]],
  5: [[28, 28], [72, 28], [50, 50], [28, 72], [72, 72]],
  6: [[28, 26], [72, 26], [28, 50], [72, 50], [28, 74], [72, 74]],
};

export function Die({
  value,
  kind,
  lost,
  delay = 0,
  size = 44,
}: {
  value: number;
  kind: "attack" | "defend";
  lost?: boolean;
  delay?: number;
  size?: number;
}) {
  const face = kind === "attack" ? "#c8383f" : "#e9e3d6";
  const pip = kind === "attack" ? "#fff6ec" : "#1b1d22";
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 100 100"
      className={`animate-dice ${lost ? "opacity-40 grayscale" : ""}`}
      style={{ animationDelay: `${delay}ms` }}
      role="img"
      aria-label={`${kind === "attack" ? "Attacker" : "Defender"} rolled ${value}`}
      data-die={value}
    >
      <rect x="4" y="4" width="92" height="92" rx="20" fill={face} stroke="#0008" strokeWidth="3" />
      <rect x="10" y="8" width="80" height="40" rx="16" fill="#fff" opacity="0.12" />
      {(PIPS[value] ?? []).map(([x, y], i) => (
        <circle key={i} cx={x} cy={y} r="9" fill={pip} />
      ))}
    </svg>
  );
}

/** Pairs sorted dice and marks which side lost each comparison. */
export function DiceDuel({
  attacker,
  defender,
  rollKey,
  size = 44,
  horizontal = false,
}: {
  attacker: number[];
  defender: number[];
  rollKey: number;
  size?: number;
  horizontal?: boolean;
}) {
  const pairs = Math.min(attacker.length, defender.length);
  return (
    <div key={rollKey} className={`flex items-center justify-center ${horizontal ? "gap-2" : "gap-5"}`}>
      <div className={`flex gap-2 ${horizontal ? "flex-row" : "flex-col"}`}>
        {attacker.map((v, i) => (
          <Die key={i} value={v} kind="attack" lost={i < pairs && v <= (defender[i] ?? 0)} delay={i * 90} size={size} />
        ))}
      </div>
      <div className="font-display text-sm text-ink-400">vs</div>
      <div className={`flex gap-2 ${horizontal ? "flex-row" : "flex-col"}`}>
        {defender.map((v, i) => (
          <Die key={i} value={v} kind="defend" lost={i < pairs && (attacker[i] ?? 0) > v} delay={120 + i * 90} size={size} />
        ))}
      </div>
    </div>
  );
}
