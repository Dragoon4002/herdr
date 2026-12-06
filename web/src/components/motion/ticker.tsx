"use client";

import { useGSAP } from "@gsap/react";
import { gsap } from "gsap";
import { useRef } from "react";
import { FULL, REDUCED } from "./timelines";

gsap.registerPlugin(useGSAP);

interface TickerProps {
  value: number;
  format: (n: number) => string;
  className?: string;
}

export function Ticker({ value, format, className }: TickerProps) {
  const ref = useRef<HTMLSpanElement>(null);
  const shown = useRef(0);

  useGSAP(
    () => {
      const el = ref.current;
      if (!el) return;
      const mm = gsap.matchMedia();
      mm.add(FULL, () => {
        const state = { n: shown.current };
        gsap.to(state, {
          n: value,
          duration: 0.9,
          ease: "power3.out",
          onUpdate: () => {
            shown.current = state.n;
            el.textContent = format(state.n);
          },
        });
      });
      mm.add(REDUCED, () => {
        shown.current = value;
        el.textContent = format(value);
      });
      return () => mm.revert();
    },
    { dependencies: [value] },
  );

  return (
    <span ref={ref} className={className}>
      {format(value)}
    </span>
  );
}
