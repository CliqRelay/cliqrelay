import { useState } from "react";

import { FileText } from "lucide-react";
import { DynamicIcon, iconNames } from "lucide-react/dynamic";

import type { GuideLogo as GuideLogoData } from "@repo/data-commons";

import { cn } from "@/lib/utils";
import { getGuideLogoContrastColor, lucideIconNameToKebab } from "@/models";

type Props = {
  logo: GuideLogoData | null;
  className?: string;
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

export function GuideLogo({ logo, className }: Props) {
  const isUrlLogo = logo !== null && "url" in logo;
  const url = isUrlLogo ? logo.url : null;
  const [imageError, setImageError] = useState(false);
  const [previousUrl, setPreviousUrl] = useState(url);
  if (url !== previousUrl) {
    setPreviousUrl(url);
    setImageError(false);
  }

  if (!logo) {
    return <Fallback className={className} />;
  }

  if ("url" in logo) {
    if (imageError) {
      return <Fallback className={className} />;
    }
    return (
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
  }

  const iconName = knownIconNames.has(logo.icon) ? logo.icon : lucideIconNameToKebab(logo.icon);
  if (!knownIconNames.has(iconName)) {
    return <Fallback className={className} />;
  }

  return (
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
  );
}
