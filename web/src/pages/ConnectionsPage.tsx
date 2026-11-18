import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { usePlaidLink } from "react-plaid-link";
import { api, apiErrorMessage } from "../api/client";
import type { PlaidItemView } from "../api/types";
import { Notice } from "../components/Notice";
import { PageHead } from "../components/PageHead";
import { useDocumentTitle } from "../hooks/useDocumentTitle";
import { useSession } from "../hooks/useSession";
import { useUserId } from "../hooks/useUserId";
import { formatTimestamp } from "../lib/period";

function daysAgo(days: number): string {
  const date = new Date();
  date.setDate(date.getDate() - days);
  const year = date.getFullYear();
  const month = String(date.getMonth() + 1).padStart(2, "0");
  const day = String(date.getDate()).padStart(2, "0");
  return `${year}-${month}-${day}`;
}

interface MappingDraft {
  itemId: number;
  plaidAccountId: string;
  name: string;
  importFrom: string;
}

function statusLabel(status: PlaidItemView["status"]): string {
  switch (status) {
    case "active":
      return "active";
    case "login_required":
      return "needs reconnect";
    case "error":
      return "error";
    case "revoked":
      return "revoked";
  }
}

function ReconnectOpener({
  token,
  onReadyOpen,
  onSuccess,
  onExit,
}: {
  token: string;
  onReadyOpen: (open: () => void, ready: boolean) => void;
  onSuccess: () => void;
  onExit: (message: string | null) => void;
}) {
  const { open, ready } = usePlaidLink({
    token,
    onSuccess: () => onSuccess(),
    onExit: (err: { error_message?: string } | null) => {
      onExit(err?.error_message ?? null);
    },
  });

  useEffect(() => {
    onReadyOpen(open, ready);
  }, [onReadyOpen, open, ready]);

  useEffect(() => {
    if (ready) {
      open();
    }
  }, [open, ready]);

  return null;
}

