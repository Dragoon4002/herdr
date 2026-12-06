"use client";

import { KeyRound, Sparkles } from "lucide-react";
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import type { Wallet } from "@/lib/api/types";
import { StepFrame } from "./step-frame";
import { Balances } from "./wallet-balances";
import { GenerateFlow } from "./wallet-generate-flow";
import { ImportForm } from "./wallet-import-form";

export function WalletStep({ passphrase, onDone }: { passphrase: string; onDone: () => void }) {
  const [wallet, setWallet] = useState<Wallet | null>(null);
  return (
    <StepFrame
      title="Add a wallet"
      description="Herdr trades from one Hedera account. Bring an existing key or let Herdr make one. Everything starts in paper mode either way."
      footer={
        <Button className="h-10 px-5" disabled={!wallet} onClick={onDone}>
          Continue
        </Button>
      }
    >
      {wallet ? (
        <Balances wallet={wallet} />
      ) : (
        <Tabs defaultValue="generate" className="max-w-2xl">
          <TabsList className="h-10">
            <TabsTrigger value="generate" className="px-3">
              <Sparkles aria-hidden /> Generate new
            </TabsTrigger>
            <TabsTrigger value="import" className="px-3">
              <KeyRound aria-hidden /> Import key
            </TabsTrigger>
          </TabsList>
          <TabsContent value="generate" className="pt-4">
            <GenerateFlow passphrase={passphrase} onReady={setWallet} />
          </TabsContent>
          <TabsContent value="import" className="pt-4">
            <ImportForm passphrase={passphrase} onImported={setWallet} />
          </TabsContent>
        </Tabs>
      )}
    </StepFrame>
  );
}
