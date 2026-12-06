"use client";

import { Check, X } from "lucide-react";
import { AnimatePresence, motion } from "motion/react";
import { toast } from "sonner";
import { listItem } from "@/components/motion/variants";
import { PageHeader } from "@/components/herd/panel";
import { EmptyBlock, QueryState } from "@/components/herd/query-state";
import { AssetMark, HashScanLink, ModeBadge } from "@/components/herd/signals";
import { describeAction, venueLabel } from "@/components/trade/action-summary";
import { Button } from "@/components/ui/button";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { errorMessage } from "@/lib/api/client";
import { useCancelOrder, useOrders } from "@/lib/api/queries";
import type { Order, OrderStatus } from "@/lib/api/types";
import { formatPrice, timeAgo } from "@/lib/format";
import { cn } from "@/lib/utils";

const OPEN: OrderStatus[] = ["open", "stale", "submitted", "pending_approval", "unknown"];
const INTENT_STEPS = ["Submitted", "Solving", "Settled"] as const;

const STATUS_STYLE: Record<OrderStatus, string> = {
  open: "text-sky",
  stale: "text-brass",
  submitted: "text-brass",
  pending_approval: "text-brass",
  unknown: "text-brass",
  filled: "text-bull",
  failed: "text-bear",
  denied: "text-bear",
  cancelled: "text-muted-foreground",
  moved: "text-muted-foreground",
};

function IntentStepper({ status }: { status: OrderStatus }) {
  const reached = status === "submitted" || status === "unknown" ? 1 : status === "filled" || status === "failed" ? 2 : 0;
  return (
    <ol aria-label={`SODAX intent: ${status}`} className="flex items-center gap-1.5 text-xs">
      {INTENT_STEPS.map((step, i) => {
        const failedHere = status === "failed" && i === 2;
        const done = i < reached || status === "filled";
        return (
          <li key={step} className="flex items-center gap-1.5">
            {i > 0 && <span aria-hidden className={cn("h-px w-4", done ? "bg-bull" : "bg-border")} />}
            <span className={cn("flex items-center gap-1", done ? "text-foreground" : "text-muted-foreground", failedHere && "text-bear")}>
              <span
                aria-hidden
                className={cn(
                  "grid size-4 place-items-center rounded-full border",
                  done && "border-bull bg-bull/20",
                  i === reached && status === "submitted" && "animate-pulse border-brass",
                  failedHere && "border-bear bg-bear/20",
                )}
              >
                {done && <Check className="size-2.5 text-bull" />}
                {failedHere && <X className="size-2.5 text-bear" />}
              </span>
              {failedHere ? "Failed" : step}
            </span>
          </li>
        );
      })}
    </ol>
  );
}

function OrderRow({ order }: { order: Order }) {
  const cancel = useCancelOrder();
  const isIntent = order.action.venue === "sodax";
  const cancellable = OPEN.includes(order.status);
  return (
    <motion.li layout variants={listItem} initial="initial" animate="enter" exit="exit" className="flex flex-wrap items-center gap-x-5 gap-y-3 border-b px-4 py-3.5 last:border-0">
      <AssetMark symbol={order.action.asset_out} kind={isIntent ? "stock" : "crypto"} />
      <div className="min-w-0 flex-1 basis-56">
        <p className="font-medium">{describeAction(order.action)}</p>
        <p className="mt-0.5 flex flex-wrap gap-x-3 text-xs text-muted-foreground">
          <span>{venueLabel(order.action.venue)}</span>
          <time dateTime={order.created_at}>{timeAgo(order.created_at)}</time>
          <span className="font-mono">{order.id}</span>
          {order.filled_px && <span className="num">at {formatPrice(order.filled_px)}</span>}
        </p>
      </div>
      {isIntent ? <IntentStepper status={order.status} /> : <span className={cn("text-sm font-medium capitalize", STATUS_STYLE[order.status])}>{order.status.replace("_", " ")}</span>}
      <ModeBadge mode={order.mode} className="h-6" />
      <div className="flex w-full items-center justify-end gap-3 sm:w-auto">
        {order.tx_id && order.mode === "live" && <HashScanLink href={`https://hashscan.io/testnet/transaction/${encodeURIComponent(order.tx_id)}`} label="Transaction" />}
        {cancellable && (
          <Button
            variant="outline"
            size="sm"
            disabled={cancel.isPending}
            onClick={() => cancel.mutate(order.id, { onSuccess: () => toast.success("Order cancelled."), onError: (e) => toast.error(errorMessage(e)) })}
            aria-label={`Cancel ${describeAction(order.action)}`}
          >
            {cancel.isPending ? "Cancelling…" : "Cancel"}
          </Button>
        )}
      </div>
    </motion.li>
  );
}

function OrderList({ orders, empty }: { orders: Order[]; empty: string }) {
  if (!orders.length) return <EmptyBlock title={empty}>Orders the agent or you place show up here with their status.</EmptyBlock>;
  return (
    <ul className="rounded-xl border bg-card">
      <AnimatePresence initial={false}>
        {orders.map((o) => (
          <OrderRow key={o.id} order={o} />
        ))}
      </AnimatePresence>
    </ul>
  );
}

export function OrdersView() {
  const orders = useOrders();
  return (
    <>
      <PageHeader title="Orders" description="Limit orders on the SaucerSwap order book, swaps, and SODAX stock intents from submission to settlement." />
      <QueryState query={orders} label="orders">
        {(list) => {
          const open = list.filter((o) => OPEN.includes(o.status));
          const done = list.filter((o) => !OPEN.includes(o.status));
          return (
            <Tabs defaultValue="open">
              <TabsList className="mb-4 h-10">
                <TabsTrigger value="open" className="px-4">
                  Open ({open.length})
                </TabsTrigger>
                <TabsTrigger value="history" className="px-4">
                  History ({done.length})
                </TabsTrigger>
              </TabsList>
              <TabsContent value="open">
                <OrderList orders={open} empty="No open orders" />
              </TabsContent>
              <TabsContent value="history">
                <OrderList orders={done} empty="No fills yet" />
              </TabsContent>
            </Tabs>
          );
        }}
      </QueryState>
    </>
  );
}
