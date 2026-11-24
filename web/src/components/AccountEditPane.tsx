import { useState, type FormEvent } from "react";
import { api, apiErrorMessage } from "../api/client";
import type { PlaidAccountView } from "../api/types";
import { daysAgo } from "../lib/period";
import { ModalPane } from "./ModalPane";
import { Notice } from "./Notice";

interface AccountEditPaneProps {
  itemId: number;
  account: PlaidAccountView;
  onClose: () => void;
  onSaved: () => void;
}

export function AccountEditPane({
  itemId,
  account,
  onClose,
  onSaved,
}: AccountEditPaneProps) {
  const mapped = account.account_id !== null;
  const [name, setName] = useState(account.name);
  const [importFrom, setImportFrom] = useState(
    account.import_from ?? daysAgo(90),
  );
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const trimmed = name.trim();
    if (trimmed === "") {
      setError("Enter an account name.");
      return;
    }
    setError(null);
    setSaving(true);
    try {
      if (account.account_id !== null) {
        await api.renameAccount(account.account_id, trimmed);
      } else {
        await api.mapPlaidAccounts(itemId, [
          {
            plaid_account_id: account.plaid_account_id,
            name: trimmed,
            import_from: importFrom,
          },
        ]);
      }
      onSaved();
      onClose();
    } catch (cause) {
      setError(apiErrorMessage(cause));
    } finally {
      setSaving(false);
    }
  }

  return (
    <ModalPane
      label={`Account: ${account.name}`}
      eyebrow="Connection"
      title={mapped ? "Edit account" : "Map account"}
      onClose={onClose}
    >
      <form className="form-card" onSubmit={submit}>
        {error ? <Notice>{error}</Notice> : null}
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
          {!mapped ? (
            <label className="field">
              <span className="field-label">Import from</span>
              <input
                type="date"
                className="input"
                value={importFrom}
                min={daysAgo(90)}
                max={daysAgo(0)}
                required
                onChange={(event) => setImportFrom(event.target.value)}
              />
            </label>
          ) : null}
        </div>
        <div className="form-actions">
          <button type="submit" className="btn btn-primary" disabled={saving}>
            {saving ? "Saving…" : "Save account"}
          </button>
          <button type="button" className="btn btn-secondary" onClick={onClose}>
            Cancel
          </button>
        </div>
      </form>
    </ModalPane>
  );
}
