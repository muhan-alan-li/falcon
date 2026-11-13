import { Navigate, Route, Routes } from "react-router-dom";
import { Layout } from "./components/Layout";
import { DashboardPage } from "./pages/DashboardPage";
import { TransactionsPage } from "./pages/TransactionsPage";
import { TransactionFormPage } from "./pages/TransactionFormPage";
import { SetupPage } from "./pages/SetupPage";
import { ImportsPage } from "./pages/ImportsPage";
import { NotFoundPage } from "./pages/NotFoundPage";

export function App() {
  return (
    <Layout>
      <Routes>
        <Route path="/" element={<Navigate to="/dashboard" replace />} />
        <Route path="/dashboard" element={<DashboardPage />} />
        <Route path="/transactions" element={<TransactionsPage />} />
        <Route path="/transactions/new" element={<TransactionFormPage mode="new" />} />
        <Route path="/transactions/:id/edit" element={<TransactionFormPage mode="edit" />} />
        <Route path="/setup" element={<SetupPage />} />
        <Route path="/labels" element={<Navigate to="/setup" replace />} />
        <Route path="/budgets" element={<Navigate to="/setup" replace />} />
        <Route path="/accounts" element={<Navigate to="/setup" replace />} />
        <Route path="/reports" element={<Navigate to="/dashboard" replace />} />
        <Route path="/imports" element={<ImportsPage />} />
        <Route path="*" element={<NotFoundPage />} />
      </Routes>
    </Layout>
  );
}
