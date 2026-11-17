import { Link, Navigate, Outlet, useLocation, useNavigate } from "react-router-dom";
import { api } from "../api/client";
import { useQuery } from "../hooks/useQuery";
import { useSpaceId } from "../hooks/useSpaceId";
import { Layout } from "./Layout";
import { Notice } from "./Notice";

// SpaceLayout loads the signed-in user and checks the active space.
// It renders the page header with the space switcher.
export function SpaceLayout() {
  const spaceId = useSpaceId();
  const navigate = useNavigate();
  const location = useLocation();
  const session = useQuery((signal) => api.me(signal), []);

  if (session.error) {
    return (
      <main className="shell main">
        <Notice>{session.error}</Notice>
        <p className="muted">Reload the page to try again.</p>
      </main>
    );
  }
  if (!session.data) {
    return (
      <main className="shell main">
        <p className="muted">Loading…</p>
      </main>
    );
  }

  const data = session.data;
  const active = data.spaces.find((space) => space.id === spaceId);
  if (!active) {
    const first = data.spaces[0];
    if (!first) {
      return (
        <main className="shell main">
          <Notice>Your user has no space.</Notice>
        </main>
      );
    }
    return <Navigate to={`/s/${first.id}/dashboard`} replace />;
  }

  function changeSpace(nextId: number) {
    const rest = location.pathname.replace(/^\/s\/\d+/, "") || "/dashboard";
    navigate(`/s/${nextId}${rest}${location.search}`);
  }

  return (
    <Layout session={data} spaceId={spaceId} onSpaceChange={changeSpace}>
      <Outlet key={spaceId} />
    </Layout>
  );
}

// LegacyRedirect sends an old path to the same page in the first space.
export function LegacyRedirect() {
  const location = useLocation();
  const session = useQuery((signal) => api.me(signal), []);

  if (session.error) {
    return (
      <main className="shell main">
        <Notice>{session.error}</Notice>
        <p className="muted">
          <Link to="/">Try again</Link>
        </p>
      </main>
    );
  }
  if (!session.data) {
    return (
      <main className="shell main">
        <p className="muted">Loading…</p>
      </main>
    );
  }
  const first = session.data.spaces[0];
  if (!first) {
    return (
      <main className="shell main">
        <Notice>Your user has no space.</Notice>
      </main>
    );
  }
  const rest = legacyPath(location.pathname);
  return (
    <Navigate to={`/s/${first.id}${rest}${location.search}`} replace />
  );
}

function legacyPath(pathname: string): string {
  switch (pathname) {
    case "/":
    case "/reports":
      return "/dashboard";
    case "/labels":
    case "/budgets":
    case "/accounts":
      return "/setup";
    default:
      return pathname;
  }
}
