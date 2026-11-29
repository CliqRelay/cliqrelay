import type { OutboxLifecycle, PinnedTab } from "@/models";

export type PinnedTabState = PinnedTab | null;

export const usePinnedTab = (lifecycle: OutboxLifecycle | undefined): PinnedTabState => {
  const pinnedTab = lifecycle?.pinnedTab;
  if (!pinnedTab) {
    return null;
  }

  return pinnedTab;
};
