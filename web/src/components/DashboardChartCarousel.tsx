import { useEffect, useState } from "react";

import type {
  CategoryIncome,
  CategorySpend,
  LabelKind,
  Transaction,
} from "../api/types";
import { formatMinor } from "../lib/money";
import { CategoryBreakdown, type BreakdownCategory } from "./CategoryBreakdown";
import { PieChart, categoryKey, type ChartDatum } from "./PieChart";

interface DashboardChartCarouselProps {
  categories: CategorySpend[];
  incomeCategories: CategoryIncome[];
  previousSpend: Map<number | null, number> | null;
  previousIncome: Map<number | null, number> | null;
  previousMonthName: string;
  budgetCount: number;
  budgetedSpendMinor: number;
  totalBudgetMinor: number;
  month: string;
  userId: number;
  accountId?: number;
  onOpenTransaction: (transaction: Transaction) => void;
}

interface ChartPage {
  direction: LabelKind;
  title: string;
  emptyTitle: string;
  emptyText: string;
  data: ChartDatum[];
  breakdown: Map<string, BreakdownCategory>;
  centerValue: number;
  centerNote: string;
  centerOverBudget: boolean;
  ariaLabel: string;
}

function budgetNote(category: CategorySpend): string | null {
  const budget = category.monthly_budget_minor;
  if (budget === null) {
    return null;
  }
  if (category.over_budget) {
    return `${formatMinor(budget)} budget · ${formatMinor(category.over_budget_by_minor)} over`;
  }
  return `${formatMinor(budget)} budget · ${formatMinor(category.remaining_minor ?? 0)} left`;
}

function changeNote(
  labelId: number | null,
  amount: number,
  previous: Map<number | null, number> | null,
  previousMonthName: string,
): { text: string; tone: string } | null {
  if (!previous || previousMonthName === "") {
    return null;
  }
  const before = previous.get(labelId);
  if (before === undefined) {
    return null;
  }
  if (before <= 0) {
    return amount > 0
      ? { text: `new vs ${previousMonthName}`, tone: "is-up" }
      : null;
  }
  const change = amount - before;
  if (change === 0) {
    return { text: `no change vs ${previousMonthName}`, tone: "" };
  }
  return {
    text: `${change > 0 ? "+" : ""}${formatMinor(change)} vs ${previousMonthName}`,
    tone: change > 0 ? "is-up" : "is-down",
  };
}

