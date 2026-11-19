import type { ReactNode } from "react";

interface EmptyStateProps {
  title: string;
  children?: ReactNode;
  actions?: ReactNode;
  inline?: boolean;
}

export function EmptyState({
  title,
  children,
  actions,
  inline,
}: EmptyStateProps) {
  const content = (
    <>
      <div className="empty-title">{title}</div>
      {children}
      {actions ? <div className="form-actions">{actions}</div> : null}
    </>
  );
  if (inline) {
    return content;
  }
  return <div className="empty">{content}</div>;
}
