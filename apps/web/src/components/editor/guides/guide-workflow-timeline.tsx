import { useEffect, useRef } from "react";

import { closestCorners, DndContext, DragOverlay } from "@dnd-kit/core";
import {
  rectSortingStrategy,
  SortableContext,
  verticalListSortingStrategy,
} from "@dnd-kit/sortable";
import { PlusIcon } from "lucide-react";
import { LayoutGroup, motion, useReducedMotion } from "motion/react";

import type { Step } from "@repo/api-client";

import { StepDragOverlay } from "../steps/step-drag-overlay";
import { StepEditCard } from "../steps/step-edit-card";
import { StepEditDialog } from "../steps/step-edit-dialog";
import { StepGridCard } from "../steps/step-grid-card";
import { StepTypeDock } from "../steps/step-type-dock";
import { GuideStepsLoadMore } from "./guide-steps-load-more";
import { Button } from "@/components/ui/button";
import { EDITOR_POINTER_IGNORE_SELECTOR } from "@/constants/editor";
import { useStepReorder } from "@/hooks/useStepReorder";
import { SPRING_LAYOUT } from "@/lib/ease";
import { cn } from "@/lib/utils";
import { getStepTitle, type StepTypeOption, type StepsViewMode } from "@/models";
import { useEditorStore } from "@/stores";

type Props = {
  steps: Step[];
  viewMode?: StepsViewMode;
  hasNextPage?: boolean;
  isFetchingNextPage?: boolean;
  onLoadMore?: () => void;
  selectedStepId?: string | null;
  onSelectStep?: (stepId: string | null) => void;
  onUpdateStep?: (stepId: string, updates: Record<string, unknown>) => void;
  onAddStepWithType?: (type: StepTypeOption) => void;
  onAddStepBeforeWithType?: (stepId: string, type: StepTypeOption) => void;
  onDeleteStep?: (stepId: string) => void;
  onDuplicateStep?: (stepId: string) => void;
  onReplaceStepMedia?: (stepId: string, file: File) => void;
  replacingStepIds?: string[];
  onReorderSteps?: (
    targetStepId: string,
    prevStepId: string | null,
    nextStepId: string | null,
  ) => void;
};

