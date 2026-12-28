import { useEffect, useRef, useState } from "react";

import {
  buildFaviconUrl,
  buildProbeFaviconUrl,
  getDisplayedGuideDomains,
  getGuideDomains,
  getGuideExcludedDomains,
  normalizeGuideDomain,
  setGuideDomains,
  setGuideExcludedDomains,
} from "@repo/data-commons";

import { envClient } from "@/constants/env-client";
import { useDebouncedValue } from "@/hooks/useDebouncedValue";

export type FaviconProbe = (hostname: string) => Promise<boolean>;

export function probeFaviconWithImage(hostname: string): Promise<boolean> {
  const url = buildProbeFaviconUrl(hostname, envClient.faviconServiceUrl);
  if (!url) {
    return Promise.resolve(false);
  }
  return new Promise<boolean>((resolve) => {
    const image = new Image();
    image.onload = () => resolve(true);
    image.onerror = () => resolve(false);
    image.src = url;
  });
}

export function getChipFaviconUrl(hostname: string, faviconServiceUrl: string): string | null {
  return buildFaviconUrl(hostname, faviconServiceUrl);
}

type UseGuideDomainsOptions = {
  metadata: Record<string, unknown> | null | undefined;
  stepDomains: string[];
  isEditMode: boolean;
  onSaveMetadata?: (metadata: Record<string, unknown>) => Promise<void>;
  probeFavicon?: FaviconProbe;
};

export type UseGuideDomainsResult = {
  displayedDomains: string[];
  input: string;
  setInput: (value: string) => void;
  probedHostname: string | null;
  showDropdown: boolean;
  error: string | null;
  isSaving: boolean;
  submitInput: () => Promise<void>;
  addProbedDomain: () => Promise<void>;
  removeDomain: (hostname: string) => Promise<void>;
};

export function useGuideDomains({
  metadata,
  stepDomains,
  isEditMode,
  onSaveMetadata,
  probeFavicon = probeFaviconWithImage,
}: UseGuideDomainsOptions): UseGuideDomainsResult {
  const [input, setInput] = useState("");
  const [probeSuccesses, setProbeSuccesses] = useState<string[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [isSaving, setIsSaving] = useState(false);
  const [pendingMetadata, setPendingMetadata] = useState<{
    base: Record<string, unknown> | null | undefined;
    next: Record<string, unknown>;
  } | null>(null);
  const saveChainRef = useRef<Promise<boolean>>(Promise.resolve(true));
  const inFlightSavesRef = useRef(0);

  if (
    pendingMetadata &&
    JSON.stringify(metadata ?? null) !== JSON.stringify(pendingMetadata.base ?? null)
  ) {
    setPendingMetadata(null);
  }

  const effectiveMetadata = pendingMetadata?.next ?? metadata;

  const debouncedInput = useDebouncedValue(input);
  const debouncedHostname = normalizeGuideDomain(debouncedInput);
  const displayedDomains = getDisplayedGuideDomains(effectiveMetadata, stepDomains);
  const probedHostname =
    debouncedHostname && probeSuccesses.includes(debouncedHostname) ? debouncedHostname : null;

  useEffect(() => {
    if (!isEditMode || !debouncedHostname || probeSuccesses.includes(debouncedHostname)) {
      return undefined;
    }
    let cancelled = false;
    const hostnameToProbe = debouncedHostname;
    void probeFavicon(hostnameToProbe).then((ok) => {
      if (cancelled || !ok) {
        return;
      }
      setProbeSuccesses((current) =>
        current.includes(hostnameToProbe) ? current : [...current, hostnameToProbe],
      );
    });
    return () => {
      cancelled = true;
    };
  }, [debouncedHostname, isEditMode, probeFavicon, probeSuccesses]);

  const persist = async (nextMetadata: Record<string, unknown>): Promise<boolean> => {
    if (!onSaveMetadata) {
      setError("Guide cannot be updated");
      return false;
    }
    setPendingMetadata({ base: effectiveMetadata, next: nextMetadata });
    inFlightSavesRef.current += 1;
    setIsSaving(true);
    setError(null);
    const runSave = saveChainRef.current.then(async () => {
      try {
        await onSaveMetadata(nextMetadata);
        return true;
      } catch {
        setPendingMetadata((current) => (current?.next === nextMetadata ? null : current));
        setError("Failed to save domains. Please try again.");
        return false;
      }
    });
    saveChainRef.current = runSave;
    try {
      return await runSave;
    } finally {
      inFlightSavesRef.current -= 1;
      if (inFlightSavesRef.current === 0) {
        setIsSaving(false);
      }
    }
  };

  const addDomain = async (hostname: string): Promise<void> => {
    const manual = getGuideDomains(effectiveMetadata);
    const excludedBefore = getGuideExcludedDomains(effectiveMetadata);
    if (manual.includes(hostname) && !excludedBefore.includes(hostname)) {
      setInput("");
      return;
    }
    const excluded = excludedBefore.filter((domain) => domain !== hostname);
    const nextManual = manual.includes(hostname) ? manual : [...manual, hostname];
    const nextMetadata = setGuideExcludedDomains(
      setGuideDomains(effectiveMetadata, nextManual),
      excluded,
    );
    const savePromise = persist(nextMetadata);
    setInput("");
    await savePromise;
  };

  const submitInput = async (): Promise<void> => {
    const hostname = normalizeGuideDomain(input);
    if (!hostname) {
      setError("Enter a valid domain such as react.dev.");
      return;
    }
    if (probeSuccesses.includes(hostname)) {
      await addDomain(hostname);
      return;
    }
    const ok = await probeFavicon(hostname);
    if (!ok || normalizeGuideDomain(input) !== hostname) {
      setError("No favicon was found for that domain.");
      return;
    }
    setProbeSuccesses((current) => (current.includes(hostname) ? current : [...current, hostname]));
    await addDomain(hostname);
  };

  const addProbedDomain = async (): Promise<void> => {
    if (probedHostname) {
      await addDomain(probedHostname);
    }
  };

  const removeDomain = async (hostname: string): Promise<void> => {
    const manual = getGuideDomains(effectiveMetadata);
    const excluded = getGuideExcludedDomains(effectiveMetadata);
    const isDerived = stepDomains.some((domain) => normalizeGuideDomain(domain) === hostname);
    const nextManual = manual.filter((domain) => domain !== hostname);
    const nextExcluded = isDerived
      ? excluded.includes(hostname)
        ? excluded
        : [...excluded, hostname]
      : excluded.filter((domain) => domain !== hostname);
    const nextMetadata = setGuideExcludedDomains(
      setGuideDomains(effectiveMetadata, nextManual),
      nextExcluded,
    );
    await persist(nextMetadata);
  };

  const showDropdown =
    isEditMode && probedHostname !== null && normalizeGuideDomain(input) === probedHostname;

  return {
    displayedDomains,
    input,
    setInput,
    probedHostname,
    showDropdown,
    error,
    isSaving,
    submitInput,
    addProbedDomain,
    removeDomain,
  };
}
