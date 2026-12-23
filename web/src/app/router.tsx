import { createBrowserRouter } from "react-router";
import { AppShell } from "./AppShell";
import { NotFound } from "./NotFound";

// Pages load on demand so the first paint only needs the shell.
export const router = createBrowserRouter([
  {
    element: <AppShell />,
    children: [
      { index: true, lazy: async () => ({ Component: (await import("@/features/today/TodayPage")).TodayPage }) },
      { path: "practice", lazy: async () => ({ Component: (await import("@/features/practice/PracticePage")).PracticePage }) },
      { path: "history", lazy: async () => ({ Component: (await import("@/features/history/HistoryPage")).HistoryPage }) },
      { path: "devices", lazy: async () => ({ Component: (await import("@/features/devices/DevicesPage")).DevicesPage }) },
      { path: "groups", lazy: async () => ({ Component: (await import("@/features/groups/GroupsPage")).GroupsPage }) },
      { path: "collector", lazy: async () => ({ Component: (await import("@/features/collector/CollectorPage")).CollectorPage }) },
      { path: "about", lazy: async () => ({ Component: (await import("@/features/about/AboutPage")).AboutPage }) },
      { path: "*", element: <NotFound /> },
    ],
  },
]);
