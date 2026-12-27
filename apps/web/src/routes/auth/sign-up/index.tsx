import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";

import { SignUpForm } from "@/components/auth/sign-up-form";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { envClient } from "@/constants/env-client";
import { authulaClient } from "@/lib/authula-client";
import { toast } from "@/lib/toast";
import { MARKETING_CONSENT_METADATA_KEY } from "@/models";

export const Route = createFileRoute("/auth/sign-up")({
  component: SignupPage,
});

function SignupPage() {
  const navigate = useNavigate();

  return (
    <Card className="w-full max-w-md">
      <CardHeader className="text-center">
        <CardTitle className="text-2xl font-bold">Sign Up</CardTitle>
        <CardDescription>Create your account to get started.</CardDescription>
      </CardHeader>
      <CardContent>
        <SignUpForm
          onSubmit={async (value) => {
            await authulaClient.emailPassword.signUp({
              name: value.name,
              email: value.email,
              password: value.password,
              callbackUrl: `${envClient.baseUrl}/create-organization`,
              metadata: {
                [MARKETING_CONSENT_METADATA_KEY]: value.marketingConsent,
              },
            });

            try {
              localStorage.setItem("email", value.email);
            } catch {
              // Verification page falls back to a generic email label.
            }

            toast("Success", {
              description: "Signed up successfully.",
            });

            navigate({ to: "/dashboard" });
          }}
          onError={(error: any) => {
            toast("Sign up failed", {
              description: error?.message || "An unknown error occurred",
            });
          }}
        />

        <div className="mt-4 text-center text-sm">
          Already have an account?{" "}
          <Link to="/auth/sign-in" className="text-blue-500 hover:underline">
            Sign In
          </Link>
        </div>
      </CardContent>
    </Card>
  );
}
