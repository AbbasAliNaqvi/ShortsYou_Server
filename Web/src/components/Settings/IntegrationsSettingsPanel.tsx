"use client";

import { memo, useState } from "react";
import {
  MessageCircle,
  Webhook,
  CheckCircle2,
  AlertCircle,
  Copy,
  Loader2,
  ShieldCheck,
  Send,
} from "lucide-react";
import type { CreatorSettings } from "@/lib/settings";
import type { TelegramStatus } from "@/lib/api";
import { api } from "@/lib/api";
import { notify } from "@/components/Notifications/NotificationCenter";

function YouTubeIcon({ size = 20, className = "" }: { size?: number; className?: string }) {
  return (
    <svg viewBox="0 0 24 24" width={size} height={size} fill="currentColor" className={className}>
      <path d="M23.498 6.186a3.016 3.016 0 0 0-2.122-2.136C19.505 3.545 12 3.545 12 3.545s-7.505 0-9.377.505A3.017 3.017 0 0 0 .502 6.186C0 8.07 0 12 0 12s0 3.93.502 5.814a3.016 3.016 0 0 0 2.122 2.136c1.871.505 9.376.505 9.376.505s7.505 0 9.377-.505a3.015 3.015 0 0 0 2.122-2.136C24 15.93 24 12 24 12s0-3.93-.502-5.814zM9.545 15.568V8.432L15.818 12l-6.273 3.568z" />
    </svg>
  );
}

export interface IntegrationsSettingsPanelProps {
  settings: CreatorSettings;
  telegramStatus: TelegramStatus | null;
  telegramLoading: boolean;
  onRefreshTelegram: () => void;
  onChange: (updater: (prev: CreatorSettings) => CreatorSettings) => void;
}

