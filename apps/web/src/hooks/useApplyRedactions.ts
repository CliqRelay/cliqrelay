import { useQueryClient } from "@tanstack/react-query";

import { api, type ApplyRedactionsRequest } from "@repo/api-client";

import { stepsQueryKey } from "@/constants/steps";
import { toast } from "@/lib/toast";
import { getCsrfTokenHeader } from "@/utils/http.utils";

export function useApplyRedactions(guideId: string) {
  const queryClient = useQueryClient();

  const apply = api.mediaAssets.useApplyMediaAssetRedactions({
    mutation: {
      onSuccess: () => {
        queryClient.invalidateQueries({ queryKey: stepsQueryKey(guideId) });
        queryClient.invalidateQueries({
          queryKey: api.guides.getGetGuideByIdQueryKey(guideId),
        });
        toast.success("Redactions applied");
      },
      onError: (error) => {
        toast.error("Error", {
          description: error instanceof Error ? error.message : "Failed to apply redactions",
        });
      },
    },
    request: {
      credentials: "include",
      headers: {
        ...getCsrfTokenHeader(),
      },
    },
  });

  const applyRedactions = (mediaAssetId: string, data: ApplyRedactionsRequest) =>
    apply.mutateAsync({ id: mediaAssetId, data });

  return { applyRedactions, isApplying: apply.isPending };
}
