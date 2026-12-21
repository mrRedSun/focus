import { Link } from "react-router";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";

export function NoPeople() {
  return (
    <Alert>
      <AlertTitle>No people yet</AlertTitle>
      <AlertDescription>
        <span>
          Add a person and claim their devices on the{" "}
          <Link to="/devices" className="underline underline-offset-4">
            Devices
          </Link>{" "}
          page.
        </span>
      </AlertDescription>
    </Alert>
  );
}
