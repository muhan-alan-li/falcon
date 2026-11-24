import { useState } from "react";
import { api, apiErrorMessage } from "../api/client";
import type { Account, LabelWithCount, Transaction } from "../api/types";
import { useSession } from "../hooks/useSession";
import { formatMinor } from "../lib/money";
import { ModalPane } from "./ModalPane";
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
  const session = useSession();
  const classifyEnabled = session?.classify_enabled === true;
  const [labelBusy, setLabelBusy] = useState(false);
  const [labelNotice, setLabelNotice] = useState<string | null>(null);
  const [labelError, setLabelError] = useState<string | null>(null);

  async function generateLabel() {
    setLabelBusy(true);
    setLabelNotice(null);
    setLabelError(null);
    try {
      await api.generateLabels([transaction.id]);
      setLabelNotice("Label generation queued.");
      onChanged();
    } catch (cause) {
      setLabelError(apiErrorMessage(cause));
    } finally {
      setLabelBusy(false);
    }
  }

  return (
    <ModalPane
      label={`Transaction: ${transaction.payee}`}
      eyebrow="Transaction"
      title={transaction.payee}
      badge={
        transaction.excluded ? (
          <div className="payee-line">
            <span className="chip chip-muted">Excluded</span>
          </div>
        ) : null
      }
      onClose={onClose}
    >
      {!readOnly && classifyEnabled && transaction.label_id === null ? (
        <div className="review-actions">
          <button
            type="button"
            className="btn btn-secondary btn-sm"
            onClick={() => {
              void generateLabel();
            }}
            disabled={labelBusy}
          >
            {labelBusy ? "Generating…" : "Generate label"}
          </button>
        </div>
      ) : null}
      {labelNotice ? <Notice kind="ok">{labelNotice}</Notice> : null}
      {labelError ? <Notice>{labelError}</Notice> : null}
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
    </ModalPane>
  );
}
