import { Navigate, Route, Routes } from "react-router-dom";
import { LegacyRedirect, UserLayout } from "./components/UserLayout";
import { ConnectionsPage } from "./pages/ConnectionsPage";
import { DashboardPage } from "./pages/DashboardPage";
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
        <Route
          path="imports"
          element={<Navigate to="../transactions" replace />}
        />
        <Route path="connections" element={<ConnectionsPage />} />
        <Route path="onboarding" element={<OnboardingPage />} />
        <Route path="*" element={<NotFoundPage />} />
      </Route>
      <Route path="*" element={<LegacyRedirect />} />
    </Routes>
  );
}
