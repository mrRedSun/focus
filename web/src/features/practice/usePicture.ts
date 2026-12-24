import { useEffect, useState } from "react";

/** Before each new attempt to load a picture that did not arrive. */
const retryMs = [250, 1000];

export interface Picture {
  /** It is in the browser and decoded, so it appears together with its wall. Also true when there is nothing to load. */
  ready: boolean;
  failed: boolean;
  retry: () => void;
}

/** Loads the picture of a question before the question is shown. */
export function usePicture(url: string | null): Picture {
  const [loaded, setLoaded] = useState<{ url: string; image: HTMLImageElement | null } | null>(null);
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    if (url === null) return;
    let current = true;
    let pause: ReturnType<typeof setTimeout> | undefined;
    const load = (tries: number) => {
      const image = new Image();
      image.src = url;
      image.decode().then(
        // Holding on to the image keeps it in the browser's memory.
        () => { if (current) setLoaded({ url, image }); },
        () => {
          if (!current) return;
          const wait = retryMs[tries];
          if (wait === undefined) setLoaded({ url, image: null });
          else pause = setTimeout(() => { load(tries + 1); }, wait);
        },
      );
    };
    load(0);
    return () => {
      current = false;
      clearTimeout(pause);
    };
  }, [url, attempt]);
  const mine = loaded?.url === url ? loaded : null;
  return {
    ready: url === null || Boolean(mine?.image),
    failed: mine !== null && mine.image === null,
    retry: () => {
      setLoaded(null);
      setAttempt(attempt + 1);
    },
  };
}
