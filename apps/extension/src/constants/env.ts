import { createEnv } from "@t3-oss/env-core";
import { z } from "zod";

export const env = createEnv({
  clientPrefix: "VITE_",
  client: {
    VITE_API_URL: z.url(),
    VITE_AUTHULA_URL: z.url(),
    VITE_WEB_URL: z.url(),
    VITE_FAVICON_SERVICE_URL: z.string().nonempty(),
  },
  runtimeEnv: import.meta.env,
  emptyStringAsUndefined: true,
});
