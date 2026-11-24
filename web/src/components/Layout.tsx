import type { ReactNode } from "react";
import { NavLink, Link } from "react-router-dom";
import type { Session } from "../api/types";

const NAV = [
  { to: "dashboard", label: "Dashboard" },
  { to: "review", label: "Review" },
  { to: "transactions", label: "Transactions" },
];

const CONNECTIONS_NAV = { to: "connections", label: "Connections" };
const IMPORTS_NAV = { to: "imports", label: "Imports" };

interface LayoutProps {
  children: ReactNode;
  session: Session;
  userId: number;
  onUserChange: (userId: number) => void;
}

export function Layout({
  children,
  session,
  userId,
  onUserChange,
}: LayoutProps) {
  return (
    <>
      <a className="skip-link" href="#main">
        Skip to content
      </a>
      <header className="site-header">
        <div className="shell header-inner">
          <Link to={`/u/${userId}/transactions`} className="brand">
            Budget
          </Link>
          <nav className="site-nav" aria-label="Main">
            {[
              ...NAV,
              session.connections_enabled ? CONNECTIONS_NAV : IMPORTS_NAV,
            ].map((item) => (
              <NavLink
                key={item.to}
                to={`/u/${userId}/${item.to}`}
                className={({ isActive }) => (isActive ? "is-active" : "")}
              >
                {item.label}
              </NavLink>
            ))}
          </nav>
          <label className="user-picker">
            <span className="field-label">User</span>
            <select
              className="select select-compact"
              value={String(userId)}
              onChange={(event) => onUserChange(Number(event.target.value))}
              aria-label="Viewing user"
            >
              {session.users.map((user) => (
                <option key={user.id} value={user.id}>
                  {user.name}
                </option>
              ))}
            </select>
          </label>
        </div>
      </header>
      <main id="main" className="shell main">
        {children}
      </main>
      <footer className="shell site-footer">
        <span>Budget · {session.user.name}</span>
        <span>
          {userId === session.user.id
            ? "Your data"
            : `Viewing ${userName(session, userId)}`}
        </span>
      </footer>
    </>
  );
}

function userName(session: Session, userId: number): string {
  const user = session.users.find((item) => item.id === userId);
  return user ? user.name : "Unknown user";
}
