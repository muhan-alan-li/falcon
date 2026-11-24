import type { Account, LabelWithCount, Transaction } from "../api/types";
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
