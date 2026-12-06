import type { Metadata } from "next";
import { CommitteeRoom } from "@/components/committee/committee-room";

export const metadata: Metadata = { title: "Committee" };

export default function CommitteePage() {
  return <CommitteeRoom />;
}
