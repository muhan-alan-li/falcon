import { useEffect, useRef, type ReactNode } from "react";

interface ModalPaneProps {
  label: string;
  eyebrow: string;
  title: string;
  badge?: ReactNode;
  onClose: () => void;
  children: ReactNode;
}

export function ModalPane({
  label,
  eyebrow,
  title,
  badge,
  onClose,
  children,
}: ModalPaneProps) {
  const closeRef = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    const previousOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    closeRef.current?.focus();
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        onClose();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => {
      document.body.style.overflow = previousOverflow;
      window.removeEventListener("keydown", onKeyDown);
    };
  }, [onClose]);

  return (
    <>
      <div className="pane-backdrop" onClick={onClose} aria-hidden="true" />
      <aside
        className="detail-pane"
        role="dialog"
        aria-modal="true"
        aria-label={label}
      >
        <div className="pane-head">
          <div>
            <p className="eyebrow">{eyebrow}</p>
            <h2 className="pane-title">{title}</h2>
            {badge}
          </div>
          <button
            type="button"
            ref={closeRef}
            className="btn btn-secondary btn-sm"
            onClick={onClose}
          >
            Close
          </button>
        </div>
        <div className="pane-body">{children}</div>
      </aside>
    </>
  );
}
