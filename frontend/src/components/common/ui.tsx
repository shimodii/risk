import { useEffect, useRef, type ButtonHTMLAttributes, type ReactNode } from "react";
import { palette } from "../../lib/colors";
import { useToasts } from "../../stores/toasts";

type Variant = "gold" | "secondary" | "ghost" | "danger";

const VARIANTS: Record<Variant, string> = {
  gold:
    "bg-gradient-to-b from-gold-400 to-gold-600 text-ink-950 shadow-[0_0_0_1px_rgb(0_0_0/0.4),0_6px_20px_-6px_rgb(217_164_65/0.55)] hover:from-gold-300 hover:to-gold-500",
  secondary: "bg-ink-700 text-ink-100 ring-1 ring-white/10 hover:bg-ink-600",
  ghost: "text-ink-200 hover:bg-white/5 hover:text-ink-100",
  danger: "bg-red-900/60 text-red-100 ring-1 ring-red-400/30 hover:bg-red-800/70",
};

export function Button({
  variant = "secondary",
  size = "md",
  className = "",
  children,
  ...rest
}: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: Variant; size?: "sm" | "md" | "lg" }) {
  const sizes = { sm: "h-8 px-3 text-sm", md: "h-10 px-4 text-sm", lg: "h-12 px-6 text-base" };
  return (
    <button
      type="button"
      className={`inline-flex items-center justify-center gap-2 rounded-lg font-semibold transition-all duration-150 active:scale-[0.97] disabled:pointer-events-none disabled:opacity-40 ${sizes[size]} ${VARIANTS[variant]} ${className}`}
      {...rest}
    >
      {children}
    </button>
  );
}

export function Spinner({ className = "h-5 w-5" }: { className?: string }) {
  return (
    <svg className={`animate-spin ${className}`} viewBox="0 0 24 24" fill="none" aria-hidden>
      <circle cx="12" cy="12" r="10" stroke="currentColor" strokeOpacity="0.2" strokeWidth="3" />
      <path d="M22 12a10 10 0 0 0-10-10" stroke="currentColor" strokeWidth="3" strokeLinecap="round" />
    </svg>
  );
}

export function Emblem({ className = "h-10 w-10" }: { className?: string }) {
  return (
    <svg className={className} viewBox="0 0 64 64" aria-hidden>
      <defs>
        <linearGradient id="emblem-g" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stopColor="#f0cf85" />
          <stop offset="1" stopColor="#b5852b" />
        </linearGradient>
      </defs>
      <path d="M32 3 57 13v18c0 15-11 25-25 30C18 56 7 46 7 31V13z" fill="#16191e" stroke="url(#emblem-g)" strokeWidth="3" />
      <path d="M32 12 45 32 32 52 19 32z" fill="url(#emblem-g)" />
      <path d="M32 12v40M19 32h26" stroke="#16191e" strokeWidth="2" />
      <circle cx="32" cy="32" r="4.5" fill="#16191e" stroke="url(#emblem-g)" strokeWidth="1.5" />
    </svg>
  );
}

export function Logo({ size = "md" }: { size?: "sm" | "md" | "lg" }) {
  const text = { sm: "text-base", md: "text-xl", lg: "text-4xl sm:text-5xl" }[size];
  const icon = { sm: "h-7 w-7", md: "h-9 w-9", lg: "h-16 w-16 sm:h-20 sm:w-20" }[size];
  return (
    <div className="flex items-center gap-3">
      <Emblem className={icon} />
      <div className="leading-none">
        <div className={`font-display font-bold tracking-wide text-ink-100 ${text}`}>
          Territory <span className="text-gold-400">Conquest</span>
        </div>
      </div>
    </div>
  );
}

export function ColorDot({ color, className = "h-3 w-3" }: { color: string; className?: string }) {
  const p = palette(color);
  return (
    <span
      className={`inline-block shrink-0 rounded-full ${className}`}
      style={{ background: `radial-gradient(circle at 35% 30%, ${p.light}, ${p.base} 60%, ${p.dark})` }}
    />
  );
}

