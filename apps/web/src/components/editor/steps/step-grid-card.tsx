import { useDndContext } from "@dnd-kit/core";
import { useSortable } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { GripVerticalIcon, ImageIcon } from "lucide-react";

import type { Step } from "@repo/api-client";

import { Card } from "@/components/ui/card";
import { cn } from "@/lib/utils";
import { getStepAnchorId, getStepTitle } from "@/models";

type Props = {
  step: Step;
  stepNumber: number;
  selectedStepId?: string | null;
  onOpen?: (stepId: string) => void;
};

type BodyProps = {
  step: Step;
  stepNumber: number;
  isSelected?: boolean;
  isDragging?: boolean;
};

export function StepGridCardBody({ step, stepNumber, isSelected, isDragging }: BodyProps) {
  const title = getStepTitle(step, stepNumber);
  const media = step.mediaAssets?.[0];
  const screenshotSrc = media?.url;
  const isImage =
    media?.mimeType?.startsWith("image/") === true && screenshotSrc != null && screenshotSrc !== "";

  return (
    <Card
      className={cn(
        "h-full flex-1 gap-0 py-0",
        isDragging && "opacity-20",
        isSelected && "border-primary ring-2 ring-primary/30",
      )}
    >
      <div className="flex flex-col gap-2 p-3">
        <div className="flex items-center gap-2">
          {step.type === "interaction" && (
            <span className="flex size-6 shrink-0 items-center justify-center rounded-full border border-muted-foreground bg-muted text-xs font-bold text-foreground">
              {stepNumber}
            </span>
          )}
          <h3 className="line-clamp-2 text-sm leading-snug font-semibold tracking-tight">
            {title}
          </h3>
        </div>

        {isImage ? (
          <div className="aspect-video w-full overflow-hidden rounded-sm border bg-muted/20">
            <img
              src={screenshotSrc}
              alt={media.altText ?? title}
              loading="lazy"
              className="h-full w-full object-contain"
            />
          </div>
        ) : (
          step.type === "interaction" && (
            <div className="flex aspect-video w-full items-center justify-center gap-2 rounded-sm border border-dashed bg-muted/20 text-muted-foreground">
              <ImageIcon className="h-4 w-4" />
              <span className="text-xs">No screenshot</span>
            </div>
          )
        )}
      </div>
    </Card>
  );
}

export function StepGridCard({ step, stepNumber, selectedStepId, onOpen }: Props) {
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({
    id: step.id,
  });

  const dndContext = useDndContext();
  const hasActiveDrag = dndContext?.active != null;

  const style = {
    transform: hasActiveDrag ? CSS.Transform.toString(transform) : undefined,
    transition,
  };

  const isSelected = selectedStepId === step.id;

  return (
    <div
      ref={setNodeRef}
      id={getStepAnchorId(step.id)}
      tabIndex={-1}
      style={style}
      className="group flex h-full items-start gap-2"
    >
      <div
        className="mt-3 cursor-grab touch-none text-muted-foreground opacity-0 transition-opacity duration-300 group-focus-within:opacity-100 group-hover:opacity-100 hover:text-foreground active:cursor-grabbing"
        {...attributes}
        {...listeners}
        aria-label={
          step.type === "interaction"
            ? `Reorder step ${stepNumber}`
            : `Reorder ${getStepTitle(step, 0)}`
        }
      >
        <GripVerticalIcon className="h-4 w-4" />
      </div>

      <button
        type="button"
        aria-label={getStepTitle(step, stepNumber)}
        onClick={() => onOpen?.(step.id)}
        className="flex h-full min-w-0 flex-1 cursor-pointer text-left"
      >
        <StepGridCardBody
          step={step}
          stepNumber={stepNumber}
          isSelected={isSelected}
          isDragging={isDragging}
        />
      </button>
    </div>
  );
}
