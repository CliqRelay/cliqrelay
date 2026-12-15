import type { ReactNode } from "react";

import { AnimatePresence, motion, useReducedMotion } from "framer-motion";
import {
  AlertCircle,
  Check,
  Crosshair,
  Loader2,
  Pause,
  Play,
  RefreshCw,
  Trash2,
  X,
} from "lucide-react";

import { RecordingIndicator } from "./RecordingIndicator";
import {
  SmartBlurPickModeToggle,
  type SmartBlurPickModeToggleProps,
} from "./SmartBlurPickModeToggle";
import {
  SmartBlurSettingsPopover,
  type SmartBlurSettingsPopoverProps,
} from "./SmartBlurSettingsPopover";
import { StepList } from "./StepList";
import { UploadStatusBadges } from "./UploadStatusBadges";
import { Button } from "@/components/ui/button";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { cn } from "@/lib/utils";
import type { PinnedTab, RecordingStatus, StepJobProgress, UploadQueueInfo } from "@/models";

type CaptureSessionPanelProps = {
  status: RecordingStatus;
  steps: StepJobProgress[];
  uploadQueue: UploadQueueInfo;
  isDraining: boolean;
  guideId: string | null;
  stepCount: number;
  pinnedTab?: PinnedTab | null;
  isPending: boolean;
  error: string | null;
  onPause: () => Promise<void>;
  onResume: () => Promise<void>;
  onStop: () => Promise<void>;
  onCancel: () => Promise<void>;
  onDeleteStep: (id: string, actionText?: string | null) => void;
  onDismiss: (stepId: string) => void;
  onRetryFailed: () => void;
  onDeleteGuide: () => void;
  smartBlur?: SmartBlurSettingsPopoverProps;
  smartBlurPickMode?: SmartBlurPickModeToggleProps & {
    error?: string | null;
    statusMessage?: string | null;
  };
};

export type CaptureSessionSmartBlurPickModeProps = NonNullable<
  CaptureSessionPanelProps["smartBlurPickMode"]
>;

