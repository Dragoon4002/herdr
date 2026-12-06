export type SourceKind = "committee" | "rule" | "agent" | "user";

export function parseSource(source: string): { kind: SourceKind; label: string } {
  const [kind, detail] = source.split(":");
  if (kind === "rule") return { kind: "rule", label: `Monitor ${detail}` };
  if (kind === "agent") return { kind: "agent", label: `Agent ${detail}` };
  if (kind === "user") return { kind: "user", label: "You" };
  return { kind: "committee", label: "Committee" };
}
