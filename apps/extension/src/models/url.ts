const CAPTURABLE_PROTOCOLS = new Set(["http:", "https:", "file:"]);

export const isCapturableUrl = (url: string): boolean => {
  try {
    return CAPTURABLE_PROTOCOLS.has(new URL(url).protocol);
  } catch {
    return false;
  }
};

export const stripHash = (url: string): string => {
  try {
    const parsed = new URL(url);
    parsed.hash = "";
    return parsed.toString();
  } catch {
    return url;
  }
};

export const isSamePageUrl = (left: string, right: string): boolean =>
  stripHash(left) === stripHash(right);
