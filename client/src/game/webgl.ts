// Kept apart from city-scene.ts so that asking for WebGL does not load Pixi.
/** True when this browser can give us a WebGL context (a jsdom test or a very old device cannot). */
let webgl: boolean | undefined;
export function canUseWebGL(): boolean {
  if (webgl !== undefined) return webgl;
  try {
    const c = document.createElement("canvas");
    webgl = !!(c.getContext("webgl2") || c.getContext("webgl"));
  } catch {
    webgl = false;
  }
  return webgl;
}
