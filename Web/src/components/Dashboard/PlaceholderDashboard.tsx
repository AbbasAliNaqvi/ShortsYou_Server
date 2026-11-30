"use client";

import { FormEvent, useCallback, useEffect, useMemo, useState, useTransition } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import dynamic from "next/dynamic";
import { useQueryClient } from "@tanstack/react-query";
import {
  useCurrentUser,
  useVideos,
  useClips,
  useJobs,
  useDailyReels,
  useExportClipMutation,
  queryKeys,
} from "@/lib/tanstack";
import { api, type PublicVideo } from "@/lib/api";
import {
  readSavedViralScores,
  saveViralScore,
} from "@/lib/viralScoreApi";
import { notify } from "@/components/Notifications/NotificationCenter";
import { WorkspaceShell, LoadingState } from "@/components/Layout";
import { HeroBanner } from "./HeroBanner";
import { PipelineStatus } from "./PipelineStatus";
import { RecommendationsTable } from "./RecommendationsTable";
import { JobsShelf } from "./JobsShelf";
import { ProductionShelf } from "./ProductionShelf";
import { DailyReelsShelf } from "./DailyReelsShelf";

// Dynamically import VideoSearchResults (only mounted when search query returns items)
const VideoSearchResults = dynamic(
  () => import("@/components/Dashboard/VideoSearchResults").then((m) => m.VideoSearchResults),
  { ssr: false }
);

