import { gsap } from "gsap";

export const REDUCED = "(prefers-reduced-motion: reduce)";
export const FULL = "(prefers-reduced-motion: no-preference)";

export function committeeReveal(root: HTMLElement): gsap.core.Timeline {
  const q = gsap.utils.selector(root);
  const tl = gsap.timeline({ defaults: { ease: "power3.out" } });
  tl.from(q("[data-reveal=rating]"), { y: 14, opacity: 0, duration: 0.4 })
    .from(q("[data-reveal=meter]"), { scaleX: 0, transformOrigin: "left center", duration: 0.6 }, "<0.1")
    .from(q("[data-reveal=legend]"), { y: 8, opacity: 0, scale: 0.8, stagger: 0.08, duration: 0.3 }, "<0.15")
    .from(q("[data-reveal=case]"), { opacity: 0, x: (i: number) => (i ? 12 : -12), stagger: 0.1, duration: 0.35 }, "<0.2")
    .from(q("[data-reveal=footer]"), { opacity: 0, duration: 0.25 }, "<0.2");
  return tl;
}

export function stepIn(root: HTMLElement): gsap.core.Timeline {
  const q = gsap.utils.selector(root);
  return gsap
    .timeline({ defaults: { ease: "power2.out" } })
    .from(q("[data-step=title]"), { y: 18, opacity: 0, duration: 0.45 })
    .from(q("[data-step=body] > *"), { y: 10, opacity: 0, stagger: 0.06, duration: 0.3 }, "<0.15");
}

export function killSequence(root: HTMLElement): gsap.core.Timeline {
  const q = gsap.utils.selector(root);
  return gsap
    .timeline()
    .from(root, { clipPath: "inset(0 100% 0 0)", duration: 0.5, ease: "power3.inOut" })
    .from(q("[data-kill=icon]"), { scale: 2.2, rotate: -90, opacity: 0, duration: 0.45, ease: "back.out(2.5)" }, "<0.25")
    .from(q("[data-kill=text]"), { x: -8, opacity: 0, duration: 0.3 }, "<0.1");
}
