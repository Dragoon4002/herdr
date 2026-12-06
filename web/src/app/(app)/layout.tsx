import { AppShell } from "@/components/shell/app-shell";
import { WalletGate } from "@/components/shell/wallet-gate";

// The gate sits outside the shell so a locked desk shows only the unlock card.
export default function AppLayout({ children }: { children: React.ReactNode }) {
  return (
    <WalletGate>
      <AppShell>{children}</AppShell>
    </WalletGate>
  );
}
