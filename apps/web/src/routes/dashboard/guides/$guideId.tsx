import { useState } from "react";

import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link } from "@tanstack/react-router";

import { ArrowLeft, Eye, PenLine } from "lucide-react";

import { api, type Guide } from "@repo/api-client";
import {
  getGuideDomains,
  getGuideExcludedDomains,
  getGuideLogo,
  setGuideDomains,
  setGuideExcludedDomains,
  setGuideLogo,
} from "@repo/data-commons";
import { ExtensionSlot } from "@repo/extensions-sdk";

import { GuideEditor } from "@/components/editor/guides/guide-editor";
import { GuideActionsDropdown } from "@/components/guides/guide-actions-dropdown";
import { GuideStatusBadge } from "@/components/guides/guide-status-badge";
import { StarButton } from "@/components/guides/star-button";
import { useToggleStar } from "@/components/guides/use-toggle-star";
import { Button } from "@/components/ui/button";
import { Separator } from "@/components/ui/separator";
import { Skeleton } from "@/components/ui/skeleton";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { ExtensionSlotKeys } from "@/constants/extension-slots";
import { useStepMediaReplace } from "@/hooks/useStepMediaReplace";
import { toast } from "@/lib/toast";
import { updateGuide } from "@/server-fns/guides";
import { useOrgStore } from "@/stores";
import { invalidateGuideLists } from "@/utils/guides-cache.utils";

export const Route = createFileRoute("/dashboard/guides/$guideId")({
  component: GuideDetailPage,
  beforeLoad: async () => {
    return { hideSiteHeader: true };
  },
  notFoundComponent: GuideNotFound,
});

function GuideNotFound() {
  return (
    <div className="flex items-center justify-center p-12">
      <div className="text-center">
        <h1 className="mb-2 text-2xl font-bold">Guide not found</h1>
        <p className="mb-4 text-sm text-muted-foreground">
          The guide you are looking for does not exist.
        </p>
        <Button asChild variant="outline">
          <Link to="/dashboard/guides">
            <ArrowLeft className="mr-2 h-4 w-4" />
            Back to guides
          </Link>
        </Button>
      </div>
    </div>
  );
}

function GuideDetailSkeleton() {
  return (
    <div className="flex flex-col">
      <header className="sticky top-0 z-10 flex flex-col border-b bg-background">
        <div className="flex items-center gap-3 px-4 py-3">
          <Skeleton className="h-8 w-20" />
          <Separator orientation="vertical" className="h-5" />
          <div className="flex flex-1 items-center gap-3">
            <Skeleton className="h-6 w-64" />
            <Skeleton className="h-5 w-16 rounded-full" />
            <Skeleton className="h-5 w-5 rounded-full" />
          </div>
          <div className="flex items-center gap-2">
            <Skeleton className="h-8 w-24 rounded-md" />
            <Skeleton className="h-8 w-8 rounded-md" />
          </div>
        </div>
      </header>
      <div className="p-6">
        <div className="mx-auto flex w-full max-w-4xl flex-col gap-4">
          <div className="mb-6 space-y-4">
            <Skeleton className="h-9 w-3/4" />
            <Skeleton className="h-5 w-full" />
            <div className="flex items-center gap-4 text-sm">
              <Skeleton className="h-4 w-24" />
              <Skeleton className="h-4 w-20" />
              <Skeleton className="h-4 w-16" />
            </div>
          </div>
          <div className="h-px bg-linear-to-r from-transparent via-slate-200 to-transparent" />
          <div className="mt-10 flex flex-col gap-6">
            {Array.from({ length: 3 }).map((_, i) => (
              <div key={i} className="space-y-3 rounded-lg border p-4">
                <div className="flex items-center gap-3">
                  <Skeleton className="size-4" />
                  <Skeleton className="h-5 w-6 rounded-full" />
                  <Skeleton className="h-4 w-16" />
                  <Skeleton className="h-4 w-32" />
                </div>
                <Skeleton className="h-32 w-full rounded-md" />
              </div>
            ))}
          </div>
        </div>
      </div>
    </div>
  );
}

