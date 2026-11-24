import { useState, type FormEvent } from "react";
import { api, apiErrorMessage } from "../api/client";
import type { Account, AccountType } from "../api/types";
import { ModalPane } from "./ModalPane";
import { Notice } from "./Notice";

const ACCOUNT_TYPES: Array<{ value: AccountType; label: string }> = [
  { value: "chequing", label: "Chequing" },
  { value: "savings", label: "Savings" },
  { value: "credit_card", label: "Credit card" },
];

export function AccountCreatePane({
  userId,
  onClose,
  onSaved,
}: {
  userId: number;
  onClose: () => void;
  onSaved: (account: Account) => void;
}) {
  const [name, setName] = useState("");
  const [type, setType] = useState<AccountType>("chequing");
  const [currency, setCurrency] = useState("CAD");
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const trimmed = name.trim();
    const code = currency.trim().toUpperCase();
    if (trimmed === "") {
      setError("Enter an account name.");
      return;
    }
    if (!/^[A-Z]{3}$/.test(code)) {
      setError("Currency must be three letters.");
      return;
    }
    setError(null);
    setSaving(true);
    try {
      const account = await api.createAccount({
        user_id: userId,
        name: trimmed,
        type,
        currency: code,
        format: "",
      });
      onSaved(account);
      onClose();
    } catch (cause) {
      setError(apiErrorMessage(cause));
    } finally {
      setSaving(false);
    }
  }

  return (
    <ModalPane
      label="New account"
      eyebrow="Account"
      title="New account"
      onClose={onClose}
    >
      <form className="form-card" onSubmit={submit}>
        {error ? <Notice>{error}</Notice> : null}
        <p className="muted">
          A manual account holds transactions that you add yourself. You cannot
          import a statement into it.
        </p>
        <div className="form-grid">
          <label className="field">
            <span className="field-label">Account name</span>
            <input
              type="text"
              className="input"
              value={name}
              maxLength={60}
              required
              onChange={(event) => setName(event.target.value)}
            />
          </label>
          <label className="field">
            <span className="field-label">Type</span>
            <select
              className="select"
              value={type}
              onChange={(event) => setType(event.target.value as AccountType)}
            >
              {ACCOUNT_TYPES.map((item) => (
                <option key={item.value} value={item.value}>
                  {item.label}
                </option>
              ))}
            </select>
          </label>
          <label className="field">
            <span className="field-label">Currency</span>
            <input
              type="text"
              className="input"
              value={currency}
              maxLength={3}
              required
              onChange={(event) => setCurrency(event.target.value)}
            />
          </label>
        </div>
        <div className="form-actions">
          <button type="submit" className="btn btn-primary" disabled={saving}>
            {saving ? "Creating…" : "Create account"}
          </button>
          <button type="button" className="btn btn-secondary" onClick={onClose}>
            Cancel
          </button>
        </div>
      </form>
    </ModalPane>
  );
}
