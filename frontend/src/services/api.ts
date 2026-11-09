import type { PublicRoom, Room, SessionResponse, Visibility, WorldMap } from "../types";

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
  ) {
    super(message);
  }
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  let res: Response;
  try {
    res = await fetch(path, {
      method,
      credentials: "same-origin",
      headers: body === undefined ? undefined : { "Content-Type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new ApiError(0, "network", "Cannot reach the server. Check your connection.");
  }
  const data: unknown = await res.json().catch(() => null);
  if (!res.ok) {
    const err = (data as { error?: { code?: string; message?: string } } | null)?.error;
    throw new ApiError(res.status, err?.code ?? "http_error", err?.message ?? `Request failed (${res.status})`);
  }
  return data as T;
}

export const api = {
  getSession: () => request<SessionResponse>("GET", "/api/guest/session"),
  createSession: (name: string) => request<SessionResponse>("POST", "/api/guest/session", { name }),
  rename: (name: string) => request<SessionResponse>("PATCH", "/api/guest/session", { name }),

  createRoom: (opts: { visibility: Visibility; max_players?: number }) => request<Room>("POST", "/api/rooms", opts),
  listRooms: () => request<{ rooms: PublicRoom[] }>("GET", "/api/rooms"),
  getRoom: (code: string) => request<Room>("GET", `/api/rooms/${encodeURIComponent(code)}`),
  joinRoom: (code: string) => request<Room>("POST", `/api/rooms/${encodeURIComponent(code)}/join`),
  leaveRoom: (code: string) => request<{ left: boolean }>("POST", `/api/rooms/${encodeURIComponent(code)}/leave`),

  getMap: () => request<WorldMap>("GET", "/api/map"),
};
