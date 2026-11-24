import { useState } from "react";

import { formatMinor } from "../lib/money";

const UNLABELED_COLOR = "var(--chart-unlabeled)";

export interface ChartDatum {
  key: string;
  labelId: number | null;
  name: string;
  amountMinor: number;
  overBudget: boolean;
  budgetNote: string | null;
  changeNote: string | null;
  changeTone: string;
}

interface PieSlice extends ChartDatum {
  value: number;
  offset: number;
  color: string;
}

export function categoryKey(category: { label_id: number | null }): string {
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

function pieSlices(data: ChartDatum[]): PieSlice[] {
  const positive = data.filter((item) => item.amountMinor > 0);
  const total = positive.reduce((sum, item) => sum + item.amountMinor, 0);
  if (total <= 0) {
    return [];
  }
  let offset = 0;
  const slices: PieSlice[] = [];
  positive.forEach((item, index) => {
    const value = item.amountMinor / total;
    slices.push({
      ...item,
      value,
      offset,
      color: sliceColor(index, positive.length, item.labelId),
    });
    offset += value;
  });
  return slices;
}

interface PieChartProps {
  data: ChartDatum[];
  selectedKey: string | null;
  onSelect: (key: string) => void;
  centerValue: number;
  centerNote: string;
  centerOverBudget?: boolean;
  ariaLabel: string;
}

export function PieChart({
  data,
  selectedKey,
  onSelect,
  centerValue,
  centerNote,
  centerOverBudget = false,
  ariaLabel,
}: PieChartProps) {
  const [hovered, setHovered] = useState<string | null>(null);
  const slices = pieSlices(data);
  const radius = 16;
  const circumference = 2 * Math.PI * radius;

  return (
    <div className="pie-wrap">
      <svg
        viewBox="-1 -1 42 42"
        className="pie-chart"
        role="group"
        aria-label={ariaLabel}
      >
        <circle cx="20" cy="20" r={radius} fill="var(--surface-2)" />
        {slices.map((slice) => {
          const key = slice.key;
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
              aria-label={`${slice.name}: ${formatMinor(slice.amountMinor)}. Show breakdown.`}
              aria-pressed={selectedKey === key}
              onMouseEnter={() => setHovered(key)}
              onMouseLeave={() => setHovered(null)}
              onFocus={() => setHovered(key)}
              onBlur={() => setHovered(null)}
              onClick={() => onSelect(key)}
              onKeyDown={(event) => {
                if (event.key === "Enter" || event.key === " ") {
                  event.preventDefault();
                  onSelect(key);
                }
              }}
            >
              <title>{`${slice.name}: ${formatMinor(slice.amountMinor)} (${Math.round(slice.value * 100)}%)`}</title>
            </circle>
          );
        })}
        <text
          x="20"
          y="19"
          textAnchor="middle"
          className={
            centerOverBudget ? "pie-center-value is-over" : "pie-center-value"
          }
        >
          {formatMinor(centerValue)}
        </text>
        <text x="20" y="23.4" textAnchor="middle" className="pie-center-note">
          {centerNote}
        </text>
      </svg>
      <ul className="pie-legend">
        {data.map((item, index) => {
          const key = item.key;
          const active = hovered === key || selectedKey === key;
          const dimmed =
            (hovered !== null && hovered !== key) ||
            (selectedKey !== null && selectedKey !== key && hovered === null);
          const slice = slices.find((candidate) => candidate.key === key);
          const swatch =
            slice?.color ??
            sliceColor(index, Math.max(data.length, 1), item.labelId);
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
                onClick={() => onSelect(key)}
              >
                <span
                  className="pie-swatch"
                  style={{ background: swatch }}
                  aria-hidden="true"
                />
                <span className="pie-label">{item.name}</span>
                <span
                  className={
                    item.overBudget ? "pie-amount is-over" : "pie-amount"
                  }
                >
                  {formatMinor(item.amountMinor)}
                </span>
                <span className="pie-meta">
                  {item.budgetNote ? (
                    <span className={item.overBudget ? "is-over" : undefined}>
                      {item.budgetNote}
                    </span>
                  ) : null}
                  {item.changeNote ? (
                    <span className={item.changeTone || undefined}>
                      {item.changeNote}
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
