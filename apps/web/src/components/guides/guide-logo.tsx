import { useState, type ReactElement } from "react";

import { FileText, Pencil } from "lucide-react";
import { DynamicIcon, iconNames } from "lucide-react/dynamic";

import type { GuideLogo as GuideLogoData } from "@repo/data-commons";

import { cn } from "@/lib/utils";
import { getGuideLogoContrastColor, lucideIconNameToKebab } from "@/models";

type Props = {
  logo: GuideLogoData | null;
  className?: string;
  showEditAffordance?: boolean;
};

const knownIconNames = new Set<string>(iconNames);

const chipClassName =
  "flex size-10 shrink-0 items-center justify-center overflow-hidden rounded-full select-none";

function Fallback({ className }: { className?: string }) {
  return (
    <div
      data-testid="guide-logo-fallback"
      className={cn(chipClassName, "bg-muted text-muted-foreground", className)}
    >
      <FileText className="size-1/2" aria-hidden />
    </div>
  );
}

function EditAffordanceBadge() {
  return (
    <span
      data-testid="guide-logo-edit-badge"
      aria-hidden
      className="absolute -right-0.5 -bottom-0.5 z-10 flex size-5 items-center justify-center rounded-full bg-primary text-primary-foreground shadow-sm ring-2 ring-background"
    >
      <Pencil className="size-3" aria-hidden />
    </span>
  );
}

export function GuideLogo({ logo, className, showEditAffordance = false }: Props) {
  const isUrlLogo = logo !== null && "url" in logo;
  const url = isUrlLogo ? logo.url : null;
  const [imageError, setImageError] = useState(false);
  const [previousUrl, setPreviousUrl] = useState(url);
  if (url !== previousUrl) {
    setPreviousUrl(url);
    setImageError(false);
  }

  let chip: ReactElement;
  if (!logo || ("url" in logo && imageError)) {
    chip = <Fallback className={className} />;
  } else if ("url" in logo) {
    chip = (
      <div data-testid="guide-logo" className={cn(chipClassName, "relative bg-muted", className)}>
        <img
          src={logo.url}
          alt=""
          aria-hidden
          draggable={false}
          referrerPolicy="no-referrer"
          className="absolute inset-0 size-full scale-150 object-cover blur-[2px]"
          onError={() => setImageError(true)}
        />
        <div className="absolute inset-0 bg-black/25" aria-hidden />
        <div className="absolute inset-[22%] flex items-center justify-center overflow-hidden rounded-full bg-white">
          <img
            src={logo.url}
            alt=""
            draggable={false}
            referrerPolicy="no-referrer"
            className="size-full object-contain"
            onError={() => setImageError(true)}
          />
        </div>
      </div>
    );
  } else {
    const iconName = knownIconNames.has(logo.icon) ? logo.icon : lucideIconNameToKebab(logo.icon);
    chip = knownIconNames.has(iconName) ? (
      <div
        data-testid="guide-logo"
        className={cn(chipClassName, className)}
        style={{ backgroundColor: logo.backgroundColor }}
      >
        <DynamicIcon
          name={iconName as never}
          size="55%"
          color={getGuideLogoContrastColor(logo.backgroundColor)}
          aria-hidden
          fallback={() => <FileText className="size-1/2" aria-hidden />}
        />
      </div>
    ) : (
      <Fallback className={className} />
    );
  }

  if (!showEditAffordance) {
    return chip;
  }

  return (
    <div className="relative shrink-0">
      {chip}
      <EditAffordanceBadge />
    </div>
  );
}
