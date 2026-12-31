import * as health from "./gen/endpoints/health/health";
import * as teams from "./gen/endpoints/teams/teams";
import * as organizations from "./gen/endpoints/organizations/organizations";
import * as guides from "./gen/endpoints/guides/guides";
import * as steps from "./gen/endpoints/steps/steps";
import * as mediaAssets from "./gen/endpoints/media-assets/media-assets";
import * as uploads from "./gen/endpoints/uploads/uploads";
export * from "./gen/models";
export { ApiError, getCachedCsrfToken } from "./mutators/custom-fetch";

export const api = {
  health,
  teams,
  organizations,
  guides,
  steps,
  mediaAssets,
  uploads,
};
