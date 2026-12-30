import { LayoutGridIcon, ListIcon } from "lucide-react";
import { motion, useReducedMotion } from "motion/react";

import { Button } from "@/components/ui/button";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { SPRING_LAYOUT } from "@/lib/ease";
import { cn } from "@/lib/utils";
import type { StepsViewMode } from "@/models";

type Props = {
  value: StepsViewMode;
  onValueChange: (value: StepsViewMode) => void;
  orientation?: "horizontal" | "vertical";
};

const VIEW_OPTIONS: { value: StepsViewMode; label: string; icon: typeof ListIcon }[] = [
  { value: "list", label: "List view", icon: ListIcon },
  { value: "grid", label: "Grid view", icon: LayoutGridIcon },
];

export function StepsViewToggle({ value, onValueChange, orientation = "horizontal" }: Props) {
  const prefersReducedMotion = useReducedMotion();

  return (
    <div
      role="group"
      aria-label="Steps view"
      className={cn(
        "flex w-fit items-center gap-0.5 rounded-md border p-0.5",
        orientation === "vertical" ? "flex-col" : "flex-row",
      )}
    >
      {VIEW_OPTIONS.map(({ value: optionValue, label, icon: Icon }) => {
        const isActive = value === optionValue;

        return (
          <Tooltip key={optionValue}>
            <TooltipTrigger asChild>
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                aria-label={label}
                aria-pressed={isActive}
                onClick={() => onValueChange(optionValue)}
                className={cn(
                  "group pointer-events-auto relative rounded-sm text-muted-foreground transition-colors hover:bg-foreground/5 hover:text-foreground",
                  isActive && "text-foreground",
                )}
              >
                {isActive &&
                  (prefersReducedMotion ? (
                    <span className="absolute inset-0 rounded-sm bg-secondary transition-colors group-hover:bg-accent" />
                  ) : (
                    <motion.span
                      layoutId="steps-view-toggle-active"
                      transition={SPRING_LAYOUT}
                      className="absolute inset-0 rounded-sm bg-secondary transition-colors group-hover:bg-accent"
                    />
                  ))}
                <Icon className="relative h-4 w-4" />
              </Button>
            </TooltipTrigger>
            <TooltipContent side={orientation === "vertical" ? "left" : "top"} className="text-xs">
              {label}
            </TooltipContent>
          </Tooltip>
        );
      })}
    </div>
  );
}
