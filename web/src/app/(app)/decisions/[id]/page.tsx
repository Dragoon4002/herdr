import { DecisionPage } from "./decision-page";

// Demo ids get their own HTML; any other id is served the "_" shell by Caddy and read from the URL.
const PRERENDERED = ["_", ...Array.from({ length: 40 }, (_, i) => String(30 + i))];

export const dynamicParams = false;

export function generateStaticParams() {
  return PRERENDERED.map((id) => ({ id }));
}

export default function Page() {
  return <DecisionPage />;
}
