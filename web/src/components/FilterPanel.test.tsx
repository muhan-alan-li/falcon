import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { FilterPanel } from "./FilterPanel";
import { DEFAULT_FILTERS } from "../lib/filters";

afterEach(() => {
  cleanup();
});

describe("FilterPanel", () => {
  it("applies the unlabeled option from the label filter", () => {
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

    fireEvent.change(screen.getByRole("combobox", { name: "Label" }), {
      target: { value: "unlabeled" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Apply" }));

    expect(onApply).toHaveBeenCalledWith(
      expect.objectContaining({ labelId: "unlabeled" }),
    );
  });

  it("does not show the removed filter controls", () => {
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

    expect(
      screen.queryByRole("checkbox", { name: "Unlabeled only" }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("checkbox", { name: "Needs review" }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("combobox", { name: "Pending" }),
    ).not.toBeInTheDocument();
  });
});
