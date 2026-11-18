import { useEffect, useMemo, useRef, useState, type PointerEvent } from "react";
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

const SWIPE_REVIEW_PX = 90;

interface DragState {
  active: boolean;
  startX: number;
  startY: number;
  x: number;
  y: number;
}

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
  const [offset, setOffset] = useState({ x: 0, y: 0 });
  const [dragging, setDragging] = useState(false);
  const drag = useRef<DragState>({
    active: false,
    startX: 0,
    startY: 0,
    x: 0,
    y: 0,
  });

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
    setOffset({ x: 0, y: 0 });
    drag.current = {
      active: false,
      startX: 0,
      startY: 0,
      x: 0,
      y: 0,
    };
  }, [current]);

  const labelOptions = useMemo(() => labels.data ?? [], [labels.data]);

  useEffect(() => {
    if (!labels.data || labelId === "") {
      return;
    }
    if (!labels.data.some((label) => String(label.id) === labelId)) {
      setLabelId("");
    }
  }, [labelId, labels.data]);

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
      setLeaving(true);
      window.setTimeout(() => {
        setItems((existing) =>
          existing.filter((item) => item.id !== current.id),
        );
        setLeaving(false);
      }, 180);
    } catch (cause) {
      setError(apiErrorMessage(cause));
      setLeaving(false);
      setOffset({ x: 0, y: 0 });
    } finally {
      setSaving(false);
    }
  }

  function startDrag(event: PointerEvent<HTMLDivElement>) {
    if (readOnly || saving || leaving) {
      return;
    }
    if (event.button !== 0) {
      return;
    }
    const target = event.target as HTMLElement | null;
    if (target?.closest("input, select, button, textarea, a")) {
      return;
    }
    event.currentTarget.setPointerCapture?.(event.pointerId);
    drag.current = {
      active: true,
      startX: event.clientX,
      startY: event.clientY,
      x: 0,
      y: 0,
    };
    setDragging(true);
  }

  function moveDrag(event: PointerEvent<HTMLDivElement>) {
    if (!drag.current.active) {
      return;
    }
    const next = {
      x: event.clientX - drag.current.startX,
      y: event.clientY - drag.current.startY,
    };
    drag.current = { ...drag.current, ...next };
    setOffset(next);
  }

  function endDrag() {
    if (!drag.current.active) {
      return;
    }
    const { x, y } = drag.current;
    drag.current = {
      active: false,
      startX: 0,
      startY: 0,
      x,
      y,
    };
    setDragging(false);
    if (y <= -SWIPE_REVIEW_PX && Math.abs(y) > Math.abs(x)) {
      void completeReview(false);
      return;
    }
    setOffset({ x: 0, y: 0 });
  }

  function cancelDrag() {
    drag.current.active = false;
    setDragging(false);
    setOffset({ x: 0, y: 0 });
  }

  const cardStyle = leaving
    ? { transform: "translateY(-140%) rotate(-2deg)", opacity: 0 }
    : {
        transform: `translate(${offset.x}px, ${offset.y}px) rotate(${offset.x / 45}deg)`,
      };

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
                <div
                  className={
                    "review-card" +
                    (dragging ? " is-dragging" : "") +
                    (leaving ? " is-leaving" : "")
                  }
                  data-testid="review-card"
                  style={cardStyle}
                  onPointerDown={startDrag}
                  onPointerMove={moveDrag}
                  onPointerUp={endDrag}
                  onPointerCancel={cancelDrag}
                >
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
                      <span className="review-hint">Swipe up to review</span>
                      <div className="review-action-buttons">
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
