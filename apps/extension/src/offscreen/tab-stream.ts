import type { StreamFrame } from "@/models";
import { WEBP_QUALITY } from "@/utils/constants";

type TabStreamConstraints = MediaStreamConstraints & {
  video: MediaTrackConstraints & {
    mandatory: {
      chromeMediaSource: "tab";
      chromeMediaSourceId: string;
    };
  };
};

export type GetUserMedia = (constraints: MediaStreamConstraints) => Promise<MediaStream>;

type TabStreamDeps = {
  getUserMedia?: GetUserMedia;
  now?: () => number;
  log?: (message: string, error: unknown) => void;
};

export type TabStream = {
  start: (streamId: string) => Promise<void>;
  grab: () => Promise<StreamFrame | null>;
  stop: () => void;
  isActive: () => boolean;
};

const defaultGetUserMedia: GetUserMedia = (constraints) =>
  navigator.mediaDevices.getUserMedia(constraints);

const FIRST_FRAME_TIMEOUT_MS = 5000;

const waitForFirstFrame = (video: HTMLVideoElement): Promise<void> =>
  new Promise((resolve, reject) => {
    const cleanup = () => {
      clearTimeout(timeoutId);
      video.removeEventListener("loadeddata", handleLoadedData);
    };
    const handleLoadedData = () => {
      cleanup();
      resolve();
    };
    const timeoutId = setTimeout(() => {
      cleanup();
      reject(new Error("Timed out waiting for the tab stream frame"));
    }, FIRST_FRAME_TIMEOUT_MS);

    if (video.readyState >= HTMLMediaElement.HAVE_CURRENT_DATA) {
      cleanup();
      resolve();
      return;
    }

    video.addEventListener("loadeddata", handleLoadedData, { once: true });
  });

export const createTabStream = ({
  getUserMedia = defaultGetUserMedia,
  now = Date.now,
  log = (message, error) => console.warn(message, error),
}: TabStreamDeps = {}): TabStream => {
  const video = document.createElement("video");
  video.muted = true;
  video.autoplay = true;
  video.playsInline = true;
  video.style.display = "none";

  const canvas = document.createElement("canvas");
  const context = canvas.getContext("2d");

  let stream: MediaStream | null = null;
  let grabQueue: Promise<unknown> = Promise.resolve();

  const stop = () => {
    if (stream) {
      for (const track of stream.getTracks()) {
        track.stop();
      }
    }

    video.pause();
    video.srcObject = null;
    stream = null;
    context?.clearRect(0, 0, canvas.width, canvas.height);
    canvas.width = 0;
    canvas.height = 0;
  };

  const start = async (streamId: string): Promise<void> => {
    stop();

    const constraints: TabStreamConstraints = {
      audio: false,
      video: {
        mandatory: {
          chromeMediaSource: "tab",
          chromeMediaSourceId: streamId,
        },
      },
    };

    const nextStream = await getUserMedia(constraints);
    stream = nextStream;
    video.srcObject = nextStream;

    try {
      await video.play();
      await waitForFirstFrame(video);
    } catch (error) {
      stop();
      log("[offscreen] Failed to start the tab stream:", error);
      throw error;
    }
  };

  const grabNow = async (): Promise<StreamFrame | null> => {
    if (!stream || !context || video.readyState < HTMLMediaElement.HAVE_CURRENT_DATA) {
      return null;
    }

    const width = video.videoWidth;
    const height = video.videoHeight;
    if (width === 0 || height === 0) {
      return null;
    }

    canvas.width = width;
    canvas.height = height;
    context.drawImage(video, 0, 0, width, height);

    return {
      dataUrl: canvas.toDataURL("image/webp", WEBP_QUALITY),
      width,
      height,
      capturedAt: now(),
    };
  };

  const grab = (): Promise<StreamFrame | null> => {
    const result = grabQueue.then(grabNow, grabNow);
    grabQueue = result.then(
      () => undefined,
      () => undefined,
    );
    return result;
  };

  return {
    start,
    grab,
    stop,
    isActive: () =>
      stream !== null && stream.getTracks().some((track) => track.readyState === "live"),
  };
};
