import { Crosshair, Loader2 } from "lucide-react";

import { Button } from "@/components/ui/button";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { cn } from "@/lib/utils";

export type SmartBlurPickModeToggleProps = {
  armed: boolean;
  canToggle?: boolean;
  disabled?: boolean;
  isPending?: boolean;
  hint?: string | null;
  onToggle: (next: boolean) => void | Promise<void>;
};

export function SmartBlurPickModeToggle({
  armed,
  canToggle,
  disabled,
  isPending = false,
  hint = null,
  onToggle,
}: SmartBlurPickModeToggleProps) {
  const isDisabled = disabled ?? (canToggle !== undefined ? !canToggle : false);
  const effectiveDisabled = isDisabled || isPending;
  const label = hint ?? (armed ? "Smart Blur pick mode on" : "Smart Blur pick mode");

  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span className="inline-flex">
          <Button
            type="button"
            variant={armed ? "default" : "outline"}
            size="icon"
            aria-label="Smart Blur pick mode"
            aria-pressed={armed}
            disabled={effectiveDisabled}
            onClick={() => {
              void onToggle(!armed);
            }}
            className={cn("size-10 shrink-0 rounded-full shadow-xs", armed && "shadow-primary/25")}
          >
            {isPending ? <Loader2 className="animate-spin" /> : <Crosshair />}
          </Button>
        </span>
      </TooltipTrigger>
      <TooltipContent side="top" className="text-[11px]">
        {label}
      </TooltipContent>
    </Tooltip>
  );
}
