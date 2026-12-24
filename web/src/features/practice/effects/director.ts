// The choreography: what the scene, the page and the sound do together for
// each event of the game. Components report events and know nothing of effects.
import { sceneLevel } from "../game/run";
import type { Material } from "../game/stages";
import { paintWall } from "./paint";
import type { Mood, Scene } from "./scene";
import type { SoundBoard } from "./sound";

type Center = { x: number; y: number };

/** The broken edge of a wall: its own colour in shadow. A dark edge would flicker as the pieces fly past. */
function sideOf(wall: Element): string {
  return `color-mix(in srgb, ${getComputedStyle(wall).backgroundColor} 72%, #17130d)`;
}

const slam = "cubic-bezier(.2,1.6,.4,1)";

export class Director {
  private scene: Scene | null = null;
  /** Holds the parts that shake, marked with data-shakes. Keys and texts stand still. */
  private stage: HTMLElement | null = null;

  constructor(
    readonly sound: SoundBoard,
    private readonly reduced: boolean,
  ) {}

  /** Takes over a scene and the stage around it; returns the way back. */
  attach(scene: Scene, stage: HTMLElement): () => void {
    this.scene = scene;
    this.stage = stage;
    return () => {
      scene.destroy();
      this.scene = null;
      this.stage = null;
    };
  }

  setMood(mood: Mood): void {
    this.scene?.setMood(mood);
  }

  setTension(t: number): void {
    this.scene?.setTension(this.reduced ? 0 : t);
  }

  /** The vanishing point is where the walls come from. */
  aimAt(el: Element): void {
    this.scene?.setFocus(this.center(el));
  }

  /** A digit is typed (or taken back): a tap with the hammer. */
  tap(wall: HTMLElement | null, slot: Element | null, typed: boolean): void {
    this.sound.key();
    if (!wall) return;
    const side = Math.random() < 0.5 ? -1 : 1;
    this.animate(wall, [{ transform: "scale(1)" }, { transform: `scale(${typed ? "0.98" : "0.99"}) rotate(${(side * 0.4).toFixed(2)}deg)`, offset: 0.25 }, { transform: "scale(1)" }], 170);
    if (typed && slot) this.scene?.sparks(this.center(slot), 5, 420);
  }

  /** One of the options is taken: it goes down like a key and strikes sparks. */
  choose(option: Element | null): void {
    this.sound.key();
    if (!option) return;
    this.press(option);
    this.scene?.sparks(this.center(option), 8, 520);
  }

  /** A mixed game changes the game: through a gate in its colour. */
  turn(color: string): void {
    this.sound.turn();
    this.scene?.passGate(color);
  }

  /** The hammer goes back while the server checks the answer. */
  windUp(wall: HTMLElement | null): void {
    if (wall) this.animate(wall, [{ transform: "scale(1)" }, { transform: "scale(0.96)" }], 110, { easing: "ease-out", fill: "forwards" });
  }

  release(wall: HTMLElement | null): void {
    if (typeof wall?.getAnimations === "function") wall.getAnimations().forEach((a) => { a.cancel(); });
  }

  /** The wall breaks at the answer. Call it while the old wall is still on the page. */
  smash(hit: HTMLElement | null, slot: Element | null, combo: number, material: Material, finale = false): void {
    const level = sceneLevel(combo);
    this.sound.hit(combo);
    if (level > sceneLevel(combo - 1)) this.sound.levelUp(combo);
    if (this.reduced || !hit) return;
    // The part that is hit wraps the wall, or is the wall itself.
    const wall = hit.querySelector<HTMLElement>("[data-material]") ?? hit;
    const power = 1 + level * 0.45 + (finale ? 1.5 : 0);
    const texture = paintWall(wall);
    if (texture && this.scene) {
      this.scene.blast({ rect: this.rect(wall), texture, from: this.center(slot ?? wall), material, side: sideOf(wall), power });
    }
    this.kick(3 + power * 3);
  }

  /** Points leave the broken wall and land in the score. */
  score(answer: { points: number; speedPoints: number }, from: Element | null, target: Element | null): void {
    if (!from || !target || answer.points === 0) return;
    this.scene?.fly(this.center(from), this.center(target), 10 + Math.round(answer.speedPoints / 2));
    this.animate(target, [{ transform: "scale(1)" }, { transform: "scale(1)", offset: 0.6 }, { transform: "scale(1.28) rotate(-3deg)", offset: 0.72 }, { transform: "scale(1)" }], 780);
  }

  /** The wall holds: a hard stop, a shake, and the combo falls apart. */
  bounce(wall: HTMLElement | null, slot: Element | null, combo: HTMLElement | null, timedOut: boolean): void {
    this.sound.miss();
    if (this.reduced) return;
    if (slot) this.scene?.sparks(this.center(slot), 14, 520, ["#17130d"]);
    const broken = combo && paintWall(combo);
    if (broken) this.scene?.blast({ rect: this.rect(combo), texture: broken, from: this.center(combo), material: "concrete", side: null, power: 0 });
    this.scene?.recoil();
    if (wall) {
      const hit = timedOut ? "1.16" : "1.05";
      this.animate(wall, [
        { transform: `scale(${hit})` },
        { transform: `scale(${hit}) translateX(-3.5%) rotate(-1.6deg)`, offset: 0.12 },
        { transform: "translateX(3%) rotate(1.3deg)", offset: 0.3 },
        { transform: "translateX(-2%) rotate(-.8deg)", offset: 0.5 },
        { transform: "translateX(1%)", offset: 0.72 },
        { transform: "none" },
      ], 460);
    }
    if (timedOut) this.kick(18);
  }

  star(el: Element | null, count: number): void {
    this.sound.count(count);
    if (!el) return;
    this.scene?.sparks(this.center(el), 26, 640);
    this.kick(8);
  }

  /** Breaking out: more paper for more stars. */
  finale(stars: number, maxStars: number): void {
    if (stars === 0) return;
    this.sound.win();
    this.scene?.celebrate(0.25 + (0.75 * stars) / maxStars);
  }

  /** The on-screen key follows the real keyboard. */
  press(key: Element | null): void {
    if (key) this.animate(key, [{ transform: "none" }, { transform: "translateY(5px)", offset: 0.35 }, { transform: "none" }], 130);
  }

  /** One knock that settles. Shaking to and fro would make every edge on the screen flash. */
  private kick(px: number): void {
    for (const el of this.stage?.querySelectorAll("[data-shakes]") ?? []) {
      this.animate(el, [{ transform: "none" }, { transform: `translate(${String(-px * 0.5)}px, ${String(px)}px)`, offset: 0.2 }, { transform: "none" }], 300, { easing: "ease-out" });
    }
  }

  private animate(el: Element, frames: Keyframe[], duration: number, options: KeyframeAnimationOptions = {}): void {
    if (this.reduced || typeof el.animate !== "function") return;
    el.animate(frames, { duration, easing: slam, ...options });
  }

  private rect(el: Element): DOMRect {
    const r = el.getBoundingClientRect();
    const o = this.scene?.origin() ?? new DOMRect();
    return new DOMRect(r.x - o.x, r.y - o.y, r.width, r.height);
  }

  private center(el: Element): Center {
    const r = this.rect(el);
    return { x: r.x + r.width / 2, y: r.y + r.height / 2 };
  }
}
