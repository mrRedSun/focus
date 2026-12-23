import type { DomainClass } from "./types";

/** The domain classes in the order and with the names the dashboard shows. */
export const domainClasses: { value: DomainClass; label: string }[] = [
  { value: "strong", label: "Strong (bytes count)" },
  { value: "shared", label: "Shared (presence only)" },
  { value: "exempt_marker", label: "Exempt marker" },
  { value: "cohosted", label: "Co-hosted (teaches addresses)" },
];