// Radix portals (Select, DropdownMenu, Tooltip, ...) render outside the timeline but belong to it
export function GuideWorkflowTimeline({
  steps,
  viewMode = "list",
  hasNextPage = false,
  isFetchingNextPage = false,
  onLoadMore,
  selectedStepId,
  onSelectStep,
  onUpdateStep,
  onAddStepWithType,
  onAddStepBeforeWithType,
  onDeleteStep,
  onDuplicateStep,
  onReplaceStepMedia,
  replacingStepIds = [],
  onReorderSteps,
}: Props) {
  const sortedSteps = [...steps];
  const stepsMap = new Map(
    steps.filter((step) => step.type === "interaction").map((step, index) => [step.id, index + 1]),
  );

  const timelineRef = useRef<HTMLDivElement>(null);
  const editingStepId = useEditorStore((state) => state.editingStepId);
  const setEditingStepId = useEditorStore((state) => state.setEditingStepId);
  const prefersReducedMotion = useReducedMotion();

  const isGrid = viewMode === "grid";
  const editingStep = editingStepId
    ? (sortedSteps.find((step) => step.id === editingStepId) ?? null)
    : null;
  const editingStepNumber = editingStep
    ? (stepsMap.get(editingStep.id) ??
      sortedSteps.findIndex((step) => step.id === editingStep.id) + 1)
    : 0;

  const { activeId, sensors, handleDragStart, handleDragEnd, handleDragCancel } = useStepReorder({
    steps: sortedSteps,
    onReorder: onReorderSteps,
  });

  useEffect(() => {
    if (!selectedStepId) return;

    const handleClickOutside = (e: MouseEvent) => {
      const target = e.target as Element;
      if (
        timelineRef.current &&
        !timelineRef.current.contains(target) &&
        !target.closest(EDITOR_POINTER_IGNORE_SELECTOR)
      ) {
        onSelectStep?.(null);
      }
    };

    document.addEventListener("mousedown", handleClickOutside);

    return () => {
      document.removeEventListener("mousedown", handleClickOutside);
    };
  }, [selectedStepId, onSelectStep]);

  const handleOpenStep = (stepId: string) => {
    setEditingStepId(stepId);
    onSelectStep?.(stepId);
  };

  const handleEditDialogOpenChange = (open: boolean) => {
    if (open) {
      return;
    }

    setEditingStepId(null);
    onSelectStep?.(null);
  };

  const handleDeleteEditingStep = (stepId: string) => {
    setEditingStepId(null);
    onDeleteStep?.(stepId);
  };

  return (
    <>
      <DndContext
        sensors={sensors}
        collisionDetection={closestCorners}
        onDragStart={handleDragStart}
        onDragEnd={handleDragEnd}
        onDragCancel={handleDragCancel}
      >
        <SortableContext
          items={sortedSteps.map((s) => s.id)}
          strategy={isGrid ? rectSortingStrategy : verticalListSortingStrategy}
        >
          <div
            ref={timelineRef}
            data-steps-view={viewMode}
            className={cn(
              "relative mt-10",
              isGrid ? "grid gap-6 sm:grid-cols-2 lg:grid-cols-3" : "flex flex-col gap-6",
            )}
          >
            <LayoutGroup>
              {sortedSteps.map((step, index) => (
                <motion.div
                  key={step.id}
                  layout={!prefersReducedMotion && activeId === null}
                  transition={SPRING_LAYOUT}
                  className={isGrid ? "group relative h-full min-w-0" : "flex flex-col gap-6"}
                >
                  {isGrid ? (
                    <>
                      <StepGridCard
                        step={step}
                        stepNumber={stepsMap.get(step.id) ?? index + 1}
                        selectedStepId={selectedStepId}
                        onOpen={handleOpenStep}
                      />
                      {onAddStepBeforeWithType && (
                        <div className="absolute top-2 right-2 z-10 opacity-0 transition-opacity group-hover:opacity-100 focus-within:opacity-100">
                          <StepTypeDock onSelect={(type) => onAddStepBeforeWithType(step.id, type)}>
                            <Button
                              type="button"
                              variant="outline"
                              size="icon-xs"
                              aria-label={`Add step before ${getStepTitle(step, stepsMap.get(step.id) ?? index + 1)}`}
                              className="rounded-full bg-background shadow-sm"
                            >
                              <PlusIcon className="h-3.5 w-3.5" />
                            </Button>
                          </StepTypeDock>
                        </div>
                      )}
                    </>
                  ) : (
                    <StepEditCard
                      step={step}
                      stepNumber={stepsMap.get(step.id) ?? index + 1}
                      selectedStepId={selectedStepId}
                      isReplacing={replacingStepIds.includes(step.id)}
                      actions={{
                        onSelect: onSelectStep,
                        onUpdate: onUpdateStep,
                        onDelete: onDeleteStep,
                        onDuplicate: onDuplicateStep,
                        onReplaceMedia: onReplaceStepMedia,
                        onAddStepBeforeWithType: onAddStepBeforeWithType,
                      }}
                    />
                  )}
                </motion.div>
              ))}
            </LayoutGroup>

            {onLoadMore && (
              <div className={isGrid ? "col-span-full" : undefined}>
                <GuideStepsLoadMore
                  hasNextPage={hasNextPage}
                  isFetchingNextPage={isFetchingNextPage}
                  onLoadMore={onLoadMore}
                  disabled={activeId !== null}
                />
              </div>
            )}

            {onAddStepWithType && !hasNextPage && (
              <div className={isGrid ? "col-span-full" : undefined}>
                <StepTypeDock onSelect={(type) => onAddStepWithType(type)}>
                  <div className="flex w-full flex-row pl-6">
                    <Button
                      variant="outline"
                      size="sm"
                      className="w-full border-dashed bg-background text-muted-foreground hover:text-foreground"
                    >
                      <PlusIcon className="mr-1 h-4 w-4" />
                      Add Step
                    </Button>
                  </div>
                </StepTypeDock>
              </div>
            )}
          </div>
        </SortableContext>
        <DragOverlay>
          {activeId
            ? (() => {
                const activeStep = sortedSteps.find((s) => s.id === activeId);
                const activeIndex = sortedSteps.findIndex((s) => s.id === activeId);
                if (!activeStep) return null;
                return (
                  <StepDragOverlay
                    step={activeStep}
                    stepNumber={stepsMap.get(activeStep.id) ?? activeIndex + 1}
                    viewMode={viewMode}
                  />
                );
              })()
            : null}
        </DragOverlay>
      </DndContext>

      <StepEditDialog
        step={editingStep}
        stepNumber={editingStepNumber}
        open={editingStepId !== null && isGrid && editingStep !== null}
        onOpenChange={handleEditDialogOpenChange}
        onUpdateStep={onUpdateStep}
        onDeleteStep={handleDeleteEditingStep}
        onDuplicateStep={onDuplicateStep}
        onReplaceMedia={onReplaceStepMedia}
        isReplacing={editingStep ? replacingStepIds.includes(editingStep.id) : false}
      />
    </>
  );
}
