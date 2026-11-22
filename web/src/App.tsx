import { Navigate, Route, Routes } from "react-router-dom";
import { LegacyRedirect, UserLayout } from "./components/UserLayout";
import { useSession } from "./hooks/useSession";
import { ConnectionsPage } from "./pages/ConnectionsPage";
import { DashboardPage } from "./pages/DashboardPage";
import { ImportsPage } from "./pages/ImportsPage";
import { OnboardingPage } from "./pages/OnboardingPage";
import { NotFoundPage } from "./pages/NotFoundPage";
import { ReviewPage } from "./pages/ReviewPage";
import { TransactionFormPage } from "./pages/TransactionFormPage";
import { TransactionsPage } from "./pages/TransactionsPage";

export function App() {
  return (
    <Routes>
      <Route path="/u/:userId" element={<UserLayout />}>
        <Route index element={<Navigate to="dashboard" replace />} />
        <Route path="dashboard" element={<DashboardPage />} />
        <Route path="transactions" element={<TransactionsPage />} />
        <Route
          path="transactions/new"
          element={<TransactionFormPage mode="new" />}
        />
        <Route
          path="transactions/:id/edit"
          element={<TransactionFormPage mode="edit" />}
        />
        <Route path="review" element={<ReviewPage />} />
        <Route path="setup" element={<Navigate to="../review" replace />} />
        <Route path="imports" element={<ImportsRoute />} />
        <Route path="connections" element={<ConnectionsRoute />} />
        <Route path="onboarding" element={<OnboardingPage />} />
        <Route path="*" element={<NotFoundPage />} />
      </Route>
      <Route path="*" element={<LegacyRedirect />} />
    </Routes>
  );
}

function ConnectionsRoute() {
  const session = useSession();
  if (session && !session.connections_enabled) {
    return <Navigate to="../imports" replace />;
  }
  return <ConnectionsPage />;
}

function ImportsRoute() {
  const session = useSession();
  if (session?.connections_enabled) {
    return <Navigate to="../connections" replace />;
  }
  return <ImportsPage />;
}