export function CaptureSessionPanel({
  status,
  steps,
  uploadQueue,
  isDraining,
  guideId,
  stepCount,
  pinnedTab = null,
  isPending,
  error,
  onPause,
  onResume,
  onStop,
  onCancel,
  onDeleteStep,
  onDismiss,
  onRetryFailed,
  onDeleteGuide,
  smartBlur,
  smartBlurPickMode,
}: CaptureSessionPanelProps) {
  const isPaused = status === "paused";
  const isStopped = status === "stopped";
  const showPickModeToggle = !isStopped && !isDraining && Boolean(smartBlurPickMode);
  const pickModeStatusMessage = smartBlurPickMode?.armed
    ? (smartBlurPickMode.statusMessage ??
      (isPaused
        ? "Pick mode is armed and resumes when recording resumes."
        : "Pick mode on — click elements to blur or unblur them."))
    : null;
  const pickModeHint =
    !smartBlurPickMode?.armed && !pickModeStatusMessage ? (smartBlurPickMode?.hint ?? null) : null;
  const handlePauseResume = isPaused ? onResume : onPause;

  return (
    <div className="flex min-h-0 flex-1 flex-col overflow-hidden">
      <SessionHeader status={status} isPaused={isPaused} stepCount={stepCount} guideId={guideId} />

      <div className="min-h-0 flex-1">
        <StepList
          mode="recording"
          steps={steps}
          onDeleteStep={onDeleteStep}
          onDismiss={onDismiss}
        />
      </div>

      <div className="shrink-0 border-t border-border/60 bg-card/70 backdrop-blur-sm">
        <div className="flex flex-col gap-2.5 p-3">
          <AnimatePresence initial={false}>
            {isDraining && (
              <Collapsible key="draining">
                <StatusStrip>
                  <Loader2 className="size-3.5 animate-spin text-muted-foreground/70" />
                  <span className="text-[11px] font-medium text-muted-foreground">
                    Finalizing uploads…
                  </span>
                </StatusStrip>
              </Collapsible>
            )}

            {stepCount > 0 && !isDraining && (
              <Collapsible key="uploads">
                <StatusStrip>
                  <UploadStatusBadges uploadQueue={uploadQueue} />
                </StatusStrip>
              </Collapsible>
            )}

            {uploadQueue.failed > 0 && (
              <Collapsible key="retry">
                <Button
                  variant="outline"
                  size="sm"
                  className="h-8 w-full gap-1.5 text-xs"
                  onClick={onRetryFailed}
                  disabled={isPending}
                >
                  <RefreshCw className="size-3.5" />
                  Retry {uploadQueue.failed} failed step
                  {uploadQueue.failed !== 1 ? "s" : ""}
                </Button>
              </Collapsible>
            )}

            {error && (
              <Collapsible key="error">
                <div className="flex items-start gap-2 rounded-lg bg-destructive/10 px-2.5 py-2 ring-1 ring-destructive/20 ring-inset">
                  <AlertCircle className="mt-px size-3.5 shrink-0 text-destructive" />
                  <p className="text-[11px] leading-relaxed text-destructive">{error}</p>
                </div>
              </Collapsible>
            )}

            {showPickModeToggle && smartBlurPickMode?.error && (
              <Collapsible key="pick-mode-error">
                <div
                  role="alert"
                  className="flex items-start gap-2 rounded-lg bg-destructive/10 px-2.5 py-2 ring-1 ring-destructive/20 ring-inset"
                >
                  <AlertCircle className="mt-px size-3.5 shrink-0 text-destructive" />
                  <p className="text-[11px] leading-relaxed text-destructive">
                    {smartBlurPickMode.error}
                  </p>
                </div>
              </Collapsible>
            )}

            {showPickModeToggle && pickModeStatusMessage && (
              <Collapsible key="pick-mode-armed">
                <StatusStrip>
                  <Crosshair className="size-3.5 shrink-0 text-muted-foreground/70" />
                  <span className="text-[11px] font-medium text-muted-foreground">
                    {pickModeStatusMessage}
                  </span>
                </StatusStrip>
              </Collapsible>
            )}

            {showPickModeToggle && !pickModeStatusMessage && pickModeHint && (
              <Collapsible key="pick-mode-hint">
                <StatusStrip>
                  <Crosshair className="size-3.5 shrink-0 text-muted-foreground/70" />
                  <span className="text-[11px] font-medium text-muted-foreground">
                    {pickModeHint}
                  </span>
                </StatusStrip>
              </Collapsible>
            )}

            {pinnedTab?.isBlocked && (
              <Collapsible key="blocked">
                <StatusStrip>
                  <AlertCircle className="size-3.5 text-amber-600" />
                  <span className="text-[11px] font-medium text-amber-700">
                    Captures blocked on this page
                  </span>
                </StatusStrip>
              </Collapsible>
            )}

            {pinnedTab && !pinnedTab.isActive && !pinnedTab.isBlocked && (
              <Collapsible key="deferred">
                <StatusStrip>
                  <AlertCircle className="size-3.5 text-muted-foreground/70" />
                  <span className="text-[11px] font-medium text-muted-foreground">
                    Screenshots for this tab resume when you switch back.
                  </span>
                </StatusStrip>
              </Collapsible>
            )}
          </AnimatePresence>

          <div className="flex flex-wrap items-center justify-center gap-2">
            {smartBlur && <SmartBlurSettingsPopover {...smartBlur} />}

            {showPickModeToggle && smartBlurPickMode && (
              <SmartBlurPickModeToggle
                armed={smartBlurPickMode.armed}
                isPending={smartBlurPickMode.isPending}
                disabled={
                  smartBlurPickMode.disabled ??
                  (smartBlurPickMode.canToggle !== undefined
                    ? !smartBlurPickMode.canToggle
                    : undefined)
                }
                hint={smartBlurPickMode.hint}
                onToggle={smartBlurPickMode.onToggle}
              />
            )}

            {!isStopped && (
              <>
                <CircleAction
                  label={isPaused ? "Resume capture" : "Pause capture"}
                  disabled={isPending}
                  onClick={handlePauseResume}
                >
                  {isPaused ? <Play /> : <Pause />}
                </CircleAction>

                <span className="mx-0.5 h-5 w-px shrink-0 bg-border" />
              </>
            )}

            {stepCount === 0 ? (
              <CircleAction label="Cancel recording" disabled={isPending} onClick={onCancel}>
                <X />
              </CircleAction>
            ) : (
              <CircleAction
                label="Delete guide"
                tone="destructive"
                disabled={isPending}
                onClick={onDeleteGuide}
              >
                <Trash2 />
              </CircleAction>
            )}
          </div>

          {!isStopped && (
            <Button
              className="h-11 w-full gap-2 rounded-xl text-sm font-semibold shadow-sm shadow-primary/25"
              onClick={onStop}
              disabled={isPending}
            >
              {isPending ? (
                <Loader2 className="size-4 animate-spin" />
              ) : (
                <Check className="size-4" />
              )}
              Complete capture
            </Button>
          )}
        </div>
      </div>
    </div>
  );
}

