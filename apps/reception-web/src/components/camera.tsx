"use client";

import jsQR from "jsqr";
import { useEffect, useEffectEvent, useRef, useState } from "react";

/** Wide enough to read a code at arm's length, small enough to read several times a second. */
const WIDTH = 640;

/** Reads codes with the camera until one is found, and goes on when `paused` ends. */
export function CodeCamera({
  paused,
  onRead,
}: {
  paused: boolean;
  onRead: (text: string) => void;
}) {
  const video = useRef<HTMLVideoElement>(null);
  const [state, setState] = useState<"starting" | "on" | "none">("starting");
  const found = useEffectEvent(onRead);

  useEffect(() => {
    let stream: MediaStream | undefined;
    let left = false;
    const start = async () => {
      stream = await navigator.mediaDevices.getUserMedia({
        video: { facingMode: "environment", width: { ideal: 1280 } },
      });
      if (left) return stream.getTracks().forEach((track) => track.stop());
      video.current!.srcObject = stream;
    };
    // No camera, no permission, or a page that was not loaded over HTTPS.
    start().catch(() => !left && setState("none"));
    return () => {
      left = true;
      stream?.getTracks().forEach((track) => track.stop());
    };
  }, []);

  useEffect(() => {
    if (state !== "on" || paused) return;
    const canvas = document.createElement("canvas");
    const context = canvas.getContext("2d", { willReadFrequently: true })!;
    const timer = setInterval(() => {
      const { videoWidth, videoHeight } = video.current!;
      if (!videoWidth) return;
      canvas.width = Math.min(videoWidth, WIDTH);
      canvas.height = Math.round((videoHeight / videoWidth) * canvas.width);
      context.drawImage(video.current!, 0, 0, canvas.width, canvas.height);
      const { data, width, height } = context.getImageData(0, 0, canvas.width, canvas.height);
      const code = jsQR(data, width, height, { inversionAttempts: "dontInvert" });
      if (code?.data) {
        clearInterval(timer);
        found(code.data);
      }
    }, 150);
    return () => clearInterval(timer);
  }, [state, paused]);

  return (
    <div className="relative aspect-video w-full overflow-hidden rounded-lg bg-ink">
      <video
        ref={video}
        autoPlay
        muted
        playsInline
        onLoadedData={() => setState("on")}
        aria-label="Camera"
        className={`size-full object-cover ${paused ? "opacity-40" : ""}`}
      />
      {state !== "on" && (
        <p className="absolute inset-0 grid place-content-center p-6 text-center text-card">
          {state === "starting"
            ? "Starting the camera. Allow it if the browser asks."
            : "No camera is available. Use a code reader instead."}
        </p>
      )}
    </div>
  );
}
