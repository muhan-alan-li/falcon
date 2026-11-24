import { useEffect, useState, type FormEvent } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { api } from "../api/client";
import { apiErrorMessage } from "../api/client";
import type { Account, LabelWithCount, Transaction } from "../api/types";
import { Notice } from "../components/Notice";
import { PageHead } from "../components/PageHead";
import { useDocumentTitle } from "../hooks/useDocumentTitle";
import { useQuery } from "../hooks/useQuery";
import { useSession } from "../hooks/useSession";
import { useUserId } from "../hooks/useUserId";
import { formatMinor, parseMoneyInput } from "../lib/money";
import { currentDate } from "../lib/period";

interface TransactionFormPageProps {
  mode: "new" | "edit";
}

export function TransactionFormPage({ mode }: TransactionFormPageProps) {
  const title = mode === "new" ? "New transaction" : "Edit transaction";
  useDocumentTitle(title);
  const { id } = useParams();
  const userId = useUserId();
  const session = useSession();
  const readOnly = session !== null && session.user.id !== userId;
  const numericId = id !== undefined && /^\d+$/.test(id) ? Number(id) : null;
  const accounts = useQuery(
    (signal) => api.listAccounts(userId, signal),
    [userId],
  );
  const labels = useQuery((signal) => api.listLabels(userId, signal), [userId]);
  const transaction = useQuery(
    (signal) =>
      mode === "edit" && numericId !== null
        ? api.getTransaction(numericId, signal)
        : Promise.resolve(null),
    [mode, numericId],
  );

  const loadError =
    accounts.error ??
    labels.error ??
    (mode === "edit" && numericId === null
      ? "The transaction id is not valid."
      : transaction.error);

  if (readOnly) {
    return (
      <>
        <PageHead title={title} />
        <Notice kind="ok" title="View only.">
          You can only edit your own transactions.{" "}
          <Link to={`/u/${userId}/transactions`} className="link-small">
            Back to transactions
          </Link>
          .
        </Notice>
      </>
    );
  }

  return (
    <>
      <PageHead title={title} />

      {loadError ? <Notice>{loadError}</Notice> : null}
      {mode === "edit" && transaction.loading ? (
        <p className="muted">Loading transaction…</p>
      ) : null}

      {mode === "new" || transaction.data ? (
        <TransactionForm
          key={mode === "edit" ? (transaction.data?.id ?? "edit") : "new"}
          mode={mode}
          userId={userId}
          transaction={transaction.data ?? null}
          accounts={accounts.data ?? []}
          labels={labels.data ?? []}
        />
      ) : null}
    </>
  );
}

interface TransactionFormProps {
  mode: "new" | "edit";
  userId: number;
  transaction: Transaction | null;
  accounts: Account[];
  labels: LabelWithCount[];
  onDone?: () => void;
  onSaved?: () => void;
}

