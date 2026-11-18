import {
  Link,
  Navigate,
  Outlet,
  useLocation,
  useNavigate,
} from "react-router-dom";
import { api } from "../api/client";
import { useQuery } from "../hooks/useQuery";
import { SessionProvider } from "../hooks/useSession";
import { useUserId } from "../hooks/useUserId";
import { Layout } from "./Layout";
import { Notice } from "./Notice";

// UserLayout loads the signed-in user and checks the viewed user.
// It renders the page header with the user switcher.
export function UserLayout() {
  const userId = useUserId();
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
  const active = data.users.find((user) => user.id === userId);
  if (!active) {
    return <Navigate to={`/u/${data.user.id}/dashboard`} replace />;
  }

  function changeUser(nextId: number) {
    const rest = location.pathname.replace(/^\/u\/\d+/, "") || "/dashboard";
    navigate(`/u/${nextId}${rest}${location.search}`);
  }

  return (
    <Layout session={data} userId={userId} onUserChange={changeUser}>
      <SessionProvider session={data}>
        <Outlet key={userId} />
      </SessionProvider>
    </Layout>
  );
}

// LegacyRedirect sends an old path to the current user.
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
  const rest = legacyPath(location.pathname);
  return (
    <Navigate
      to={`/u/${session.data.user.id}${rest}${location.search}`}
      replace
    />
  );
}

function legacyPath(pathname: string): string {
  const scoped = pathname.match(/^\/s\/\d+(\/.*)?$/);
  if (scoped) {
    return scoped[1] || "/dashboard";
  }
  switch (pathname) {
    case "/":
    case "/reports":
      return "/dashboard";
    case "/labels":
    case "/budgets":
    case "/accounts":
    case "/setup":
      return "/review";
    case "/imports":
      return "/transactions";
    default:
      return pathname;
  }
}
