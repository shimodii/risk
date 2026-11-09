import type { ReactNode } from "react";
import { Link } from "react-router-dom";
import { Logo } from "./ui";
import { toast } from "../../stores/toasts";
import type { ConnectionStatus } from "../../services/socket";

export function inviteLink(code: string): string {
  return `${location.origin}/room/${code}`;
}

export async function copyInvite(code: string) {
  const link = inviteLink(code);
  try {
    await navigator.clipboard.writeText(link);
    toast.success("Invitation link copied");
  } catch {
    toast.info(link);
  }
}

const STATUS: Record<string, { label: string; cls: string }> = {
  open: { label: "Live", cls: "bg-emerald-400 shadow-emerald-400" },
  connecting: { label: "Connecting", cls: "bg-amber-400 shadow-amber-400 animate-pulse" },
  reconnecting: { label: "Reconnecting", cls: "bg-amber-400 shadow-amber-400 animate-pulse" },
  closed: { label: "Offline", cls: "bg-red-500 shadow-red-500" },
  idle: { label: "Offline", cls: "bg-ink-500" },
};

export function TopBar({ code, connection, children }: { code: string; connection: ConnectionStatus | "idle"; children?: ReactNode }) {
  const st = STATUS[connection] ?? STATUS.idle!;
  return (
    <header className="flex flex-wrap items-center gap-x-4 gap-y-2 px-3 py-2 sm:px-4">
      <Link to="/" aria-label="Main menu">
        <Logo size="sm" />
      </Link>
      <button
        onClick={() => copyInvite(code)}
        className="group flex items-center gap-2 rounded-md bg-ink-800/80 px-2.5 py-1 ring-1 ring-white/10 hover:ring-gold-500/50"
        title="Copy invitation link"
      >
        <span className="text-[10px] tracking-[0.2em] text-ink-400 uppercase">Room</span>
        <span className="font-mono text-sm font-bold tracking-[0.15em] text-gold-300" data-testid="room-code">
          {code}
        </span>
        <svg viewBox="0 0 20 20" className="h-3.5 w-3.5 text-ink-400 group-hover:text-gold-300" fill="currentColor" aria-hidden>
          <path d="M7 3a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h6a2 2 0 0 0 2-2V5a2 2 0 0 0-2-2H7zm-4 4a1 1 0 0 1 1 1v8a1 1 0 0 0 1 1h6a1 1 0 1 1 0 2H5a3 3 0 0 1-3-3V8a1 1 0 0 1 1-1z" />
        </svg>
      </button>
      <div className="ml-auto flex items-center gap-3">
        {children}
        <span className="flex items-center gap-1.5 text-xs text-ink-300" data-testid="connection-status">
          <span className={`h-2 w-2 rounded-full shadow-[0_0_6px] ${st.cls}`} />
          {st.label}
        </span>
      </div>
    </header>
  );
}
