import { useEffect, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";

import { ApiError, api } from "../api/client";
import type { CategorySpend, PlaidItemView, Transaction } from "../api/types";
import { Notice } from "../components/Notice";
import { PageHead } from "../components/PageHead";
import { useDocumentTitle } from "../hooks/useDocumentTitle";
import { useQuery } from "../hooks/useQuery";
import { useSession } from "../hooks/useSession";
import { useUserId } from "../hooks/useUserId";
import { formatMinor } from "../lib/money";
import {
  currentMonth,
  formatMonthLabel,
  formatMonthShort,
  formatTimestamp,
  monthBounds,
  previousMonth,
} from "../lib/period";

const MONTH_PATTERN = /^\d{4}-(0[1-9]|1[0-2])$/;
const ACCOUNT_PATTERN = /^[1-9]\d*$/;
const UNLABELED_COLOR = "var(--chart-unlabeled)";

interface PieSlice extends CategorySpend {
  value: number;
  offset: number;
  color: string;
}

function categoryKey(category: Pick<CategorySpend, "label_id">): string {
  return category.label_id === null ? "unlabeled" : String(category.label_id);
}

function sliceColor(
  index: number,
  total: number,
  labelId: number | null,
): string {
  if (labelId === null) {
    return UNLABELED_COLOR;
  }
  const strong = 86;
  const light = 28;
  const pct =
    total <= 1
      ? strong
      : Math.round(strong - (index / (total - 1)) * (strong - light));
  return `color-mix(in srgb, var(--accent) ${pct}%, white)`;
}

function newestPlaidItem(items: PlaidItemView[]): PlaidItemView | null {
  if (items.length === 0) {
    return null;
  }
  const score = (item: PlaidItemView): string =>
    item.last_checked_at ?? item.last_synced_at ?? "";
  let best = items[0] as PlaidItemView;
  for (const item of items.slice(1)) {
    const a = score(item);
    const b = score(best);
    if (a > b || (b === "" && a !== "")) {
      best = item;
    }
  }
  return best;
}

function pieSlices(categories: CategorySpend[]): PieSlice[] {
  const positive = categories.filter((category) => category.spend_minor > 0);
  const total = positive.reduce(
    (sum, category) => sum + category.spend_minor,
    0,
  );
  if (total <= 0) {
    return [];
  }
  let offset = 0;
  const slices: PieSlice[] = [];
  positive.forEach((category, index) => {
    const value = category.spend_minor / total;
    slices.push({
      ...category,
      value,
      offset,
      color: sliceColor(index, positive.length, category.label_id),
    });
    offset += value;
  });
  return slices;
}

interface PieChartProps {
  categories: CategorySpend[];
  selectedKey: string | null;
  onSelect: (category: CategorySpend) => void;
  previousSpend: Map<number | null, number> | null;
  previousMonthName: string;
  budgetCount: number;
  budgetedSpendMinor: number;
  totalBudgetMinor: number;
}

function PieChart({
  categories,
  selectedKey,
  onSelect,
  previousSpend,
  previousMonthName,
  budgetCount,
  budgetedSpendMinor,
  totalBudgetMinor,
}: PieChartProps) {
  const [hovered, setHovered] = useState<string | null>(null);
  const slices = pieSlices(categories);
  const radius = 16;
  const circumference = 2 * Math.PI * radius;
  const totalSpend = categories.reduce(
    (sum, category) => sum + Math.max(0, category.spend_minor),
    0,
  );
  const overBudget = budgetedSpendMinor > totalBudgetMinor;
  const budgetPct =
    totalBudgetMinor > 0
      ? Math.round((budgetedSpendMinor / totalBudgetMinor) * 100)
      : 0;

  function budgetNote(category: CategorySpend): {
    text: string;
    over: boolean;
  } {
    const budget = category.monthly_budget_minor;
    if (budget === null) {
      return { text: "No budget", over: false };
    }
    if (category.over_budget) {
      return {
        text: `${formatMinor(budget)} budget · ${formatMinor(category.over_budget_by_minor)} over`,
        over: true,
      };
    }
    return {
      text: `${formatMinor(budget)} budget · ${formatMinor(category.remaining_minor ?? 0)} left`,
      over: false,
    };
  }

  function changeNote(
    category: CategorySpend,
  ): { text: string; tone: string } | null {
    if (!previousSpend) {
      return null;
    }
    const previous = previousSpend.get(category.label_id);
    if (previous === undefined) {
      return null;
    }
    if (previous <= 0) {
      return category.spend_minor > 0
        ? { text: `new vs ${previousMonthName}`, tone: "is-up" }
        : null;
    }
    const change = category.spend_minor - previous;
    if (change === 0) {
      return { text: `no change vs ${previousMonthName}`, tone: "" };
    }
    return {
      text: `${change > 0 ? "+" : ""}${formatMinor(change)} vs ${previousMonthName}`,
      tone: change > 0 ? "is-up" : "is-down",
    };
  }

  return (
    <div className="pie-wrap">
      <svg
        viewBox="-1 -1 42 42"
        className="pie-chart"
        role="group"
        aria-label="Net spend by label"
      >
        <circle cx="20" cy="20" r={radius} fill="var(--surface-2)" />
        {slices.map((slice) => {
          const key = categoryKey(slice);
          const active = hovered === key || selectedKey === key;
          const dimmed =
            (hovered !== null && hovered !== key) ||
            (selectedKey !== null && selectedKey !== key && hovered === null);
          return (
            <circle
              key={key}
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
              role="button"
              tabIndex={0}
              aria-label={`${slice.label_name}: ${formatMinor(slice.spend_minor)}. Show breakdown.`}
              aria-pressed={selectedKey === key}
              onMouseEnter={() => setHovered(key)}
              onMouseLeave={() => setHovered(null)}
              onFocus={() => setHovered(key)}
              onBlur={() => setHovered(null)}
              onClick={() => onSelect(slice)}
              onKeyDown={(event) => {
                if (event.key === "Enter" || event.key === " ") {
                  event.preventDefault();
                  onSelect(slice);
                }
              }}
            >
              <title>{`${slice.label_name}: ${formatMinor(slice.spend_minor)} (${Math.round(slice.value * 100)}%)`}</title>
            </circle>
          );
        })}
        {budgetCount > 0 ? (
          <>
            <text
              x="20"
              y="19"
              textAnchor="middle"
              className={
                overBudget ? "pie-center-value is-over" : "pie-center-value"
              }
            >
              {formatMinor(budgetedSpendMinor)}
            </text>
            <text
              x="20"
              y="23.4"
              textAnchor="middle"
              className="pie-center-note"
            >
              of {formatMinor(totalBudgetMinor)} · {budgetPct}%
            </text>
          </>
        ) : (
          <>
            <text
              x="20"
              y="19"
              textAnchor="middle"
              className="pie-center-value"
            >
              {formatMinor(totalSpend)}
            </text>
            <text
              x="20"
              y="23.4"
              textAnchor="middle"
              className="pie-center-note"
            >
              total spend
            </text>
          </>
        )}
      </svg>
      <ul className="pie-legend">
        {categories.map((category, index) => {
          const key = categoryKey(category);
          const active = hovered === key || selectedKey === key;
          const dimmed =
            (hovered !== null && hovered !== key) ||
            (selectedKey !== null && selectedKey !== key && hovered === null);
          const budget = budgetNote(category);
          const change = changeNote(category);
          const slice = slices.find((item) => categoryKey(item) === key);
          const swatch =
            slice?.color ??
            sliceColor(
              index,
              Math.max(categories.length, 1),
              category.label_id,
            );
          return (
            <li key={key}>
              <button
                type="button"
                className={
                  "pie-legend-item" +
                  (dimmed ? " is-dimmed" : "") +
                  (active ? " is-active" : "")
                }
                aria-pressed={selectedKey === key}
                onMouseEnter={() => setHovered(key)}
                onMouseLeave={() => setHovered(null)}
                onFocus={() => setHovered(key)}
                onBlur={() => setHovered(null)}
                onClick={() => onSelect(category)}
              >
                <span
                  className="pie-swatch"
                  style={{ background: swatch }}
                  aria-hidden="true"
                />
                <span className="pie-label">{category.label_name}</span>
                <span
                  className={
                    category.over_budget ? "pie-amount is-over" : "pie-amount"
                  }
                >
                  {formatMinor(category.spend_minor)}
                </span>
                <span className="pie-meta">
                  <span className={budget.over ? "is-over" : undefined}>
                    {budget.text}
                  </span>
                  {change ? (
                    <span className={change.tone || undefined}>
                      {change.text}
                    </span>
                  ) : null}
                </span>
              </button>
            </li>
          );
        })}
      </ul>
    </div>
  );
}

function CategoryBreakdown({
  category,
  month,
  userId,
  accountId,
  onClose,
}: {
  category: CategorySpend;
  month: string;
  userId: number;
  accountId?: number;
  onClose: () => void;
}) {
  const bounds = monthBounds(month);
  const { data, error, loading } = useQuery(
    (signal) =>
      api.listTransactions(
        {
          user_id: userId,
          account_id: accountId,
          label_id: category.label_id ?? undefined,
          unlabeled: category.label_id === null ? true : undefined,
          from: bounds.from || undefined,
          to: bounds.to || undefined,
          excluded: false,
          sort: "date_desc",
          limit: 200,
        },
        signal,
      ),
    [category.label_id, month, userId, accountId],
  );

  const transactions: Transaction[] = data?.transactions ?? [];

  return (
    <section
      className="dashboard-breakdown"
      aria-label={`${category.label_name} breakdown`}
    >
      <div className="dashboard-breakdown-head">
        <div>
          <h3 className="section-title">{category.label_name}</h3>
          <p className="muted">
            {category.transaction_count} transactions ·{" "}
            {formatMinor(category.spend_minor)}
          </p>
        </div>
        <button type="button" className="btn btn-secondary" onClick={onClose}>
          Close
        </button>
      </div>
      {loading ? <p className="muted">Loading transactions…</p> : null}
      {error ? <Notice>{error}</Notice> : null}
      {!loading && !error ? (
        transactions.length > 0 ? (
          <div className="table-wrap">
            <table className="data-table">
              <thead>
                <tr>
                  <th>Date</th>
                  <th>Payee</th>
                  <th>Memo</th>
                  <th className="num">Amount</th>
                </tr>
              </thead>
              <tbody>
                {transactions.map((tx) => (
                  <tr key={tx.id}>
                    <td>{tx.posted_on}</td>
                    <td>{tx.payee || "—"}</td>
                    <td>{tx.memo || "—"}</td>
                    <td
                      className={
                        tx.amount_minor < 0 ? "num is-negative" : "num"
                      }
                    >
                      {formatMinor(tx.amount_minor)}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : (
          <p className="muted">No transactions for this label.</p>
        )
      ) : null}
    </section>
  );
}

export function DashboardPage() {
  useDocumentTitle("Dashboard");

  const userId = useUserId();
  const session = useSession();
  const readOnly = session !== null && session.user.id !== userId;
  const [searchParams, setSearchParams] = useSearchParams();
  const monthParam = searchParams.get("month");
  const accountParam = searchParams.get("account_id");

  const month = monthParam && MONTH_PATTERN.test(monthParam) ? monthParam : "";
  const accountId =
    accountParam && ACCOUNT_PATTERN.test(accountParam)
      ? Number(accountParam)
      : undefined;

  const accounts = useQuery(
    (signal) => api.listAccounts(userId, signal),
    [userId],
  );
  const { data, error, loading } = useQuery(
    (signal) => api.dashboard(userId, month || undefined, accountId, signal),
    [userId, month, accountId],
  );
  const months = useQuery(
    (signal) => api.dashboardMonths(userId, accountId, signal),
    [userId, accountId],
  );
  const plaidItems = useQuery(
    async (signal) => {
      try {
        return await api.listPlaidItems(userId, signal);
      } catch (cause) {
        if (cause instanceof ApiError && cause.code === "plaid_disabled") {
          return null;
        }
        throw cause;
      }
    },
    [userId],
  );
  const imports = useQuery(
    (signal) => api.listImports(userId, signal),
    [userId],
  );
  const [bannerDismissed, setBannerDismissed] = useState(false);

  useEffect(() => {
    const key = `plaid-banner-dismissed:${userId}`;
    setBannerDismissed(window.localStorage.getItem(key) === "1");
  }, [userId]);

  function dismissBanner() {
    const key = `plaid-banner-dismissed:${userId}`;
    window.localStorage.setItem(key, "1");
    setBannerDismissed(true);
  }

  const shownMonth = month || data?.month || currentMonth();
  const monthOptions = Array.from(new Set([shownMonth, ...(months.data ?? [])]))
    .filter((value) => value !== "")
    .sort()
    .reverse();

  const activeMonth = month || data?.month || "";
  const compareMonth = activeMonth === "" ? "" : previousMonth(activeMonth);
  const previous = useQuery(
    async (signal) => {
      if (compareMonth === "") {
        return {
          month: "",
          hasData: false,
          spends: new Map<number | null, number>(),
        };
      }
      const result = await api.dashboard(
        userId,
        compareMonth,
        accountId,
        signal,
      );
      return {
        month: compareMonth,
        hasData: result.transaction_count > 0,
        spends: new Map<number | null, number>(
          result.categories.map((category): [number | null, number] => [
            category.label_id,
            category.spend_minor,
          ]),
        ),
      };
    },
    [compareMonth, userId, accountId],
  );
  const previousSpend =
    previous.data &&
    previous.data.hasData &&
    previous.data.month === compareMonth
      ? previous.data.spends
      : null;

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

  const [selected, setSelected] = useState<CategorySpend | null>(null);

  useEffect(() => {
    setSelected(null);
  }, [shownMonth, accountId, userId]);

  useEffect(() => {
    const list = accounts.data;
    if (!list || accountId === undefined) {
      return;
    }
    if (list.some((account) => account.id === accountId)) {
      return;
    }
    const next = new URLSearchParams(searchParams);
    next.delete("account_id");
    setSearchParams(next, { replace: true });
  }, [accounts.data, accountId, searchParams, setSearchParams]);

  if (loading && !data) {
    return <p className="muted">Loading dashboard…</p>;
  }

  const d = data;

  function toggleSelected(category: CategorySpend): void {
    setSelected((current) =>
      current && categoryKey(current) === categoryKey(category)
        ? null
        : category,
    );
  }

  const plaidList = plaidItems.data ?? [];
  const importList = imports.data ?? [];
  const showConnectBanner =
    !readOnly &&
    !bannerDismissed &&
    plaidItems.data !== null &&
    imports.data !== null &&
    plaidList.length === 0 &&
    importList.length === 0;
  const newestItem = newestPlaidItem(plaidList);

  return (
    <>
      <PageHead
        dashboard
        title="Overview"
        actions={
          <>
            <Link to={`/u/${userId}/review`} className="btn btn-secondary">
              Review
            </Link>
            <Link to={`/u/${userId}/transactions`} className="btn btn-primary">
              All transactions
            </Link>
          </>
        }
      />

      {showConnectBanner ? (
        <Notice kind="ok" title="Connect your bank.">
          You can link a bank account to import transactions.{" "}
          <Link to={`/u/${userId}/onboarding`} className="link-small">
            Connect your bank
          </Link>
          {" · "}
          <button type="button" className="link-small" onClick={dismissBanner}>
            Dismiss
          </button>
        </Notice>
      ) : null}
      {d && d.includes_pending ? (
        <Notice kind="ok" title="Pending.">
          Includes pending transactions.
        </Notice>
      ) : null}
      {d && d.needs_review_count > 0 ? (
        <Notice title="Review needed.">
          Needs review: {d.needs_review_count}.{" "}
          <Link
            to={`/u/${userId}/transactions?needs_review=1`}
            className="link-small"
          >
            Review transactions
          </Link>
        </Notice>
      ) : null}
      {newestItem ? (
        <p className="muted dashboard-sync">
          Last checked by bank:{" "}
          {newestItem.last_checked_at
            ? formatTimestamp(newestItem.last_checked_at)
            : "not yet"}
          {" · "}
          Last imported:{" "}
          {newestItem.last_synced_at
            ? formatTimestamp(newestItem.last_synced_at)
            : "not yet"}
        </p>
      ) : null}

      {error ? <Notice>{error}</Notice> : null}
      {accounts.error ? <Notice>{accounts.error}</Notice> : null}
      {imports.error ? <Notice>{imports.error}</Notice> : null}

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
              <select
                className="select"
                value={shownMonth}
                onChange={(event) => updateMonth(event.target.value)}
              >
                {monthOptions.map((value) => (
                  <option key={value} value={value}>
                    {formatMonthLabel(value)}
                  </option>
                ))}
              </select>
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
                <p
                  className={
                    d.net < 0 ? "stat-value is-negative" : "stat-value"
                  }
                >
                  {formatMinor(d.net)}
                </p>
              </article>
              <article className="stat">
                <p className="eyebrow">Daily average</p>
                <p className="stat-value">{formatMinor(d.average_daily)}</p>
              </article>
            </div>

            <section className="dashboard-section dashboard-main">
              <div className="panel-head">
                <h2 className="section-title">Net spend by label</h2>
              </div>
              {d.categories.length > 0 ? (
                <>
                  <PieChart
                    categories={d.categories}
                    selectedKey={selected ? categoryKey(selected) : null}
                    onSelect={toggleSelected}
                    previousSpend={previousSpend}
                    previousMonthName={
                      compareMonth === "" ? "" : formatMonthShort(compareMonth)
                    }
                    budgetCount={d.budget_count}
                    budgetedSpendMinor={d.budgeted_spend_minor}
                    totalBudgetMinor={d.total_budget_minor}
                  />
                  {selected ? (
                    <CategoryBreakdown
                      category={selected}
                      month={shownMonth}
                      userId={userId}
                      accountId={accountId}
                      onClose={() => setSelected(null)}
                    />
                  ) : null}
                </>
              ) : (
                <div className="empty">
                  <div className="empty-title">No transactions</div>
                  No transactions in this month.
                </div>
              )}
            </section>
          </>
        ) : null}
      </div>
    </>
  );
}
