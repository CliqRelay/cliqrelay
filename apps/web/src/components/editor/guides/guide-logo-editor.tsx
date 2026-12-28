import { useEffect, useRef, useState } from "react";

import { useVirtualizer } from "@tanstack/react-virtual";

import { DynamicIcon } from "lucide-react/dynamic";

import type { GuideLogo } from "@repo/data-commons";

import { GuideLogo as GuideLogoPreview } from "@/components/guides/guide-logo";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { useGuideLogoEditor } from "@/hooks/useGuideLogoEditor";
import { cn } from "@/lib/utils";
import { lucideIconNameToKebab } from "@/models";

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  logo: GuideLogo | null;
  onSave: (logo: GuideLogo | null) => Promise<boolean> | Promise<void> | void;
};

const ICON_PICKER_COLUMNS = 4;
const ICON_PICKER_ROW_HEIGHT = 80;

function GuideLogoEditorForm({
  logo,
  onOpenChange,
  onSave,
  onSavingChange,
}: Omit<Props, "open"> & { onSavingChange: (isSaving: boolean) => void }) {
  const editor = useGuideLogoEditor({ logo, onSave, onOpenChange, onSavingChange });
  const [iconScrollElement, setIconScrollElement] = useState<HTMLDivElement | null>(null);

  useEffect(() => {
    iconScrollElement?.scrollTo({ top: 0 });
  }, [editor.iconSearch, iconScrollElement]);

  const iconRows: (typeof editor.filteredIconNames)[] = [];
  for (let index = 0; index < editor.filteredIconNames.length; index += ICON_PICKER_COLUMNS) {
    iconRows.push(editor.filteredIconNames.slice(index, index + ICON_PICKER_COLUMNS));
  }

  // oxlint-disable-next-line react/incompatible-library
  const iconRowVirtualizer = useVirtualizer({
    count: iconRows.length,
    getScrollElement: () => iconScrollElement,
    estimateSize: () => ICON_PICKER_ROW_HEIGHT,
    overscan: 2,
  });

  return (
    <>
      <DialogHeader>
        <DialogTitle>Guide logo</DialogTitle>
        <DialogDescription>Choose a website favicon or an icon for this guide.</DialogDescription>
      </DialogHeader>

      <div className="flex items-center gap-4">
        <GuideLogoPreview logo={editor.previewLogo} className="size-14" />
        <p className="text-sm text-muted-foreground">Preview</p>
      </div>

      <Tabs
        value={editor.tab}
        onValueChange={(value) => editor.setTab(value as "favicon" | "icon")}
      >
        <TabsList>
          <TabsTrigger value="favicon">Favicon</TabsTrigger>
          <TabsTrigger value="icon">Icon</TabsTrigger>
        </TabsList>

        <TabsContent value="favicon" className="space-y-4 pt-2">
          <div className="space-y-2">
            <Label htmlFor="guide-logo-domain">Domain</Label>
            <Input
              id="guide-logo-domain"
              placeholder="react.dev"
              value={editor.domain}
              onChange={(e) => editor.setDomain(e.target.value)}
            />
          </div>
          <div className="space-y-2">
            <Label htmlFor="guide-logo-url">Image URL override</Label>
            <Input
              id="guide-logo-url"
              placeholder="https://example.com/favicon.png"
              value={editor.urlOverride}
              onChange={(e) => editor.setUrlOverride(e.target.value)}
            />
            <p className="text-xs text-muted-foreground">
              Paste a direct image URL to override the domain favicon.
            </p>
          </div>
        </TabsContent>

        <TabsContent value="icon" className="space-y-4 pt-2">
          <div className="space-y-2">
            <Label htmlFor="guide-logo-icon-search">Search icons</Label>
            <Input
              id="guide-logo-icon-search"
              placeholder="Search icons"
              value={editor.iconSearch}
              onChange={(e) => editor.setIconSearch(e.target.value)}
            />
          </div>
          {editor.filteredIconNames.length === 0 ? (
            <div className="flex h-48 items-center justify-center rounded-md border text-sm text-muted-foreground">
              No icons match “{editor.iconSearch.trim()}”.
            </div>
          ) : (
            <div
              ref={setIconScrollElement}
              data-testid="icon-picker-scroll"
              className="relative h-48 overflow-y-auto rounded-md border"
            >
              <div
                className="relative w-full"
                style={{ height: iconRowVirtualizer.getTotalSize() }}
              >
                {iconRowVirtualizer.getVirtualItems().map((virtualRow) => (
                  <div
                    key={virtualRow.key}
                    className="absolute top-0 left-0 grid w-full grid-cols-4 gap-1 px-2 py-0.5"
                    style={{
                      height: ICON_PICKER_ROW_HEIGHT,
                      transform: `translateY(${virtualRow.start}px)`,
                    }}
                  >
                    {(iconRows[virtualRow.index] ?? []).map((name) => {
                      const isSelected = lucideIconNameToKebab(editor.selectedIcon) === name;
                      return (
                        <button
                          key={name}
                          type="button"
                          aria-pressed={isSelected}
                          aria-label={name}
                          onClick={() => editor.setSelectedIcon(name)}
                          className={cn(
                            "flex flex-col items-center justify-center gap-1 rounded-md px-1 py-2 text-[10px] hover:bg-muted",
                            isSelected && "bg-primary/10 text-primary ring-1 ring-primary",
                          )}
                        >
                          <DynamicIcon name={name} size={18} aria-hidden />
                          <span className="line-clamp-2 break-all">{name}</span>
                        </button>
                      );
                    })}
                  </div>
                ))}
              </div>
            </div>
          )}
          <div className="flex items-end gap-2">
            <div className="space-y-2">
              <Label htmlFor="guide-logo-background-color">Background colour</Label>
              <div className="flex gap-2">
                <Input
                  id="guide-logo-background-color"
                  type="color"
                  className="h-9 w-12 p-1"
                  value={
                    /^#[0-9a-fA-F]{6}$/.test(editor.backgroundColor)
                      ? editor.backgroundColor
                      : "#4f46e5"
                  }
                  onChange={(e) => editor.setBackgroundColor(e.target.value)}
                />
                <Input
                  aria-label="Background colour hex"
                  value={editor.backgroundColor}
                  onChange={(e) => editor.setBackgroundColor(e.target.value)}
                />
              </div>
            </div>
          </div>
          <p className="text-xs text-muted-foreground">Selected icon: {editor.selectedIcon}</p>
        </TabsContent>
      </Tabs>

      {editor.error && (
        <p role="alert" className="text-sm text-destructive">
          {editor.error}
        </p>
      )}

      <DialogFooter>
        {editor.hasExistingLogo && (
          <Button
            type="button"
            variant="destructive"
            onClick={editor.handleClear}
            disabled={editor.isSaving}
            className="sm:mr-auto"
          >
            Clear logo
          </Button>
        )}
        <Button
          type="button"
          variant="outline"
          onClick={() => onOpenChange(false)}
          disabled={editor.isSaving}
        >
          Cancel
        </Button>
        <Button type="button" onClick={editor.handleSave} disabled={editor.isSaving}>
          Save
        </Button>
      </DialogFooter>
    </>
  );
}

export function GuideLogoEditor({ open, onOpenChange, logo, onSave }: Props) {
  const isSavingRef = useRef(false);

  return (
    <Dialog
      open={open}
      onOpenChange={(nextOpen) => {
        if (!nextOpen && isSavingRef.current) {
          return;
        }
        onOpenChange(nextOpen);
      }}
    >
      <DialogContent className="sm:max-w-md">
        {open && (
          <GuideLogoEditorForm
            logo={logo}
            onOpenChange={onOpenChange}
            onSave={onSave}
            onSavingChange={(isSaving) => {
              isSavingRef.current = isSaving;
            }}
          />
        )}
      </DialogContent>
    </Dialog>
  );
}
