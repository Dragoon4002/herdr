"use client";

import { ConnectionsForm } from "@/components/settings/connections-form";
import { Button } from "@/components/ui/button";
import { StepFrame } from "./step-frame";

export function ConnectionsStep({ onDone }: { onDone: () => void }) {
  return (
    <StepFrame
      title="Connect to Hedera and SODAX"
      description="A dedicated RPC makes quotes and swaps reliable. The SODAX key unlocks tokenized stocks. Both are optional and can be changed in Settings."
      footer={
        <Button className="h-10 px-5" onClick={onDone}>
          Continue
        </Button>
      }
    >
      <ConnectionsForm />
    </StepFrame>
  );
}
