import { CircleAlert, RotateCw } from "lucide-react";

export function ErrorNote({ what, onRetry }: { what: string; onRetry?: () => void }) {
  return (
    <div role="alert" className="flex flex-wrap items-center gap-3 rounded-xl border border-bear/30 bg-bear/5 px-4 py-3 text-sm">
      <CircleAlert className="size-4 shrink-0 text-bear" aria-hidden="true" />
      <p className="min-w-0 flex-1 [overflow-wrap:anywhere]">{what} couldn&apos;t be loaded from Hedera. The RPC may be busy.</p>
      {onRetry && (
        <button type="button" onClick={onRetry} className="inline-flex items-center gap-1.5 rounded-md border bg-card px-2.5 py-1 font-medium hover:bg-muted">
          <RotateCw className="size-3.5" aria-hidden="true" /> Retry
        </button>
      )}
    </div>
  );
}

export function EmptyNote({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <div className="rounded-xl border border-dashed px-5 py-8 text-center">
      <p className="font-medium">{title}</p>
      <p className="mx-auto mt-1 max-w-sm text-sm text-muted-foreground">{children}</p>
    </div>
  );
}
