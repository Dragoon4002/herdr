"use client";

import { CheckCircle2, ExternalLink, Eye, EyeOff } from "lucide-react";
import { useState, type FormEvent } from "react";
import { QueryState } from "@/components/herd/query-state";
import { FieldError } from "@/components/onboarding/step-frame";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { ApiError, errorMessage } from "@/lib/api/client";
import { useNetworkSettings, useSaveNetworkSettings } from "@/lib/api/queries";
import type { NetworkSettings } from "@/lib/api/types";

const SODAX_PORTAL = "https://portal.sodax.com";

const SOURCE_LABEL: Record<NetworkSettings["hedera_rpc"]["source"], string> = {
  user: "set by you",
  env: "from the server .env",
  default: "public Hashio default",
};

const ERROR_COPY: Record<string, string> = {
  rpc_invalid: "That URL didn’t answer as a Hedera JSON-RPC endpoint. Check it and try again.",
  rpc_wrong_chain: "That RPC is not Hedera mainnet. Herdr only trades on mainnet (chain id 0x127).",
  sodax_key_invalid: "SODAX rejected that key. Copy it again from the portal.",
};

const describeError = (e: unknown) => (e instanceof ApiError && ERROR_COPY[e.code]) || errorMessage(e);

function RpcForm({ current }: { current: NetworkSettings["hedera_rpc"] }) {
  const save = useSaveNetworkSettings();
  const [url, setUrl] = useState("");
  const [revealed, setRevealed] = useState(false);
  const submit = (e: FormEvent) => {
    e.preventDefault();
    save.mutate({ hedera_rpc_url: url.trim() }, { onSuccess: () => setUrl("") });
  };
  return (
    <form onSubmit={submit} className="space-y-2">
      <Label htmlFor="hedera-rpc">Hedera RPC URL</Label>
      <p className="text-sm text-muted-foreground">
        Now using <span className="font-mono text-foreground">{current.url_masked}</span> ({SOURCE_LABEL[current.source]}).
      </p>
      <div className="flex flex-wrap gap-2">
        <div className="relative min-w-0 flex-1 basis-72">
          <Input
            id="hedera-rpc"
            type={revealed ? "text" : "password"}
            inputMode="url"
            autoComplete="off"
            spellCheck={false}
            placeholder="https://mainnet.hedera.validationcloud.io/v1/…"
            className="h-10 pr-10 font-mono text-sm"
            value={url}
            onChange={(e) => setUrl(e.target.value)}
            aria-invalid={save.isError}
            aria-describedby="hedera-rpc-hint"
          />
          <Button
            type="button"
            variant="ghost"
            size="icon"
            className="absolute top-1/2 right-1 size-8 -translate-y-1/2"
            aria-label={revealed ? "Hide RPC URL" : "Show RPC URL"}
            aria-pressed={revealed}
            onClick={() => setRevealed((r) => !r)}
          >
            {revealed ? <EyeOff aria-hidden /> : <Eye aria-hidden />}
          </Button>
        </div>
        <Button type="submit" variant="outline" className="h-10" disabled={save.isPending}>
          {save.isPending ? "Testing…" : url.trim() ? "Test and save" : "Use public RPC"}
        </Button>
      </div>
      <p id="hedera-rpc-hint" className="text-xs text-muted-foreground">
        Validation Cloud or Arkhia free tier recommended. Leave empty for the public Hashio RPC, which can’t quote SaucerSwap.
      </p>
      {save.isError && <FieldError id="hedera-rpc-error">{describeError(save.error)}</FieldError>}
      {save.isSuccess && (
        <p role="status" className="flex items-center gap-1.5 text-sm text-bull">
          <CheckCircle2 aria-hidden className="size-4" /> Mainnet RPC answered. Saved.
        </p>
      )}
    </form>
  );
}

function SodaxForm({ keySet }: { keySet: boolean }) {
  const save = useSaveNetworkSettings();
  const [key, setKey] = useState("");
  const submit = (e: FormEvent) => {
    e.preventDefault();
    save.mutate({ sodax_api_key: key }, { onSuccess: () => setKey("") });
  };
  return (
    <form onSubmit={submit} className="space-y-2">
      <Label htmlFor="sodax-key">SODAX API key</Label>
      <p className="text-sm text-muted-foreground">
        Needed to swap tokenized stocks like NVDA. Without it, stocks stay view-only.{" "}
        <a href={SODAX_PORTAL} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1 text-brass hover:underline">
          Get a key at portal.sodax.com <ExternalLink aria-hidden className="size-3" />
        </a>
      </p>
      <p className="text-sm">{keySet ? "A key is saved. Paste a new one to replace it." : "No key saved: stock swaps are off."}</p>
      <div className="flex flex-wrap gap-2">
        <Input
          id="sodax-key"
          type="password"
          autoComplete="off"
          className="h-10 min-w-0 flex-1 basis-72 font-mono"
          value={key}
          onChange={(e) => setKey(e.target.value)}
          aria-invalid={save.isError}
        />
        <Button type="submit" variant="outline" className="h-10" disabled={!key || save.isPending}>
          {save.isPending ? "Checking…" : "Check and save"}
        </Button>
      </div>
      {save.isError && <FieldError id="sodax-key-error">{describeError(save.error)}</FieldError>}
      {save.isSuccess && (
        <p role="status" className="flex items-center gap-1.5 text-sm text-bull">
          <CheckCircle2 aria-hidden className="size-4" /> SODAX accepted the key. Stock swaps are on.
        </p>
      )}
    </form>
  );
}

export function ConnectionsForm() {
  const network = useNetworkSettings();
  return (
    <QueryState query={network} label="network settings">
      {(n) => (
        <div className="max-w-2xl space-y-8">
          <RpcForm current={n.hedera_rpc} />
          <SodaxForm keySet={n.sodax_key_set} />
        </div>
      )}
    </QueryState>
  );
}
