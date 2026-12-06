"use client";

import { CheckCircle2, CircleHelp, XCircle } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import { QueryState } from "@/components/herd/query-state";
import { ConnectForm, RolePicker } from "@/components/onboarding/model-step";
import { Button } from "@/components/ui/button";
import { useLlmConnections, useLlmRoles } from "@/lib/api/queries";
import type { LlmConnection } from "@/lib/api/types";
import { cn } from "@/lib/utils";

const STATUS_ICON = { ok: CheckCircle2, failed: XCircle, untested: CircleHelp };

function ConnectionRow({ conn, onPick }: { conn: LlmConnection; onPick: () => void }) {
  const Icon = STATUS_ICON[conn.status ?? "untested"];
  return (
    <li className="flex flex-wrap items-center justify-between gap-3 py-3">
      <div className="min-w-0">
        <p className="flex items-center gap-2 font-medium">
          <Icon aria-hidden className={cn("size-4", conn.status === "ok" ? "text-bull" : conn.status === "failed" ? "text-bear" : "text-muted-foreground")} />
          {conn.provider}
        </p>
        <p className="truncate font-mono text-xs text-muted-foreground">{conn.base_url}</p>
      </div>
      <Button variant="outline" size="sm" onClick={onPick} aria-label={`Test and pick models from ${conn.provider}`}>
        Test and pick models
      </Button>
    </li>
  );
}

function Roles() {
  const roles = useLlmRoles();
  if (!roles.data) return null;
  return (
    <dl className="grid max-w-xl grid-cols-2 gap-3 text-sm">
      <div className="rounded-lg bg-raised p-3">
        <dt className="text-xs text-muted-foreground">Deep model (committee)</dt>
        <dd className="font-mono">{roles.data.deep || "not set"}</dd>
      </div>
      <div className="rounded-lg bg-raised p-3">
        <dt className="text-xs text-muted-foreground">Quick model (chat)</dt>
        <dd className="font-mono">{roles.data.quick || "not set"}</dd>
      </div>
    </dl>
  );
}

export function ModelsSection() {
  const connections = useLlmConnections();
  const [picked, setPicked] = useState<LlmConnection | null>(null);
  const [adding, setAdding] = useState(false);
  const done = () => {
    toast.success("Model roles saved.");
    setPicked(null);
  };
  return (
    <div className="space-y-5">
      <Roles />
      <QueryState query={connections} label="model connections">
        {(list) => (
          <ul aria-label="Model connections" className="divide-y">
            {list.map((c) => (
              <ConnectionRow key={c.id} conn={c} onPick={() => setPicked(c)} />
            ))}
          </ul>
        )}
      </QueryState>
      {picked && <RolePicker key={picked.id} connection={picked} onSaved={done} />}
      {adding ? (
        <ConnectForm
          onConnected={(c) => {
            setAdding(false);
            setPicked(c);
          }}
        />
      ) : (
        <Button variant="outline" className="h-9" onClick={() => setAdding(true)}>
          Add a connection
        </Button>
      )}
    </div>
  );
}
