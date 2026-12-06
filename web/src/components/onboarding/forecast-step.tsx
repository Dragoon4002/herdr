"use client";

import { ForecastForm } from "@/components/forecast/forecast-form";
import { Button } from "@/components/ui/button";
import { StepFrame } from "./step-frame";

export function ForecastStep({ onDone }: { onDone: () => void }) {
  return (
    <StepFrame
      title="Choose how forecasting runs"
      description="Kronos samples possible price paths to estimate the odds of a higher close. The defaults work on any machine; a GPU makes it faster and lets you sample more paths."
      footer={
        <Button variant="ghost" className="h-10" onClick={onDone}>
          Skip and keep Built-in CPU, Balanced
        </Button>
      }
    >
      <ForecastForm onSaved={onDone} submitLabel="Save and continue" />
    </StepFrame>
  );
}
