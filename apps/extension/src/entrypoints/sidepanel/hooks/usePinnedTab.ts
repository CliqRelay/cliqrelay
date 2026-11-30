import type { OutboxLifecycle, PinnedTab } from "@/models";

export type PinnedTabState = PinnedTab | null;

export const usePinnedTab = (lifecycle: OutboxLifecycle | undefined): PinnedTabState =>
  lifecycle?.pinnedTab ?? null;