function CircleAction({
  label,
  tone = "default",
  disabled,
  onClick,
  children,
}: {
  label: string;
  tone?: "default" | "destructive";
  disabled?: boolean;
  onClick: () => void;
  children: ReactNode;
}) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Button
          variant="outline"
          size="icon"
          aria-label={label}
          disabled={disabled}
          onClick={onClick}
          className={cn(
            "size-10 rounded-full shadow-xs",
            tone === "destructive" &&
              "text-destructive/80 hover:border-destructive/30 hover:bg-destructive/10 hover:text-destructive",
          )}
        >
          {children}
        </Button>
      </TooltipTrigger>
      <TooltipContent side="top" className="text-[11px]">
        {label}
      </TooltipContent>
    </Tooltip>
  );
}

function SessionHeader({
  status,
  isPaused,
  stepCount,
  guideId,
}: {
  status: RecordingStatus;
  isPaused: boolean;
  stepCount: number;
  guideId: string | null;
}) {
  return (
    <div
      className={cn(
        "relative shrink-0 overflow-hidden border-b border-border/60 px-4 py-3 transition-colors duration-500",
        isPaused ? "bg-amber-500/10" : "bg-destructive/5",
      )}
    >
      <LiveRail isPaused={isPaused} />

      <div className="flex items-center gap-2">
        <RecordingIndicator status={status} />
        <span className="ml-auto text-[11px] font-medium text-muted-foreground tabular-nums">
          {stepCount} step{stepCount !== 1 ? "s" : ""}
        </span>
      </div>

      <div className="mt-1.5 flex items-end gap-2">
        <p className="min-w-0 flex-1 text-[11px] leading-relaxed text-muted-foreground/70">
          {isPaused
            ? "Paused — actions on the page aren't captured."
            : "Capturing clicks and inputs across your tabs."}
        </p>
        {guideId && (
          <Tooltip>
            <TooltipTrigger asChild>
              <span className="shrink-0 font-mono text-[10px] text-muted-foreground/50">
                {guideId.slice(0, 8)}
              </span>
            </TooltipTrigger>
            <TooltipContent side="top" className="font-mono text-[11px]">
              {guideId}
            </TooltipContent>
          </Tooltip>
        )}
      </div>
    </div>
  );
}

function LiveRail({ isPaused }: { isPaused: boolean }) {
  const shouldReduceMotion = useReducedMotion();

  if (isPaused) {
    return <div className="absolute inset-x-0 top-0 h-0.5 bg-amber-500/40" />;
  }

  if (shouldReduceMotion) {
    return <div className="absolute inset-x-0 top-0 h-0.5 bg-destructive/40" />;
  }

  return (
    <div className="absolute inset-x-0 top-0 h-0.5 overflow-hidden bg-destructive/10">
      <motion.div
        className="h-full w-1/3 bg-linear-to-r from-transparent via-destructive to-transparent"
        animate={{ x: ["-100%", "300%"] }}
        transition={{ duration: 2.4, repeat: Infinity, ease: "easeInOut" }}
      />
    </div>
  );
}

function Collapsible({ children }: { children: ReactNode }) {
  return (
    <motion.div
      initial={{ opacity: 0, height: 0 }}
      animate={{ opacity: 1, height: "auto" }}
      exit={{ opacity: 0, height: 0 }}
      transition={{ duration: 0.18 }}
      className="overflow-hidden"
    >
      {children}
    </motion.div>
  );
}

function StatusStrip({ children }: { children: ReactNode }) {
  return (
    <div className="flex items-center gap-2 rounded-lg bg-muted/50 px-2.5 py-1.5 ring-1 ring-border/60 ring-inset">
      {children}
    </div>
  );
}
