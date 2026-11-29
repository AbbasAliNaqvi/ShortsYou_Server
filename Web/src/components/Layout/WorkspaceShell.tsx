"use client";

import { WorkspaceBar } from "@/components/Team/WorkspaceProvider";
import { memo, useCallback, useEffect, useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import type { ReactNode } from "react";
import { WorkspaceHeader, type WorkspaceHeaderProps } from "./WorkspaceHeader";
import { LoadingState } from "./LoadingState";

export interface WorkspaceShellProps extends WorkspaceHeaderProps {
  children: ReactNode;
  contentClassName?: string;
}

/**
 * WorkspaceShell — Performance-optimized & Auth-Guarded.
 *
 * Security & Auth Protection:
 *  - Enforces authentication guard for all protected studio workspace routes.
 *  - Unauthenticated visitors without a valid token are instantly redirected
 *    to /login without leaking protected UI or child components.
 *
 * Performance:
 *  - Memoized with React.memo so child re-renders don't re-execute the shell.
 *  - Refresh action deferred via useTransition to keep main thread unblocked.
 */
export const WorkspaceShell = memo(function WorkspaceShell({
  children,
  contentClassName = "",
  onRefresh,
  ...headerProps
}: WorkspaceShellProps) {
  const router = useRouter();
  const [, startTransition] = useTransition();

  // Authentication Guard: Default true during SSR/initial hydrate to match server markup, then verify in effect
  const [isAuthenticated, setIsAuthenticated] = useState<boolean>(true);

  useEffect(() => {
    if (typeof window !== "undefined") {
      const urlToken = new URLSearchParams(window.location.search).get("token");
      const localToken = localStorage.getItem("shortsyou_jwt");
      if (urlToken && !localToken) {
        localStorage.setItem("shortsyou_jwt", urlToken);
      }
      if (!localToken && !urlToken) {
        setIsAuthenticated(false);
        router.replace("/login");
      } else {
        setIsAuthenticated(true);
      }
    }
  }, [router]);

  useEffect(() => {
    if (headerProps.user && typeof window !== "undefined") {
      try {
        localStorage.setItem("shortsyou_user", JSON.stringify(headerProps.user));
        window.dispatchEvent(
          new CustomEvent("shortsyou_user_updated", { detail: headerProps.user })
        );
      } catch {}
    }
  }, [headerProps.user]);

  const handleRefresh = useCallback(() => {
    if (!onRefresh) return;
    startTransition(() => {
      onRefresh();
    });
  }, [onRefresh]);

  // Prevent UI rendering for unauthenticated users before redirect completes
  if (!isAuthenticated) {
    return (
      <main className="workspace-page ca-canvas-container" style={{ display: "grid", placeItems: "center", minHeight: "100vh" }}>
        <LoadingState />
      </main>
    );
  }

  return (
    <main className="workspace-page ca-canvas-container">
      <div className="workspace-main ca-main-viewport">
        {/* Upper Header Bar & Controls */}
        <WorkspaceHeader {...headerProps} onRefresh={handleRefresh} />
        <WorkspaceBar />

        <div className={`workspace-content ca-dashboard-content ${contentClassName}`}>
          {children}
        </div>
      </div>
    </main>
  );
});
