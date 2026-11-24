interface MeterProps {
  percent: number;
  label: string;
  over?: boolean;
}

export function Meter({ percent, label, over }: MeterProps) {
  const width = Math.min(100, Math.max(0, Math.round(percent)));
  return (
    <div
      className={over ? "meter is-over" : "meter"}
      role="img"
      aria-label={label}
    >
      <span className="meter-fill" style={{ width: `${width}%` }} />
    </div>
  );
}
