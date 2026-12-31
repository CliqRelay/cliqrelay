import type { Step } from "@repo/api-client";

import { StepEditCard } from "./step-edit-card";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { cancelStepDebouncedSave, flushStepDebouncedSave } from "@/hooks/useDebouncedSave";
import { getStepTitle } from "@/models";

type Props = {
  step: Step | null;
  stepNumber: number;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onUpdateStep?: (stepId: string, updates: Record<string, unknown>) => void;
  onDeleteStep?: (stepId: string) => void;
  onDuplicateStep?: (stepId: string) => void;
  onReplaceMedia?: (stepId: string, file: File) => void;
  isReplacing?: boolean;
};

export function StepEditDialog({
  step,
  stepNumber,
  open,
  onOpenChange,
  onUpdateStep,
  onDeleteStep,
  onDuplicateStep,
  onReplaceMedia,
  isReplacing,
}: Props) {
  const title = step ? getStepTitle(step, stepNumber) : "Edit step";

  const handleOpenChange = (nextOpen: boolean) => {
    if (!nextOpen && step) {
      flushStepDebouncedSave(step.id);
    }
    onOpenChange(nextOpen);
  };

  const handleDeleteStep = () => {
    if (!step) return;

    cancelStepDebouncedSave(step.id);
    onDeleteStep?.(step.id);
  };

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent
        className="max-h-[85dvh] overflow-y-auto sm:max-w-2xl"
        onOpenAutoFocus={(event) => {
          event.preventDefault();
          if (event.currentTarget instanceof HTMLElement) {
            event.currentTarget.focus();
          }
        }}
      >
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription className="sr-only">Edit this step.</DialogDescription>
        </DialogHeader>

        {step && (
          <StepEditCard
            step={step}
            stepNumber={stepNumber}
            selectedStepId={step.id}
            embedded
            isReplacing={isReplacing}
            actions={{
              onUpdate: onUpdateStep,
              onDelete: onDeleteStep ? handleDeleteStep : undefined,
              onDuplicate: onDuplicateStep ? () => onDuplicateStep(step.id) : undefined,
              onReplaceMedia,
            }}
          />
        )}
      </DialogContent>
    </Dialog>
  );
}
