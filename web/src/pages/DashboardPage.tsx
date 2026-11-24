import { useEffect, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";

import { ApiError, api } from "../api/client";
import type { Transaction } from "../api/types";
import { DashboardChartCarousel } from "../components/DashboardChartCarousel";
import { Notice } from "../components/Notice";
import { TransactionDetailPane } from "../components/TransactionDetailPane";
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
  previousMonth,
} from "../lib/period";

const MONTH_PATTERN = /^\d{4}-(0[1-9]|1[0-2])$/;
const ACCOUNT_PATTERN = /^[1-9]\d*$/;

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
  const labels = useQuery((signal) => api.listLabels(userId, signal), [userId]);
  const dashboardQuery = useQuery(
    (signal) => api.dashboard(userId, month || undefined, accountId, signal),
    [userId, month, accountId],
  );
  const { data, error, loading } = dashboardQuery;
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
  const [openTransaction, setOpenTransaction] = useState<Transaction | null>(
    null,
  );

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
          incomes: new Map<number | null, number>(),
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
        incomes: new Map<number | null, number>(
          result.income_categories.map((category): [number | null, number] => [
            category.label_id,
            category.income_minor,
          ]),
        ),
      };
    },
    [compareMonth, userId, accountId],
  );
  const previousData = previous.data;
  const previousReady =
    previousData !== null &&
    previousData.hasData &&
    previousData.month === compareMonth;
  const previousSpend = previousReady ? previousData.spends : null;
  const previousIncome = previousReady ? previousData.incomes : null;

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

  const plaidList = plaidItems.data ?? [];
  const importList = imports.data ?? [];
  const showConnectBanner =
    !readOnly &&
    !bannerDismissed &&
    plaidItems.data !== null &&
    imports.data !== null &&
    plaidList.length === 0 &&
    importList.length === 0;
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
      {d && d.needs_review_count > 0 ? (
        <Notice title="Review needed.">
          Needs review: {d.needs_review_count}.{" "}
          <Link to={`/u/${userId}/review`} className="link-small">
            Review transactions
          </Link>
        </Notice>
      ) : null}
      {error ? <Notice>{error}</Notice> : null}
      {accounts.error ? <Notice>{accounts.error}</Notice> : null}
      {imports.error ? <Notice>{imports.error}</Notice> : null}

      <div className="dashboard-frame">
        <div className="period-bar">
          <div>
            <p className="period-range">{formatMonthLabel(shownMonth)}</p>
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
              <DashboardChartCarousel
                categories={d.categories}
                incomeCategories={d.income_categories}
                previousSpend={previousSpend}
                previousIncome={previousIncome}
                previousMonthName={
                  compareMonth === "" ? "" : formatMonthShort(compareMonth)
                }
                budgetCount={d.budget_count}
                budgetedSpendMinor={d.budgeted_spend_minor}
                totalBudgetMinor={d.total_budget_minor}
                month={shownMonth}
                userId={userId}
                accountId={accountId}
                onOpenTransaction={setOpenTransaction}
              />
            </section>
          </>
        ) : null}
      </div>
      {openTransaction ? (
        <TransactionDetailPane
          transaction={openTransaction}
          userId={userId}
          accounts={accounts.data ?? []}
          labels={labels.data ?? []}
          readOnly={readOnly}
          onClose={() => setOpenTransaction(null)}
          onChanged={() => {
            setOpenTransaction(null);
            dashboardQuery.reload();
            accounts.reload();
            labels.reload();
          }}
        />
      ) : null}
    </>
  );
}
