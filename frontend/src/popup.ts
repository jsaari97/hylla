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

type PopupOptions = { close: () => void } & (
  | { anchor: Anchor }
  | { trigger: HTMLElement; selectedIndex: number }
);

const viewportInset = 8;

export function popup(node: HTMLElement, options: PopupOptions) {
  const { close } = options;
  const anchor = "anchor" in options ? options.anchor : undefined;
  const trigger = "trigger" in options ? options.trigger : options.anchor.trigger;
  // Filtering can shorten a point-anchored popup. Keep its search field in place.
  let top = anchor?.y ?? 0;
  function position() {
    if (anchor) {
      const left = Math.max(viewportInset, Math.min(anchor.x, innerWidth - node.offsetWidth - viewportInset));
      top = Math.max(viewportInset, Math.min(top, innerHeight - node.offsetHeight - viewportInset));
      node.style.left = left + "px";
      node.style.transformOrigin = `${anchor.x - left}px ${anchor.y - top}px`;
    } else {
      const rect = trigger.getBoundingClientRect();
      const below = rect.bottom + 5;
      const fitsBelow = below + node.offsetHeight <= innerHeight - viewportInset;
      top = Math.max(viewportInset, fitsBelow ? below : rect.top - node.offsetHeight - 5);
      node.style.left = Math.max(viewportInset, rect.right - node.offsetWidth) + "px";
      node.style.transformOrigin = fitsBelow ? "top right" : "bottom right";
    }
    node.style.top = top + "px";
  }

  // Svelte marks the fading surface inert before the next panel takes focus.
  const surface = node.querySelector<HTMLElement>(".book-popup") ?? node;
  function dismiss(event: Event) {
    const path = event.composedPath();
    if (!surface.inert && !path.includes(node) && (anchor || !path.includes(trigger))) close();
  }
  function escape(event: KeyboardEvent) {
    if (!surface.inert && event.key === "Escape" && !event.defaultPrevented) {
      event.preventDefault();
      close();
      trigger.focus({ preventScroll: true });
    }
  }

  position();
  let observer: ResizeObserver | undefined;
  if ("selectedIndex" in options) {
    node.querySelectorAll("button")[options.selectedIndex]?.focus({ preventScroll: true });
    // The shelf and details panel have independent scroll containers.
    window.addEventListener("scroll", dismiss, true);
    window.addEventListener("resize", dismiss);
  } else {
    observer = new ResizeObserver(position);
    observer.observe(node);
    (node.querySelector("input") ?? node.querySelector("button"))?.focus({ preventScroll: true });
    window.addEventListener("keydown", escape);
    window.addEventListener("resize", position);
    window.addEventListener("blur", close);
  }
  window.addEventListener("pointerdown", dismiss, true);
  window.addEventListener("focusin", dismiss);
  return {
    destroy() {
      observer?.disconnect();
      window.removeEventListener("keydown", escape);
      window.removeEventListener("pointerdown", dismiss, true);
      window.removeEventListener("focusin", dismiss);
      window.removeEventListener("scroll", dismiss, true);
      window.removeEventListener("resize", dismiss);
      window.removeEventListener("resize", position);
      window.removeEventListener("blur", close);
    },
  };
}