export function PlaceholderDashboard() {
  const router = useRouter();
  const queryClient = useQueryClient();
  const [, startTransition] = useTransition();

  const [token, setToken] = useState<string | null>(null);
  const [sourceUrl, setSourceUrl] = useState("");
  const [videoResults, setVideoResults] = useState<PublicVideo[]>([]);
  const [refreshing, setRefreshing] = useState(false);
  const [notice, setNotice] = useState("");
  const [exportingClip, setExportingClip] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);

  useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    const paramToken = params.get("token");
    if (paramToken) {
      localStorage.setItem("shortsyou_jwt", paramToken);
      window.history.replaceState({}, document.title, "/dashboard");
      setToken(paramToken);
    } else {
      const stored = localStorage.getItem("shortsyou_jwt") || sessionStorage.getItem("shortsyou_jwt");
      if (stored) {
        localStorage.setItem("shortsyou_jwt", stored);
        setToken(stored);
      } else {
        router.replace("/login");
      }
    }
  }, [router]);

  // TanStack Queries for high-performance reactive caching and zero redundant network waterfalls
  const { data: user = null } = useCurrentUser(token);
  const { data: videos = [], isLoading: videosLoading, error: videosError } = useVideos(token);
  const { data: clips = [], isLoading: clipsLoading, error: clipsError } = useClips(token);
  const { data: dailyReels = [], isLoading: reelsLoading } = useDailyReels(token);
  const { data: jobs = [] } = useJobs(token, 10_000);

  const exportMutation = useExportClipMutation(token);

  const loading = Boolean(token) && (videosLoading || clipsLoading || reelsLoading);
  const error = videosError || clipsError ? "The studio API is unavailable. Check that the Go server is running." : "";

  const loadDashboard = useCallback(async () => {
    setRefreshing(true);
    await Promise.allSettled([
      queryClient.invalidateQueries({ queryKey: queryKeys.auth.all }),
      queryClient.invalidateQueries({ queryKey: queryKeys.videos.all }),
      queryClient.invalidateQueries({ queryKey: queryKeys.clips.all }),
      queryClient.invalidateQueries({ queryKey: queryKeys.jobs.all }),
    ]);
    setRefreshing(false);
  }, [queryClient]);

  const [savedAvgScore, setSavedAvgScore] = useState(0);

  useEffect(() => {
    const { clipScores } = readSavedViralScores();
    const vals = Object.values(clipScores).filter((v) => typeof v === "number" && v > 0);
    if (vals.length > 0) {
      setSavedAvgScore(Math.round(vals.reduce((s, v) => s + v, 0) / vals.length));
    }
  }, [clips, dailyReels]);

  const scoredClips = useMemo(() => {
    const { clipScores, videoScores } = readSavedViralScores();
    return clips.map((c) => {
      if (c.viralScore && c.viralScore > 0) return c;
      const resolved =
        clipScores[c.id] ||
        (c.videoId ? videoScores[c.videoId] : 0) ||
        0;
      return resolved > 0 ? { ...c, viralScore: resolved } : c;
    });
  }, [clips]);

  // Stabilize heavy computations with useMemo to isolate re-render cascades
  const recommendations = useMemo(
    () => [...scoredClips].sort((a, b) => b.viralScore - a.viralScore).slice(0, 4),
    [scoredClips]
  );

  const activeJobs = useMemo(
    () => jobs.filter((j) => !["completed", "failed"].includes(j.status)),
    [jobs]
  );

  const avgViralScore = useMemo(() => {
    const backendAvg =
      scoredClips.length > 0
        ? Math.round(scoredClips.reduce((s, c) => s + (c.viralScore || 0), 0) / scoredClips.length)
        : 0;
    return backendAvg > 0 ? backendAvg : savedAvgScore;
  }, [scoredClips, savedAvgScore]);

  const totalClipsRendered = useMemo(
    () =>
      clips.filter(
        (c) =>
          ["exported", "published", "completed", "rendered", "ready"].includes(c.status) ||
          Boolean(c.supabaseShortUrl)
      ).length,
    [clips]
  );

  const displayedVideos = useMemo(() => videos.slice(0, 4), [videos]);

  const signOut = useCallback(() => {
    localStorage.removeItem("shortsyou_jwt");
    queryClient.clear();
    router.push("/login");
  }, [router, queryClient]);

  const handleSourceUrlChange = useCallback((val: string) => {
    startTransition(() => {
      setSourceUrl(val);
    });
  }, []);

  const handleAutoCreate = useCallback(
    async (event: FormEvent) => {
      event.preventDefault();
      if (!token || !sourceUrl.trim()) return;

      if (!/^https?:\/\//i.test(sourceUrl.trim())) {
        try {
          const searchResults = await api.searchVideos(token, sourceUrl.trim());
          setVideoResults(searchResults);
          setNotice("Select a video and let AI create your shorts automatically.");
        } catch (err) {
          setNotice(err instanceof Error ? err.message : "No videos found.");
        }
        return;
      }

      setCreating(true);
      setNotice("Opening AI Director…");
      try {
        const result = await api.ingest(token, sourceUrl.trim());
        setSourceUrl("");
        void queryClient.invalidateQueries({ queryKey: queryKeys.videos.all });
        void queryClient.invalidateQueries({ queryKey: queryKeys.jobs.all });
        router.push(`/editor/${result.videoId}`);
      } catch (ingestError) {
        setNotice(
          ingestError instanceof Error ? ingestError.message : "Unable to open AI Director."
        );
      } finally {
        setCreating(false);
      }
    },
    [sourceUrl, token, queryClient]
  );

  const ingestSearchResult = useCallback(
    async (video: PublicVideo) => {
      if (!token) return;
      setNotice("AI Auto-Create started for this video...");
      try {
        const result = await api.autoCreateIngest(
          token,
          `https://youtube.com/watch?v=${video.youtubeVideoId}`
        );
        setVideoResults([]);
        setSourceUrl("");
        setNotice(`${result.title} — AI Auto-Create in progress! Your shorts will appear below when ready.`);
        notify("AI Auto-Create Started", `${video.title} is being processed.`, "success");
        void queryClient.invalidateQueries({ queryKey: queryKeys.videos.all });
        void queryClient.invalidateQueries({ queryKey: queryKeys.jobs.all });
      } catch (err) {
        setNotice(err instanceof Error ? err.message : "Unable to queue this video.");
      }
    },
    [token, queryClient]
  );

  const copySource = useCallback(() => {
    void navigator.clipboard?.writeText(sourceUrl);
    setNotice("Source URL copied.");
  }, [sourceUrl]);

  const createShort = useCallback(
    async (clipId: string) => {
      if (!token) return;
      setExportingClip(clipId);
      setNotice("Creating your short...");
      try {
        const reel = dailyReels.find((r) => r.id === clipId);
        if (reel) {
          const res = await api.createManualShort(
            token,
            reel.videoId,
            reel.startTime,
            reel.endTime,
            reel.hookText || "",
            {
              backgroundStyle: "crop",
              colorGrade: "vibrant",
              musicMood: "energetic",
              captionStyle: "karaoke",
              layout: "standard",
              removeSilences: true,
              removeFillers: true,
            }
          );
          if (res?.clipId) {
            const { clipScores } = readSavedViralScores();
            if (clipScores[reel.id] > 0) {
              saveViralScore(res.clipId, reel.videoId, clipScores[reel.id]);
            }
          }
        } else {
          await exportMutation.mutateAsync(clipId);
        }
        setNotice("Short rendering started.");
        router.push("/clips");
      } catch (createError) {
        setNotice(
          createError instanceof Error ? createError.message : "Unable to create this short."
        );
      } finally {
        setExportingClip(null);
      }
    },
    [token, dailyReels, exportMutation, router]
  );

  const clearVideoResults = useCallback(() => setVideoResults([]), []);

  return (
    <WorkspaceShell
      title="Channel Analytics"
      user={user}
      refreshing={refreshing}
      onRefresh={loadDashboard}
      onSignOut={signOut}
    >
      {/* Bento Upper Grid (Hero Card + Pipeline Status) */}
      <div className="ca-bento-grid">
        <HeroBanner
          sourceUrl={sourceUrl}
          notice={notice}
          creating={creating}
          videoCount={videos.length}
          clipCount={clips.length}
          renderedCount={totalClipsRendered}
          avgViralScore={avgViralScore}
          onChangeSourceUrl={handleSourceUrlChange}
          onCopySourceUrl={copySource}
          onSubmitAutoCreate={handleAutoCreate}
          onBrowseMetrics={() => router.push("/analytics")}
        />

        <div className="ca-side-stack">
          <PipelineStatus jobs={activeJobs} videos={videos} avgScore={avgViralScore} />
        </div>
      </div>

      {/* YouTube Video Search Results If Active (Code-split dynamic component) */}
      <VideoSearchResults
        results={videoResults}
        onSelect={ingestSearchResult}
        onClear={clearVideoResults}
      />

      {/* Daily 5 AI Auto-Generated Reels Section */}
      <DailyReelsShelf
        reels={dailyReels}
        loading={loading}
        exportingClip={exportingClip}
        onExportClip={createShort}
      />

      {error && (
        <div className="dashboard-error ca-glass">
          {error} <Link href="/login">Return to sign in</Link>
        </div>
      )}

      {loading ? (
        <LoadingState />
      ) : (
        <div className="ca-secondary-shelves">
          <ProductionShelf videos={displayedVideos} clips={clips} />
        </div>
      )}
    </WorkspaceShell>
  );
}
