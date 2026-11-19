import { useState } from "react";

import type { CategorySpend } from "../api/types";
import { formatMinor } from "../lib/money";

const UNLABELED_COLOR = "var(--chart-unlabeled)";

interface PieSlice extends CategorySpend {
  value: number;
  offset: number;
  color: string;
}

export function categoryKey(category: Pick<CategorySpend, "label_id">): string {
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

export function PieChart({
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
