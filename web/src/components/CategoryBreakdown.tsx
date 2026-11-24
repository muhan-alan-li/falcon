import { api } from "../api/client";
import type { LabelKind, Transaction } from "../api/types";
import { formatMinor } from "../lib/money";
import { monthBounds } from "../lib/period";
import { useQuery } from "../hooks/useQuery";
import { Notice } from "./Notice";

export interface BreakdownCategory {
  labelId: number | null;
  name: string;
  amountMinor: number;
  transactionCount: number;
}

export function CategoryBreakdown({
  category,
  direction,
  month,
  userId,
  accountId,
  onOpen,
  onClose,
}: {
  category: BreakdownCategory;
  direction: LabelKind;
  month: string;
  userId: number;
  accountId?: number;
  onOpen: (transaction: Transaction) => void;
  onClose: () => void;
}) {
  const bounds = monthBounds(month);
  const { data, error, loading } = useQuery(
    (signal) =>
      api.listTransactions(
        {
          user_id: userId,
          account_id: accountId,
          label_id: category.labelId ?? undefined,
          direction,
          unlabeled: category.labelId === null ? true : undefined,
          from: bounds.from || undefined,
          to: bounds.to || undefined,
          excluded: false,
          sort: "date_desc",
          limit: 200,
        },
        signal,
      ),
    [category.labelId, direction, month, userId, accountId],
  );

  const transactions: Transaction[] = data?.transactions ?? [];

  return (
    <section
      className="dashboard-breakdown"
      aria-label={`${category.name} breakdown`}
    >
      <div className="dashboard-breakdown-head">
        <div>
          <h3 className="section-title">{category.name}</h3>
          <p className="muted">
            {category.transactionCount} transactions ·{" "}
            {formatMinor(category.amountMinor)}
          </p>
        </div>
        <button type="button" className="btn btn-secondary" onClick={onClose}>
          Close
        </button>
      </div>
      {loading ? <p className="muted">Loading transactions…</p> : null}
      {error ? <Notice>{error}</Notice> : null}
      {!loading && !error ? (
        transactions.length > 0 ? (
          <div className="table-wrap">
            <table className="data-table">
              <thead>
                <tr>
                  <th>Date</th>
                  <th>Payee</th>
                  <th className="col-memo">Memo</th>
                  <th className="num">Amount</th>
                </tr>
              </thead>
              <tbody>
                {transactions.map((tx) => (
                  <tr
                    key={tx.id}
                    onClick={() => onOpen(tx)}
                    className="row-clickable"
                  >
                    <td>{tx.posted_on}</td>
                    <td>
                      <button
                        type="button"
                        className="payee-link payee-button"
                        onClick={(event) => {
                          event.stopPropagation();
                          onOpen(tx);
                        }}
                        aria-label={`Open ${tx.payee}`}
                      >
                        {tx.payee || "—"}
                      </button>
                    </td>
                    <td className="col-memo">{tx.memo || "—"}</td>
                    <td
                      className={
                        tx.amount_minor < 0 ? "num is-negative" : "num"
                      }
                    >
                      {formatMinor(tx.amount_minor)}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : (
          <p className="muted">No transactions for this label.</p>
        )
      ) : null}
    </section>
  );
}
