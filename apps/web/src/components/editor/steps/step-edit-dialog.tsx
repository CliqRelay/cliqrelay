import type { Step } from "@repo/api-client";

import { StepEditCard } from "./step-edit-card";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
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

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        className="max-h-[85dvh] overflow-y-auto sm:max-w-2xl"
        onOpenAutoFocus={(event) => event.preventDefault()}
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
            sortable={false}
            anchor={false}
            isReplacing={isReplacing}
            actions={{
              onUpdate: onUpdateStep,
              onDelete: onDeleteStep ? () => onDeleteStep(step.id) : undefined,
              onDuplicate: onDuplicateStep ? () => onDuplicateStep(step.id) : undefined,
              onReplaceMedia,
            }}
          />
        )}
      </DialogContent>
    </Dialog>
  );
}