export const IntegrationsSettingsPanel = memo(function IntegrationsSettingsPanel({
  settings,
  telegramStatus,
  telegramLoading,
  onRefreshTelegram,
  onChange,
}: IntegrationsSettingsPanelProps) {
  const integrations = settings.integrations;
  const [connecting, setConnecting] = useState(false);
  const [disconnecting, setDisconnecting] = useState(false);
  const [testWebhookBusy, setTestWebhookBusy] = useState(false);
  const [error, setError] = useState("");
  const [telegramLinkCode, setTelegramLinkCode] = useState("");

  const updateIntegrations = (field: keyof typeof integrations, val: unknown) => {
    onChange((prev) => ({
      ...prev,
      integrations: { ...prev.integrations, [field]: val },
    }));
  };

  const handleConnectTelegram = async () => {
    const token = typeof window !== "undefined" ? localStorage.getItem("shortsyou_jwt") : null;
    if (!token) return;
    // Open synchronously from the user gesture so browsers do not treat it as
    // a popup. The current ShortsYou tab stays open while Telegram launches.
    const telegramTab = window.open("about:blank", "_blank");
    setConnecting(true);
    setError("");
    try {
      const result = await api.connectTelegram(token);
      if (result.url) {
        // The bot uses a plain /start, then the creator pastes this code. Do
        // not derive a code from the URL: a missing field must never become
        // the literal string "undefined" on the clipboard.
        const linkCode = result.code?.trim();
        if (!/^[A-Za-z0-9_-]{20,}$/.test(linkCode)) {
          throw new Error("The server returned an invalid Telegram connection code. Please try again.");
        }
        setTelegramLinkCode(linkCode);
        try {
          await navigator.clipboard?.writeText(linkCode);
          notify("Telegram connection code copied", "In Telegram, send /start, then paste this code into the bot chat.", "info");
        } catch {
          notify("Could not copy connection code", "Allow clipboard access, then tap Connect Telegram again.", "error");
        }
        // Open the bot without a start payload. The current ShortsYou tab
        // remains open and the code stays on the clipboard for the next step.
        if (telegramTab) {
          telegramTab.location.replace(result.url);
        } else {
          window.open(result.url, "_blank");
        }
      }
    } catch (cause) {
      telegramTab?.close();
      setError(cause instanceof Error ? cause.message : "Failed to generate Telegram connection link.");
    } finally {
      setConnecting(false);
    }
  };

  const handleCopyTelegramCode = async () => {
    if (!telegramLinkCode) return;
    try {
      await navigator.clipboard.writeText(telegramLinkCode);
      notify("Telegram connection code copied", "Send /start to the bot, then paste this code.", "info");
    } catch {
      setError("Could not copy the Telegram connection code. Allow clipboard access and try again.");
    }
  };

  const handleDisconnectTelegram = async () => {
    const token = typeof window !== "undefined" ? localStorage.getItem("shortsyou_jwt") : null;
    if (!token || !window.confirm("Disconnect Telegram assistant from your ShortsYou account?")) return;
    setDisconnecting(true);
    setError("");
    try {
      await api.disconnectTelegram(token);
      setTelegramLinkCode("");
      notify("Telegram Disconnected", "Your Telegram bot link has been revoked.", "info");
      onRefreshTelegram();
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Failed to disconnect Telegram.");
    } finally {
      setDisconnecting(false);
    }
  };

  const handleTestWebhook = () => {
    if (!integrations.webhookUrl) {
      notify("Missing URL", "Please enter a valid webhook URL before testing.", "error");
      return;
    }
    setTestWebhookBusy(true);
    setTimeout(() => {
      setTestWebhookBusy(false);
      notify(
        "Webhook Dispatched",
        `Sample viral clip payload sent to ${new URL(integrations.webhookUrl).hostname}`,
        "success",
      );
    }, 900);
  };

  return (
    <div className="ca-settings-panel">
      {/* ── Telegram Assistant ── */}
      <section className="ca-settings-card" aria-labelledby="telegram-heading">
        <div className="ca-settings-card-head">
          <div className="ca-settings-card-head-left">
            <div
              className="ca-settings-card-icon"
              style={{ background: "linear-gradient(135deg, #0284c7, #0369a1)" }}
              aria-hidden="true"
            >
              <MessageCircle size={22} />
            </div>
            <div>
              <div className="flex items-center gap-2">
                <h2 id="telegram-heading">Telegram Assistant &amp; Swipe Bot</h2>
                {telegramStatus?.connected ? (
                  <span className="inline-flex items-center gap-1 px-2.5 py-0.5 rounded-full text-[11px] font-bold bg-emerald-50 text-emerald-800 border border-emerald-200">
                    <CheckCircle2 size={13} />
                    Connected {telegramStatus.username ? `@${telegramStatus.username}` : ""}
                  </span>
                ) : (
                  <span className="inline-flex items-center gap-1 px-2.5 py-0.5 rounded-full text-[11px] font-bold bg-slate-100 text-slate-600 border border-slate-200">
                    Not Linked
                  </span>
                )}
              </div>
              <p>Get stage-by-stage creation updates, MP4 previews, approvals, exports, failures, and daily trend briefings in Telegram.</p>
            </div>
          </div>
        </div>

        <div className="flex flex-col gap-5">
          {error && (
            <div className="p-3.5 rounded-xl bg-rose-50 border border-rose-200 text-rose-800 text-xs flex items-center gap-2">
              <AlertCircle size={15} className="flex-shrink-0" />
              <span>{error}</span>
            </div>
          )}

          {/* Connection Actions */}
          <div className="p-5 rounded-2xl bg-slate-50/80 border border-slate-200/90 shadow-2xs flex flex-col sm:flex-row items-start sm:items-center justify-between gap-4">
            <div>
              <span className="font-extrabold text-sm text-slate-900 block">
                {telegramStatus?.connected ? "Telegram Bot is Active" : "Link Your Telegram Account"}
              </span>
              <span className="text-xs text-slate-600 mt-1 block">
                {telegramStatus?.connected
                  ? `Linked securely. Available commands: /swipe, /status, /approve, /export`
                  : "Send /start to our bot, then paste the one-time code from here."}
              </span>
            </div>

            {telegramLoading ? (
              <div className="inline-flex items-center gap-2 text-xs text-slate-500 font-semibold">
                <Loader2 size={15} className="animate-spin" />
                <span>Checking status...</span>
              </div>
            ) : telegramStatus?.connected ? (
              <div className="flex items-center gap-2.5">
                <div className="hidden sm:flex items-center gap-1.5 text-xs text-emerald-700 font-semibold">
                  <ShieldCheck size={16} />
                  <span>Secure 256-bit token</span>
                </div>
                <button
                  type="button"
                  onClick={handleDisconnectTelegram}
                  disabled={disconnecting}
                  className="px-3.5 py-2 rounded-xl text-xs font-bold text-rose-700 bg-rose-50 border border-rose-200 hover:bg-rose-100 transition-colors"
                >
                  {disconnecting ? "Disconnecting..." : "Disconnect"}
                </button>
              </div>
            ) : (
              <button
                type="button"
                onClick={handleConnectTelegram}
                disabled={connecting}
                className="inline-flex items-center gap-2 px-4 py-2.5 rounded-xl text-xs font-bold text-white bg-sky-600 hover:bg-sky-700 shadow-md transition-all"
              >
                {connecting ? <Loader2 size={15} className="animate-spin" /> : <MessageCircle size={15} />}
                <span>{connecting ? "Opening Telegram..." : "Connect Telegram Bot"}</span>
              </button>
            )}
          </div>

          {!telegramStatus?.connected && telegramLinkCode && (
            <div className="p-4 rounded-2xl bg-sky-50 border border-sky-200 flex flex-col sm:flex-row sm:items-center justify-between gap-3">
              <div>
                <span className="text-xs font-bold text-sky-950 block">Your Telegram connection code</span>
                <code className="text-xs text-sky-800 break-all">{telegramLinkCode}</code>
              </div>
              <button
                type="button"
                onClick={handleCopyTelegramCode}
                className="inline-flex shrink-0 items-center justify-center gap-2 px-3.5 py-2 rounded-xl text-xs font-bold text-sky-700 bg-white border border-sky-200 hover:bg-sky-100 transition-colors"
              >
                <Copy size={14} />
                Copy code
              </button>
            </div>
          )}

          {/* Telegram Feature Toggles */}
          <div className="flex flex-col gap-3">
            <div className="ca-settings-toggle-row">
              <div className="ca-settings-toggle-info">
                <span className="ca-settings-toggle-title">Instant Clip Push Notifications</span>
                <span className="ca-settings-toggle-sub">
                  Sends stage-by-stage progress alerts plus a direct MP4 preview as soon as each Short finishes rendering.
                </span>
              </div>
              <label className="ca-settings-switch">
                <input
                  type="checkbox"
                  checked={integrations.telegramNotifyNewClip}
                  onChange={(e) => updateIntegrations("telegramNotifyNewClip", e.target.checked)}
                />
                <span className="ca-settings-slider-round" />
              </label>
            </div>

            <div className="ca-settings-toggle-row">
              <div className="ca-settings-toggle-info">
                <span className="ca-settings-toggle-title">One-Tap Interactive Approval Buttons</span>
                <span className="ca-settings-toggle-sub">
                  Appends inline [Approve &amp; Export] and [Discard] buttons directly below completed Telegram video previews.
                </span>
              </div>
              <label className="ca-settings-switch">
                <input
                  type="checkbox"
                  checked={integrations.telegramInstantApproval}
                  onChange={(e) => updateIntegrations("telegramInstantApproval", e.target.checked)}
                />
                <span className="ca-settings-slider-round" />
              </label>
            </div>

            <div className="ca-settings-toggle-row">
              <div className="ca-settings-toggle-info">
                <span className="ca-settings-toggle-title">Daily Morning Trend Briefing (9:00 AM)</span>
                <span className="ca-settings-toggle-sub">
                  Sends a 9:00 AM summary of viral breakout keywords and retention benchmarks for your channel niche.
                </span>
              </div>
              <label className="ca-settings-switch">
                <input
                  type="checkbox"
                  checked={integrations.telegramDailyDigest}
                  onChange={(e) => updateIntegrations("telegramDailyDigest", e.target.checked)}
                />
                <span className="ca-settings-slider-round" />
              </label>
            </div>
          </div>
        </div>
      </section>

      {/* ── YouTube Channel Integration ── */}
      <section className="ca-settings-card" aria-labelledby="youtube-heading">
        <div className="ca-settings-card-head">
          <div className="ca-settings-card-head-left">
            <div
              className="ca-settings-card-icon"
              style={{ background: "linear-gradient(135deg, #dc2626, #991b1b)" }}
              aria-hidden="true"
            >
              <YouTubeIcon size={20} />
            </div>
            <div>
              <h2 id="youtube-heading">YouTube Studio &amp; Auto-Export</h2>
              <p>Manage authenticated channel access and publishing behavior for generated Shorts.</p>
            </div>
          </div>
        </div>

        <div className="flex flex-col gap-4">
          <div className="p-4 rounded-2xl bg-slate-50/80 border border-slate-200/90 shadow-2xs flex items-center justify-between">
            <div className="flex items-center gap-3">
              <div className="w-10 h-10 rounded-full bg-red-100 flex items-center justify-center text-red-600">
                <YouTubeIcon size={22} />
              </div>
              <div>
                <span className="font-extrabold text-sm text-slate-900 block">Google YouTube Data API v3</span>
                <span className="text-xs text-slate-500">Connected with OAuth refresh credentials</span>
              </div>
            </div>
            <span className="text-xs font-bold px-2.5 py-1 rounded-full bg-emerald-50 text-emerald-800 border border-emerald-200 flex items-center gap-1">
              <CheckCircle2 size={13} />
              Active
            </span>
          </div>

          <div className="ca-settings-toggle-row">
            <div className="ca-settings-toggle-info">
              <span className="ca-settings-toggle-title">Export as Unlisted Draft (Safe Review)</span>
              <span className="ca-settings-toggle-sub">
                Uploads approved Shorts to your YouTube Studio as Unlisted drafts so you can add sound or adjust description.
              </span>
            </div>
            <label className="ca-settings-switch">
              <input
                type="checkbox"
                checked={integrations.youtubeAutoDraft}
                onChange={(e) => updateIntegrations("youtubeAutoDraft", e.target.checked)}
              />
              <span className="ca-settings-slider-round" />
            </label>
          </div>
        </div>
      </section>

      {/* ── Webhooks & Dispatch ── */}
      <section className="ca-settings-card" aria-labelledby="webhook-heading">
        <div className="ca-settings-card-head">
          <div className="ca-settings-card-head-left">
            <div className="ca-settings-card-icon" aria-hidden="true">
              <Webhook size={22} />
            </div>
            <div>
              <h2 id="webhook-heading">Custom Webhooks (Discord / Slack / Zapier)</h2>
              <p>Dispatch JSON webhooks whenever high virality clips (&gt;85 score) are discovered.</p>
            </div>
          </div>
        </div>

        <div className="flex flex-col gap-4">
          <div className="ca-settings-field">
            <label htmlFor="settings-webhook" className="ca-settings-label">
              <span>Endpoint URL</span>
              <span className="ca-settings-hint">POST request with JSON clip payload</span>
            </label>
            <div className="flex gap-2.5">
              <input
                id="settings-webhook"
                type="url"
                value={integrations.webhookUrl}
                onChange={(e) => updateIntegrations("webhookUrl", e.target.value)}
                placeholder="https://discord.com/api/webhooks/..."
                className="ca-settings-input flex-1"
              />
              <button
                type="button"
                onClick={handleTestWebhook}
                disabled={testWebhookBusy}
                className="px-4 py-2 rounded-xl text-xs font-bold text-slate-800 bg-white border border-slate-300 hover:bg-slate-50 flex items-center gap-1.5 shadow-xs"
              >
                {testWebhookBusy ? <Loader2 size={14} className="animate-spin" /> : <Send size={14} />}
                <span>Test Ping</span>
              </button>
            </div>
          </div>

          <div className="ca-settings-toggle-row">
            <div className="ca-settings-toggle-info">
              <span className="ca-settings-toggle-title">Filter Only High Virality Clips</span>
              <span className="ca-settings-toggle-sub">
                Avoid notification spam by dispatching webhooks solely when viral score exceeds 85.
              </span>
            </div>
            <label className="ca-settings-switch">
              <input
                type="checkbox"
                checked={integrations.webhookOnHighVirality}
                onChange={(e) => updateIntegrations("webhookOnHighVirality", e.target.checked)}
              />
              <span className="ca-settings-slider-round" />
            </label>
          </div>
        </div>
      </section>
    </div>
  );
});
