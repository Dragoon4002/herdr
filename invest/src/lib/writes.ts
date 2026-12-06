import { simulateContract, writeContract } from "wagmi/actions";
import type { Abi, Address, ContractFunctionName } from "viem";
import { wagmiConfig } from "./wagmi";

// Simulate first so reverts surface with a decoded reason before MetaMask opens.
export async function simulateAndWrite<const abi extends Abi>(
  address: Address,
  abi: abi,
  functionName: ContractFunctionName<abi, "nonpayable">,
  args: readonly unknown[] = [],
) {
  const { request } = await simulateContract(wagmiConfig, { address, abi, functionName, args } as never);
  return writeContract(wagmiConfig, request as never);
}
