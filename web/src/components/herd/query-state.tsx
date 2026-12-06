"use client";

import type { UseQueryResult } from "@tanstack/react-query";
import { AlertTriangle, RotateCw } from "lucide-react";
import type { ReactNode } from "react";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { errorMessage } from "@/lib/api/client";

interface QueryStateProps<T> {
  query: UseQueryResult<T>;
  label: string;
  isEmpty?: (data: T) => boolean;
  empty?: ReactNode;
  skeleton?: ReactNode;
  children: (data: T) => ReactNode;
}

export function QueryState<T>({ query, label, isEmpty, empty, skeleton, children }: QueryStateProps<T>) {
  if (query.isPending) {
    return (
      <div role="status" aria-busy="true" aria-label={`Loading ${label}`}>
        {skeleton ?? <SkeletonRows />}
      </div>
    );
  }
  if (query.isError) return <ErrorBlock label={label} error={query.error} onRetry={() => query.refetch()} />;
  if (isEmpty?.(query.data)) return <>{empty}</>;
  return <>{children(query.data)}</>;
}

export function SkeletonRows({ rows = 3 }: { rows?: number }) {
  return (
    <div className="space-y-2.5">
      {Array.from({ length: rows }, (_, i) => (
        <Skeleton key={i} className="h-10 w-full bg-raised" />
      ))}
    </div>
  );
}

export function ErrorBlock({ label, error, onRetry }: { label: string; error: unknown; onRetry?: () => void }) {
  return (
    <div role="alert" className="flex flex-wrap items-start gap-3 rounded-lg border border-bear/40 bg-bear/5 p-3.5 text-sm">
      <AlertTriangle aria-hidden className="mt-0.5 size-4 shrink-0 text-bear" />
      <div className="min-w-0 flex-1">
        <p className="font-medium">Couldn’t load {label}.</p>
        <p className="mt-0.5 break-words text-muted-foreground">{errorMessage(error)}</p>
      </div>
      {onRetry && (
        <Button size="sm" variant="outline" onClick={onRetry}>
          <RotateCw aria-hidden /> Retry
        </Button>
      )}
    </div>
  );
}

export function EmptyBlock({ title, children, action }: { title: string; children?: ReactNode; action?: ReactNode }) {
  return (
    <div className="flex flex-col items-start gap-2 rounded-lg border border-dashed p-5">
      <p className="font-medium">{title}</p>
      {children && <p className="max-w-[56ch] text-sm text-muted-foreground">{children}</p>}
      {action && <div className="mt-1">{action}</div>}
    </div>
  );
}
