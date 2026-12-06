import type { Transition, Variants } from "motion/react";

export const EASE_HERD = [0.22, 1, 0.36, 1] as const;

export const quick: Transition = { duration: 0.18, ease: EASE_HERD };
export const settle: Transition = { duration: 0.28, ease: EASE_HERD };
export const spring: Transition = { type: "spring", stiffness: 420, damping: 34 };

export const page: Variants = {
  initial: { opacity: 0, y: 6 },
  enter: { opacity: 1, y: 0, transition: settle },
};

export const card: Variants = {
  initial: { opacity: 0, y: 10, scale: 0.985 },
  enter: { opacity: 1, y: 0, scale: 1, transition: settle },
  exit: { opacity: 0, x: 24, transition: quick },
};

export const listItem: Variants = {
  initial: { opacity: 0, x: -8 },
  enter: { opacity: 1, x: 0, transition: quick },
  exit: { opacity: 0, height: 0, transition: quick },
};

export const stagger = (step = 0.04): Variants => ({
  enter: { transition: { staggerChildren: step } },
});
