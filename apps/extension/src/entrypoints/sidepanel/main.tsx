import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { RouterProvider } from "@tanstack/react-router";

import ReactDOM from "react-dom/client";

import { getRouter } from "./router";
import { applyPreferredTheme } from "@/utils/theme";

applyPreferredTheme();

const queryClient = new QueryClient();
const router = getRouter(queryClient);

const rootElement = document.getElementById("app")!;

if (!rootElement.innerHTML) {
  const root = ReactDOM.createRoot(rootElement);
  root.render(
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  );
}
