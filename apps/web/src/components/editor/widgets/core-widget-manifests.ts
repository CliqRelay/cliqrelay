import { ListOrderedIcon } from "lucide-react";

import { StepsReorderPanel } from "./steps-reorder-panel";
import type { EditorWidgetManifest } from "@/models";

export const CORE_WIDGET_MANIFESTS = [
  {
    id: "reorder-steps",
    label: "Reorder steps",
    icon: ListOrderedIcon,
    panel: StepsReorderPanel,
  },
] as const satisfies readonly EditorWidgetManifest[];