export function ConnectionsPage() {
  useDocumentTitle("Connections");
  const userId = useUserId();
  const session = useSession();
  const readOnly = session !== null && session.user.id !== userId;
  const [items, setItems] = useState<PlaidItemView[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [pollNotice, setPollNotice] = useState<string | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);
  const [busyItemId, setBusyItemId] = useState<number | null>(null);
  const [reconnect, setReconnect] = useState<{
    itemId: number;
    token: string;
  } | null>(null);
  const [mapping, setMapping] = useState<MappingDraft | null>(null);
  const [pollNonce, setPollNonce] = useState(0);

  async function load(signal?: AbortSignal, quiet = false): Promise<void> {
    if (!quiet) {
      setLoading(true);
    }
    try {
      const data = await api.listPlaidItems(userId, signal);
      setItems(data);
      setError(null);
    } catch (cause) {
      if (signal?.aborted) {
        return;
      }
      setError(apiErrorMessage(cause));
    } finally {
      if (!quiet) {
        setLoading(false);
      }
    }
  }

  useEffect(() => {
    const controller = new AbortController();
    void load(controller.signal);
    return () => controller.abort();
  }, [userId, pollNonce]);

  useEffect(() => {
    let stopped = false;
    let timer: number | null = null;
    let failures = 0;

    const schedule = (ms: number) => {
      if (stopped) {
        return;
      }
      timer = window.setTimeout(tick, ms);
    };

    const tick = async () => {
      if (stopped) {
        return;
      }
      if (document.visibilityState !== "visible") {
        schedule(30000);
        return;
      }
      try {
        const data = await api.listPlaidItems(userId);
        if (stopped) {
          return;
        }
        setItems(data);
        failures = 0;
        setPollNotice(null);
      } catch (cause) {
        if (stopped) {
          return;
        }
        failures += 1;
        if (failures >= 5) {
          setPollNotice(
            `${apiErrorMessage(cause)} Polling stopped. Reload the page to try again.`,
          );
          return;
        }
      }
      schedule(30000);
    };

    schedule(30000);
    return () => {
      stopped = true;
      if (timer !== null) {
        window.clearTimeout(timer);
      }
    };
  }, [pollNonce, userId]);

  async function startReconnect(itemId: number) {
    setActionError(null);
    setBusyItemId(itemId);
    try {
      const token = await api.createPlaidUpdateLink(itemId);
      setReconnect({ itemId, token: token.link_token });
    } catch (cause) {
      setActionError(apiErrorMessage(cause));
    } finally {
      setBusyItemId(null);
    }
  }

  async function completeReconnect(itemId: number) {
    setActionError(null);
    setBusyItemId(itemId);
    try {
      await api.completePlaidUpdate(itemId);
      setReconnect(null);
      await load(undefined, true);
    } catch (cause) {
      setActionError(apiErrorMessage(cause));
    } finally {
      setBusyItemId(null);
    }
  }

  async function saveMapping() {
    if (!mapping) {
      return;
    }
    setActionError(null);
    setBusyItemId(mapping.itemId);
    try {
      await api.mapPlaidAccounts(mapping.itemId, [
        {
          plaid_account_id: mapping.plaidAccountId,
          name: mapping.name,
          import_from: mapping.importFrom,
        },
      ]);
      setMapping(null);
      await load(undefined, true);
    } catch (cause) {
      setActionError(apiErrorMessage(cause));
    } finally {
      setBusyItemId(null);
    }
  }

  async function unlink(itemId: number) {
    if (
      !window.confirm("Unlink this bank connection? Local transactions stay.")
    ) {
      return;
    }
    setActionError(null);
    setBusyItemId(itemId);
    try {
      await api.unlinkPlaidItem(itemId);
      await load(undefined, true);
    } catch (cause) {
      setActionError(apiErrorMessage(cause));
    } finally {
      setBusyItemId(null);
    }
  }

  return (
    <>
      <PageHead
        title="Connections"
        actions={
          readOnly ? undefined : (
            <Link to={`/u/${userId}/onboarding`} className="btn btn-primary">
              Connect another bank
            </Link>
          )
        }
      />

      {readOnly ? (
        <Notice kind="ok" title="View only.">
          You can view this user's bank connections. You can only change your
          own.
        </Notice>
      ) : null}

      {pollNotice ? (
        <Notice>
          {pollNotice}{" "}
          <button
            type="button"
            className="link-small"
            onClick={() => {
              setPollNotice(null);
              setPollNonce((value) => value + 1);
            }}
          >
            Retry
          </button>
        </Notice>
      ) : null}
      {actionError ? <Notice>{actionError}</Notice> : null}
      {error ? <Notice>{error}</Notice> : null}

      {reconnect ? (
        <ReconnectOpener
          token={reconnect.token}
          onReadyOpen={() => {}}
          onSuccess={() => {
            void completeReconnect(reconnect.itemId);
          }}
          onExit={(message) => {
            if (message) {
              setActionError(message);
            }
            setReconnect(null);
          }}
        />
      ) : null}

      {loading ? <p className="muted">Loading connections…</p> : null}

      {!loading && items.length === 0 ? (
        <section className="form-card">
          <p className="muted">No bank connections.</p>
          {readOnly ? null : (
            <div className="form-actions">
              <Link
                to={`/u/${userId}/onboarding`}
                className="btn btn-secondary"
              >
                Connect a bank
              </Link>
            </div>
          )}
        </section>
      ) : null}

      <div className="setup-grid">
        {items.map((item) => (
          <section key={item.id} className="panel setup-panel">
            <div className="panel-head">
              <h2 className="section-title">
                {item.institution_name || "Bank connection"}
              </h2>
              <span className="muted">Status: {statusLabel(item.status)}</span>
            </div>
            <p className="muted">
              Last checked by bank:{" "}
              {item.last_checked_at
                ? formatTimestamp(item.last_checked_at)
                : "not yet"}
            </p>
            <p className="muted">
              Last imported:{" "}
              {item.last_synced_at
                ? formatTimestamp(item.last_synced_at)
                : "not yet"}
            </p>
            {item.last_error ? <Notice>{item.last_error}</Notice> : null}

            <div className="table-card">
              <div className="table-wrap">
                <table className="data-table data-table-compact">
                  <thead>
                    <tr>
                      <th>Account</th>
                      <th>Mask</th>
                      <th>Status</th>
                    </tr>
                  </thead>
                  <tbody>
                    {item.accounts.map((account) => (
                      <tr key={account.plaid_account_id}>
                        <td>{account.name}</td>
                        <td>{account.mask || "—"}</td>
                        <td>
                          {account.supported ? (
                            account.mapped ? (
                              "Mapped"
                            ) : readOnly ? (
                              "Not mapped"
                            ) : (
                              <button
                                type="button"
                                className="link-small"
                                onClick={() =>
                                  setMapping({
                                    itemId: item.id,
                                    plaidAccountId: account.plaid_account_id,
                                    name: account.name,
                                    importFrom: daysAgo(90),
                                  })
                                }
                              >
                                Map account
                              </button>
                            )
                          ) : (
                            <span className="text-danger">
                              {account.unsupported_reason ||
                                "This account is not supported. Use CSV import for this account."}
                            </span>
                          )}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>

            {!readOnly && mapping?.itemId === item.id ? (
              <form
                className="form-card"
                onSubmit={(event) => {
                  event.preventDefault();
                  void saveMapping();
                }}
              >
                <div className="form-grid">
                  <label className="field">
                    <span className="field-label">Account name</span>
                    <input
                      type="text"
                      className="input input-compact"
                      value={mapping.name}
                      maxLength={60}
                      onChange={(event) =>
                        setMapping({ ...mapping, name: event.target.value })
                      }
                      required
                    />
                  </label>
                  <label className="field">
                    <span className="field-label">Import from</span>
                    <input
                      type="date"
                      className="input input-compact"
                      value={mapping.importFrom}
                      min={daysAgo(90)}
                      max={daysAgo(0)}
                      onChange={(event) =>
                        setMapping({
                          ...mapping,
                          importFrom: event.target.value,
                        })
                      }
                      required
                    />
                  </label>
                </div>
                <div className="form-actions">
                  <button
                    type="submit"
                    className="btn btn-primary btn-sm"
                    disabled={busyItemId === item.id}
                  >
                    {busyItemId === item.id ? "Saving…" : "Save account"}
                  </button>
                  <button
                    type="button"
                    className="btn btn-secondary btn-sm"
                    onClick={() => setMapping(null)}
                  >
                    Cancel
                  </button>
                </div>
              </form>
            ) : null}

            {readOnly ? null : (
              <div className="form-actions">
                <button
                  type="button"
                  className="btn btn-secondary btn-sm"
                  onClick={() => {
                    void startReconnect(item.id);
                  }}
                  disabled={busyItemId === item.id}
                >
                  {busyItemId === item.id && reconnect?.itemId !== item.id
                    ? "Working…"
                    : "Reconnect"}
                </button>
                <button
                  type="button"
                  className="btn btn-danger btn-sm"
                  onClick={() => {
                    void unlink(item.id);
                  }}
                  disabled={busyItemId === item.id}
                >
                  Unlink
                </button>
              </div>
            )}
          </section>
        ))}
      </div>
    </>
  );
}