export function DashboardChartCarousel({
  categories,
  incomeCategories,
  previousSpend,
  previousIncome,
  previousMonthName,
  budgetCount,
  budgetedSpendMinor,
  totalBudgetMinor,
  month,
  userId,
  accountId,
  onOpenTransaction,
}: DashboardChartCarouselProps) {
  const [page, setPage] = useState<LabelKind>("out");
  const [selectedOut, setSelectedOut] = useState<string | null>(null);
  const [selectedIn, setSelectedIn] = useState<string | null>(null);

  useEffect(() => {
    setSelectedOut(null);
    setSelectedIn(null);
  }, [month, accountId, userId]);

  const spendData: ChartDatum[] = categories.map((category) => {
    const change = changeNote(
      category.label_id,
      category.spend_minor,
      previousSpend,
      previousMonthName,
    );
    return {
      key: categoryKey(category),
      labelId: category.label_id,
      name: category.label_name,
      amountMinor: category.spend_minor,
      overBudget: category.over_budget,
      budgetNote: budgetNote(category),
      changeNote: change?.text ?? null,
      changeTone: change?.tone ?? "",
    };
  });
  const incomeData: ChartDatum[] = incomeCategories.map((category) => {
    const change = changeNote(
      category.label_id,
      category.income_minor,
      previousIncome,
      previousMonthName,
    );
    return {
      key: categoryKey(category),
      labelId: category.label_id,
      name: category.label_name,
      amountMinor: category.income_minor,
      overBudget: false,
      budgetNote: null,
      changeNote: change?.text ?? null,
      changeTone: change?.tone ?? "",
    };
  });

  const spendBreakdown = new Map<string, BreakdownCategory>(
    categories.map((category) => [
      categoryKey(category),
      {
        labelId: category.label_id,
        name: category.label_name,
        amountMinor: category.spend_minor,
        transactionCount: category.transaction_count,
      },
    ]),
  );
  const incomeBreakdown = new Map<string, BreakdownCategory>(
    incomeCategories.map((category) => [
      categoryKey(category),
      {
        labelId: category.label_id,
        name: category.label_name,
        amountMinor: category.income_minor,
        transactionCount: category.transaction_count,
      },
    ]),
  );

  const totalSpend = categories.reduce(
    (sum, category) => sum + Math.max(0, category.spend_minor),
    0,
  );
  const totalIncome = incomeCategories.reduce(
    (sum, category) => sum + Math.max(0, category.income_minor),
    0,
  );
  const budgetPct =
    totalBudgetMinor > 0
      ? Math.round((budgetedSpendMinor / totalBudgetMinor) * 100)
      : 0;

  const pages: Record<LabelKind, ChartPage> = {
    out: {
      direction: "out",
      title: "Net spend by label",
      emptyTitle: "No spending",
      emptyText: "No money out in this month.",
      data: spendData,
      breakdown: spendBreakdown,
      centerValue: budgetCount > 0 ? budgetedSpendMinor : totalSpend,
      centerNote:
        budgetCount > 0
          ? `of ${formatMinor(totalBudgetMinor)} · ${budgetPct}%`
          : "total spend",
      centerOverBudget: budgetedSpendMinor > totalBudgetMinor,
      ariaLabel: "Net spend by label",
    },
    in: {
      direction: "in",
      title: "Money in by label",
      emptyTitle: "No money in",
      emptyText: "No money in this month.",
      data: incomeData,
      breakdown: incomeBreakdown,
      centerValue: totalIncome,
      centerNote: "money in",
      centerOverBudget: false,
      ariaLabel: "Money in by label",
    },
  };
  const current = pages[page];
  const selectedKey = page === "out" ? selectedOut : selectedIn;
  const selected =
    selectedKey === null ? null : (current.breakdown.get(selectedKey) ?? null);

  function toggleSelected(key: string) {
    const update = page === "out" ? setSelectedOut : setSelectedIn;
    update((currentKey) => (currentKey === key ? null : key));
  }

  return (
    <div className="dashboard-chart-carousel">
      <div className="chart-carousel-head">
        <div
          className="chart-carousel-tabs"
          role="tablist"
          aria-label="Money direction"
        >
          <button
            type="button"
            role="tab"
            aria-selected={page === "out"}
            className={
              page === "out" ? "carousel-tab is-active" : "carousel-tab"
            }
            onClick={() => setPage("out")}
          >
            Money out
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={page === "in"}
            className={
              page === "in" ? "carousel-tab is-active" : "carousel-tab"
            }
            onClick={() => setPage("in")}
          >
            Money in
          </button>
        </div>
        <div className="chart-carousel-nav">
          <button
            type="button"
            className="carousel-arrow"
            aria-label="Previous page"
            disabled={page === "out"}
            onClick={() => setPage("out")}
          >
            ←
          </button>
          <button
            type="button"
            className="carousel-arrow"
            aria-label="Next page"
            disabled={page === "in"}
            onClick={() => setPage("in")}
          >
            →
          </button>
        </div>
      </div>

      <div
        className="chart-carousel-body"
        role="tabpanel"
        aria-label={current.title}
      >
        <h3 className="chart-carousel-title">{current.title}</h3>
        {current.data.length > 0 ? (
          <>
            <PieChart
              data={current.data}
              selectedKey={selectedKey}
              onSelect={toggleSelected}
              centerValue={current.centerValue}
              centerNote={current.centerNote}
              centerOverBudget={current.centerOverBudget}
              ariaLabel={current.ariaLabel}
            />
            {selected ? (
              <CategoryBreakdown
                category={selected}
                direction={current.direction}
                month={month}
                userId={userId}
                accountId={accountId}
                onOpen={onOpenTransaction}
                onClose={() =>
                  (page === "out" ? setSelectedOut : setSelectedIn)(null)
                }
              />
            ) : null}
          </>
        ) : (
          <div className="empty">
            <div className="empty-title">{current.emptyTitle}</div>
            {current.emptyText}
          </div>
        )}
      </div>
    </div>
  );
}
