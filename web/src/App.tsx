import { Navigate, Route, Routes } from "react-router-dom";
import { LegacyRedirect, SpaceLayout } from "./components/SpaceLayout";
import { DashboardPage } from "./pages/DashboardPage";
import { TransactionsPage } from "./pages/TransactionsPage";
import { TransactionFormPage } from "./pages/TransactionFormPage";
import { SetupPage } from "./pages/SetupPage";
import { ImportsPage } from "./pages/ImportsPage";
import { NotFoundPage } from "./pages/NotFoundPage";

export function App() {
  return (
    <Routes>
      <Route path="/s/:spaceId" element={<SpaceLayout />}>
        <Route index element={<Navigate to="dashboard" replace />} />
        <Route path="dashboard" element={<DashboardPage />} />
        <Route path="transactions" element={<TransactionsPage />} />
        <Route path="transactions/new" element={<TransactionFormPage mode="new" />} />
        <Route
          path="transactions/:id/edit"
          element={<TransactionFormPage mode="edit" />}
        />
        <Route path="setup" element={<SetupPage />} />
        <Route path="imports" element={<ImportsPage />} />
        <Route path="*" element={<NotFoundPage />} />
      </Route>
      <Route path="*" element={<LegacyRedirect />} />
    </Routes>
  );
}
