const DARK_CLASS = "dark";
const DARK_QUERY = "(prefers-color-scheme: dark)";

type ThemeRoot = Pick<HTMLElement, "classList">;
type ThemeMedia = Pick<MediaQueryList, "matches" | "addEventListener" | "removeEventListener">;

export const syncTheme = (root: ThemeRoot, media: ThemeMedia): (() => void) => {
  const apply = () => {
    root.classList.toggle(DARK_CLASS, media.matches);
  };

  apply();
  media.addEventListener("change", apply);

  return () => media.removeEventListener("change", apply);
};

export const applyPreferredTheme = (root: HTMLElement = document.documentElement): (() => void) => {
  if (typeof window === "undefined" || typeof window.matchMedia !== "function") {
    return () => {};
  }

  return syncTheme(root, window.matchMedia(DARK_QUERY));
};
