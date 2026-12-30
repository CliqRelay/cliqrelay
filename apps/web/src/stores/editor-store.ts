import { create } from "zustand";

import type { StepsViewMode } from "@/models";

interface EditorState {
  guideId: string | null;
  selectedStepId: string | null;
  dirtyStepIds: Record<string, boolean>;
  activeWidgetId: string | null;
  stepsViewMode: StepsViewMode;

  setGuideId: (guideId: string) => void;
  setSelectedStepId: (stepId: string | null) => void;
  markClean: (stepId: string) => void;
  toggleWidget: (widgetId: string) => void;
  closeWidget: () => void;
  setStepsViewMode: (mode: StepsViewMode) => void;
  reset: () => void;
}

const initialState = {
  guideId: null as string | null,
  selectedStepId: null as string | null,
  dirtyStepIds: {} as Record<string, boolean>,
  activeWidgetId: null as string | null,
  stepsViewMode: "list" as StepsViewMode,
};

export const useEditorStore = create<EditorState>((set) => ({
  ...initialState,

  setGuideId: (guideId) => set({ guideId }),

  setSelectedStepId: (selectedStepId) => set({ selectedStepId }),

  markClean: (stepId) =>
    set((state) => {
      const { [stepId]: _, ...rest } = state.dirtyStepIds;
      return { dirtyStepIds: rest };
    }),

  toggleWidget: (widgetId) =>
    set((state) => ({
      activeWidgetId: state.activeWidgetId === widgetId ? null : widgetId,
    })),

  closeWidget: () => set({ activeWidgetId: null }),

  setStepsViewMode: (stepsViewMode) => set({ stepsViewMode }),

  reset: () => set(initialState),
}));
