import { useState } from "react";

import { Globe, X } from "lucide-react";

import { getGuideDomainLabel } from "@repo/data-commons";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Popover, PopoverAnchor, PopoverContent } from "@/components/ui/popover";
import { envClient } from "@/constants/env-client";
import { getChipFaviconUrl, useGuideDomains, type FaviconProbe } from "@/hooks/useGuideDomains";
import { cn } from "@/lib/utils";

type Props = {
  metadata: Record<string, unknown> | null | undefined;
  stepDomains: string[];
  isEditMode: boolean;
  faviconServiceUrl?: string;
  probeFavicon?: FaviconProbe;
  onSaveMetadata?: (metadata: Record<string, unknown>) => Promise<void>;
};

function DomainChip({
  hostname,
  faviconServiceUrl,
  onRemove,
  removeDisabled = false,
}: {
  hostname: string;
  faviconServiceUrl: string;
  onRemove?: () => void;
  removeDisabled?: boolean;
}): React.JSX.Element {
  const [imageError, setImageError] = useState(false);
  const [previousUrl, setPreviousUrl] = useState<string | null>(null);
  const faviconUrl = getChipFaviconUrl(hostname, faviconServiceUrl);
  if (faviconUrl !== previousUrl) {
    setPreviousUrl(faviconUrl);
    setImageError(false);
  }
  const label = getGuideDomainLabel(hostname);
  return (
    <Badge variant="secondary" className="h-6 gap-1.5 border-border/70 py-0 pr-1.5 pl-2">
      {faviconUrl && !imageError ? (
        <img
          src={faviconUrl}
          alt=""
          aria-hidden
          draggable={false}
          referrerPolicy="no-referrer"
          className="size-3.5 shrink-0 rounded-sm object-contain"
          onError={() => setImageError(true)}
        />
      ) : (
        <Globe className="size-3.5 shrink-0" aria-hidden />
      )}
      <span>{label}</span>
      {onRemove && (
        <Button
          type="button"
          variant="ghost"
          size="icon-xs"
          disabled={removeDisabled}
          aria-label={`Remove ${label}`}
          className="-mr-0.5 size-4 rounded-full text-muted-foreground hover:text-foreground focus-visible:text-foreground"
          onClick={onRemove}
        >
          <X aria-hidden />
        </Button>
      )}
    </Badge>
  );
}

export function GuideDomainChips({
  metadata,
  stepDomains,
  isEditMode,
  faviconServiceUrl = envClient.faviconServiceUrl,
  probeFavicon,
  onSaveMetadata,
}: Props): React.JSX.Element | null {
  const [dropdownDismissed, setDropdownDismissed] = useState(false);
  const domains = useGuideDomains({
    metadata,
    stepDomains,
    isEditMode,
    onSaveMetadata,
    probeFavicon,
  });

  if (!isEditMode && domains.displayedDomains.length === 0) {
    return null;
  }

  const dropdownOpen = domains.showDropdown && !dropdownDismissed;
  const probedLabel = domains.probedHostname ? getGuideDomainLabel(domains.probedHostname) : null;

  const chips = domains.displayedDomains.map((hostname) => (
    <DomainChip
      key={hostname}
      hostname={hostname}
      faviconServiceUrl={faviconServiceUrl}
      onRemove={isEditMode ? () => void domains.removeDomain(hostname) : undefined}
      removeDisabled={domains.isSaving}
    />
  ));

  if (!isEditMode) {
    return (
      <div className="mt-3 flex flex-wrap items-center gap-1.5" aria-label="Guide domains">
        {chips}
      </div>
    );
  }

  return (
    <div className="mt-3">
      <Popover open={dropdownOpen} onOpenChange={() => undefined}>
        <PopoverAnchor asChild>
          <div
            className={cn(
              "flex max-w-xl flex-wrap items-center gap-1.5 rounded-md border border-input bg-background px-2 py-1.5 shadow-xs",
              "focus-within:border-ring focus-within:ring-[3px] focus-within:ring-ring/50",
            )}
          >
            {chips}
            <Input
              aria-label="Add domain"
              placeholder="Add domain such as react.dev"
              value={domains.input}
              disabled={domains.isSaving}
              onChange={(event) => {
                setDropdownDismissed(false);
                domains.setInput(event.target.value);
              }}
              onKeyDown={(event) => {
                if (event.key === "Enter") {
                  event.preventDefault();
                  void domains.submitInput();
                }
                if (event.key === "Escape") {
                  setDropdownDismissed(true);
                }
              }}
              className="h-7 min-w-40 flex-1 border-0 bg-transparent px-1 shadow-none focus-visible:border-0 focus-visible:ring-0 dark:bg-transparent"
            />
          </div>
        </PopoverAnchor>
        <PopoverContent
          align="start"
          side="bottom"
          sideOffset={4}
          onOpenAutoFocus={(event) => event.preventDefault()}
          onCloseAutoFocus={(event) => event.preventDefault()}
          className="w-64 p-1"
        >
          {domains.probedHostname && probedLabel && (
            <button
              type="button"
              disabled={domains.isSaving}
              className="flex w-full items-center gap-2 rounded-sm px-2 py-1.5 text-left text-sm hover:bg-accent disabled:pointer-events-none disabled:opacity-50"
              onMouseDown={(event) => event.preventDefault()}
              onClick={() => void domains.addProbedDomain()}
            >
              <img
                src={getChipFaviconUrl(domains.probedHostname, faviconServiceUrl) ?? undefined}
                alt=""
                aria-hidden
                draggable={false}
                referrerPolicy="no-referrer"
                className="size-4 shrink-0 object-contain"
              />
              <span className="font-medium">{probedLabel}</span>
              <span className="text-muted-foreground">{domains.probedHostname}</span>
            </button>
          )}
        </PopoverContent>
      </Popover>
      {domains.error && (
        <p role="alert" className="mt-1.5 text-xs text-destructive">
          {domains.error}
        </p>
      )}
    </div>
  );
}
