import type { Metadata } from "next";
import { SetupWizard } from "@/components/onboarding/wizard";

export const metadata: Metadata = { title: "Set up" };

export default function SetupPage() {
  return <SetupWizard />;
}
