import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { usePlaidLink } from "react-plaid-link";
import { api, apiErrorMessage } from "../api/client";
import type { PlaidAccountView, PlaidItemView } from "../api/types";
import { AccountCreatePane } from "../components/AccountCreatePane";
import { AccountEditPane } from "../components/AccountEditPane";
import { ManualAccountsPanel } from "../components/ManualAccountsPanel";
import { Notice } from "../components/Notice";
import { PageHead } from "../components/PageHead";
import { useDocumentTitle } from "../hooks/useDocumentTitle";
import { useQuery } from "../hooks/useQuery";
import { useSession } from "../hooks/useSession";
import { useUserId } from "../hooks/useUserId";
import { formatTimestamp } from "../lib/period";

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
  const [editingAccount, setEditingAccount] = useState<{
    itemId: number;
    account: PlaidAccountView;
  } | null>(null);
  const [creatingAccount, setCreatingAccount] = useState(false);
  const [createdNotice, setCreatedNotice] = useState(false);
  const [pollNonce, setPollNonce] = useState(0);
  const accounts = useQuery(
    (signal) => api.listAccounts(userId, signal),
    [userId],
  );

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
            <>
              <button
                type="button"
                className="btn btn-secondary"
                onClick={() => {
                  setCreatedNotice(false);
                  setCreatingAccount(true);
                }}
              >
                New account
              </button>
              <Link to={`/u/${userId}/onboarding`} className="btn btn-primary">
                Connect another bank
              </Link>
            </>
          )
        }
      />

      {readOnly ? (
        <Notice kind="ok" title="View only.">
          You can view this user's bank connections. You can only change your
          own.
        </Notice>
      ) : null}
      {createdNotice ? (
        <Notice kind="ok">
          Account created. You can add transactions to it.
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

      {accounts.error ? <Notice>{accounts.error}</Notice> : null}
      <ManualAccountsPanel accounts={accounts.data ?? []} />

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
              <h2
                className="section-title"
                title={item.institution_name || "Bank connection"}
              >
                {item.institution_name || "Bank connection"}
              </h2>
            </div>
            <p className="muted">
              Last imported:{" "}
              {item.last_synced_at
                ? formatTimestamp(item.last_synced_at)
                : "not yet"}
            </p>
            {item.last_error ? <Notice>{item.last_error}</Notice> : null}

            <div className="connection-accounts">
              <table className="data-table data-table-compact connection-table">
                <thead>
                  <tr>
                    <th>Account</th>
                    <th>Mask</th>
                  </tr>
                </thead>
                <tbody>
                  {item.accounts.map((account) => {
                    const editable =
                      !readOnly && (account.mapped || account.supported);
                    const status = !account.supported
                      ? "unsupported"
                      : account.mapped
                        ? "healthy"
                        : "pending";
                    const statusText =
                      status === "unsupported"
                        ? "Unsupported"
                        : status === "healthy"
                          ? "Healthy"
                          : "Not mapped";
                    return (
                      <tr key={account.plaid_account_id}>
                        <td>
                          <span className="account-cell">
                            <span
                              className={`status-dot status-dot-${status}`}
                              role="img"
                              aria-label={statusText}
                              title={
                                status === "unsupported"
                                  ? account.unsupported_reason || statusText
                                  : statusText
                              }
                            />
                            {editable ? (
                              <button
                                type="button"
                                className="account-name-button"
                                title={
                                  account.mapped
                                    ? "Edit account name"
                                    : "Map account"
                                }
                                onClick={() =>
                                  setEditingAccount({
                                    itemId: item.id,
                                    account,
                                  })
                                }
                              >
                                {account.name}
                              </button>
                            ) : (
                              <span className="account-name-static">
                                {account.name}
                              </span>
                            )}
                          </span>
                        </td>
                        <td>{account.mask || "—"}</td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>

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

      {editingAccount ? (
        <AccountEditPane
          itemId={editingAccount.itemId}
          account={editingAccount.account}
          onClose={() => setEditingAccount(null)}
          onSaved={() => {
            void load(undefined, true);
          }}
        />
      ) : null}
      {creatingAccount ? (
        <AccountCreatePane
          userId={userId}
          onClose={() => setCreatingAccount(false)}
          onSaved={() => {
            accounts.reload();
            setCreatedNotice(true);
          }}
        />
      ) : null}
    </>
  );
}
