import { useState } from "react";

import type { Guide } from "@repo/api-client";
import { getGuideLogo, setGuideLogo, type GuideLogo as GuideLogoData } from "@repo/data-commons";

import { GuideDomainChips } from "./guide-domain-chips";
import { GuideEditableDescription } from "./guide-editable-description";
import { GuideEditableTitle } from "./guide-editable-title";
import { GuideLogoEditor } from "./guide-logo-editor";
import { GuideMetadataCard } from "./guide-metadata-card";
import { GuideLogo } from "@/components/guides/guide-logo";
import { envClient } from "@/constants/env-client";

type GuideUpdates = {
  title?: string;
  description?: string | null;
  metadata?: Record<string, unknown> | null;
};

type Props = {
  guide: Guide;
  isEditMode: boolean;
  stepCount: number;
  stepDomains?: string[];
  onUpdateGuide?: (updates: GuideUpdates) => Promise<boolean> | void;
};

export function GuideHeader({
  guide,
  isEditMode,
  stepCount,
  stepDomains = [],
  onUpdateGuide,
}: Props) {
  const [editingGuideField, setEditingGuideField] = useState<"title" | "description" | null>(null);
  const [logoEditorOpen, setLogoEditorOpen] = useState(false);

  const logo = getGuideLogo(guide.metadata);

  const handleSaveMetadata = async (metadata: Record<string, unknown>): Promise<void> => {
    if (!onUpdateGuide) {
      throw new Error("Guide cannot be updated");
    }
    const metadataWithoutLogo = { ...metadata };
    delete metadataWithoutLogo.logo;
    const result = await onUpdateGuide({ metadata: metadataWithoutLogo });
    if (result === false) {
      throw new Error("Guide update failed");
    }
  };

  const handleSaveLogo = async (nextLogo: GuideLogoData | null): Promise<void> => {
    if (!onUpdateGuide) {
      throw new Error("Guide cannot be updated");
    }
    const metadata = setGuideLogo(guide.metadata, nextLogo);
    const result = await onUpdateGuide({
      metadata: nextLogo === null ? { ...metadata, logo: null } : metadata,
    });
    if (result === false) {
      throw new Error("Guide update failed");
    }
  };

  const isLogoEditable = isEditMode && !!onUpdateGuide;
  const logoChip = (
    <GuideLogo logo={logo} className="size-12" showEditAffordance={isLogoEditable} />
  );

  return (
    <div className="mb-6">
      <div className="flex items-start gap-4">
        {isLogoEditable ? (
          <button
            type="button"
            aria-label="Edit guide logo"
            title="Edit guide logo"
            onClick={() => setLogoEditorOpen(true)}
            className="mt-1 shrink-0 cursor-pointer rounded-full transition-opacity outline-none hover:opacity-80 focus-visible:ring-2 focus-visible:ring-ring"
          >
            {logoChip}
          </button>
        ) : (
          <div className="mt-1 shrink-0">{logoChip}</div>
        )}

        <div className="min-w-0 flex-1">
          <GuideEditableTitle
            title={guide.title}
            isEditMode={isEditMode}
            onUpdate={(title) => onUpdateGuide?.({ title })}
            isEditing={editingGuideField === "title"}
            onStartEditing={() => setEditingGuideField("title")}
            onStopEditing={() => setEditingGuideField(null)}
          />

          <GuideEditableDescription
            description={guide.description ?? null}
            isEditMode={isEditMode}
            onUpdate={(description) => onUpdateGuide?.({ description })}
            isEditing={editingGuideField === "description"}
            onStartEditing={() => setEditingGuideField("description")}
            onStopEditing={() => setEditingGuideField(null)}
          />

          <GuideMetadataCard guide={guide} stepCount={stepCount} />
          <GuideDomainChips
            metadata={guide.metadata}
            stepDomains={stepDomains}
            isEditMode={isEditMode && !!onUpdateGuide}
            faviconServiceUrl={envClient.faviconServiceUrl}
            onSaveMetadata={handleSaveMetadata}
          />
        </div>
      </div>

      <GuideLogoEditor
        open={logoEditorOpen}
        onOpenChange={setLogoEditorOpen}
        logo={logo}
        onSave={handleSaveLogo}
      />
    </div>
  );
}
