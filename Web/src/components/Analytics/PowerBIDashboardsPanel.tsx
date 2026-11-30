"use client";

import { useCallback, useEffect, useState } from "react";
import Image from "next/image";
import { AnimatePresence, motion, useReducedMotion } from "framer-motion";
import {
  BarChart3,
  ChevronLeft,
  ChevronRight,
  Maximize2,
  Minimize2,
  Pause,
  Play,
} from "lucide-react";

const DASHBOARD_PAGES = [
  { id: "overview", label: "Overview", src: "/samm/dashboard-3.jpeg" },
  { id: "clip-intelligence", label: "Clip Intelligence", src: "/samm/dashboard-1.jpeg" },
  { id: "clip-ml-scores", label: "Clip ML Scores", src: "/samm/dashboard-2.jpeg" },
  { id: "trends-genre", label: "Trends & Genre", src: "/samm/dashboard-5.jpeg" },
  { id: "model-quality", label: "Model Quality", src: "/samm/dashboard-4.jpeg" },
  { id: "creator-dna-gaps", label: "Creator DNA & Gaps", src: "/samm/dashboard-6.jpeg" },
] as const;

const SLIDE_EASE = [0.22, 1, 0.36, 1] as const;

const slideVariants = {
  enter: (direction: number) => ({
    x: direction >= 0 ? 56 : -56,
    opacity: 0,
    scale: 0.985,
  }),
  center: {
    x: 0,
    opacity: 1,
    scale: 1,
  },
  exit: (direction: number) => ({
    x: direction >= 0 ? -56 : 56,
    opacity: 0,
    scale: 0.985,
  }),
};

