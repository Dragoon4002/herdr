"use client";

import { KeyRound } from "lucide-react";
import { useState, type FormEvent } from "react";
import { toast } from "sonner";
import { CopyButton } from "@/components/herd/copy-button";
import { EmptyBlock, QueryState } from "@/components/herd/query-state";
import { FieldError } from "@/components/onboarding/step-frame";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { errorMessage } from "@/lib/api/client";
import { useAgentTokens, useCreateAgentToken, useRevokeAgentToken } from "@/lib/api/queries";
import type { AgentToken } from "@/lib/api/types";
import { timeAgo } from "@/lib/format";

type Client = AgentToken["client"];

const MCP_URL = "http://127.0.0.1:7070/mcp";
const AGENT_SCOPES = ["read", "propose", "chat"];

const CLIENTS: Record<Client, { name: string; snippet: (token: string) => string }> = {
  "claude-code": {
    name: "Claude Code",
    snippet: (t) => `claude mcp add --transport http herdr ${MCP_URL} --header "Authorization: Bearer ${t}"`,
  },
  codex: {
    name: "Codex",
    snippet: (t) => `# ~/.codex/config.toml\n[mcp_servers.herdr]\nurl = "${MCP_URL}"\nbearer_token = "${t}"`,
  },
  opencode: {
    name: "opencode",
    snippet: (t) => JSON.stringify({ mcp: { herdr: { type: "remote", url: MCP_URL, headers: { Authorization: `Bearer ${t}` } } } }, null, 2),
  },
};

function NewToken({ token }: { token: AgentToken }) {
  const snippet = CLIENTS[token.client].snippet(token.token!);
  return (
    <div role="status" className="space-y-3 rounded-xl border border-brass/50 bg-brass/5 p-4">
      <p className="text-sm font-medium">Copy this now. Herdr shows the token once and only stores its hash.</p>
      <div className="flex items-center gap-2">
        <code className="min-w-0 flex-1 truncate rounded-md bg-background px-3 py-2 font-mono text-sm">{token.token}</code>
        <CopyButton value={token.token!} label="Copy token" />
      </div>
      <p className="text-sm text-muted-foreground">Add it to {CLIENTS[token.client].name}:</p>
      <div className="flex items-start gap-2">
        <pre className="min-w-0 flex-1 overflow-x-auto rounded-md bg-background p-3 font-mono text-xs leading-relaxed">{snippet}</pre>
        <CopyButton value={snippet} label="Copy install snippet" />
      </div>
    </div>
  );
}

function CreateToken({ onCreated }: { onCreated: (t: AgentToken) => void }) {
  const create = useCreateAgentToken();
  const [client, setClient] = useState<Client>("claude-code");
  const [name, setName] = useState("");
  const submit = (e: FormEvent) => {
    e.preventDefault();
    create.mutate({ name: name || `${CLIENTS[client].name} on this machine`, client, scopes: AGENT_SCOPES }, { onSuccess: onCreated });
  };
  return (
    <form onSubmit={submit} className="flex flex-wrap items-end gap-3">
      <div className="space-y-1.5">
        <Label htmlFor="agent-client">Agent</Label>
        <Select value={client} onValueChange={(v) => setClient(v as Client)}>
          <SelectTrigger id="agent-client" className="h-10 w-40">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {Object.entries(CLIENTS).map(([id, c]) => (
              <SelectItem key={id} value={id}>
                {c.name}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      <div className="min-w-48 flex-1 space-y-1.5">
        <Label htmlFor="agent-name">Name (optional)</Label>
        <Input id="agent-name" className="h-10" placeholder="Work laptop" value={name} onChange={(e) => setName(e.target.value)} />
      </div>
      <Button type="submit" className="h-10" disabled={create.isPending}>
        <KeyRound aria-hidden /> {create.isPending ? "Creating…" : "Create token"}
      </Button>
      {create.isError && <FieldError id="agent-token-error">{errorMessage(create.error)}</FieldError>}
    </form>
  );
}

function TokenRow({ token }: { token: AgentToken }) {
  const revoke = useRevokeAgentToken();
  return (
    <li className="flex flex-wrap items-center justify-between gap-3 py-3">
      <div className="min-w-0">
        <p className="font-medium break-words">{token.name}</p>
        <p className="text-xs text-muted-foreground">
          {CLIENTS[token.client].name}, scopes {token.scopes.join(", ")}. Created {timeAgo(token.created_at)}
          {token.last_used_at ? `, last used ${timeAgo(token.last_used_at)}` : ", never used"}.
        </p>
      </div>
      <Button
        variant="outline"
        size="sm"
        className="text-bear"
        disabled={revoke.isPending}
        aria-label={`Revoke ${token.name}`}
        onClick={() => revoke.mutate(token.id, { onSuccess: () => toast.success(`${token.name} revoked.`), onError: (e) => toast.error(errorMessage(e)) })}
      >
        Revoke
      </Button>
    </li>
  );
}

export function AgentsSection() {
  const tokens = useAgentTokens();
  const [fresh, setFresh] = useState<AgentToken | null>(null);
  return (
    <div className="space-y-5">
      <p className="max-w-[65ch] text-sm text-muted-foreground">
        Let Claude Code, Codex or opencode on this machine read your portfolio, ask the committee and propose trades. Agents can never approve trades, loosen
        limits, go live or see your keys.
      </p>
      <CreateToken onCreated={setFresh} />
      {fresh && <NewToken token={fresh} />}
      <QueryState query={tokens} label="agent tokens" isEmpty={(t) => !t.length} empty={<EmptyBlock title="No agents connected">Create a token above to connect one.</EmptyBlock>}>
        {(list) => (
          <ul aria-label="Connected agents" className="divide-y">
            {list.map((t) => (
              <TokenRow key={t.id} token={t} />
            ))}
          </ul>
        )}
      </QueryState>
    </div>
  );
}
