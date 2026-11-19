import type { ReactNode } from "react";

interface PageHeadProps {
  eyebrow?: string;
  title: string;
  lede?: string;
  actions?: ReactNode;
  dashboard?: boolean;
}

export function PageHead({
  eyebrow,
  title,
  lede,
  actions,
  dashboard,
}: PageHeadProps) {
  return (
    <section
      className={dashboard ? "page-head dashboard-page-head" : "page-head"}
    >
      <div>
        {eyebrow ? <p className="eyebrow">{eyebrow}</p> : null}
        <h1 className="display">{title}</h1>
        {lede ? <p className="lede">{lede}</p> : null}
      </div>
      {actions ? <div className="page-actions">{actions}</div> : null}
    </section>
  );
}
