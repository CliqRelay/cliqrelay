import { createFileRoute, redirect } from "@tanstack/react-router";

import { resolveNotFoundRedirectTarget } from "@/lib/not-found-redirect";

export const Route = createFileRoute("/$")({
  beforeLoad: async () => {
    throw redirect({ to: await resolveNotFoundRedirectTarget() });
  },
  component: NotFoundPage,
});

function NotFoundPage() {
  return null;
}
