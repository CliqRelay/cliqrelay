import { useEffect } from "react";

import { useForm } from "@tanstack/react-form";

import { LocalSyncSection, type LocalSyncSectionProps } from "./LocalSyncSection";
import { Card, CardContent } from "@/components/ui/card";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import {
  defaultExtensionSettings,
  type ExtensionSettings,
  extensionSettingsSchema,
  MASK_CATEGORIES,
  maskCategoryLabels,
} from "@/models";

type SettingsViewProps = {
  settings: ExtensionSettings | undefined;
  onUpdate: (payload: Partial<ExtensionSettings>) => void;
  localSync: LocalSyncSectionProps;
};

type ToggleRowProps = {
  id: string;
  label: string;
  description?: string;
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
};

function ToggleRow({ id, label, description, checked, onCheckedChange }: ToggleRowProps) {
  return (
    <div className="flex items-start justify-between gap-3">
      <div className="space-y-0.5">
        <Label htmlFor={id} className="text-xs font-medium">
          {label}
        </Label>
        {description && <p className="text-[11px] text-muted-foreground">{description}</p>}
      </div>
      <Switch id={id} checked={checked} onCheckedChange={onCheckedChange} />
    </div>
  );
}

export function SettingsView({ settings, onUpdate, localSync }: SettingsViewProps) {
  const form = useForm({
    defaultValues: settings ?? defaultExtensionSettings,
    validators: { onChange: extensionSettingsSchema },
  });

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

  return (
    <div className="flex flex-col gap-4">
      <Card size="sm" className="overflow-hidden border-border/60 shadow-sm">
        <CardContent className="flex flex-col gap-0 p-0">
          <form.Field name="capturePreferences">
            {(field) => (
              <div className="flex flex-col gap-3 px-4 py-3">
                <p className="text-[11px] font-medium text-muted-foreground">Capture</p>
                <ToggleRow
                  id="capture-clicks"
                  label="Capture clicks"
                  description="Record click and navigation steps."
                  checked={field.state.value.captureClicks}
                  onCheckedChange={(checked) => {
                    const next = { ...field.state.value, captureClicks: checked };
                    field.handleChange(next);
                    onUpdate({ capturePreferences: next });
                  }}
                />
                <ToggleRow
                  id="capture-input"
                  label="Capture input"
                  description="Record typed text and form changes."
                  checked={field.state.value.captureInput}
                  onCheckedChange={(checked) => {
                    const next = { ...field.state.value, captureInput: checked };
                    field.handleChange(next);
                    onUpdate({ capturePreferences: next });
                  }}
                />
              </div>
            )}
          </form.Field>

          <form.Field name="masking">
            {(field) => {
              const updateMasking = (next: ExtensionSettings["masking"]) => {
                field.handleChange(next);
                onUpdate({ masking: next });
              };

              return (
                <div className="flex flex-col gap-3 border-t border-border/50 px-4 py-3">
                  <p className="text-[11px] font-medium text-muted-foreground">Privacy</p>

                  <ToggleRow
                    id="masking-enabled"
                    label="Mask sensitive fields"
                    description="Hide sensitive information in captured screenshots."
                    checked={field.state.value.enabled}
                    onCheckedChange={(checked) =>
                      updateMasking({ ...field.state.value, enabled: checked })
                    }
                  />

                  {field.state.value.enabled && (
                    <>
                      <ToggleRow
                        id="masking-solid"
                        label="Solid fill"
                        description="Paint an opaque box instead of a blur."
                        checked={field.state.value.mode === "solid"}
                        onCheckedChange={(checked) =>
                          updateMasking({
                            ...field.state.value,
                            mode: checked ? "solid" : "blur",
                          })
                        }
                      />

                      <div className="flex flex-col gap-2 border-t border-border/50 pt-3">
                        <p className="text-[11px] text-muted-foreground">Fields to mask</p>
                        {MASK_CATEGORIES.map((category) => (
                          <ToggleRow
                            key={category}
                            id={`masking-${category}`}
                            label={maskCategoryLabels[category]}
                            checked={field.state.value.categories[category]}
                            onCheckedChange={(checked) =>
                              updateMasking({
                                ...field.state.value,
                                categories: {
                                  ...field.state.value.categories,
                                  [category]: checked,
                                },
                              })
                            }
                          />
                        ))}
                      </div>
                    </>
                  )}
                </div>
              );
            }}
          </form.Field>
        </CardContent>
      </Card>

      <LocalSyncSection {...localSync} />
    </div>
  );
}
