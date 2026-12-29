import { useEffect } from "react";

import { useNavigate } from "@tanstack/react-router";

import { resolveNotFoundRedirectTarget } from "@/lib/not-found-redirect";

export function useNotFoundRedirect(): void {
  const navigate = useNavigate();

  useEffect(() => {
    let cancelled = false;

    void resolveNotFoundRedirectTarget().then((to) => {
      if (!cancelled) {
        void navigate({ to, replace: true });
      }
    });

    return () => {
      cancelled = true;
    };
  }, [navigate]);
}
