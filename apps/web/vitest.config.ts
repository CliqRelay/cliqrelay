import { storybookTest } from "@storybook/addon-vitest/vitest-plugin";
import { playwright } from "@vitest/browser-playwright";
import path from "path";
import { fileURLToPath } from "url";
import { defineConfig } from "vitest/config";

const __dirname = path.dirname(fileURLToPath(import.meta.url));

const alias = {
  "@": path.resolve(__dirname, "./src"),
};

export default defineConfig({
  test: {
    reporters: ["verbose"],
    passWithNoTests: true,
    projects: [
      {
        test: {
          name: "unit",
          globals: true,
          environment: "node",
          dir: "./src",
        },
        resolve: { alias },
      },
      {
        plugins: [storybookTest({ configDir: path.resolve(__dirname, ".storybook") })],
        test: {
          name: "storybook",
          env: {
            VITE_EXTENSION_ID: "test-extension-id",
            VITE_AUTHULA_URL: "http://localhost:8080/api/auth",
            VITE_BASE_URL: "http://localhost:3000",
            VITE_APP_SITE_URL: "https://cliqrelay.com",
            VITE_APP_NAME: "CliqRelay",
            VITE_FAVICON_SERVICE_URL:
              "https://favicon.example.com/{hostname}?larger=true&throw-error-on-404=true",
          },
          browser: {
            enabled: true,
            headless: true,
            provider: playwright(),
            instances: [{ browser: "chromium" }],
          },
        },
        resolve: { alias },
      },
    ],
  },
});
