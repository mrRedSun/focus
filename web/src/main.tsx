import { QueryClientProvider } from "@tanstack/react-query";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { RouterProvider } from "react-router";
import { createQueryClient } from "@/app/queryClient";
import { router } from "@/app/router";
import { SelectedPersonProvider } from "@/features/people/SelectedPersonProvider";
import "./index.css";

const root = document.getElementById("root");
if (!root) throw new Error("missing #root");

createRoot(root).render(
  <StrictMode>
    <QueryClientProvider client={createQueryClient()}>
      <SelectedPersonProvider>
        <RouterProvider router={router} />
      </SelectedPersonProvider>
    </QueryClientProvider>
  </StrictMode>,
);
