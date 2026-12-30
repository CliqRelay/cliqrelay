import { useQueryClient } from "@tanstack/react-query";

import { api, type Guide } from "@repo/api-client";

import { toast } from "@/lib/toast";
import { mergeGuideMetadataUpdates } from "@/models/guides";
import { updateGuide } from "@/server-fns/guides";
import { invalidateGuideLists, updateCachedGuide } from "@/utils/guides-cache.utils";

export type GuideUpdates = {
  title?: string;
  description?: string | null;
  metadata?: Record<string, unknown> | null;
};

export function useUpdateGuide(
  guideId: string,
  refetchGuide: () => Promise<Guide | null | undefined>,
): { handleUpdateGuide: (updates: GuideUpdates) => Promise<boolean> } {
  const queryClient = useQueryClient();
  const guideQueryKey = api.guides.getGetGuideByIdQueryKey(guideId);

  const handleUpdateGuide = async (updates: GuideUpdates): Promise<boolean> => {
    let rollbackOptimisticUpdate: (() => void) | undefined;

    try {
      if (!guideId) {
        return false;
      }

      let effectiveUpdates = updates;
      if (updates.metadata !== undefined) {
        const freshGuide =
          (await refetchGuide()) ??
          queryClient.getQueryData<{ guide?: Guide | null }>(guideQueryKey)?.guide;
        effectiveUpdates = {
          ...updates,
          metadata: mergeGuideMetadataUpdates(
            freshGuide?.metadata as Record<string, unknown> | null | undefined,
            updates.metadata,
          ),
        };
      }

      if (updates.title !== undefined || updates.description !== undefined) {
        await queryClient.cancelQueries({ queryKey: guideQueryKey });
        const previousGuide =
          queryClient.getQueryData<{ guide?: Guide | null }>(guideQueryKey)?.guide ?? null;
        if (previousGuide) {
          rollbackOptimisticUpdate = () => {
            updateCachedGuide(queryClient, guideId, (prev) => ({
              ...prev,
              ...(updates.title !== undefined && prev.title === updates.title
                ? { title: previousGuide.title }
                : {}),
              ...(updates.description !== undefined && prev.description === updates.description
                ? { description: previousGuide.description }
                : {}),
            }));
          };
          updateCachedGuide(queryClient, guideId, (prev) => ({
            ...prev,
            ...(updates.title !== undefined ? { title: updates.title } : {}),
            ...(updates.description !== undefined ? { description: updates.description } : {}),
          }));
        }
      }

      const updatedGuide = await updateGuide({
        data: {
          guideId,
          input: effectiveUpdates,
        },
      });
      if (!updatedGuide) {
        rollbackOptimisticUpdate?.();
        toast.error("Error", { description: "Failed to save" });
        return false;
      }
      if (
        updates.title !== undefined ||
        updates.description !== undefined ||
        updates.metadata !== undefined
      ) {
        updateCachedGuide(queryClient, guideId, (prev) => ({
          ...prev,
          ...(updates.title !== undefined ? { title: updatedGuide.title } : {}),
          ...(updates.description !== undefined ? { description: updatedGuide.description } : {}),
          ...(updates.metadata !== undefined ? { metadata: updatedGuide.metadata } : {}),
          isStarred: prev.isStarred,
          creator: updatedGuide.creator ?? prev.creator,
        }));
      }
      invalidateGuideLists(queryClient);
      return true;
    } catch (error) {
      rollbackOptimisticUpdate?.();
      toast.error("Error", {
        description: error instanceof Error ? error.message : "Failed to save",
      });
      return false;
    }
  };

  return { handleUpdateGuide };
}
