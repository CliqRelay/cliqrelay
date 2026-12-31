import type { StorybookConfig } from "@storybook/react-vite";
import type { PluginOption } from "vite";

const appPluginPrefixes = ["tanstack-start:", "nitro", "@tanstack/devtools"];

const withoutAppPlugins = (plugins: PluginOption[]): PluginOption[] =>
  plugins.flatMap((plugin): PluginOption[] => {
    if (Array.isArray(plugin)) {
      return withoutAppPlugins(plugin);
    }
    if (
      plugin &&
      typeof plugin === "object" &&
      "name" in plugin &&
      appPluginPrefixes.some((prefix) => String(plugin.name).startsWith(prefix))
    ) {
      return [];
    }
    return [plugin];
  });

const config: StorybookConfig = {
  stories: ["../src/**/*.stories.@(js|jsx|mjs|ts|tsx)"],
  addons: ["@storybook/addon-vitest"],
  framework: {
    name: "@storybook/react-vite",
    options: {},
  },
  async viteFinal(config) {
    const { default: tailwindcss } = await import("@tailwindcss/vite");
    config.plugins = [...withoutAppPlugins(config.plugins || []), tailwindcss()];
    return config;
  },
};
export default config;
