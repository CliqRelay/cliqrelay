import { useState } from "react";

import { StepsReorderDialog } from "./steps-reorder-dialog";
import { Button } from "@/components/ui/button";
import type { EditorWidgetProps } from "@/models";

export function StepsReorderPanel(props: EditorWidgetProps) {
  const [dialogOpen, setDialogOpen] = useState(false);

  return (
    <div className="flex flex-col gap-3">
      <p className="text-sm text-muted-foreground">Drag steps in the editor to reorder them.</p>

      <Button type="button" variant="outline" onClick={() => setDialogOpen(true)}>
        Open reorder dialog
      </Button>

      <StepsReorderDialog {...props} open={dialogOpen} onOpenChange={setDialogOpen} />
    </div>
  );
}
