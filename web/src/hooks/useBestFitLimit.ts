import { useEffect, useState, type RefObject } from "react";
import {
  DEFAULT_FIT_LIMIT,
  MAX_FIT_LIMIT,
  MIN_FIT_LIMIT,
} from "../lib/filters";

function computeFitLimit(
  wrap: RefObject<HTMLElement | null>,
  table: RefObject<HTMLElement | null>,
  pager: RefObject<HTMLElement | null>,
): number {
  const wrapElement = wrap.current;
  if (!wrapElement) {
    return DEFAULT_FIT_LIMIT;
  }
  const tableElement = table.current;
  const header = tableElement?.querySelector("thead");
  const row = tableElement?.querySelector("tbody tr");
  const headerHeight = header?.getBoundingClientRect().height ?? 40;
  const rowHeight = row?.getBoundingClientRect().height ?? 44;
  const pagerHeight = pager.current?.getBoundingClientRect().height ?? 56;
  const top = wrapElement.getBoundingClientRect().top;
  const available = window.innerHeight - top - pagerHeight - 24;
  let rows = Math.floor((available - headerHeight) / rowHeight);
  if (!Number.isFinite(rows)) {
    rows = DEFAULT_FIT_LIMIT;
  }
  return Math.min(MAX_FIT_LIMIT, Math.max(MIN_FIT_LIMIT, rows));
}

export function useBestFitLimit(
  wrap: RefObject<HTMLElement | null>,
  table: RefObject<HTMLElement | null>,
  pager: RefObject<HTMLElement | null>,
  enabled: boolean,
  version: number,
): number {
  const [limit, setLimit] = useState(DEFAULT_FIT_LIMIT);

  useEffect(() => {
    if (!enabled) {
      return;
    }
    let timer = 0;
    const recompute = () => {
      const next = computeFitLimit(wrap, table, pager);
      setLimit((current) => (current === next ? current : next));
    };
    const schedule = () => {
      window.clearTimeout(timer);
      timer = window.setTimeout(recompute, 150);
    };
    schedule();
    window.addEventListener("resize", schedule);
    let observer: ResizeObserver | null = null;
    if (typeof ResizeObserver !== "undefined" && wrap.current) {
      observer = new ResizeObserver(schedule);
      observer.observe(wrap.current);
    }
    return () => {
      window.clearTimeout(timer);
      window.removeEventListener("resize", schedule);
      observer?.disconnect();
    };
  }, [enabled, version, wrap, table, pager]);

  return limit;
}
