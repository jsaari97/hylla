import { cubicOut } from "svelte/easing";

export function popupMotion(_node: HTMLElement, { closing = false } = {}) {
  const reduced = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  return {
    duration: reduced ? 0 : closing ? 100 : 140,
    easing: cubicOut,
    css: (t: number, u: number) =>
      `opacity: ${t}; transform: scale(${1 - u * (closing ? 0.02 : 0.04)})`,
  };
}

export function nextMenuItem(key: string, items: HTMLButtonElement[], active: Element | null) {
  if (!items.length) return undefined;
  const index = items.findIndex((item) => item === active);
  switch (key) {
    case "ArrowDown": return items[(index + 1) % items.length];
    case "ArrowUp": return items[(index + items.length - 1) % items.length];
    case "Home": return items[0];
    case "End": return items[items.length - 1];
  }
}

export type Anchor = { x: number; y: number; trigger: HTMLElement };

export function popup(node: HTMLElement, { anchor, close }: { anchor: Anchor; close: () => void }) {
  // Filtering can shorten the list. Keep the search field in place.
  let top = anchor.y;
  function position() {
    const left = Math.max(8, Math.min(anchor.x, innerWidth - node.offsetWidth - 8));
    node.style.left = left + "px";
    top = Math.max(8, Math.min(top, innerHeight - node.offsetHeight - 8));
    node.style.top = top + "px";
    node.style.transformOrigin = `${anchor.x - left}px ${anchor.y - top}px`;
  }
  // Svelte marks the fading surface inert before the next panel takes focus.
  const surface = node.querySelector<HTMLElement>(".book-popup") ?? node;
  function dismiss(event: Event) {
    if (!surface.inert && !event.composedPath().includes(node)) close();
  }
  function escape(event: KeyboardEvent) {
    if (!surface.inert && event.key === "Escape" && !event.defaultPrevented) {
      event.preventDefault();
      close();
      anchor.trigger.focus({ preventScroll: true });
    }
  }
  const observer = new ResizeObserver(position);
  observer.observe(node);
  position();
  (node.querySelector("input") ?? node.querySelector("button"))?.focus({ preventScroll: true });
  window.addEventListener("keydown", escape);
  window.addEventListener("pointerdown", dismiss, true);
  window.addEventListener("focusin", dismiss);
  window.addEventListener("resize", position);
  window.addEventListener("blur", close);
  return {
    destroy() {
      observer.disconnect();
      window.removeEventListener("keydown", escape);
      window.removeEventListener("pointerdown", dismiss, true);
      window.removeEventListener("focusin", dismiss);
      window.removeEventListener("resize", position);
      window.removeEventListener("blur", close);
    },
  };
}
