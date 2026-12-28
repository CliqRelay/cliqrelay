import { createFileRoute } from "@tanstack/react-router";

import { DashboardHero } from "@/components/dashboard/dashboard-hero";
import { QuickActions } from "@/components/dashboard/quick-actions";
import { QuickCaptureCard } from "@/components/dashboard/quick-capture-card";
import { RecentGuides } from "@/components/dashboard/recent-guides";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { useOrgStore, useTeamStore } from "@/stores";

export const Route = createFileRoute("/dashboard/")({
  component: DashboardPage,
});

function NoTeamsView({ orgName }: { orgName: string | null }) {
  return (
    <div className="dashboard-page__wrapper">
      <div className="space-y-6 p-6">
        <Card className="mx-auto mt-12 w-full max-w-lg">
          <CardHeader className="text-center">
            <CardTitle className="text-2xl font-bold">
              👋 Welcome to {orgName ?? "your organization"}!
            </CardTitle>
            <CardDescription className="mt-2 text-base">
              You're a member of this organization, but you haven't been assigned to a team yet.
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="space-y-3 rounded-lg border bg-card p-4">
              <div className="text-left">
                <div className="font-medium">Request Team Access</div>
                <div className="text-xs font-normal text-muted-foreground">
                  Reach out to an org admin to get added to a team
                </div>
              </div>
            </div>
          </CardContent>
        </Card>
      </div>
    </div>
  );
}

function DashboardSkeleton() {
  return (
    <div className="dashboard-page__wrapper">
      <div className="mb-4">
        <Skeleton className="h-7 w-56 max-w-full" />
        <Skeleton className="mt-1.5 h-8 w-80 max-w-full" />
      </div>

      <div className="mb-8 surface-card rounded-[20px] p-4">
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:flex xl:flex-row xl:flex-wrap xl:items-center xl:justify-between">
          <div className="relative flex h-32.5 flex-1 flex-col justify-between surface-card rounded-[20px] p-4">
            <Skeleton className="size-8 rounded-2xl" />
            <Skeleton className="absolute top-1/2 right-3.5 size-10 -translate-y-1/2 rounded-full" />
            <div>
              <Skeleton className="h-4 w-28" />
              <Skeleton className="mt-1 h-3 w-44" />
            </div>
          </div>
          <div className="flex h-32.5 flex-1 flex-col justify-between surface-card rounded-[20px] p-4">
            <Skeleton className="size-11 rounded-2xl" />
            <div>
              <Skeleton className="h-4 w-32" />
              <Skeleton className="mt-1 h-3 w-48" />
            </div>
          </div>
          <div className="flex h-32.5 flex-1 flex-col justify-between surface-card rounded-[20px] p-4">
            <div className="flex items-start justify-between">
              <Skeleton className="size-11 rounded-2xl" />
              <Skeleton className="h-5 w-20 rounded-md" />
            </div>
            <div>
              <Skeleton className="h-4 w-24" />
              <Skeleton className="mt-1 h-3 w-36" />
            </div>
          </div>
        </div>
      </div>

      <div className="grid grid-cols-1 gap-3 lg:grid-cols-[2fr_1fr]">
        <div className="surface-card rounded-[20px] p-4">
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-2">
              <Skeleton className="size-4" />
              <Skeleton className="h-4 w-24" />
            </div>
            <Skeleton className="h-9 w-20 rounded-md" />
          </div>
          <div className="mt-2 grid grid-cols-1 gap-3 sm:grid-cols-2">
            {Array.from({ length: 4 }).map((_, i) => (
              <div
                key={i}
                className="mx-auto flex h-full w-full max-w-sm flex-col gap-2 overflow-hidden surface-card rounded-2xl py-0"
              >
                <div className="flex items-start justify-between px-3 pt-3">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <Skeleton className="h-5 w-16 rounded-md" />
                    <Skeleton className="h-5 w-14 rounded-md" />
                  </div>
                  <Skeleton className="size-7 shrink-0 rounded-lg" />
                </div>
                <div className="flex min-h-0 flex-1 flex-col gap-1 px-5">
                  <div className="flex items-start gap-2.5">
                    <Skeleton className="size-9 shrink-0 rounded-full" />
                    <div className="min-w-0 flex-1 space-y-1">
                      <Skeleton className="h-5 w-full max-w-40" />
                      <Skeleton className="h-4 w-3/4" />
                    </div>
                  </div>
                  <div className="mt-auto flex items-center gap-1 pt-2">
                    <Skeleton className="size-4 shrink-0 rounded-full" />
                    <Skeleton className="h-3.5 w-20" />
                  </div>
                </div>
                <div className="flex items-center gap-1.5 px-5 pb-3">
                  <Skeleton className="size-3 shrink-0" />
                  <Skeleton className="h-3.5 w-10" />
                  <Skeleton className="h-3.5 w-16" />
                  <Skeleton className="h-5 w-16 rounded-md" />
                </div>
              </div>
            ))}
          </div>
        </div>

        <div className="flex flex-col items-center gap-4 surface-card rounded-[20px] p-5 text-center">
          <div className="flex w-full items-center gap-2">
            <Skeleton className="size-4" />
            <Skeleton className="h-4 w-24" />
          </div>
          <div className="relative mt-5 w-full">
            <Skeleton className="mx-auto h-27.5 w-45 rounded-lg" />
          </div>
          <Skeleton className="mt-4 h-5 w-36" />
          <div className="mt-1 flex w-full max-w-60 flex-col items-center gap-1.5">
            <Skeleton className="h-3.5 w-full" />
            <Skeleton className="h-3.5 w-5/6" />
            <Skeleton className="h-3.5 w-2/3" />
          </div>
          <Skeleton className="mt-auto h-10 w-full rounded-md" />
        </div>
      </div>
    </div>
  );
}

function DashboardPage() {
  const teams = useTeamStore((s) => s.teams);
  const loaded = useTeamStore((s) => s.loaded);
  const activeTeamId = useTeamStore((s) => s.activeTeamId);
  const orgName = useOrgStore((s) => s.orgName);

  if (!loaded) {
    return <DashboardSkeleton />;
  }

  if (teams.length === 0) {
    return <NoTeamsView orgName={orgName} />;
  }

  return (
    <div className="dashboard-page__wrapper">
      <DashboardHero />
      <QuickActions />
      <div className="grid grid-cols-1 gap-3 lg:grid-cols-[2fr_1fr]">
        <RecentGuides teamId={activeTeamId ?? undefined} />
        <QuickCaptureCard />
      </div>
    </div>
  );
}
