export type Anchor = { x: number; y: number; trigger: HTMLElement };

export function popup(node: HTMLElement, { anchor, close }: { anchor: Anchor; close: () => void }) {
  // Filtering can shorten the list. Keep the search field in place.
  let top = anchor.y;
  function position() {
    node.style.left = Math.max(8, Math.min(anchor.x, innerWidth - node.offsetWidth - 8)) + "px";
    top = Math.max(8, Math.min(top, innerHeight - node.offsetHeight - 8));
    node.style.top = top + "px";
  }
  function dismiss(event: Event) {
    if (!event.composedPath().includes(node)) close();
  }
  function escape(event: KeyboardEvent) {
    if (event.key === "Escape" && !event.defaultPrevented) {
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
