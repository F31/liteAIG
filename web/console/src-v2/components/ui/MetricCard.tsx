import type { ReactNode } from "react";

export function MetricCard({
  label,
  value,
  note,
  tone,
}: {
  label: string;
  value: ReactNode;
  note?: ReactNode;
  tone?: "positive" | "negative";
}) {
  return (
    <div className="v2-kpi">
      <div className="label">{label}</div>
      <strong className={tone ? tone : undefined}>{value}</strong>
      {note ? <small>{note}</small> : null}
    </div>
  );
}
