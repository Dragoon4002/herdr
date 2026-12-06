"use client";

import { useState } from "react";
import { toast } from "sonner";
import { QueryState } from "@/components/herd/query-state";
import { ConnectForm, RolePicker, type Connected } from "@/components/onboarding/model-step";
import { Button } from "@/components/ui/button";
import { useLlmConnections, useLlmRoles } from "@/lib/api/queries";
import type { LlmConnection, LlmRoleBinding } from "@/lib/api/types";

const budgetLabel = (c: LlmConnection) => (c.unlimited ? "no token cap" : `${(c.daily_token_budget ?? 200_000).toLocaleString()} tokens/day`);

function ConnectionRow({ conn, onPick }: { conn: LlmConnection; onPick: () => void }) {
  return (
    <li className="flex flex-wrap items-center justify-between gap-3 py-3">
      <div className="min-w-0">
        <p className="font-medium">{conn.name}</p>
        <p className="truncate font-mono text-xs text-muted-foreground">{conn.base_url}</p>
        <p className="text-xs text-muted-foreground">
          {conn.max_concurrency} concurrent · {budgetLabel(conn)}
        </p>
      </div>
      <Button variant="outline" size="sm" onClick={onPick} aria-label={`Test ${conn.name}`}>
        Test and pick models
      </Button>
    </li>
  );
}

function Roles({ roles, connections }: { roles: LlmRoleBinding[]; connections: LlmConnection[] }) {
  if (!roles.length) return <p className="text-sm text-muted-foreground">No model is bound yet.</p>;
  const name = (id: number) => connections.find((c) => c.id === id)?.name ?? `#${id}`;
  return (
    <dl className="grid max-w-xl grid-cols-2 gap-3 text-sm">
      {roles.map((r) => (
        <div key={r.role} className="rounded-lg bg-raised p-3">
          <dt className="text-xs text-muted-foreground">{r.role === "default" ? "Default (committee)" : r.role}</dt>
          <dd className="font-mono">
            {name(r.connection_id)} · {r.model}
          </dd>
        </div>
      ))}
    </dl>
  );
}

export function ModelsSection() {
  const connections = useLlmConnections();
  const roles = useLlmRoles();
  const [picked, setPicked] = useState<Connected | null>(null);
  const [adding, setAdding] = useState(false);
  const pick = (c: LlmConnection) => setPicked({ id: c.id, name: c.name, model: roles.data?.find((r) => r.connection_id === c.id)?.model ?? "" });
  const done = () => {
    toast.success("Model roles saved.");
    setPicked(null);
  };
  return (
    <div className="space-y-5">
      <QueryState query={connections} label="model connections">
        {(list) => (
          <>
            <Roles roles={roles.data ?? []} connections={list} />
            <ul aria-label="Model connections" className="divide-y">
              {list.map((c) => (
                <ConnectionRow key={c.id} conn={c} onPick={() => pick(c)} />
              ))}
            </ul>
          </>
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
