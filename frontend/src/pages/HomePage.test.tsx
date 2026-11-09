import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes, useParams } from "react-router-dom";
import { HomePage } from "./HomePage";
import { api, ApiError } from "../services/api";
import { useSession } from "../stores/session";

vi.mock("../services/api", async (orig) => {
  const mod = await orig<typeof import("../services/api")>();
  return {
    ...mod,
    api: {
      getSession: vi.fn(),
      createSession: vi.fn(),
      rename: vi.fn(),
      createRoom: vi.fn(),
      listRooms: vi.fn(),
      getRoom: vi.fn(),
      joinRoom: vi.fn(),
      leaveRoom: vi.fn(),
      getMap: vi.fn(),
    },
  };
});

const mocked = vi.mocked(api);

function RoomStub() {
  const { code } = useParams();
  return <div>room page {code}</div>;
}

function renderHome() {
  render(
    <MemoryRouter initialEntries={["/"]}>
      <Routes>
        <Route path="/" element={<HomePage />} />
        <Route path="/room/:code" element={<RoomStub />} />
      </Routes>
    </MemoryRouter>,
  );
}

describe("HomePage", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    useSession.setState({ player: null, activeRooms: [], status: "unknown" });
    mocked.getSession.mockRejectedValue(new ApiError(401, "unauthorized", "no session"));
    mocked.listRooms.mockResolvedValue({ rooms: [{ code: "PUBL23", host_name: "Cara", player_count: 2, max_players: 4, created_at: "" }] });
    mocked.getMap.mockRejectedValue(new Error("offline"));
    mocked.createSession.mockResolvedValue({ player: { id: "p1", name: "Alice" }, active_rooms: [] });
  });

  it("creates a guest session and a room, then opens it", async () => {
    mocked.createRoom.mockResolvedValue({ code: "NEWR00" } as never);
    renderHome();
    await userEvent.type(screen.getByTestId("name-input"), "Alice");
    await userEvent.click(screen.getByRole("radio", { name: "public" }));
    await userEvent.click(screen.getByTestId("create-game"));
    expect(mocked.createSession).toHaveBeenCalledWith("Alice");
    expect(mocked.createRoom).toHaveBeenCalledWith({ visibility: "public" });
    expect(await screen.findByText("room page NEWR00")).toBeInTheDocument();
  });

  it("requires a name and a valid code before joining", async () => {
    renderHome();
    await userEvent.type(screen.getByTestId("join-code"), "abc");
    await userEvent.click(screen.getByTestId("join-game"));
    expect(screen.getByRole("alert")).toHaveTextContent("Choose a commander name");
    await userEvent.type(screen.getByTestId("name-input"), "Bob");
    await userEvent.click(screen.getByTestId("join-game"));
    expect(screen.getByRole("alert")).toHaveTextContent("six letters");
    await userEvent.type(screen.getByTestId("join-code"), "d23");
    await userEvent.click(screen.getByTestId("join-game"));
    expect(await screen.findByText("room page ABCD23")).toBeInTheDocument();
  });

  it("lists public rooms", async () => {
    renderHome();
    expect(await screen.findByText("PUBL23")).toBeInTheDocument();
    expect(screen.getByText("Cara's room")).toBeInTheDocument();
  });
});
