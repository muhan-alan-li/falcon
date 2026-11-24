import { Link } from "react-router-dom";
import { useDocumentTitle } from "../hooks/useDocumentTitle";

export function NotFoundPage() {
  useDocumentTitle("Not found");
  return (
    <section className="page-head error-page">
      <div>
        <h1 className="display">Not found</h1>
        <div className="page-actions">
          <Link to="/transactions" className="btn btn-secondary">
            Back to transactions
          </Link>
        </div>
      </div>
    </section>
  );
}
