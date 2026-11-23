import { useState } from "react";

import { resetDemoState } from "./transport";

const buttonStyle = {
  position: "fixed",
  right: "16px",
  bottom: "16px",
  zIndex: 1000,
  padding: "6px 10px",
  border: "1px solid var(--line-strong)",
  borderRadius: "var(--radius)",
  background: "var(--surface)",
  color: "var(--muted)",
  font: "inherit",
  fontSize: "12px",
  cursor: "pointer",
} as const;

const panelStyle = {
  position: "fixed",
  right: "16px",
  bottom: "16px",
  zIndex: 1000,
  display: "flex",
  alignItems: "center",
  gap: "10px",
  padding: "10px 12px",
  border: "1px solid var(--line-strong)",
  borderRadius: "var(--radius)",
  background: "var(--surface)",
  color: "var(--ink)",
  font: "inherit",
  fontSize: "12px",
  boxShadow: "0 6px 24px rgba(10, 18, 38, 0.18)",
} as const;

export function DemoControl() {
  const [confirming, setConfirming] = useState(false);

  if (!confirming) {
    return (
      <button
        type="button"
        style={buttonStyle}
        onClick={() => setConfirming(true)}
      >
        Demo data · Reset
      </button>
    );
  }

  return (
    <div style={panelStyle} role="dialog" aria-label="Reset demo data">
      <span>Reset all demo changes?</span>
      <button
        type="button"
        style={buttonStyle}
        onClick={() => {
          resetDemoState();
          window.location.reload();
        }}
      >
        Reset
      </button>
      <button
        type="button"
        style={buttonStyle}
        onClick={() => setConfirming(false)}
      >
        Cancel
      </button>
    </div>
  );
}
