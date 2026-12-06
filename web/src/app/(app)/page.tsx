import { ChatView } from "@/components/chat/chat-view";
import { DeskRail } from "@/components/chat/desk-rail";

export default function AdvisorPage() {
  return <ChatView rail={<DeskRail />} />;
}
