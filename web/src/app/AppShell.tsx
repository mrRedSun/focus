import { NavLink, Outlet, useLocation } from "react-router";
import { PersonSelect } from "@/features/people/PersonSelect";
import { cn } from "@/lib/utils";

const nav = [
  { to: "/", label: "Today" },
  { to: "/practice", label: "Practice" },
  { to: "/history", label: "History" },
  { to: "/devices", label: "Devices" },
  { to: "/groups", label: "Groups" },
  { to: "/collector", label: "Collector" },
  { to: "/about", label: "About" },
];

/** Pages that use wide screens; the header follows so both keep the same left edge. */
const widePages = ["/about"];

export function AppShell() {
  const { pathname } = useLocation();
  const wide = widePages.includes(pathname.replace(/\/+$/, ""));
  const width = wide ? "max-w-[107.5rem] min-[140rem]:max-w-[140rem]" : "max-w-5xl";
  return (
    <div className="min-h-svh">
      <header className="sticky top-0 z-10 border-b bg-background/95 backdrop-blur">
        <div className={cn("mx-auto flex items-center justify-between gap-3 px-4 py-3", width)}>
          <span className="font-semibold tracking-tight">focus</span>
          <PersonSelect />
        </div>
        <nav className={cn("mx-auto flex gap-1 overflow-x-auto px-2 pb-2", width)} aria-label="Main">
          {nav.map((item) => (
            <NavLink
              key={item.to}
              to={item.to}
              end={item.to === "/"}
              className={({ isActive }) =>
                cn(
                  "rounded-md px-3 py-1.5 text-sm whitespace-nowrap text-muted-foreground transition-colors hover:text-foreground",
                  isActive && "bg-muted font-medium text-foreground",
                )
              }
            >
              {item.label}
            </NavLink>
          ))}
        </nav>
      </header>
      <main className={cn("mx-auto px-4 py-6", width)}>
        <Outlet />
      </main>
    </div>
  );
}
