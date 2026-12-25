"use client";

import { useEffect, useRef, useState } from "react";

import { unwrap } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";
import { Button, Problem, useAction } from "@gatepass/web-ui";

/** Large enough to recognize somebody, small enough to load at once. */
const SIDE = 720;

/** Cuts the middle square out of a picture and makes a small JPEG of it. */
async function portrait(source: CanvasImageSource, width: number, height: number) {
  const crop = Math.min(width, height);
  const canvas = document.createElement("canvas");
  canvas.width = canvas.height = Math.min(crop, SIDE);
  canvas
    .getContext("2d")!
    .drawImage(
      source,
      (width - crop) / 2,
      (height - crop) / 2,
      crop,
      crop,
      0,
      0,
      canvas.width,
      canvas.height,
    );
  const photo = await new Promise<Blob | null>((resolve) =>
    canvas.toBlob(resolve, "image/jpeg", 0.9),
  );
  if (!photo) throw new Error("The browser could not make a photo.");
  return photo;
}

/** Takes a photo with the camera, or accepts a picture where there is none. */
export function TakePhoto({
  visitorId,
  onSaved,
}: {
  visitorId: string;
  onSaved: () => Promise<void>;
}) {
  const { session } = useSession();
  const video = useRef<HTMLVideoElement>(null);
  const [camera, setCamera] = useState<"starting" | "on" | "none">("starting");
  const [photo, setPhoto] = useState<{ file: Blob; url: string }>();
  const [unreadable, setUnreadable] = useState(false);

  useEffect(() => {
    let stream: MediaStream | undefined;
    let left = false;
    const start = async () => {
      stream = await navigator.mediaDevices.getUserMedia({ video: { width: 1280, height: 720 } });
      if (left) return stream.getTracks().forEach((track) => track.stop());
      video.current!.srcObject = stream;
    };
    // No camera, no permission, or a page that was not loaded over HTTPS.
    start().catch(() => !left && setCamera("none"));
    return () => {
      left = true;
      stream?.getTracks().forEach((track) => track.stop());
    };
  }, []);
  useEffect(() => () => URL.revokeObjectURL(photo?.url ?? ""), [photo]);

  const keep = (file: Blob) => setPhoto({ file, url: URL.createObjectURL(file) });
  const take = useAction(async () => {
    const { videoWidth, videoHeight } = video.current!;
    keep(await portrait(video.current!, videoWidth, videoHeight));
  });
  const choose = async (file: File | undefined) => {
    if (!file) return;
    setUnreadable(false);
    try {
      const picture = await createImageBitmap(file);
      keep(await portrait(picture, picture.width, picture.height));
    } catch {
      setUnreadable(true);
    }
  };
  const save = useAction(async () => {
    await unwrap(
      session.api.PUT("/reception/visitors/{id}/photo", {
        params: { path: { id: visitorId } },
        // The contract calls a file a string.
        body: photo!.file as unknown as string,
        bodySerializer: (body) => body as unknown as Blob,
        headers: { "Content-Type": "image/jpeg" },
      }),
    );
    await onSaved();
  });

  return (
    <div className="grid gap-5">
      <Problem error={take.error ?? save.error} />
      <div className="relative mx-auto aspect-square w-full max-w-80 overflow-hidden rounded-lg bg-ink">
        <video
          ref={video}
          autoPlay
          muted
          playsInline
          // Only now is there a picture to take. Being allowed to use the camera comes earlier.
          onLoadedData={() => setCamera("on")}
          aria-label="Camera"
          className="size-full object-cover"
        />
        {photo && (
          // eslint-disable-next-line @next/next/no-img-element
          <img
            src={photo.url}
            alt="The new photo"
            className="absolute inset-0 size-full object-cover"
          />
        )}
        {camera !== "on" && !photo && (
          <p className="absolute inset-0 grid place-content-center p-6 text-center text-card">
            {camera === "starting"
              ? "Starting the camera. Allow it if the browser asks."
              : "No camera is available. Choose a picture instead."}
          </p>
        )}
      </div>
      {photo ? (
        <div className="flex flex-wrap justify-center gap-3">
          <Button busy={save.busy} onClick={() => void save.run()}>
            Use this photo
          </Button>
          <Button look="quiet" onClick={() => setPhoto(undefined)}>
            Try again
          </Button>
        </div>
      ) : (
        <div className="flex flex-wrap justify-center gap-3">
          {camera === "on" && (
            <Button busy={take.busy} onClick={() => void take.run()}>
              Take photo
            </Button>
          )}
          <label className="flex min-h-11 cursor-pointer items-center rounded-lg border border-line bg-card px-5 font-semibold hover:border-ink has-focus-visible:outline-3 has-focus-visible:outline-offset-2 has-focus-visible:outline-green">
            Choose a picture
            <input
              type="file"
              accept="image/*"
              className="sr-only"
              onChange={(event) => void choose(event.target.files?.[0])}
            />
          </label>
        </div>
      )}
      <p role="alert" className="text-center text-danger empty:hidden">
        {unreadable && "This file is not a picture that the browser can read. Choose another one."}
      </p>
    </div>
  );
}