function GuideDetailPage() {
  const { guideId } = Route.useParams();
  const queryClient = useQueryClient();
  const { toggleStar } = useToggleStar();
  const { handleReplaceMedia, replacingStepIds } = useStepMediaReplace(guideId);

  const currentMemberRole = useOrgStore((s) => s.currentMember?.role);

  const [mode, setMode] = useState<"view" | "edit">("view");
  const canEdit = !!currentMemberRole && currentMemberRole !== "viewer";

  const guideQuery = api.guides.useGetGuideById(guideId, {
    request: { credentials: "include" },
  });

  const guide = guideQuery.data?.guide ?? null;
  const currentGuide = guide;

  const updateCachedGuide = (updater: (prev: Guide) => Guide) => {
    queryClient.setQueryData(api.guides.getGetGuideByIdQueryKey(guideId), (old: unknown) => {
      const prev = (old as { guide?: Guide | null } | undefined)?.guide;
      if (!prev) {
        return old;
      }
      return { guide: updater(prev) };
    });
  };

  const handleUpdateGuide = async (updates: {
    title?: string;
    description?: string | null;
    metadata?: Record<string, unknown> | null;
  }): Promise<boolean> => {
    try {
      if (!currentGuide?.id) {
        return false;
      }

      let effectiveUpdates = updates;
      if (updates.metadata !== undefined) {
        const freshGuide = (await guideQuery.refetch()).data?.guide ?? currentGuide;
        let nextMetadata = freshGuide.metadata as Record<string, unknown> | null | undefined;
        if (!updates.metadata) {
          nextMetadata = setGuideLogo(nextMetadata, null);
        } else {
          if ("logo" in updates.metadata) {
            nextMetadata = setGuideLogo(nextMetadata, getGuideLogo(updates.metadata));
          }
          if ("domains" in updates.metadata) {
            nextMetadata = setGuideDomains(nextMetadata, getGuideDomains(updates.metadata));
          }
          if ("excludedDomains" in updates.metadata || "excluded_domains" in updates.metadata) {
            nextMetadata = setGuideExcludedDomains(
              nextMetadata,
              getGuideExcludedDomains(updates.metadata),
            );
          }
        }
        effectiveUpdates = {
          ...updates,
          metadata: nextMetadata ?? null,
        };
      }

      const updatedGuide = await updateGuide({
        data: {
          guideId: currentGuide.id,
          input: effectiveUpdates,
        },
      });
      if (!updatedGuide) {
        return false;
      }
      if (
        updates.title !== undefined ||
        updates.description !== undefined ||
        updates.metadata !== undefined
      ) {
        queryClient.setQueryData(
          api.guides.getGetGuideByIdQueryKey(currentGuide.id),
          (old: unknown) => {
            const prev = (old as { guide?: Guide | null } | undefined)?.guide ?? currentGuide;
            const mergedGuide: Guide = {
              ...prev,
              ...(updates.title !== undefined ? { title: updatedGuide.title } : {}),
              ...(updates.description !== undefined
                ? { description: updatedGuide.description }
                : {}),
              ...(updates.metadata !== undefined ? { metadata: updatedGuide.metadata } : {}),
              isStarred: prev.isStarred,
              creator: updatedGuide.creator ?? prev.creator,
            };
            return { guide: mergedGuide };
          },
        );
      }
      invalidateGuideLists(queryClient);
      return true;
    } catch (error) {
      toast.error("Error", {
        description: error instanceof Error ? error.message : "Failed to save",
      });
      return false;
    }
  };

  const toggleStarred = () => {
    if (!currentGuide) {
      return;
    }
    updateCachedGuide((prev) => ({ ...prev, isStarred: !prev.isStarred }));
  };

  const handleStarToggle = async () => {
    if (!currentGuide?.id) {
      return;
    }

    toggleStarred();
    const toggled = await toggleStar(currentGuide);
    if (!toggled) {
      toggleStarred();
    }
  };

  if (guideQuery.isPending) {
    return <GuideDetailSkeleton />;
  }

  if (!guide) {
    return <GuideNotFound />;
  }

  return (
    <div className="flex flex-col">
      <ExtensionSlot
        name={ExtensionSlotKeys.GUIDE_DETAIL_VIEW_TRACKER}
        props={{
          guideId: guide.id,
          status: guide.status,
          creatorId: guide.creatorId,
        }}
      />
      <header className="sticky top-0 z-10 flex flex-col border-b bg-background">
        <div className="flex items-center gap-3 px-4 py-3">
          <Button asChild variant="ghost" size="sm">
            <Link to="/dashboard/guides">
              <ArrowLeft className="h-4 w-4" />
              <span className="sr-only sm:not-sr-only sm:ml-1">Back</span>
            </Link>
          </Button>

          <Separator orientation="vertical" className="h-5" />

          <div className="flex flex-1 items-center gap-3">
            <h1 className="truncate text-lg font-bold">{currentGuide?.title}</h1>
            {currentGuide && <GuideStatusBadge status={currentGuide.status} />}
            {currentGuide && (
              <StarButton isStarred={currentGuide.isStarred} onToggle={handleStarToggle} />
            )}
          </div>

          {canEdit && currentGuide && (
            <>
              <ToggleGroup
                type="single"
                value={mode}
                onValueChange={(value) => {
                  if (value === "view" || value === "edit") {
                    setMode(value);
                  }
                }}
                variant="outline"
                size="sm"
              >
                <ToggleGroupItem value="view" className="gap-1.5">
                  <Eye className="h-3.5 w-3.5" />
                  View
                </ToggleGroupItem>
                <ToggleGroupItem value="edit" className="gap-1.5">
                  <PenLine className="h-3.5 w-3.5" />
                  Edit
                </ToggleGroupItem>
              </ToggleGroup>

              <GuideActionsDropdown guide={guide} replacingStepIds={replacingStepIds} />
            </>
          )}
        </div>
      </header>

      <div className="p-6">
        {currentGuide && (
          <GuideEditor
            guide={currentGuide}
            mode={mode}
            canEdit={canEdit}
            onModeChange={setMode}
            onUpdateGuide={handleUpdateGuide}
            mediaReplace={{ handleReplaceMedia, replacingStepIds }}
          />
        )}
      </div>
    </div>
  );
}
