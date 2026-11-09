import { BrowserRouter, Link, Route, Routes } from "react-router-dom";
import { HomePage } from "../pages/HomePage";
import { RoomPage } from "../pages/RoomPage";
import { Button, FullScreenMessage, Toasts } from "../components/common/ui";

export function App() {
  return (
    <BrowserRouter>
      <Routes>
        <Route path="/" element={<HomePage />} />
        <Route path="/room/:code" element={<RoomPage />} />
        <Route
          path="*"
          element={
            <FullScreenMessage title="Uncharted waters">
              <p className="text-ink-300">This page is not on any map.</p>
              <Link to="/">
                <Button variant="gold">Return home</Button>
              </Link>
            </FullScreenMessage>
          }
        />
      </Routes>
      <Toasts />
    </BrowserRouter>
  );
}
