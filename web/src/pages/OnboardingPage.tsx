import { useEffect, useMemo, useRef, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { usePlaidLink } from "react-plaid-link";
import { api, apiErrorMessage } from "../api/client";
import type { PlaidAccountView, PlaidItemView } from "../api/types";
import { Notice } from "../components/Notice";
import { PageHead } from "../components/PageHead";
import { useDocumentTitle } from "../hooks/useDocumentTitle";
import { useSession } from "../hooks/useSession";
import { useUserId } from "../hooks/useUserId";

type Step = "welcome" | "link" | "review" | "sync";

interface ReviewDraft {
  selected: boolean;
  name: string;
  importFrom: string;
}

interface OnboardingState {
  step: Step;
  linkToken: string;
  itemId: number | null;
  institutionName: string;
  candidates: PlaidAccountView[];
  review: Record<string, ReviewDraft>;
}

function isoDate(date: Date): string {
  const year = date.getFullYear();
  const month = String(date.getMonth() + 1).padStart(2, "0");
  const day = String(date.getDate()).padStart(2, "0");
  return `${year}-${month}-${day}`;
}

function daysAgo(days: number): string {
  const date = new Date();
  date.setDate(date.getDate() - days);
  return isoDate(date);
}

function defaultState(): OnboardingState {
  return {
    step: "welcome",
    linkToken: "",
    itemId: null,
    institutionName: "",
    candidates: [],
    review: {},
  };
}

function storageKey(userId: number): string {
  return `plaid-onboarding:${userId}`;
}

function loadState(userId: number): OnboardingState {
  try {
    const raw = window.sessionStorage.getItem(storageKey(userId));
    if (!raw) {
      return defaultState();
    }
    const parsed = JSON.parse(raw) as Partial<OnboardingState>;
    return {
      ...defaultState(),
      ...parsed,
      review: parsed.review ?? {},
      candidates: parsed.candidates ?? [],
    };
  } catch {
    return defaultState();
  }
}

function saveState(userId: number, state: OnboardingState): void {
  window.sessionStorage.setItem(storageKey(userId), JSON.stringify(state));
}

function buildReview(
  candidates: PlaidAccountView[],
  previous: Record<string, ReviewDraft>,
): Record<string, ReviewDraft> {
  const start = daysAgo(90);
  const next: Record<string, ReviewDraft> = {};
  for (const account of candidates) {
    const old = previous[account.plaid_account_id];
    const supported = account.supported && !account.mapped;
    next[account.plaid_account_id] = {
      selected: old?.selected ?? supported,
      name: old?.name ?? account.name,
      importFrom: old?.importFrom ?? start,
    };
  }
  return next;
}

export function OnboardingPage() {
  useDocumentTitle("Onboarding");
  const userId = useUserId();
  const session = useSession();
  const readOnly = session !== null && session.user.id !== userId;
  const [search] = useSearchParams();
  const oauthStateId = search.get("oauth_state_id");
  const [state, setState] = useState<OnboardingState>(() => loadState(userId));
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [item, setItem] = useState<PlaidItemView | null>(null);
  const [pollError, setPollError] = useState<string | null>(null);
  const [pollNonce, setPollNonce] = useState(0);
  const exchangedRef = useRef(false);
  const minDate = daysAgo(90);
  const today = isoDate(new Date());

  useEffect(() => {
    saveState(userId, state);
  }, [userId, state]);

  const receivedRedirectUri =
    oauthStateId && typeof window !== "undefined"
      ? window.location.href
      : undefined;

  const { open, ready } = usePlaidLink({
    token: state.linkToken || null,
    receivedRedirectUri,
    onSuccess: (publicToken: string | null) => {
      if (publicToken) {
        void onPlaidSuccess(publicToken);
      }
    },
    onExit: (err: { error_message?: string } | null) => {
      if (err?.error_message) {
        setError(err.error_message);
      }
    },
  });

  useEffect(() => {
    if (oauthStateId && state.linkToken && ready && !exchangedRef.current) {
      open();
    }
  }, [oauthStateId, open, ready, state.linkToken]);

  async function startLink() {
    setError(null);
    setBusy(true);
    try {
      const token = await api.createPlaidLinkToken(userId);
      setState((current) => ({
        ...current,
        step: "link",
        linkToken: token.link_token,
      }));
    } catch (cause) {
      setError(apiErrorMessage(cause));
    } finally {
      setBusy(false);
    }
  }

  async function onPlaidSuccess(publicToken: string) {
    if (exchangedRef.current) {
      return;
    }
    exchangedRef.current = true;
    setError(null);
    setBusy(true);
    try {
      const result = await api.exchangePlaidToken(userId, publicToken);
      const candidates = result.accounts ?? [];
      setState((current) => ({
        ...current,
        step: "review",
        itemId: result.item.id,
        institutionName: result.item.institution_name,
        candidates,
        review: buildReview(candidates, current.review),
      }));
    } catch (cause) {
      exchangedRef.current = false;
      setError(apiErrorMessage(cause));
    } finally {
      setBusy(false);
    }
  }

  function updateReview(
    plaidAccountId: string,
    patch: Partial<ReviewDraft>,
  ): void {
    setState((current) => ({
      ...current,
      review: {
        ...current.review,
        [plaidAccountId]: {
          ...(current.review[plaidAccountId] ?? {
            selected: false,
            name: "",
            importFrom: minDate,
          }),
          ...patch,
        },
      },
    }));
  }

  async function submitReview() {
    if (!state.itemId) {
      setError("The bank connection is missing. Start again.");
      return;
    }
    const selected = state.candidates.filter((account) => {
      const draft = state.review[account.plaid_account_id];
      return draft?.selected && account.supported && !account.mapped;
    });
    if (selected.length === 0) {
      setError("Select at least one account.");
      return;
    }
    setError(null);
    setBusy(true);
    try {
      await api.mapPlaidAccounts(
        state.itemId,
        selected.map((account) => {
          const draft = state.review[account.plaid_account_id];
          return {
            plaid_account_id: account.plaid_account_id,
            name: (draft?.name || account.name).trim(),
            import_from: draft?.importFrom || minDate,
          };
        }),
      );
      setState((current) => ({ ...current, step: "sync" }));
    } catch (cause) {
      setError(apiErrorMessage(cause));
    } finally {
      setBusy(false);
    }
  }

  useEffect(() => {
    if (state.step !== "sync" || !state.itemId) {
      return;
    }
    let stopped = false;
    let timer: number | null = null;
    let failures = 0;

    const poll = async () => {
      if (stopped) {
        return;
      }
      if (document.visibilityState !== "visible") {
        timer = window.setTimeout(poll, 5000);
        return;
      }
      try {
        const items = await api.listPlaidItems(userId);
        if (stopped) {
          return;
        }
        const found = items.find((entry) => entry.id === state.itemId) ?? null;
        setItem(found);
        setPollError(null);
        failures = 0;
        const done =
          !!found &&
          (found.initial_update_complete || found.sync?.state === "failed");
        if (!done) {
          timer = window.setTimeout(poll, 2000);
        }
      } catch (cause) {
        if (stopped) {
          return;
        }
        failures += 1;
        if (failures >= 5) {
          setPollError(
            `${apiErrorMessage(cause)} Polling stopped. Retry to continue.`,
          );
          return;
        }
        timer = window.setTimeout(poll, 2000);
      }
    };

    void poll();
    return () => {
      stopped = true;
      if (timer !== null) {
        window.clearTimeout(timer);
      }
    };
  }, [pollNonce, userId, state.itemId, state.step]);

  const syncCounts = useMemo(() => {
    if (!item?.sync) {
      return null;
    }
    return {
      added: item.sync.added_count ?? 0,
      modified: item.sync.modified_count ?? 0,
      removed: item.sync.removed_count ?? 0,
      skipped: item.sync.skipped_count ?? 0,
    };
  }, [item]);

  if (readOnly) {
    return (
      <>
        <PageHead title="Connect a bank" />
        <Notice kind="ok" title="View only.">
          You can only connect a bank for yourself.{" "}
          <Link to={`/u/${userId}/connections`} className="link-small">
            Back to connections
          </Link>
          .
        </Notice>
      </>
    );
  }

  return (
    <>
      <PageHead title="Connect a bank" />
      {error ? <Notice>{error}</Notice> : null}

      {state.step === "welcome" ? (
        <section className="form-card">
          <div className="panel-head">
            <h2 className="section-title">Welcome</h2>
          </div>
          <p>
            You can connect a bank account through Plaid. Plaid reads your bank
            data. The budget database stays on this machine.
          </p>
          <p className="muted">The first import covers 90 days.</p>
          <div className="form-actions">
            <button
              type="button"
              className="btn btn-primary"
              onClick={() => {
                void startLink();
              }}
              disabled={busy}
            >
              {busy ? "Preparing…" : "Connect a bank"}
            </button>
          </div>
        </section>
      ) : null}

      {state.step === "link" ? (
        <section className="form-card">
          <div className="panel-head">
            <h2 className="section-title">Link</h2>
          </div>
          <p className="muted">Open Plaid Link to sign in to your bank.</p>
          <div className="form-actions">
            <button
              type="button"
              className="btn btn-primary"
              disabled={!ready || !state.linkToken || busy}
              onClick={() => open()}
            >
              Open Plaid Link
            </button>
            <button
              type="button"
              className="btn btn-secondary"
              onClick={() => {
                setState(defaultState());
                setError(null);
              }}
            >
              Start again
            </button>
          </div>
          {state.institutionName ? (
            <p className="muted">Institution: {state.institutionName}</p>
          ) : null}
        </section>
      ) : null}

      {state.step === "review" ? (
        <section className="form-card">
          <div className="panel-head">
            <h2 className="section-title">Review accounts</h2>
          </div>
          {state.institutionName ? (
            <p className="muted">Institution: {state.institutionName}</p>
          ) : null}
          <div className="table-card">
            <div className="table-wrap">
              <table className="data-table">
                <thead>
                  <tr>
                    <th>Select</th>
                    <th>Account</th>
                    <th>Type</th>
                    <th>Mask</th>
                    <th>Name</th>
                    <th>Import from</th>
                  </tr>
                </thead>
                <tbody>
                  {state.candidates.map((account) => {
                    const draft = state.review[account.plaid_account_id];
                    const selectable = account.supported && !account.mapped;
                    return (
                      <tr key={account.plaid_account_id}>
                        <td>
                          <input
                            type="checkbox"
                            className="checkbox"
                            checked={!!draft?.selected && selectable}
                            disabled={!selectable}
                            aria-label={`Select ${account.name}`}
                            onChange={(event) =>
                              updateReview(account.plaid_account_id, {
                                selected: event.target.checked,
                              })
                            }
                          />
                        </td>
                        <td>
                          <div>{account.official_name || account.name}</div>
                          {!account.supported ? (
                            <div className="row-sub text-danger">
                              {account.unsupported_reason ||
                                "This account is not supported."}
                            </div>
                          ) : null}
                          {account.mapped ? (
                            <div className="row-sub">Already mapped.</div>
                          ) : null}
                        </td>
                        <td>
                          {account.type}
                          {account.subtype ? ` / ${account.subtype}` : ""}
                        </td>
                        <td>{account.mask || "—"}</td>
                        <td>
                          <input
                            type="text"
                            className="input input-compact"
                            value={draft?.name ?? account.name}
                            disabled={!selectable}
                            onChange={(event) =>
                              updateReview(account.plaid_account_id, {
                                name: event.target.value,
                              })
                            }
                            aria-label={`Name for ${account.name}`}
                          />
                        </td>
                        <td>
                          <input
                            type="date"
                            className="input input-compact"
                            value={draft?.importFrom ?? minDate}
                            min={minDate}
                            max={today}
                            disabled={!selectable}
                            onChange={(event) =>
                              updateReview(account.plaid_account_id, {
                                importFrom: event.target.value,
                              })
                            }
                            aria-label={`Import from for ${account.name}`}
                          />
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          </div>
          <div className="form-actions">
            <button
              type="button"
              className="btn btn-primary"
              onClick={() => {
                void submitReview();
              }}
              disabled={busy}
            >
              {busy ? "Saving…" : "Continue"}
            </button>
            <button
              type="button"
              className="btn btn-secondary"
              onClick={() =>
                setState((current) => ({ ...current, step: "link" }))
              }
            >
              Back
            </button>
          </div>
        </section>
      ) : null}

      {state.step === "sync" ? (
        <section className="form-card">
          <div className="panel-head">
            <h2 className="section-title">Sync</h2>
          </div>
          {pollError ? (
            <Notice>
              {pollError}{" "}
              <button
                type="button"
                className="link-small"
                onClick={() => {
                  setPollError(null);
                  setPollNonce((value) => value + 1);
                }}
              >
                Retry
              </button>
            </Notice>
          ) : null}
          {!item ? (
            <p className="muted">Waiting for sync status…</p>
          ) : (
            <>
              <p>
                Initial 30-day update:{" "}
                {item.initial_update_complete ? "complete" : "in progress"}
              </p>
              <p>
                Historical update:{" "}
                {item.historical_update_complete ? "complete" : "in progress"}
              </p>
              {syncCounts ? (
                <p className="muted">
                  Added {syncCounts.added}, modified {syncCounts.modified},
                  removed {syncCounts.removed}, skipped {syncCounts.skipped}.
                </p>
              ) : null}
              {item.last_error ? <Notice>{item.last_error}</Notice> : null}
              <div className="form-actions">
                <Link to={`/u/${userId}/dashboard`} className="btn btn-primary">
                  Open dashboard
                </Link>
              </div>
              {!item.historical_update_complete ? (
                <p className="muted">
                  The older history can take more time. You can use the
                  dashboard now.
                </p>
              ) : null}
            </>
          )}
        </section>
      ) : null}
    </>
  );
}
