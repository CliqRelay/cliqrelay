import { useEffect, useRef, useState } from "react";

import { useForm, useSelector } from "@tanstack/react-form";

import { AlertCircle, AlertTriangle, Loader2 } from "lucide-react";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Switch } from "@/components/ui/switch";
import { cn } from "@/lib/utils";
import type { SmartBlurSettings } from "@/models";
import {
  defaultSmartBlurSettings,
  isSmartBlurActive,
  smartBlurPresets,
  smartBlurSettingsSchema,
} from "@/models";

export type SmartBlurSettingsFormProps = {
  settings: SmartBlurSettings | undefined;
  isLoading?: boolean;
  loadError?: string | null;
  onRetryLoad?: () => void;
  onUpdate: (smartBlur: SmartBlurSettings) => Promise<unknown>;
  variant?: "compact" | "settings";
};

export function SmartBlurSettingsForm({
  settings,
  isLoading = false,
  loadError = null,
  onRetryLoad,
  onUpdate,
  variant = "compact",
}: SmartBlurSettingsFormProps) {
  const [updateError, setUpdateError] = useState<string | null>(null);
  const [failedSnapshot, setFailedSnapshot] = useState<SmartBlurSettings | null>(null);
  const seededSettingsRef = useRef(settings);

  const form = useForm({
    defaultValues: settings ?? defaultSmartBlurSettings,
    validators: {
      onChange: smartBlurSettingsSchema,
    },
    onSubmit: async ({ value, formApi }) => {
      setUpdateError(null);
      setFailedSnapshot(null);
      try {
        await onUpdate(value);
        formApi.reset(value);
      } catch (error) {
        formApi.reset(settings ?? defaultSmartBlurSettings);
        setFailedSnapshot(value);
        setUpdateError(
          error instanceof Error ? error.message : "Failed to save Smart Blur settings.",
        );
      }
    },
  });

  const values = useSelector(form.store, (state) => state.values);
  const isSubmitting = useSelector(form.store, (state) => state.isSubmitting);

  useEffect(() => {
    if (!isSubmitting && settings && settings !== seededSettingsRef.current) {
      seededSettingsRef.current = settings;
      form.reset(settings);
    }
  }, [settings, isSubmitting, form]);

  const isSettingsVariant = variant === "settings";
  const active = isSmartBlurActive(values);
  const hasAnyPreset = smartBlurPresets.some(({ key }) => values.presets[key]);
  const enabledPresetCount = smartBlurPresets.filter(({ key }) => values.presets[key]).length;
  const showWarning = values.enabled && !hasAnyPreset;
  const isLoadingState = isLoading || (settings === undefined && !loadError);
  const switchesDisabled =
    isSubmitting || isLoadingState || (settings === undefined && !!loadError);

  const handleRetry = () => {
    if (failedSnapshot) {
      form.reset(failedSnapshot);
      void form.handleSubmit();
    }
  };

  const presetRows = smartBlurPresets.map(({ key, label, description }) => (
    <form.Field key={key} name={`presets.${key}`}>
      {(field) => (
        <div
          className={cn(
            "flex items-center justify-between gap-3",
            isSettingsVariant && "px-3 py-2.5",
          )}
        >
          <div className="flex min-w-0 flex-col gap-0.5">
            <span
              className={cn(
                "text-xs",
                isSettingsVariant ? "font-medium text-foreground/80" : "text-foreground/70",
              )}
            >
              {label}
            </span>
            {isSettingsVariant && (
              <p className="text-[11px] leading-relaxed text-muted-foreground">{description}</p>
            )}
          </div>
          <Switch
            aria-label={label}
            checked={field.state.value}
            disabled={switchesDisabled}
            onBlur={field.handleBlur}
            onCheckedChange={(checked) => {
              field.handleChange(checked);
              void form.handleSubmit();
            }}
          />
        </div>
      )}
    </form.Field>
  ));

  return (
    <form
      className="flex flex-col gap-3"
      onSubmit={(event) => {
        event.preventDefault();
        event.stopPropagation();
        void form.handleSubmit();
      }}
    >
      {!isSettingsVariant && (
        <>
          <div className="flex flex-col gap-0.5">
            <span className="text-[13px] font-semibold text-foreground/80">Smart Blur</span>
            <p className="text-[11px] leading-relaxed text-muted-foreground">
              Configure Smart Blur presets
            </p>
          </div>

          <div aria-live="polite">{active && <Badge>Active</Badge>}</div>
        </>
      )}

      {isLoadingState &&
        (isSettingsVariant ? (
          <div className="flex items-center gap-2 rounded-lg bg-muted/50 px-3 py-2.5 ring-1 ring-border/60 ring-inset">
            <Loader2 className="size-3.5 animate-spin text-muted-foreground/70" />
            <p className="text-[11px] leading-relaxed text-muted-foreground">Loading settings…</p>
          </div>
        ) : (
          <p className="text-[11px] leading-relaxed text-muted-foreground">Loading settings…</p>
        ))}

      {loadError && settings === undefined && (
        <div
          role="alert"
          className={cn(
            "flex flex-col gap-2",
            isSettingsVariant &&
              "rounded-lg bg-destructive/10 px-3 py-2.5 ring-1 ring-destructive/20 ring-inset",
          )}
        >
          <p className="flex items-start gap-1.5 text-[11px] leading-relaxed text-destructive">
            <AlertCircle className="mt-px size-3.5 shrink-0" />
            {loadError}
          </p>
          {onRetryLoad && (
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="self-start"
              onClick={onRetryLoad}
            >
              Retry
            </Button>
          )}
        </div>
      )}

      <form.Field name="enabled">
        {(field) => (
          <div className="flex items-center justify-between gap-3">
            {isSettingsVariant ? (
              <div className="flex min-w-0 flex-col gap-1">
                <span className="flex flex-wrap items-center gap-2 text-[13px] font-medium text-foreground">
                  Smart Blur
                  <span aria-live="polite">{active && <Badge>Active</Badge>}</span>
                </span>
                <p className="text-[11px] leading-relaxed text-muted-foreground">
                  Blur the content types you choose on pages and in captures.
                </p>
              </div>
            ) : (
              <span className="text-xs font-medium text-foreground/80">Smart Blur</span>
            )}
            <Switch
              aria-label="Smart Blur"
              checked={field.state.value}
              disabled={switchesDisabled}
              onBlur={field.handleBlur}
              onCheckedChange={(checked) => {
                field.handleChange(checked);
                void form.handleSubmit();
              }}
            />
          </div>
        )}
      </form.Field>

      {isSettingsVariant ? (
        <div className={cn("flex flex-col gap-2", !values.enabled && "opacity-60")}>
          <div className="flex items-center justify-between gap-2 px-0.5">
            <span className="text-[10px] font-semibold tracking-wider text-muted-foreground uppercase">
              Presets
            </span>
            <span className="text-[10px] text-muted-foreground/70 tabular-nums">
              {enabledPresetCount} of {smartBlurPresets.length} on
            </span>
          </div>
          <div className="flex flex-col divide-y divide-border/60 overflow-hidden rounded-lg bg-muted/40 ring-1 ring-border/60 ring-inset">
            {presetRows}
          </div>
        </div>
      ) : (
        <div className={cn("flex flex-col gap-2", !values.enabled && "opacity-60")}>
          {presetRows}
        </div>
      )}

      {showWarning &&
        (isSettingsVariant ? (
          <div className="flex items-start gap-2 rounded-lg bg-amber-500/10 px-3 py-2.5 ring-1 ring-amber-500/25 ring-inset">
            <AlertTriangle className="mt-px size-3.5 shrink-0 text-amber-600" />
            <p className="text-[11px] leading-relaxed text-amber-700">
              Enabled with no presets — automatic blur is off, but manual picking still works.
            </p>
          </div>
        ) : (
          <p className="text-[11px] leading-relaxed text-amber-600">
            Enabled with no presets — automatic blur is off, but manual picking still works.
          </p>
        ))}

      {updateError && (
        <div
          role="alert"
          className={cn(
            "flex flex-col gap-2",
            isSettingsVariant &&
              "rounded-lg bg-destructive/10 px-3 py-2.5 ring-1 ring-destructive/20 ring-inset",
          )}
        >
          <p className="flex items-start gap-1.5 text-[11px] leading-relaxed text-destructive">
            <AlertCircle className="mt-px size-3.5 shrink-0" />
            {updateError}
          </p>
          {failedSnapshot && (
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="self-start"
              onClick={handleRetry}
              disabled={isSubmitting}
            >
              Retry
            </Button>
          )}
        </div>
      )}
    </form>
  );
}
