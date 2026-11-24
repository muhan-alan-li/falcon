import type { Account, AccountType } from "../api/types";

const TYPE_LABELS: Record<AccountType, string> = {
  chequing: "Chequing",
  savings: "Savings",
  credit_card: "Credit card",
};

export function ManualAccountsPanel({ accounts }: { accounts: Account[] }) {
  const manual = accounts.filter((account) => !account.plaid_linked);

  return (
    <details className="panel setup-panel accounts-panel">
      <summary className="accounts-summary">
        <h2 className="section-title">Manual accounts</h2>
        <span className="accounts-summary-meta">
          {manual.length} {manual.length === 1 ? "account" : "accounts"}
        </span>
      </summary>
      <div className="accounts-body">
        <p className="muted">
          These accounts are not linked to a bank. Add transactions to them by
          hand.
        </p>
        <div className="table-card">
          <div className="table-wrap">
            <table className="data-table data-table-compact accounts-table">
              <thead>
                <tr>
                  <th>Account</th>
                  <th>Type</th>
                  <th>Currency</th>
                  <th>Statement format</th>
                </tr>
              </thead>
              <tbody>
                {manual.length === 0 ? (
                  <tr>
                    <td colSpan={4} className="empty">
                      No manual accounts. Use New account to add one.
                    </td>
                  </tr>
                ) : (
                  manual.map((account) => (
                    <tr key={account.id}>
                      <td>{account.name}</td>
                      <td>{TYPE_LABELS[account.type] ?? account.type}</td>
                      <td>{account.currency}</td>
                      <td>{account.format || "None"}</td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
        </div>
      </div>
    </details>
  );
}
