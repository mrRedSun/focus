import { Link } from "react-router";
import { PageHeader } from "./PageHeader";

export function NotFound() {
  return (
    <>
      <PageHeader title="Not found" />
      <Link to="/" className="text-sm underline underline-offset-4">
        Back to today
      </Link>
    </>
  );
}
