"use client";

import { LogIn } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState, type FormEvent } from "react";
import { RETURN_TO_KEY } from "@/app/providers";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { errorMessage } from "@/lib/api/client";
import { useAuthStatus, useLogin } from "@/lib/api/queries";
import { Logo } from "./nav";

export function LoginForm() {
  const login = useLogin();
  const router = useRouter();
  const [passphrase, setPassphrase] = useState("");
  const status = useAuthStatus();
  const setupRequired = status.data?.setup_required;

  useEffect(() => {
    if (setupRequired) router.replace("/setup");
  }, [setupRequired, router]);

  const submit = (e: FormEvent) => {
    e.preventDefault();
    login.mutate(passphrase, {
      onSuccess: () => {
        const next = sessionStorage.getItem(RETURN_TO_KEY) ?? "/";
        sessionStorage.removeItem(RETURN_TO_KEY);
        router.replace(next);
      },
    });
  };

  return (
    <main className="contour grid min-h-dvh place-items-center p-6">
      <form onSubmit={submit} className="w-full max-w-sm space-y-6 rounded-2xl border bg-card p-7">
        <Logo />
        <div>
          <h1 className="text-2xl font-semibold">Sign in</h1>
          <p className="mt-1 text-sm text-muted-foreground">Use the master passphrase you set during setup.</p>
        </div>
        <div className="space-y-1.5">
          <Label htmlFor="login-passphrase">Master passphrase</Label>
          <Input
            id="login-passphrase"
            type="password"
            autoComplete="current-password"
            autoFocus
            className="h-10"
            value={passphrase}
            onChange={(e) => setPassphrase(e.target.value)}
            aria-invalid={login.isError}
            aria-describedby={login.isError ? "login-error" : undefined}
            required
          />
          {login.isError && (
            <p id="login-error" role="alert" className="text-sm text-bear">
              {errorMessage(login.error)}
            </p>
          )}
        </div>
        <Button type="submit" className="h-10 w-full" disabled={login.isPending || !passphrase}>
          <LogIn aria-hidden /> {login.isPending ? "Signing in…" : "Sign in"}
        </Button>
        <p className="text-center text-xs text-muted-foreground">
          First time here?{" "}
          <Link href="/setup" className="text-brass hover:underline">
            Set up Herdr
          </Link>
        </p>
      </form>
    </main>
  );
}
