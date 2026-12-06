"use client";

import { LogOut } from "lucide-react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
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
