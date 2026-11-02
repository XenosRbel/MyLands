import { useEffect, useRef, useState } from "react";
import { Application } from "pixi.js";
import { drawCityScene, type CityScene, type SceneDebug, type SceneHandlers, type SceneInput } from "../game/city-scene";

/** The city board on a WebGL canvas. The scene is redrawn when the input changes; the canvas keeps the size of its box. */
export function CityBoardCanvas({ input, handlers, debug }: { input: SceneInput; handlers: SceneHandlers; debug?: SceneDebug }) {
  const host = useRef<HTMLDivElement>(null);
  const app = useRef<Application | null>(null);
  const scene = useRef<CityScene | null>(null);
  const [ready, setReady] = useState(false);
  const latest = useRef({ input, handlers, debug });
  latest.current = { input, handlers, debug };
  const key = JSON.stringify(input) + JSON.stringify(debug ?? {});

  useEffect(() => {
    let gone = false;
    const a = new Application();
    const ready = a.init({ resizeTo: host.current!, backgroundAlpha: 0, antialias: true, resolution: window.devicePixelRatio || 1, autoDensity: true }).then(() => {
      if (gone) return;
      host.current!.appendChild(a.canvas);
      app.current = a;
      a.renderer.on("resize", () => scene.current?.fit("cover"));
    });
    (host.current as HTMLDivElement & { _ready?: Promise<void> })._ready = ready;
    return () => {
      gone = true;
      app.current = null;
      scene.current = null;
      void ready.then(() => { try { a.destroy(true, { children: true }); } catch { /* already destroyed */ } });
    };
  }, []);

  useEffect(() => {
    let stale = false;
    const ready = (host.current as HTMLDivElement & { _ready?: Promise<void> })._ready;
    void ready?.then(async () => {
      const a = app.current;
      if (!a || stale) return;
      const next = await drawCityScene(a, latest.current.input, latest.current.handlers, latest.current.debug);
      if (stale || app.current !== a) { next.destroy(); return; }
      scene.current?.destroy();
      scene.current = next;
      setReady(true); // the first finished scene fades in over the dark base
    });
    return () => { stale = true; };
  }, [key]);

  return <div ref={host} className={"city-board-canvas" + (ready ? " ready" : "")} />;
}
