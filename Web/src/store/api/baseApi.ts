import { selectedWorkspace } from "@/lib/workspace";
import { createApi, fetchBaseQuery } from "@reduxjs/toolkit/query/react";

const getBaseUrl = (): string => {
  if (process.env.NEXT_PUBLIC_API_URL) return process.env.NEXT_PUBLIC_API_URL;
  if (typeof window !== "undefined") {
    if (window.location.hostname !== "localhost" && window.location.hostname !== "127.0.0.1") {
      return "https://shortsyou-server.onrender.com";
    }
  }
  return "http://localhost:5050";
};

export const baseApi = createApi({
  reducerPath: "api",
  baseQuery: async (args, api, extraOptions) => {
    const result = await fetchBaseQuery({
    baseUrl: getBaseUrl(),
    prepareHeaders: (headers) => {
      if (typeof window !== "undefined") {
        const token = localStorage.getItem("shortsyou_jwt");
        if (token) {
          headers.set("Authorization", `Bearer ${token}`);
        }
      }
      const workspace = selectedWorkspace();
      if (workspace) headers.set("X-Workspace-ID", workspace);
      headers.set("Content-Type", "application/json");
      return headers;
    },
  })(args, api, extraOptions);
    if (result.error?.data && typeof result.error.data === "object" && "code" in result.error.data && result.error.data.code === "workspace_access_denied") {
      window.dispatchEvent(new Event("shortsyou_workspace_denied"));
    }
    return result;
  },
  tagTypes: [
    "SwipeDeck",
    "SwipeStats",
    "Clips",
    "Videos",
    "Jobs",
    "Analytics",
    "Auth",
    "Discover",
    "DailyReels",
  ],
  endpoints: () => ({}),
});
