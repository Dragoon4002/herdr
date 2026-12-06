"use client";

import { useGSAP } from "@gsap/react";
import { gsap } from "gsap";
import { useRef, type ReactNode } from "react";
import { FULL, stepIn } from "@/components/motion/timelines";

interface StepFrameProps {
  title: string;
  description: ReactNode;
  children: ReactNode;
  footer: ReactNode;
}

export function StepFrame({ title, description, children, footer }: StepFrameProps) {
  const root = useRef<HTMLElement>(null);
  const heading = useRef<HTMLHeadingElement>(null);

  useGSAP(
    () => {
      heading.current?.focus({ preventScroll: true });
      const mm = gsap.matchMedia();
      mm.add(FULL, () => {
        if (root.current) stepIn(root.current);
      });
      return () => mm.revert();
    },
    { scope: root },
  );

  return (
    <section ref={root} aria-labelledby="step-title" className="flex min-h-full flex-col">
      <div data-step="title">
        <h1 id="step-title" ref={heading} tabIndex={-1} className="text-3xl font-semibold outline-none sm:text-4xl">
          {title}
        </h1>
        <div className="mt-2 max-w-[60ch] text-muted-foreground">{description}</div>
      </div>
      <div data-step="body" className="mt-8 flex-1 space-y-5">
        {children}
      </div>
      <footer className="mt-10 flex flex-wrap items-center gap-3 border-t pt-5">{footer}</footer>
    </section>
  );
}

export function FieldError({ id, children }: { id: string; children: ReactNode }) {
  return (
    <p id={id} role="alert" className="text-sm text-bear">
      {children}
    </p>
  );
}
