"use client";

import { useSearchParams } from "next/navigation";
import { Suspense } from "react";
import { ChatView } from "@/components/chat/chat-view";
import { DeskRail } from "@/components/chat/desk-rail";

// Keyed by session so opening another chat from the sidebar starts from that chat's history.
function Advisor() {
  const session = useSearchParams().get("session") ?? undefined;
  return <ChatView key={session ?? "new"} session={session} rail={<DeskRail />} />;
}

export default function AdvisorPage() {
  return (
    <Suspense>
      <Advisor />
    </Suspense>
  );
}
