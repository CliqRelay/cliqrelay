import { Settings2 } from "lucide-react";

import { SmartBlurSettingsForm, type SmartBlurSettingsFormProps } from "./SmartBlurSettingsForm";
import { Button } from "@/components/ui/button";
import {
  Popover,
  PopoverContent,
  PopoverDescription,
  PopoverHeader,
  PopoverTitle,
  PopoverTrigger,
} from "@/components/ui/popover";
import { cn } from "@/lib/utils";
import { isAutomaticSmartBlurActive } from "@/models";

export type SmartBlurSettingsPopoverProps = SmartBlurSettingsFormProps;

export function SmartBlurSettingsPopover(props: SmartBlurSettingsPopoverProps) {
  const { settings } = props;
  const active = settings ? isAutomaticSmartBlurActive(settings) : false;

  return (
    <Popover>
      <PopoverTrigger asChild>
        <Button
          type="button"
          variant="outline"
          size="icon"
          aria-label="Smart Blur settings"
          className="relative size-10 shrink-0 rounded-full shadow-xs"
        >
          <Settings2 />
          {active && (
            <span
              data-testid="smart-blur-active-dot"
              className={cn(
                "absolute top-1 right-1 size-2 rounded-full bg-primary ring-2 ring-background",
              )}
            />
          )}
        </Button>
      </PopoverTrigger>
      <PopoverContent align="center" className="w-64">
        <PopoverHeader>
          <PopoverTitle>Smart Blur settings</PopoverTitle>
          <PopoverDescription>Configure Smart Blur presets</PopoverDescription>
        </PopoverHeader>
        <SmartBlurSettingsForm {...props} />
      </PopoverContent>
    </Popover>
  );
}
