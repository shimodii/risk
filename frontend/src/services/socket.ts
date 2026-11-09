import type { ClientAction, ServerMessage } from "../types";

export type ConnectionStatus = "connecting" | "open" | "reconnecting" | "closed";

export class ActionError extends Error {
  constructor(
    public code: string,
    message: string,
  ) {
    super(message);
  }
}

interface Pending {
  frame: string;
  resolve: () => void;
  reject: (e: ActionError) => void;
}

export interface SocketHandlers {
  onMessage: (msg: ServerMessage) => void;
  onStatus: (status: ConnectionStatus) => void;
  /** Fatal close (room deleted, left, unauthorised): stop reconnecting. */
  onFatal?: (code: string, message: string) => void;
}

const FATAL_CODES = new Set(["room_closed", "left_room"]);

function newRequestId(): string {
  if (typeof crypto !== "undefined" && "randomUUID" in crypto) return crypto.randomUUID();
  return `${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`;
}

/**
 * GameSocket keeps one WebSocket to a room alive, reconnecting with
 * exponential backoff. Requests carry a request_id; requests that were in
 * flight when the connection dropped are re-sent with the same id after
 * reconnecting, and the server's idempotency check guarantees they are
 * applied at most once.
 */
export class GameSocket {
  private ws: WebSocket | null = null;
  private pending = new Map<string, Pending>();
  private attempt = 0;
  private timer: ReturnType<typeof setTimeout> | null = null;
  private stopped = false;

  private url: string;

  constructor(
    room: string,
    private handlers: SocketHandlers,
    url?: string,
  ) {
    this.url = url ?? defaultUrl(room);
  }

  connect(): void {
    this.stopped = false;
    this.open();
  }

  private open(): void {
    this.handlers.onStatus(this.attempt === 0 ? "connecting" : "reconnecting");
    const ws = new WebSocket(this.url);
    this.ws = ws;
    ws.onopen = () => {
      this.attempt = 0;
      this.handlers.onStatus("open");
    };
    ws.onmessage = (ev) => {
      let msg: ServerMessage;
      try {
        msg = JSON.parse(String(ev.data)) as ServerMessage;
      } catch {
        return;
      }
      this.route(msg);
      this.handlers.onMessage(msg);
      if (msg.type === "welcome") this.flushPending();
    };
    ws.onclose = () => {
      if (this.ws !== ws) return;
      this.ws = null;
      if (this.stopped) {
        this.handlers.onStatus("closed");
        return;
      }
      this.scheduleReconnect();
    };
  }

  private route(msg: ServerMessage): void {
    if (msg.type === "ack" && msg.request_id) {
      const p = this.pending.get(msg.request_id);
      if (p) {
        this.pending.delete(msg.request_id);
        p.resolve();
      }
    } else if (msg.type === "error") {
      if (FATAL_CODES.has(msg.payload.code)) {
        this.stopped = true;
        this.handlers.onFatal?.(msg.payload.code, msg.payload.message);
      }
      if (msg.request_id) {
        const p = this.pending.get(msg.request_id);
        if (p) {
          this.pending.delete(msg.request_id);
          p.reject(new ActionError(msg.payload.code, msg.payload.message));
        }
      }
    }
  }

  private flushPending(): void {
    for (const p of this.pending.values()) this.ws?.send(p.frame);
  }

  private scheduleReconnect(): void {
    this.handlers.onStatus("reconnecting");
    const delay = Math.min(10_000, 500 * 2 ** this.attempt) * (0.75 + Math.random() * 0.5);
    this.attempt++;
    this.timer = setTimeout(() => this.open(), delay);
  }

  /** Sends an action and resolves when the server acknowledges it. */
  send(action: ClientAction): Promise<void> {
    const id = newRequestId();
    const frame = JSON.stringify({ v: 1, request_id: id, ...action });
    return new Promise<void>((resolve, reject) => {
      this.pending.set(id, { frame, resolve, reject });
      if (this.ws?.readyState === WebSocket.OPEN) this.ws.send(frame);
      setTimeout(() => {
        if (this.pending.delete(id)) reject(new ActionError("timeout", "The server did not respond. Please try again."));
      }, 15_000);
    });
  }

  close(): void {
    this.stopped = true;
    if (this.timer) clearTimeout(this.timer);
    for (const p of this.pending.values()) p.reject(new ActionError("closed", "Connection closed"));
    this.pending.clear();
    this.ws?.close();
    this.ws = null;
    this.handlers.onStatus("closed");
  }
}

function defaultUrl(room: string): string {
  const proto = location.protocol === "https:" ? "wss:" : "ws:";
  return `${proto}//${location.host}/ws?room=${encodeURIComponent(room)}`;
}
