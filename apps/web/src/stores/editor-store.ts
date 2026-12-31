import { create } from "zustand";

import { flushStepDebouncedSave } from "@/hooks/useDebouncedSave";
import type { StepsViewMode } from "@/models";

interface EditorState {
  guideId: string | null;
  selectedStepId: string | null;
  dirtyStepIds: Record<string, boolean>;
  activeWidgetId: string | null;
  stepsViewMode: StepsViewMode;
  editingStepId: string | null;

  setGuideId: (guideId: string) => void;
  setSelectedStepId: (stepId: string | null) => void;
  markClean: (stepId: string) => void;
  toggleWidget: (widgetId: string) => void;
  closeWidget: () => void;
  setStepsViewMode: (mode: StepsViewMode) => void;
  setEditingStepId: (stepId: string | null) => void;
  reset: () => void;
}

const initialState = {
  guideId: null as string | null,
  selectedStepId: null as string | null,
  dirtyStepIds: {} as Record<string, boolean>,
  activeWidgetId: null as string | null,
  stepsViewMode: "list" as StepsViewMode,
  editingStepId: null as string | null,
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

  setStepsViewMode: (stepsViewMode) =>
    set((state) => {
      if (stepsViewMode === "grid" || !state.editingStepId) {
        return { stepsViewMode };
      }

      flushStepDebouncedSave(state.editingStepId);
      return { stepsViewMode, editingStepId: null, selectedStepId: null };
    }),

  setEditingStepId: (editingStepId) => set({ editingStepId }),

  reset: () => set(initialState),
}));