export function PowerBIDashboardsPanel() {
  const prefersReducedMotion = useReducedMotion();
  const [[activeIndex, direction], setSlide] = useState<[number, number]>([0, 0]);
  const [expanded, setExpanded] = useState(false);
  const [autoPlay, setAutoPlay] = useState(false);

  const total = DASHBOARD_PAGES.length;
  const activePage = DASHBOARD_PAGES[activeIndex] ?? DASHBOARD_PAGES[0];

  const paginate = useCallback(
    (delta: number) => {
      setSlide(([prev]) => [(prev + delta + total) % total, delta]);
    },
    [total]
  );

  const jumpTo = useCallback((targetIndex: number) => {
    setSlide(([prev]) => {
      if (targetIndex === prev) return [prev, 0];
      return [targetIndex, targetIndex > prev ? 1 : -1];
    });
  }, []);

  useEffect(() => {
    if (!autoPlay) return;
    const timer = window.setInterval(() => {
      paginate(1);
    }, 4500);
    return () => window.clearInterval(timer);
  }, [autoPlay, paginate]);

  const handleKeyDown = (e: React.KeyboardEvent<HTMLElement>) => {
    if (e.key === "ArrowLeft") {
      e.preventDefault();
      paginate(-1);
    } else if (e.key === "ArrowRight") {
      e.preventDefault();
      paginate(1);
    }
  };

  return (
    <section
      aria-label="Power BI Dashboard Gallery"
      aria-roledescription="carousel"
      tabIndex={0}
      onKeyDown={handleKeyDown}
      className="rounded-3xl border border-slate-200/90 bg-white shadow-[0_12px_36px_-12px_rgba(15,23,42,0.08)] overflow-hidden flex flex-col focus:outline-none focus-visible:ring-2 focus-visible:ring-amber-400"
    >
      {/* Header */}
      <div className="px-5 sm:px-6 py-4 border-b border-slate-200/80 bg-gradient-to-r from-white via-amber-50/30 to-white flex flex-col sm:flex-row sm:items-center sm:justify-between gap-3">
        <div className="flex items-center gap-3.5">
          <div className="h-10 w-10 rounded-2xl bg-gradient-to-br from-amber-100 to-amber-50 border border-amber-200/80 flex items-center justify-center text-amber-600 shadow-xs shrink-0">
            <BarChart3 size={19} />
          </div>
          <div>
            <div className="flex items-center gap-2">
              <h2 className="text-base sm:text-lg font-semibold text-slate-900 tracking-tight">
                Power BI Analytics
              </h2>
              <span className="inline-flex items-center px-2 py-0.5 rounded-full text-[11px] font-semibold bg-amber-100/80 text-amber-800 border border-amber-200/80 tabular-nums">
                {activeIndex + 1} / {total}
              </span>
            </div>
            <p className="text-xs text-slate-500 mt-0.5">
              {activePage.label}
            </p>
          </div>
        </div>

        {/* Header Controls */}
        <div className="flex items-center gap-2 self-start sm:self-auto">
          <div className="inline-flex items-center rounded-xl bg-slate-100/90 p-1 border border-slate-200/80">
            <button
              type="button"
              onClick={() => paginate(-1)}
              aria-label="Previous dashboard photo"
              className="h-8 w-8 rounded-lg flex items-center justify-center text-slate-700 hover:bg-white hover:shadow-xs transition-all cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-amber-400"
            >
              <ChevronLeft size={16} />
            </button>
            <button
              type="button"
              onClick={() => setAutoPlay((prev) => !prev)}
              aria-label={autoPlay ? "Pause slideshow" : "Play slideshow"}
              aria-pressed={autoPlay}
              className={`h-8 px-2.5 rounded-lg flex items-center gap-1.5 text-xs font-medium transition-all cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-amber-400 ${
                autoPlay
                  ? "bg-amber-400/20 text-amber-900"
                  : "text-slate-600 hover:bg-white hover:text-slate-900"
              }`}
            >
              {autoPlay ? <Pause size={12} /> : <Play size={12} />}
              <span className="hidden sm:inline">{autoPlay ? "Pause" : "Auto"}</span>
            </button>
            <button
              type="button"
              onClick={() => paginate(1)}
              aria-label="Next dashboard photo"
              className="h-8 w-8 rounded-lg flex items-center justify-center text-slate-700 hover:bg-white hover:shadow-xs transition-all cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-amber-400"
            >
              <ChevronRight size={16} />
            </button>
          </div>

          <button
            type="button"
            onClick={() => setExpanded((prev) => !prev)}
            className="inline-flex items-center gap-1.5 h-10 px-3.5 rounded-xl text-xs font-medium bg-slate-100 hover:bg-slate-200/80 text-slate-700 border border-slate-200 transition-colors cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-amber-400"
          >
            {expanded ? <Minimize2 size={14} /> : <Maximize2 size={14} />}
            <span>{expanded ? "Compact" : "Expand"}</span>
          </button>
        </div>
      </div>

      {/* Main Carousel Stage (no overlay arrows) */}
      <div className="p-3 sm:p-5 bg-gradient-to-b from-slate-100/80 to-slate-50">
        <div
          className={`relative w-full overflow-hidden rounded-2xl border border-slate-200/90 bg-white shadow-inner transition-[height] duration-300 ${
            expanded ? "h-[78vh] min-h-[540px]" : "aspect-video min-h-[400px] max-h-[680px]"
          }`}
        >
          <AnimatePresence initial={false} custom={direction} mode="popLayout">
            <motion.div
              key={activePage.id}
              custom={direction}
              variants={prefersReducedMotion ? undefined : slideVariants}
              initial={prefersReducedMotion ? { opacity: 0 } : "enter"}
              animate={prefersReducedMotion ? { opacity: 1 } : "center"}
              exit={prefersReducedMotion ? { opacity: 0 } : "exit"}
              transition={{
                x: { duration: 0.38, ease: SLIDE_EASE },
                opacity: { duration: 0.25 },
                scale: { duration: 0.35, ease: SLIDE_EASE },
              }}
              drag={prefersReducedMotion ? false : "x"}
              dragConstraints={{ left: 0, right: 0 }}
              dragElastic={0.18}
              onDragEnd={(_, info) => {
                if (info.offset.x < -55 || info.velocity.x < -400) {
                  paginate(1);
                } else if (info.offset.x > 55 || info.velocity.x > 400) {
                  paginate(-1);
                }
              }}
              className="absolute inset-0 p-2 sm:p-4 cursor-grab active:cursor-grabbing"
            >
              <div className="relative w-full h-full">
                <Image
                  src={activePage.src}
                  alt={`Power BI - ${activePage.label}`}
                  fill
                  sizes="(max-width: 768px) 100vw, 1200px"
                  priority={activeIndex === 0}
                  className="object-contain select-none pointer-events-none"
                />
              </div>
            </motion.div>
          </AnimatePresence>
        </div>
      </div>

      {/* Bottom Report Page Tabs */}
      <div
        role="tablist"
        aria-label="Power BI Report Pages"
        className="flex items-center gap-1 px-4 sm:px-6 bg-white border-t border-slate-200/80 overflow-x-auto"
      >
        {DASHBOARD_PAGES.map((page, idx) => {
          const active = idx === activeIndex;
          return (
            <button
              key={page.id}
              type="button"
              role="tab"
              aria-selected={active}
              onClick={() => jumpTo(idx)}
              className={`relative px-4 py-3 text-xs font-medium whitespace-nowrap transition-colors shrink-0 cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-amber-400 ${
                active
                  ? "text-slate-900 bg-slate-50/90 font-semibold"
                  : "text-slate-500 hover:text-slate-800 hover:bg-slate-50/50"
              }`}
            >
              {active && (
                <motion.span
                  layoutId="powerbi-active-tab-indicator"
                  transition={{ duration: 0.25, ease: SLIDE_EASE }}
                  className="absolute inset-x-0 top-0 h-0.5 bg-[#F2C811]"
                />
              )}
              {page.label}
            </button>
          );
        })}
      </div>
    </section>
  );
}
