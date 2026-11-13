import type { ReactNode } from "react";
import { NavLink, Link } from "react-router-dom";

const NAV = [
  { to: "/dashboard", label: "Dashboard" },
  { to: "/transactions", label: "Transactions" },
  { to: "/setup", label: "Setup" },
  { to: "/imports", label: "Imports" },
];

export function Layout({ children }: { children: ReactNode }) {
  return (
    <>
      <a className="skip-link" href="#main">
        Skip to content
      </a>
      <header className="site-header">
        <div className="shell header-inner">
          <Link to="/transactions" className="brand">
            Budget
          </Link>
          <nav className="site-nav" aria-label="Main">
            {NAV.map((item) => (
              <NavLink
                key={item.to}
                to={item.to}
                className={({ isActive }) => (isActive ? "is-active" : "")}
              >
                {item.label}
              </NavLink>
            ))}
          </nav>
        </div>
      </header>
      <main id="main" className="shell main">
        {children}
      </main>
      <footer className="shell site-footer">
        <span>Budget · local data</span>
        <span>SQLite · no network calls</span>
      </footer>
    </>
  );
}
