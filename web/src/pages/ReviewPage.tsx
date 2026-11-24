import { useEffect, useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { api, apiErrorMessage } from "../api/client";
import type { Transaction } from "../api/types";
import { EmptyState } from "../components/EmptyState";
import { LabelsBudgetsPanel } from "../components/LabelsBudgetsPanel";
import { Notice } from "../components/Notice";
import { PageHead } from "../components/PageHead";
import { useDocumentTitle } from "../hooks/useDocumentTitle";
import { useQuery } from "../hooks/useQuery";
import { useSession } from "../hooks/useSession";
import { useUserId } from "../hooks/useUserId";
import { formatMinor } from "../lib/money";

export function ReviewPage() {
  useDocumentTitle("Review");
  const userId = useUserId();
  const session = useSession();
  const readOnly = session !== null && session.user.id !== userId;
  const labels = useQuery((signal) => api.listLabels(userId, signal), [userId]);
  const pending = useQuery(
    (signal) =>
      api.listTransactions(
        {
          user_id: userId,
          reviewed: false,
          limit: 0,
          sort: "date_asc",
        },
        signal,
      ),
    [userId],
  );

  const [items, setItems] = useState<Transaction[]>([]);
  const [payee, setPayee] = useState("");
  const [labelId, setLabelId] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [leaving, setLeaving] = useState(false);

  useEffect(() => {
    if (pending.data) {
      setItems(pending.data.transactions);
    }
  }, [pending.data]);

  const current = items[0] ?? null;

  useEffect(() => {
    if (!current) {
      setPayee("");
      setLabelId("");
      return;
    }
    setPayee(current.payee);
    setLabelId(current.label_id === null ? "" : String(current.label_id));
    setError(null);
    setLeaving(false);
  }, [current]);

  const labelOptions = useMemo(() => {
    const kind = current && current.amount_minor > 0 ? "in" : "out";
    return (labels.data ?? []).filter(
      (label) => (label.kind ?? "out") === kind,
    );
  }, [labels.data, current]);

  useEffect(() => {
    if (labelId === "") {
      return;
    }
    if (!labelOptions.some((label) => String(label.id) === labelId)) {
      setLabelId("");
    }
  }, [labelId, labelOptions]);

  function advance(updater: (existing: Transaction[]) => Transaction[]) {
    setLeaving(true);
    window.setTimeout(() => {
      setItems(updater);
      setLeaving(false);
    }, 180);
  }

  async function completeReview(exclude: boolean) {
    if (!current || saving) {
      return;
    }
    const trimmed = payee.trim();
    if (!exclude && trimmed === "") {
      setError("Enter a name for the transaction.");
      return;
    }
    setError(null);
    setSaving(true);
    try {
      await api.updateTransaction(
        current.id,
        exclude
          ? { excluded: true, reviewed: true }
          : {
              payee: trimmed,
              label_id: labelId === "" ? null : Number(labelId),
              reviewed: true,
            },
      );
      advance((existing) => existing.filter((item) => item.id !== current.id));
    } catch (cause) {
      setError(apiErrorMessage(cause));
      setLeaving(false);
    } finally {
      setSaving(false);
    }
  }

  function skip() {
    if (!current || saving || leaving) {
      return;
    }
    setError(null);
    // Keep the skipped card in the queue so the user can review it later.
    advance((existing) => [
      ...existing.filter((item) => item.id !== current.id),
      current,
    ]);
  }

  return (
    <div className="review-page">
      <PageHead title="Review" />

      <div className="review-layout">
        <aside className="review-side">
          <LabelsBudgetsPanel
            userId={userId}
            readOnly={readOnly}
            onChanged={() => {
              labels.reload();
            }}
          />
        </aside>

        <section className="panel review-panel">
          {readOnly ? (
            <Notice kind="ok" title="View only.">
              You can view this user's review queue. You can only review your
              own.
            </Notice>
          ) : null}
          {pending.error ? <Notice>{pending.error}</Notice> : null}
          {labels.error ? <Notice>{labels.error}</Notice> : null}
          {error ? <Notice>{error}</Notice> : null}

          {pending.loading && !pending.data ? (
            <p className="muted">Loading transactions…</p>
          ) : current === null ? (
            <EmptyState title="All caught up">
              <p className="muted">
                No transactions wait for review.{" "}
                <Link to={`/u/${userId}/transactions`} className="link-small">
                  Open transactions
                </Link>
                .
              </p>
            </EmptyState>
          ) : (
            <>
              <div className="review-progress">
                <span className="eyebrow">Unreviewed</span>
                <span className="review-count">{items.length}</span>
              </div>

              <div className="review-carousel">
                <div className="review-card-stack" aria-hidden="true" />
                <div className={"review-card" + (leaving ? " is-leaving" : "")}>
                  <div className="review-card-head">
                    <div>
                      <p className="review-account">{current.account_name}</p>
                      <p className="muted review-date">
                        {current.posted_on}
                        {current.pending ? " · pending" : ""}
                      </p>
                    </div>
                    <p
                      className={
                        "review-amount" +
                        (current.amount_minor < 0 ? " is-out" : " is-in")
                      }
                    >
                      {formatMinor(current.amount_minor)} {current.currency}
                    </p>
                  </div>

                  {current.needs_review ? (
                    <Notice title="Check this transaction">
                      {current.review_reason ||
                        "The bank amount needs a manual check."}
                    </Notice>
                  ) : null}

                  <div className="review-fields">
                    <label className="field">
                      <span className="field-label">Name</span>
                      <input
                        type="text"
                        className="input"
                        value={payee}
                        maxLength={200}
                        disabled={readOnly}
                        onChange={(event) => setPayee(event.target.value)}
                      />
                    </label>
                    <label className="field">
                      <span className="field-label">Label</span>
                      <select
                        className="select"
                        value={labelId}
                        disabled={readOnly}
                        onChange={(event) => setLabelId(event.target.value)}
                      >
                        <option value="">No label</option>
                        {labelOptions.map((label) => (
                          <option key={label.id} value={label.id}>
                            {label.name}
                          </option>
                        ))}
                      </select>
                    </label>
                  </div>

                  {readOnly ? null : (
                    <div className="review-card-actions">
                      <div className="review-action-buttons">
                        <button
                          type="button"
                          className="btn btn-ghost"
                          onClick={skip}
                          disabled={saving || leaving}
                        >
                          Skip
                        </button>
                        <button
                          type="button"
                          className="btn btn-secondary"
                          onClick={() => {
                            void completeReview(true);
                          }}
                          disabled={saving || leaving}
                        >
                          Exclude
                        </button>
                        <button
                          type="button"
                          className="btn btn-primary"
                          onClick={() => {
                            void completeReview(false);
                          }}
                          disabled={saving || leaving}
                        >
                          {saving ? "Saving…" : "Mark reviewed"}
                        </button>
                      </div>
                    </div>
                  )}
                </div>
              </div>
            </>
          )}
        </section>
      </div>
    </div>
  );
}