export function Modal({
  open,
  onClose,
  title,
  children,
  className = "",
}: {
  open: boolean;
  onClose?: () => void;
  title?: ReactNode;
  children: ReactNode;
  className?: string;
}) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose?.();
    };
    window.addEventListener("keydown", onKey);
    ref.current?.focus();
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onClose]);
  if (!open) return null;
  return (
    <div className="fixed inset-0 z-40 flex items-end justify-center p-3 sm:items-center" role="presentation">
      <div className="absolute inset-0 bg-black/60 backdrop-blur-[2px]" onClick={onClose} />
      <div
        ref={ref}
        tabIndex={-1}
        role="dialog"
        aria-modal="true"
        aria-label={typeof title === "string" ? title : undefined}
        className={`panel relative w-full max-w-md animate-fade-up p-5 outline-none ${className}`}
      >
        {title && (
          <div className="mb-4 flex items-center justify-between gap-4">
            <h2 className="font-display text-lg font-semibold tracking-wide text-gold-300">{title}</h2>
            {onClose && (
              <button onClick={onClose} className="rounded p-1 text-ink-300 hover:bg-white/5 hover:text-ink-100" aria-label="Close">
                <svg viewBox="0 0 20 20" className="h-5 w-5" fill="currentColor">
                  <path d="M5.3 5.3a1 1 0 0 1 1.4 0L10 8.6l3.3-3.3a1 1 0 1 1 1.4 1.4L11.4 10l3.3 3.3a1 1 0 0 1-1.4 1.4L10 11.4l-3.3 3.3a1 1 0 0 1-1.4-1.4L8.6 10 5.3 6.7a1 1 0 0 1 0-1.4z" />
                </svg>
              </button>
            )}
          </div>
        )}
        {children}
      </div>
    </div>
  );
}

export function Stepper({
  value,
  min,
  max,
  onChange,
  label,
}: {
  value: number;
  min: number;
  max: number;
  onChange: (v: number) => void;
  label: string;
}) {
  return (
    <div className="flex items-center gap-2" role="group" aria-label={label}>
      <button
        className="h-9 w-9 rounded-lg bg-ink-700 text-lg font-bold text-ink-100 ring-1 ring-white/10 hover:bg-ink-600 disabled:opacity-30"
        onClick={() => onChange(Math.max(min, value - 1))}
        disabled={value <= min}
        aria-label={`Decrease ${label}`}
      >
        −
      </button>
      <output className="w-10 text-center font-display text-xl font-bold tabular-nums text-gold-300" aria-live="polite">
        {value}
      </output>
      <button
        className="h-9 w-9 rounded-lg bg-ink-700 text-lg font-bold text-ink-100 ring-1 ring-white/10 hover:bg-ink-600 disabled:opacity-30"
        onClick={() => onChange(Math.min(max, value + 1))}
        disabled={value >= max}
        aria-label={`Increase ${label}`}
      >
        +
      </button>
    </div>
  );
}

const TOAST_STYLE = {
  info: "border-white/15 bg-ink-800/95 text-ink-100",
  success: "border-emerald-500/50 bg-emerald-950/90 text-emerald-100",
  warning: "border-amber-500/50 bg-amber-950/90 text-amber-100",
  error: "border-red-500/50 bg-red-950/90 text-red-100",
};

export function Toasts() {
  const toasts = useToasts((s) => s.toasts);
  const dismiss = useToasts((s) => s.dismiss);
  return (
    <div className="pointer-events-none fixed inset-x-0 top-3 z-50 flex flex-col items-center gap-2 px-3" aria-live="polite">
      {toasts.map((t) => (
        <button
          key={t.id}
          onClick={() => dismiss(t.id)}
          className={`pointer-events-auto max-w-md animate-fade-up rounded-lg border px-4 py-2 text-sm shadow-xl backdrop-blur ${TOAST_STYLE[t.kind]}`}
        >
          {t.message}
        </button>
      ))}
    </div>
  );
}

export function FullScreenMessage({ title, children }: { title: string; children?: ReactNode }) {
  return (
    <div className="flex min-h-full flex-col items-center justify-center gap-4 p-6 text-center">
      <Emblem className="h-14 w-14 opacity-80" />
      <h1 className="font-display text-2xl text-gold-300">{title}</h1>
      {children}
    </div>
  );
}
