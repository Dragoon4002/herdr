"use client";

import { IconLogout } from "@tabler/icons-react";
import { LogOut } from "lucide-react";
import { useRouter } from "next/navigation";
import type { MouseEvent } from "react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { SidebarLink } from "@/components/ui/sidebar";
import { errorMessage } from "@/lib/api/client";
import { useLogout } from "@/lib/api/queries";

export function SignOutButton({ className }: { className?: string }) {
  const logout = useLogout();
  const router = useRouter();
  return (
    <Button
      variant="ghost"
      className={className}
      disabled={logout.isPending}
      onClick={() => logout.mutate(undefined, { onSuccess: () => router.replace("/login"), onError: (e) => toast.error(errorMessage(e)) })}
    >
      <LogOut aria-hidden /> {logout.isPending ? "Signing out…" : "Sign out"}
    </Button>
  );
}

export function SidebarSignOut() {
  const logout = useLogout();
  const router = useRouter();
  const signOut = (e: MouseEvent<HTMLAnchorElement>) => {
    e.preventDefault();
    logout.mutate(undefined, { onSuccess: () => router.replace("/login"), onError: (err) => toast.error(errorMessage(err)) });
  };
  return (
    <SidebarLink
      onClick={signOut}
      className="px-1"
      link={{ href: "/login", label: logout.isPending ? "Signing out…" : "Sign out", icon: <IconLogout aria-hidden className="h-5 w-5 shrink-0 text-neutral-400" /> }}
    />
  );
}
