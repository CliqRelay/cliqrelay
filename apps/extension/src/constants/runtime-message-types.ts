export const RUNTIME_MESSAGE_TYPES = {
  GET_CSRF_TOKEN: "get_csrf_token",
  GET_ACTIVE_TEAM_ID: "get_active_team_id",
  GET_OUTBOX_STATE: "get_outbox_state",
  HIGHLIGHT_SUPPRESS: "highlight_suppress",
  HIGHLIGHT_RESTORE: "highlight_restore",
  GET_SMART_BLUR_PICK_MODE: "get_smart_blur_pick_mode",
  SMART_BLUR_PICK_MODE_CHANGED: "smart_blur_pick_mode_changed",
  PRIME_SCREENSHOT: "prime_screenshot",
  OFFSCREEN_START_STREAM: "offscreen_start_stream",
  OFFSCREEN_GRAB_FRAME: "offscreen_grab_frame",
  OFFSCREEN_STOP_STREAM: "offscreen_stop_stream",
} as const;
