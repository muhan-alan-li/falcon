import type { Account, LabelWithCount } from "../api/types";
import { ModalPane } from "./ModalPane";
import { TransactionForm } from "../pages/TransactionFormPage";

interface TransactionFormPaneProps {
  userId: number;
  accounts: Account[];
  labels: LabelWithCount[];
  onClose: () => void;
  onSaved: () => void;
}

export function TransactionFormPane({
  userId,
  accounts,
  labels,
  onClose,
  onSaved,
}: TransactionFormPaneProps) {
  return (
    <ModalPane
      label="New transaction"
      eyebrow="Transaction"
      title="New transaction"
      onClose={onClose}
    >
      <TransactionForm
        mode="new"
        userId={userId}
        transaction={null}
        accounts={accounts}
        labels={labels}
        onDone={onClose}
        onSaved={onSaved}
      />
    </ModalPane>
  );
}
