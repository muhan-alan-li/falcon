import { useEffect, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";

import { api } from "../api/client";
import { Meter } from "../components/Meter";
import { Notice } from "../components/Notice";
import { PageHead } from "../components/PageHead";
import { useDocumentTitle } from "../hooks/useDocumentTitle";
import { useQuery } from "../hooks/useQuery";
import { formatMinor } from "../lib/money";
import { currentMonth, formatMonthLabel } from "../lib/period";

const MONTH_PATTERN = /^\d{4}-(0[1-9]|1[0-2])$/;
const ACCOUNT_PATTERN = /^[1-9]\d*$/;

const PIE_COLORS = [
  "var(--accent)",
  "var(--ink)",
  "var(--muted)",
  "#b45309",
  "#0f766e",
  "#7c3aed",
  "#be123c",
  "#2563eb",
];

function pieSlices(
  categories: Array<{ label_name: string; spend_minor: number; share_pct: number }>,
) {
  const total = categories.reduce((sum, c) => sum + Math.max(0, c.spend_minor), 0);
  if (total <= 0) return [];
  let offset = 0;
  return categories
    .filter((c) => c.spend_minor > 0)
    .map((c, i) => {
      const value = c.spend_minor / total;
      const slice = { ...c, value, offset, color: PIE_COLORS[i % PIE_COLORS.length] };
      offset += value;
      return slice;
    });
}

function PieChart({
  categories,
}: {
  categories: Array<{ label_name: string; spend_minor: number; share_pct: number }>;
}) {
  const [selected, setSelected] = useState<string | null>(null);
  const slices = pieSlices(categories);
  const radius = 16;
  const circumference = 2 * Math.PI * radius;

  function toggle(name: string) {
    setSelected((current) => (current === name ? null : name));
  }

  return (
    <div className="pie-wrap">
      <svg
        viewBox="0 0 40 40"
        className="pie-chart"
        role="img"
        aria-label="Net spend by label"
      >
        <circle cx="20" cy="20" r={radius} fill="var(--surface-2)" />
        {slices.map((slice) => {
          const active = selected === slice.label_name;
          const dimmed = selected !== null && !active;
          return (
            <circle
              key={slice.label_name}
              cx="20"
              cy="20"
              r={radius}
              fill="transparent"
              stroke={slice.color}
              strokeWidth={active ? "9" : "8"}
              strokeDasharray={`${slice.value * circumference} ${circumference}`}
              strokeDashoffset={-slice.offset * circumference}
              transform="rotate(-90 20 20)"
              className={dimmed ? "pie-slice is-dimmed" : "pie-slice"}
              onClick={() => toggle(slice.label_name)}
            >
              <title>
                {slice.label_name}: {formatMinor(slice.spend_minor)} ({Math.round(slice.value * 100)}%)
              </title>
            </circle>
          );
        })}
      </svg>
      <ul className="pie-legend">
        {categories.map((category, i) => {
          const color = PIE_COLORS[i % PIE_COLORS.length];
          const active = selected === category.label_name;
          const dimmed = selected !== null && !active;
          return (
            <li key={category.label_name}>
              <button
                type="button"
                className={
                  dimmed
                    ? "pie-legend-item is-dimmed"
                    : active
                      ? "pie-legend-item is-active"
                      : "pie-legend-item"
                }
                onClick={() => toggle(category.label_name)}
              >
                <span
                  className="pie-swatch"
                  style={{ background: color }}
                  aria-hidden="true"
                />
                <span className="pie-label">{category.label_name}</span>
                <span className="pie-amount">{formatMinor(category.spend_minor)}</span>
              </button>
            </li>
          );
        })}
      </ul>
    </div>
  );
}

export function DashboardPage() {
  useDocumentTitle("Dashboard");

  const [searchParams, setSearchParams] = useSearchParams();
  const monthParam = searchParams.get("month");
  const accountParam = searchParams.get("account_id");

  const month = monthParam && MONTH_PATTERN.test(monthParam) ? monthParam : "";
  const accountId =
    accountParam && ACCOUNT_PATTERN.test(accountParam)
      ? Number(accountParam)
      : undefined;

  const accounts = useQuery((signal) => api.listAccounts(signal), []);
  const { data, error, loading } = useQuery(
    (signal) => api.dashboard(month || undefined, accountId, signal),
    [month, accountId],
  );

  const shownMonth = month || data?.month || currentMonth();

  useEffect(() => {
    const next = new URLSearchParams(searchParams);
    let changed = false;

    if (monthParam && !MONTH_PATTERN.test(monthParam)) {
      next.delete("month");
      changed = true;
    }
    if (accountParam && !ACCOUNT_PATTERN.test(accountParam)) {
      next.delete("account_id");
      changed = true;
    }
    if (!monthParam && data?.month) {
      next.set("month", data.month);
      changed = true;
    }

    if (changed) {
      setSearchParams(next, { replace: true });
    }
  }, [accountParam, data?.month, monthParam, searchParams, setSearchParams]);

  function updateMonth(value: string) {
    const next = new URLSearchParams(searchParams);
    if (value === "") {
      next.delete("month");
    } else {
      next.set("month", value);
    }
    setSearchParams(next, { replace: true });
  }

  function updateAccount(value: string) {
    const next = new URLSearchParams(searchParams);
    if (value === "") {
      next.delete("account_id");
    } else {
      next.set("account_id", value);
    }
    setSearchParams(next, { replace: true });
  }

  if (loading && !data) {
    return <p className="muted">Loading dashboard…</p>;
  }

  const d = data;

  return (
    <>
      <PageHead
        dashboard
        title="Overview"
        actions={
          <>
            <Link to="/setup" className="btn btn-secondary">
              Edit setup
            </Link>
            <Link to="/transactions" className="btn btn-primary">
              Review transactions
            </Link>
          </>
        }
      />

      {error ? <Notice>{error}</Notice> : null}
      {accounts.error ? <Notice>{accounts.error}</Notice> : null}

      <div className="dashboard-frame">
        <div className="period-bar">
          <div>
            <p className="period-range">{formatMonthLabel(shownMonth)}</p>
            <p className="muted">
              {d ? `${d.days} days · ${d.transaction_count} transactions` : "…"}
            </p>
          </div>
          <div className="period-form">
            <label className="field">
              <span className="field-label">Month</span>
              <input
                type="month"
                className="input"
                value={shownMonth}
                onChange={(event) => updateMonth(event.target.value)}
              />
            </label>
            <label className="field">
              <span className="field-label">Account</span>
              <select
                className="select"
                value={accountId === undefined ? "" : String(accountId)}
                onChange={(event) => updateAccount(event.target.value)}
              >
                <option value="">All accounts</option>
                {(accounts.data ?? []).map((account) => (
                  <option key={account.id} value={account.id}>
                    {account.name}
                  </option>
                ))}
              </select>
            </label>
          </div>
        </div>

        {d ? (
          <>
            <div className="stat-grid">
              <article className="stat">
                <p className="eyebrow">Money in</p>
                <p className="stat-value">{formatMinor(d.money_in)}</p>
              </article>
              <article className="stat">
                <p className="eyebrow">Money out</p>
                <p className="stat-value">{formatMinor(d.money_out)}</p>
              </article>
              <article className="stat">
                <p className="eyebrow">Net</p>
                <p className={d.net < 0 ? "stat-value is-negative" : "stat-value"}>
                  {formatMinor(d.net)}
                </p>
              </article>
              <article className="stat">
                <p className="eyebrow">Daily average</p>
                <p className="stat-value">{formatMinor(d.average_daily)}</p>
              </article>
            </div>

            <div className="dashboard-grid">
              <section className="dashboard-section dashboard-main">
                <div className="panel-head">
                  <h2 className="section-title">Net spend by label</h2>
                </div>
                {d.categories.length > 0 ? (
                  <PieChart categories={d.categories} />
                ) : (
                  <div className="empty">
                    <div className="empty-title">No transactions</div>
                    No transactions in this month.
                  </div>
                )}
              </section>

              <aside className="dashboard-side">
                <section className="dashboard-section">
                  <div className="panel-head">
                    <h2 className="section-title">Budget status</h2>
                    {accountId === undefined ? (
                      <Link to="/setup" className="link-small">
                        Edit
                      </Link>
                    ) : null}
                  </div>
                  {accountId !== undefined ? (
                    <p className="muted">
                      Budget status uses all accounts. Select all accounts to
                      compare budgets.
                    </p>
                  ) : d.budget_count > 0 ? (
                    <>
                      <div className="budget-total">
                        <span className="muted">Monthly budget</span>
                        <strong>{formatMinor(d.total_budget_minor)}</strong>
                      </div>
                      <Meter
                        percent={d.budget_pct}
                        label={`Budget used: ${d.budget_pct} percent`}
                        over={d.over_budget_count > 0}
                      />
                      <p className="muted">
                        {formatMinor(d.budgeted_spend_minor)} /{" "}
                        {formatMinor(d.total_budget_minor)}
                      </p>
                      {d.over_budget_count > 0 ? (
                        <p className="budget-alert">
                          {d.over_budget_count} over ·{" "}
                          {formatMinor(d.over_budget_minor)}
                        </p>
                      ) : null}
                    </>
                  ) : (
                    <div className="form-actions">
                      <Link to="/setup" className="btn btn-secondary btn-sm">
                        Set budgets
                      </Link>
                    </div>
                  )}
                </section>

                <section className="dashboard-section">
                  <div className="panel-head">
                    <h2 className="section-title">Merchants</h2>
                  </div>
                  {d.merchants.length > 0 ? (
                    <ol className="merchant-list">
                      {d.merchants.map((merchant) => (
                        <li key={merchant.payee} className="merchant">
                          <span className="merchant-name">{merchant.payee}</span>
                          <span className="merchant-amount">
                            {formatMinor(merchant.spend_minor)}
                          </span>
                          <span className="merchant-count">
                            {merchant.transaction_count} charges
                          </span>
                        </li>
                      ))}
                    </ol>
                  ) : (
                    <p className="muted">No charges in this month.</p>
                  )}
                </section>
              </aside>
            </div>
          </>
        ) : null}
      </div>
    </>
  );
}
