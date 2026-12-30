import { Activity, useEffect } from "react";

import type { Guide } from "@repo/api-client";

import { GuideEditorWidgetPanel } from "../widgets/guide-editor-widget-panel";
import { GuideHeader } from "./guide-header";
import { GuideWorkflowEditMode } from "./guide-workflow-edit-mode";
import { GuideWorkflowViewMode } from "./guide-workflow-view-mode";
import { useGuideStepMutations } from "@/hooks/useGuideStepMutations";
import { useRevealStep } from "@/hooks/useRevealStep";
import { useStepEditor } from "@/hooks/useStepEditor";
import { getStepGuideDomains } from "@/models/guides";
import { useEditorStore } from "@/stores";

type MediaReplace = {
  handleReplaceMedia: (stepId: string, file: File) => Promise<void>;
  replacingStepIds: string[];
};

type Props = {
  guide: Guide;
  mode: "view" | "edit";
  canEdit?: boolean;
  onModeChange?: (mode: "view" | "edit") => void;
  onUpdateGuide?: (updates: {
    title?: string;
    description?: string | null;
    metadata?: Record<string, unknown> | null;
  }) => Promise<boolean> | void;
  mediaReplace: MediaReplace;
};

export function GuideEditor({ guide, mode, canEdit = true, onUpdateGuide, mediaReplace }: Props) {
  const {
    steps,
    totalSteps,
    selectedStepId,
    isLoading: stepsLoading,
    hasNextPage,
    isFetchingNextPage,
    fetchNextPage,
    selectStep,
  } = useStepEditor(guide.id);

  const { handleAddStepWithType, handleSave, handleDelete, handleDuplicate, handleReorder } =
    useGuideStepMutations(guide.id);
  const { handleReplaceMedia, replacingStepIds } = mediaReplace;
  const revealStep = useRevealStep(selectStep);

  const resetEditor = useEditorStore((state) => state.reset);
  const stepsViewMode = useEditorStore((state) => state.stepsViewMode);

  useEffect(() => {
    resetEditor();
  }, [guide.id, mode, resetEditor]);

  return (
    <>
      <Activity mode={mode === "edit" ? "visible" : "hidden"}>
        {canEdit && (
          <GuideEditorWidgetPanel
            guide={guide}
            steps={steps}
            stepsLoading={stepsLoading}
            selectedStepId={selectedStepId}
            onSelectStep={selectStep}
            hasNextPage={hasNextPage}
            isFetchingNextPage={isFetchingNextPage}
            onLoadMore={fetchNextPage}
            onReorderSteps={handleReorder}
            onRevealStep={revealStep}
          />
        )}
      </Activity>

      <div className="mx-auto flex w-full max-w-4xl flex-col gap-4">
        <GuideHeader
          guide={guide}
          isEditMode={mode === "edit"}
          stepCount={totalSteps}
          stepDomains={getStepGuideDomains(steps)}
          onUpdateGuide={mode === "edit" ? onUpdateGuide : undefined}
        />

        <div className="h-px bg-linear-to-r from-transparent via-slate-200 to-transparent" />

        <Activity mode={mode === "edit" ? "visible" : "hidden"}>
          <GuideWorkflowEditMode
            steps={steps}
            viewMode={stepsViewMode}
            stepsLoading={stepsLoading}
            hasNextPage={hasNextPage}
            isFetchingNextPage={isFetchingNextPage}
            onLoadMore={fetchNextPage}
            selectedStepId={selectedStepId}
            onSelectStep={selectStep}
            onUpdateStep={handleSave}
            onAddStepWithType={(type) => handleAddStepWithType(type, selectStep)}
            onAddStepBeforeWithType={(stepId, type) =>
              handleAddStepWithType(type, selectStep, stepId)
            }
            onDeleteStep={(stepId) => handleDelete(stepId, selectedStepId, selectStep)}
            onDuplicateStep={(stepId) => handleDuplicate(stepId)}
            onReplaceStepMedia={handleReplaceMedia}
            replacingStepIds={replacingStepIds}
            onReorderSteps={handleReorder}
          />
        </Activity>

        <Activity mode={mode === "view" ? "visible" : "hidden"}>
          <GuideWorkflowViewMode
            steps={steps}
            stepsLoading={stepsLoading}
            hasNextPage={hasNextPage}
            isFetchingNextPage={isFetchingNextPage}
            onLoadMore={fetchNextPage}
          />
        </Activity>
      </div>
    </>
  );
}
