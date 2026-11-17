import type { ReactNode } from "react";
import { NavLink, Link } from "react-router-dom";
import type { Session } from "../api/types";

const NAV = [
  { to: "dashboard", label: "Dashboard" },
  { to: "transactions", label: "Transactions" },
  { to: "setup", label: "Setup" },
  { to: "imports", label: "Imports" },
];

interface LayoutProps {
  children: ReactNode;
  session: Session;
  spaceId: number;
  onSpaceChange: (spaceId: number) => void;
}

export function Layout({ children, session, spaceId, onSpaceChange }: LayoutProps) {
  return (
    <>
      <a className="skip-link" href="#main">
        Skip to content
      </a>
      <header className="site-header">
        <div className="shell header-inner">
          <Link to={`/s/${spaceId}/transactions`} className="brand">
            Budget
          </Link>
          <nav className="site-nav" aria-label="Main">
            {NAV.map((item) => (
              <NavLink
                key={item.to}
                to={`/s/${spaceId}/${item.to}`}
                className={({ isActive }) => (isActive ? "is-active" : "")}
              >
                {item.label}
              </NavLink>
            ))}
          </nav>
          <label className="space-picker">
            <span className="field-label">Space</span>
            <select
              className="select select-compact"
              value={String(spaceId)}
              onChange={(event) => onSpaceChange(Number(event.target.value))}
              aria-label="Active space"
            >
              {session.spaces.map((space) => (
                <option key={space.id} value={space.id}>
                  {space.name}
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
        <span>
          Budget · {session.user.name} · {spaceName(session, spaceId)}
        </span>
        <span>SQLite · no network calls</span>
      </footer>
    </>
  );
}

function spaceName(session: Session, spaceId: number): string {
  const space = session.spaces.find((item) => item.id === spaceId);
  return space ? space.name : "No space";
}
