import { useState } from "react";

import { iconNames } from "lucide-react/dynamic";

import { buildFaviconUrl, guideLogoSchema, type GuideLogo } from "@repo/data-commons";

import { envClient } from "@/constants/env-client";
import { useDebouncedValue } from "@/hooks/useDebouncedValue";
import { kebabToLucideIconName, lucideIconNameToKebab } from "@/models";

export type GuideLogoEditorTab = "favicon" | "icon";

type UseGuideLogoEditorOptions = {
  logo: GuideLogo | null;
  onSave: (logo: GuideLogo | null) => Promise<boolean> | Promise<void> | void;
  onOpenChange: (open: boolean) => void;
  onSavingChange?: (isSaving: boolean) => void;
};

const BACKGROUND_COLOR_PATTERN = /^#[0-9a-fA-F]{6}$/;

const searchableIconNames = iconNames.map((name) => ({
  name,
  searchText: `${name} ${kebabToLucideIconName(name).toLowerCase()}`,
}));

export function useGuideLogoEditor({
  logo,
  onSave,
  onOpenChange,
  onSavingChange,
}: UseGuideLogoEditorOptions) {
  const [tab, setTab] = useState<GuideLogoEditorTab>(logo && "icon" in logo ? "icon" : "favicon");
  const [domain, setDomain] = useState("");
  const [urlOverride, setUrlOverride] = useState(logo && "url" in logo ? logo.url : "");
  const [iconSearch, setIconSearch] = useState("");
  const [selectedIcon, setSelectedIcon] = useState(
    logo && "icon" in logo ? lucideIconNameToKebab(logo.icon) : "rocket",
  );
  const [backgroundColor, setBackgroundColor] = useState(
    logo && "icon" in logo ? logo.backgroundColor : "#4f46e5",
  );
  const [error, setError] = useState<string | null>(null);
  const [isSaving, setIsSaving] = useState(false);

  const debouncedDomain = useDebouncedValue(domain);
  const debouncedUrlOverride = useDebouncedValue(urlOverride);
  const debouncedIconSearch = useDebouncedValue(iconSearch);
  const debouncedBackgroundColor = useDebouncedValue(backgroundColor);

  const search = debouncedIconSearch.trim().toLowerCase();
  const filteredIconNames = search
    ? searchableIconNames
        .filter((entry) => entry.searchText.includes(search))
        .map((entry) => entry.name)
    : iconNames;

  const faviconPreviewUrl = (): string | null => {
    const override = debouncedUrlOverride.trim();
    if (override) {
      return guideLogoSchema.safeParse({ url: override }).success ? override : null;
    }
    return buildFaviconUrl(debouncedDomain, envClient.faviconServiceUrl);
  };

  const previewLogo: GuideLogo | null =
    tab === "favicon"
      ? (() => {
          const url = faviconPreviewUrl();
          return url ? { url } : null;
        })()
      : selectedIcon && BACKGROUND_COLOR_PATTERN.test(debouncedBackgroundColor)
        ? { icon: selectedIcon, backgroundColor: debouncedBackgroundColor }
        : null;

  const persist = async (nextLogo: GuideLogo | null): Promise<void> => {
    setIsSaving(true);
    onSavingChange?.(true);
    setError(null);
    try {
      const result = await onSave(nextLogo);
      if (result === false) {
        setError("Failed to save the guide logo. Please try again.");
        return;
      }
      onOpenChange(false);
    } catch {
      setError("Failed to save the guide logo. Please try again.");
    } finally {
      setIsSaving(false);
      onSavingChange?.(false);
    }
  };

  const handleSave = (): void => {
    if (tab === "favicon") {
      const override = urlOverride.trim();
      if (override) {
        const parsed = guideLogoSchema.safeParse({ url: override });
        if (!parsed.success) {
          setError("Enter a valid http or https image URL, or clear it to use the domain.");
          return;
        }
        void persist({ url: override });
        return;
      }
      const url = buildFaviconUrl(domain, envClient.faviconServiceUrl);
      if (!url) {
        setError("Enter a valid domain such as react.dev.");
        return;
      }
      void persist({ url });
      return;
    }

    if (!selectedIcon.trim()) {
      setError("Choose an icon.");
      return;
    }
    if (!BACKGROUND_COLOR_PATTERN.test(backgroundColor)) {
      setError("Enter a six-digit hex colour such as #abc123.");
      return;
    }
    void persist({ icon: selectedIcon, backgroundColor });
  };

  const handleClear = (): void => {
    void persist(null);
  };

  return {
    tab,
    setTab,
    domain,
    setDomain,
    urlOverride,
    setUrlOverride,
    iconSearch,
    setIconSearch,
    filteredIconNames,
    selectedIcon,
    setSelectedIcon,
    backgroundColor,
    setBackgroundColor,
    error,
    isSaving,
    previewLogo,
    handleSave,
    handleClear,
    hasExistingLogo: logo !== null,
  };
}
