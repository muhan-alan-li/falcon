import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { FilterPanel } from "./FilterPanel";
import { DEFAULT_FILTERS } from "../lib/filters";

afterEach(() => {
  cleanup();
});

describe("FilterPanel", () => {
  it("applies the unlabeled filter from the main row", () => {
    const onApply = vi.fn();
    render(
      <FilterPanel
        filters={DEFAULT_FILTERS}
        accounts={[]}
        labels={[]}
        onApply={onApply}
        onClear={vi.fn()}
      />,
    );

    fireEvent.click(screen.getByRole("checkbox", { name: "Unlabeled only" }));
    fireEvent.click(screen.getByRole("button", { name: "Apply" }));

    expect(onApply).toHaveBeenCalledWith(
      expect.objectContaining({ unlabeled: true }),
    );
  });
});