export function TransactionForm({
  mode,
  userId,
  transaction,
  accounts,
  labels,
  onDone,
  onSaved,
}: TransactionFormProps) {
  const navigate = useNavigate();
  const [accountId, setAccountId] = useState(
    transaction ? String(transaction.account_id) : "",
  );
  const [postedOn, setPostedOn] = useState(
    transaction?.posted_on ?? currentDate(),
  );
  const [transactedOn, setTransactedOn] = useState(
    transaction?.transacted_on ?? "",
  );
  const [amount, setAmount] = useState(
    transaction ? formatMinor(transaction.amount_minor) : "",
  );
  const [payee, setPayee] = useState(transaction?.payee ?? "");
  const [memo, setMemo] = useState(transaction?.memo ?? "");
  const [labelId, setLabelId] = useState(
    transaction?.label_id !== null && transaction?.label_id !== undefined
      ? String(transaction.label_id)
      : "",
  );
  const [excluded, setExcluded] = useState(transaction?.excluded ?? false);
  const parsedAmount = parseMoneyInput(amount);
  const direction = parsedAmount.ok
    ? parsedAmount.minor < 0
      ? "out"
      : "in"
    : null;
  const labelOptions =
    direction === null
      ? labels
      : labels.filter((label) => (label.kind ?? "out") === direction);

  useEffect(() => {
    if (
      labelId !== "" &&
      !labelOptions.some((label) => String(label.id) === labelId)
    ) {
      setLabelId("");
    }
  }, [labelId, labelOptions]);

  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const isPlaid = transaction?.source === "plaid";

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError(null);
    if (accountId === "") {
      setError("select an account");
      return;
    }
    const parsed = parseMoneyInput(amount);
    if (!parsed.ok) {
      setError(parsed.error);
      return;
    }
    const trimmedPayee = payee.trim();
    if (trimmedPayee === "") {
      setError("payee is required");
      return;
    }
    const labelValue = labelId === "" ? null : Number(labelId);
    setSaving(true);
    try {
      if (mode === "new") {
        await api.createTransaction({
          account_id: Number(accountId),
          posted_on: postedOn,
          transacted_on: transactedOn === "" ? null : transactedOn,
          amount_minor: parsed.minor,
          payee: trimmedPayee,
          memo,
          label_id: labelValue,
          excluded,
        });
      } else if (transaction) {
        await api.updateTransaction(transaction.id, {
          ...(transaction.source === "plaid"
            ? {}
            : { account_id: Number(accountId) }),
          posted_on: postedOn,
          transacted_on: transactedOn === "" ? null : transactedOn,
          amount_minor: parsed.minor,
          payee: trimmedPayee,
          memo,
          label_id: labelValue,
          excluded,
        });
      }
      if (onDone) {
        onSaved?.();
        onDone();
      } else {
        navigate(`/u/${userId}/transactions`, { replace: true });
      }
    } catch (cause) {
      setError(apiErrorMessage(cause));
    } finally {
      setSaving(false);
    }
  }

  return (
    <>
      {error ? <Notice>{error}</Notice> : null}
      {accounts.length === 0 ? (
        <Notice>
          Connect a bank before you add a transaction.{" "}
          <Link to={`/u/${userId}/connections`}>Open connections</Link>.
        </Notice>
      ) : null}

      <form method="post" className="form-card" onSubmit={submit}>
        <div className="form-grid">
          <label className="field">
            <span className="field-label">Account</span>
            <select
              name="account_id"
              value={accountId}
              onChange={(event) => setAccountId(event.target.value)}
              required
              disabled={isPlaid}
              className="select"
            >
              <option value="">Select an account</option>
              {accounts.map((account) => (
                <option key={account.id} value={account.id}>
                  {account.name} ({account.currency})
                </option>
              ))}
            </select>
          </label>
          <label className="field">
            <span className="field-label">Posted on</span>
            <input
              type="date"
              name="posted_on"
              value={postedOn}
              onChange={(event) => setPostedOn(event.target.value)}
              required
              className="input"
            />
          </label>
          <label className="field">
            <span className="field-label">Transacted on</span>
            <input
              type="date"
              name="transacted_on"
              value={transactedOn}
              onChange={(event) => setTransactedOn(event.target.value)}
              className="input"
            />
          </label>
          <label className="field">
            <span className="field-label">Amount</span>
            <input
              type="text"
              name="amount"
              value={amount}
              onChange={(event) => setAmount(event.target.value)}
              inputMode="decimal"
              placeholder="-12.34"
              required
              className="input"
            />
          </label>
          <label className="field">
            <span className="field-label">Payee</span>
            <input
              type="text"
              name="payee"
              value={payee}
              onChange={(event) => setPayee(event.target.value)}
              required
              maxLength={200}
              className="input"
              placeholder="Merchant or person"
            />
          </label>
          <label className="field">
            <span className="field-label">Memo</span>
            <input
              type="text"
              name="memo"
              value={memo}
              onChange={(event) => setMemo(event.target.value)}
              maxLength={500}
              className="input"
              placeholder="Optional note"
            />
          </label>
          <label className="field">
            <span className="field-label">Label</span>
            <select
              name="label_id"
              value={labelId}
              onChange={(event) => setLabelId(event.target.value)}
              className="select"
            >
              <option value="">No label</option>
              {labelOptions.map((label) => (
                <option key={label.id} value={label.id}>
                  {label.name}
                </option>
              ))}
            </select>
          </label>
          <label className="check-field">
            <input
              type="checkbox"
              name="excluded"
              value="1"
              checked={excluded}
              onChange={(event) => setExcluded(event.target.checked)}
              className="checkbox"
            />
            Excluded from totals
          </label>
        </div>
        <div className="form-actions">
          <button type="submit" className="btn btn-primary" disabled={saving}>
            {saving ? "Saving…" : "Save transaction"}
          </button>
          {onDone ? (
            <button
              type="button"
              className="btn btn-secondary"
              onClick={onDone}
            >
              Cancel
            </button>
          ) : (
            <Link
              to={`/u/${userId}/transactions`}
              className="btn btn-secondary"
            >
              Cancel
            </Link>
          )}
        </div>
      </form>
    </>
  );
}
