import { useEffect, useState } from "react";

import { useForm, useStore } from "@tanstack/react-form";

import { CheckCircle2 } from "lucide-react";

import { LocalSyncSection, type LocalSyncSectionProps } from "./LocalSyncSection";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardFooter } from "@/components/ui/card";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";
import {
  defaultExtensionSettings,
  type ExtensionSettings,
  extensionSettingsSchema,
  MASK_CATEGORIES,
  maskCategoryLabels,
  type MaskMode,
} from "@/models";

type SettingsViewProps = {
  settings: ExtensionSettings | undefined;
  onUpdate: (payload: Partial<ExtensionSettings>) => void;
  localSync: LocalSyncSectionProps;
};

export function SettingsView({ settings, onUpdate, localSync }: SettingsViewProps) {
  const [saved, setSaved] = useState<boolean>(false);

  const form = useForm({
    defaultValues: settings ?? defaultExtensionSettings,
    validators: { onChange: extensionSettingsSchema },
  });

  const isDirty = useStore(form.store, (state) => state.isDirty);
  const formValues = useStore(form.store, (state) => state.values);

  useEffect(() => {
    if (settings) {
      form.reset(settings);
    }
    // oxlint-disable-next-line react-hooks/exhaustive-deps
  }, [settings, form.reset]);

  if (!settings) {
    return (
      <div className="flex flex-col gap-4">
        <div className="flex items-center justify-center py-8">
          <p className="text-[11px] text-muted-foreground">Loading settings...</p>
        </div>
        <LocalSyncSection {...localSync} />
      </div>
    );
  }

  const handleSave = () => {
    onUpdate(formValues);
    form.reset(formValues);
    setSaved(true);
  };

  const handleReset = () => {
    form.reset(settings);
    setSaved(false);
  };

  return (
    <div className="flex flex-col gap-4">
      <Card size="sm" className="overflow-hidden border-border/60 shadow-sm">
        <CardContent className="flex flex-col gap-0 p-0">
          <form.Field name="masking">
            {(field) => (
              <div className="flex flex-col gap-3 px-4 py-3">
                <div className="flex items-start justify-between gap-3">
                  <div className="space-y-0.5">
                    <Label htmlFor="masking-enabled" className="text-xs font-medium">
                      Mask sensitive fields
                    </Label>
                    <p className="text-[11px] text-muted-foreground">
                      Hide passwords, card numbers and marked elements in captured screenshots.
                    </p>
                  </div>
                  <Switch
                    id="masking-enabled"
                    checked={field.state.value.enabled}
                    onCheckedChange={(checked) =>
                      field.handleChange({ ...field.state.value, enabled: checked })
                    }
                  />
                </div>

                {field.state.value.enabled && (
                  <>
                    <div className="flex items-center justify-between gap-3">
                      <Label className="text-xs font-medium">Mask style</Label>
                      <Select
                        value={field.state.value.mode}
                        onValueChange={(mode) =>
                          field.handleChange({ ...field.state.value, mode: mode as MaskMode })
                        }
                      >
                        <SelectTrigger className="h-7 w-28 text-xs">
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          <SelectItem value="blur">Blur</SelectItem>
                          <SelectItem value="solid">Solid fill</SelectItem>
                        </SelectContent>
                      </Select>
                    </div>

                    <div className="flex flex-col gap-2 border-t border-border/50 pt-3">
                      <p className="text-[11px] text-muted-foreground">Fields to mask</p>
                      {MASK_CATEGORIES.map((category) => (
                        <div key={category} className="flex items-center justify-between gap-3">
                          <Label htmlFor={`masking-${category}`} className="text-xs font-medium">
                            {maskCategoryLabels[category]}
                          </Label>
                          <Switch
                            id={`masking-${category}`}
                            checked={field.state.value.categories[category]}
                            onCheckedChange={(checked) =>
                              field.handleChange({
                                ...field.state.value,
                                categories: {
                                  ...field.state.value.categories,
                                  [category]: checked,
                                },
                              })
                            }
                          />
                        </div>
                      ))}
                    </div>
                  </>
                )}
              </div>
            )}
          </form.Field>
        </CardContent>

        {isDirty && (
          <CardFooter className="flex items-center justify-between border-t border-border/50 px-4 py-2.5">
            <Button variant="ghost" size="xs" onClick={handleReset}>
              Reset
            </Button>
            <Button size="xs" onClick={handleSave}>
              Save Changes
            </Button>
          </CardFooter>
        )}
        {saved && !isDirty && (
          <CardFooter className="border-t border-border/50 px-4 py-2.5">
            <span className="slide-in-from-bottom-0.5 flex animate-in items-center gap-1.5 text-[10px] text-green-600 duration-300 fade-in">
              <CheckCircle2 className="size-3.5" />
              Settings saved
            </span>
          </CardFooter>
        )}
      </Card>

      <LocalSyncSection {...localSync} />
    </div>
  );
}
