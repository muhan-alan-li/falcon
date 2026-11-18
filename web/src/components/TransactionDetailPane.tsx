import { useEffect, useRef } from "react";
import type { Account, LabelWithCount, Transaction } from "../api/types";
import { formatMinor } from "../lib/money";
import { Notice } from "./Notice";
import { TransactionForm } from "../pages/TransactionFormPage";

interface TransactionDetailPaneProps {
  transaction: Transaction;
  userId: number;
  accounts: Account[];
  labels: LabelWithCount[];
  readOnly: boolean;
  onClose: () => void;
  onChanged: () => void;
}

export function TransactionDetailPane({
  transaction,
  userId,
  accounts,
  labels,
  readOnly,
  onClose,
  onChanged,
}: TransactionDetailPaneProps) {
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
        aria-label={`Transaction: ${transaction.payee}`}
      >
        <div className="pane-head">
          <div>
            <p className="eyebrow">Transaction</p>
            <h2 className="pane-title">{transaction.payee}</h2>
            {transaction.excluded ? (
              <div className="payee-line">
                <span className="chip chip-muted">Excluded</span>
              </div>
            ) : null}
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
        <div className="pane-body">
          {transaction.needs_review && transaction.review_reason ? (
            <Notice title="Review needed.">{transaction.review_reason}</Notice>
          ) : null}
          {readOnly ? (
            <>
              <dl className="detail-list">
                <dt>Date</dt>
                <dd>{transaction.posted_on}</dd>
                <dt>Amount</dt>
                <dd>{formatMinor(transaction.amount_minor)}</dd>
                <dt>Account</dt>
                <dd>{transaction.account_name}</dd>
                <dt>Label</dt>
                <dd>{transaction.label_name ?? "No label"}</dd>
                {transaction.memo ? (
                  <>
                    <dt>Memo</dt>
                    <dd>{transaction.memo}</dd>
                  </>
                ) : null}
              </dl>
              <Notice kind="ok" title="View only.">
                You can only edit your own transactions.
              </Notice>
            </>
          ) : (
            <TransactionForm
              key={`${transaction.id}-${transaction.updated_at}`}
              mode="edit"
              userId={userId}
              transaction={transaction}
              accounts={accounts}
              labels={labels}
              onDone={onClose}
              onSaved={onChanged}
            />
          )}
        </div>
      </aside>
    </>
  );
}
