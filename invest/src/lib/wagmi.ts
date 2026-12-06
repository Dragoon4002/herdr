import { createPublicClient, http } from "viem";
import { createConfig, injected, mock } from "wagmi";
import { hederaTestnet, USE_MOCKS } from "@/config/chain";

export const wagmiConfig = createConfig({
  chains: [hederaTestnet],
  // Dev mocks get a fake wallet so the connected states can be seen without MetaMask.
  connectors: USE_MOCKS ? [mock({ accounts: ["0x5262c1cC5a74ed6BDEFC2C6908C19B1A11af9133"] }), injected()] : [injected()],
  transports: { [hederaTestnet.id]: http() },
  ssr: true,
});

export const publicClient = createPublicClient({ chain: hederaTestnet, transport: http() });
