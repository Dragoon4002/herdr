import { ChatView } from "@/components/chat/chat-view";
import { DeskRail } from "@/components/chat/desk-rail";

export default function AdvisorPage() {
  return (
    <div className="grid gap-8 xl:grid-cols-[minmax(0,1fr)_320px]">
      <div className="mx-auto w-full max-w-3xl min-w-0">
        <ChatView />
      </div>
      <div className="hidden xl:block">
        <div className="sticky top-20">
          <DeskRail />
        </div>
      </div>
    </div>
  );
}
