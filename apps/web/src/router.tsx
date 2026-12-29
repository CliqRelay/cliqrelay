import type { QueryClient } from "@tanstack/react-query";
import { createRouter as createTanStackRouter } from "@tanstack/react-router";
import { setupRouterSsrQueryIntegration } from "@tanstack/react-router-ssr-query";

import { extensionRegistry } from "@repo/extensions-sdk";

import { useNotFoundRedirect } from "./hooks/useNotFoundRedirect";
import { getContext } from "./integrations/tanstack-query/RootProvider";
import type { AppUser } from "./models/auth";
import { routeTree } from "./routeTree.gen";

await import("virtual:extensions");
extensionRegistry.freeze();

export interface MyRouterContext {
  queryClient: QueryClient;
  user: AppUser | null;
  activeTeamId: string | null;
  teams: Array<{ id: string; name: string }>;
  hideSiteHeader?: boolean;
}

function NotFoundRedirect() {
  useNotFoundRedirect();

  return null;
}

export function getRouter() {
  const context = getContext();

  const router = createTanStackRouter({
    routeTree,
    context,
    scrollRestoration: true,
    defaultPreload: false,
    defaultPreloadStaleTime: 0,
    defaultNotFoundComponent: NotFoundRedirect,
  });

  setupRouterSsrQueryIntegration({ router, queryClient: context.queryClient });

  return router;
}

declare module "@tanstack/react-router" {
  interface Register {
    router: ReturnType<typeof getRouter>;
  }
}
