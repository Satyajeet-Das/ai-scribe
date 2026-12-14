"use client";

import { useState, type FormEvent } from "react";
import { Loader2 } from "lucide-react";
import { ProtectedRoute } from "@/components/auth/protected-route";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { DESIGN_TOKENS } from "@/lib/constants";
import { monitoringApi } from "@/services/monitoring-api";
import { ApiError } from "@/services/api";
import type { Role } from "@/types/auth";

const ROLES: { value: Role; label: string }[] = [
  { value: "PROCTOR", label: "Proctor" },
  { value: "TEACHER", label: "Teacher" },
  { value: "ADMIN", label: "Administrator" },
];

const EMPTY = { firstName: "", lastName: "", email: "", password: "" };

/** Staff accounts that people cannot create for themselves. */
export default function AccountsPage() {
  const [role, setRole] = useState<Role>("PROCTOR");
  const [form, setForm] = useState(EMPTY);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string | null>(null);
  const [created, setCreated] = useState("");

  const field = (name: keyof typeof EMPTY, label: string, type = "text", hint?: string) => (
    <div className="space-y-1.5">
      <Label htmlFor={`account-${name}`}>{label}</Label>
      <Input
        id={`account-${name}`}
        type={type}
        required
        minLength={name === "password" ? 8 : undefined}
        autoComplete={name === "password" ? "new-password" : "off"}
        value={form[name]}
        onChange={(e) => setForm((prev) => ({ ...prev, [name]: e.target.value }))}
        disabled={busy}
        aria-describedby={hint ? `account-${name}-hint` : undefined}
      />
      {hint && (
        <p id={`account-${name}-hint`} className="text-xs text-muted-foreground">
          {hint}
        </p>
      )}
    </div>
  );

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (busy) return;
    setBusy(true);
    setProblem(null);
    setCreated("");
    try {
      const { user } = await monitoringApi.createAccount({
        email: form.email.trim(),
        password: form.password,
        firstName: form.firstName.trim(),
        lastName: form.lastName.trim(),
        role,
      });
      setCreated(`Account created for ${user.email}.`);
      setForm(EMPTY);
    } catch (err) {
      setProblem(err instanceof ApiError ? err.message : "The account could not be created.");
    } finally {
      setBusy(false);
    }
  };

  return (
    <ProtectedRoute allowedRoles={["ADMIN"]}>
      <div className={DESIGN_TOKENS.layout.containerNarrow}>
        <div className={DESIGN_TOKENS.layout.pageSection}>
          <Card>
            <CardHeader>
              <CardTitle>
                <h1>Create a staff account</h1>
              </CardTitle>
              <CardDescription>
                Proctor and administrator accounts can only be created here. Students register
                themselves.
              </CardDescription>
            </CardHeader>
            <CardContent>
              <form onSubmit={submit} className="space-y-4">
                <fieldset className="space-y-2">
                  <legend className="text-sm font-medium">Role</legend>
                  <div className="flex flex-wrap gap-2">
                    {ROLES.map((r) => (
                      <Button
                        key={r.value}
                        type="button"
                        variant={role === r.value ? "default" : "outline"}
                        aria-pressed={role === r.value}
                        onClick={() => setRole(r.value)}
                      >
                        {r.label}
                      </Button>
                    ))}
                  </div>
                </fieldset>
                <div className="grid gap-4 sm:grid-cols-2">
                  {field("firstName", "First name")}
                  {field("lastName", "Last name")}
                </div>
                {field("email", "Email", "email")}
                {field(
                  "password",
                  "Temporary password",
                  "password",
                  "At least 8 characters. Give it to the person safely."
                )}
                {problem && (
                  <p role="alert" className="text-sm font-medium text-destructive">
                    {problem}
                  </p>
                )}
                <p role="status" className="text-sm font-medium">
                  {created}
                </p>
                <Button type="submit" disabled={busy}>
                  {busy && <Loader2 className="mr-2 size-4 animate-spin" />}
                  Create account
                </Button>
              </form>
            </CardContent>
          </Card>
        </div>
      </div>
    </ProtectedRoute>
  );
}
