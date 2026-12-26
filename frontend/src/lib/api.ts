export interface User {
  id: string;
  email: string;
  username: string;
  display_name: string;
  role: "listener" | "artist" | "admin";
  status: string;
}

export interface AuthResponse {
  token: string;
  user: User;
}

export interface Mixtape {
  id: string;
  creator_id: string;
  creator_username?: string;
  title: string;
  slug: string;
  description: string;
  cover_key?: string;
  genre: string;
  tags: string[];
  status: "draft" | "published" | "unpublished";
  allow_downloads: boolean;
  created_at: string;
}

export interface PopularTrack {
  id: string;
  mixtape_id: string;
  mixtape_title: string;
  title: string;
  duration_ms: number;
  streams: number;
}

export interface ArtistProfile {
  id: string;
  username: string;
  display_name: string;
  bio: string;
  total_streams: number;
  mixtape_count: number;
  mixtapes: Mixtape[];
  popular_tracks: PopularTrack[];
}

export interface AdminModelComparison {
  id: string;
  name: string;
  version: string;
  mode: "active" | "shadow" | "disabled";
  config: { min_played_ms?: number; cooldown_seconds?: number };
  total_streams: number;
  delta_pct: number;
}

export interface TopMixtapeStat {
  id: string;
  title: string;
  artist: string;
  streams: number;
  downloads: number;
}

export interface AdminOverview {
  window_days: number;
  active_model_id: string;
  total_streams: number;
  total_downloads: number;
  total_mixtapes: number;
  listeners_count: number;
  artists_count: number;
  models: AdminModelComparison[];
  top_mixtapes: TopMixtapeStat[];
}

export interface Report {
  id: string;
  reporter_id: string;
  target_type: string;
  target_id: string;
  reason: string;
  status: string;
  created_at: string;
}

export interface Track {
  id: string;
  mixtape_id: string;
  title: string;
  track_number: number;
  featured_artists: string;
  lyrics: string;
  explicit: boolean;
  duration_ms: number;
  allow_download: boolean;
  status: "uploading" | "processing" | "ready" | "failed";
}

export interface TrackStats {
  track_id: string;
  title: string;
  streams: number;
  downloads: number;
  likes: number;
}

export interface MixtapeAnalytics {
  mixtape_id: string;
  model_id: string;
  window_days: number;
  total_streams: number;
  total_downloads: number;
  total_likes: number;
  tracks: TrackStats[];
}

export interface PlaybackEventPayload {
  session_id: string;
  track_id: string;
  event_type: "start" | "heartbeat" | "end";
  position_ms: number;
  played_delta_ms: number;
}

export class ApiError extends Error {
  readonly status: number;

  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

async function request<T>(
  path: string,
  options: {
    method?: string;
    token?: string | null;
    body?: BodyInit;
    json?: unknown;
    signal?: AbortSignal;
  } = {}
): Promise<T> {
  const headers: Record<string, string> = {};
  if (options.token) {
    headers["Authorization"] = `Bearer ${options.token}`;
  }

  let body = options.body;
  if (options.json !== undefined) {
    headers["Content-Type"] = "application/json";
    body = JSON.stringify(options.json);
  }

  const res = await fetch(path, {
    method: options.method ?? "GET",
    headers,
    body,
    signal: options.signal,
  });

  if (!res.ok) {
    let msg = `Request failed (${res.status})`;
    try {
      const data = (await res.json()) as { error?: string };
      if (data.error) msg = data.error;
    } catch {
      // Keep status-based fallback message when body is non-JSON.
    }
    throw new ApiError(res.status, msg);
  }

  if (res.status === 204 || res.status === 202) {
    return undefined as T;
  }
  return (await res.json()) as T;
}

export const api = {
  register(input: { email: string; password: string; username: string; display_name: string }) {
    return request<AuthResponse>("/api/auth/register", { method: "POST", json: input });
  },

  login(input: { email: string; password: string }) {
    return request<AuthResponse>("/api/auth/login", { method: "POST", json: input });
  },

  upgradeToArtist(token: string) {
    return request<AuthResponse>("/api/auth/upgrade-artist", { method: "POST", token });
  },

  listMixtapes(
    opts: { genre?: string; q?: string; sort?: "latest" | "trending" },
    signal?: AbortSignal
  ) {
    const params = new URLSearchParams();
    if (opts.genre) params.set("genre", opts.genre);
    if (opts.q) params.set("q", opts.q);
    if (opts.sort) params.set("sort", opts.sort);
    const qs = params.toString();
    return request<Mixtape[]>(`/api/mixtapes${qs ? `?${qs}` : ""}`, { signal });
  },

  getMixtape(mixtapeId: string, signal?: AbortSignal) {
    return request<Mixtape>(`/api/mixtapes/${encodeURIComponent(mixtapeId)}`, { signal });
  },

  listTracks(mixtapeId: string, signal?: AbortSignal) {
    return request<Track[]>(`/api/mixtapes/${encodeURIComponent(mixtapeId)}/tracks`, { signal });
  },

  uploadCover(token: string, mixtapeId: string, file: File) {
    const form = new FormData();
    form.append("cover", file);
    return request<{ cover_key: string }>(`/api/mixtapes/${encodeURIComponent(mixtapeId)}/cover`, {
      method: "POST",
      token,
      body: form,
    });
  },

  addLike(token: string, targetType: "track" | "mixtape", targetId: string) {
    return request<void>("/api/likes", {
      method: "POST",
      token,
      json: { target_type: targetType, target_id: targetId },
    });
  },

  removeLike(token: string, targetType: "track" | "mixtape", targetId: string) {
    return request<void>("/api/likes", {
      method: "DELETE",
      token,
      json: { target_type: targetType, target_id: targetId },
    });
  },

  listFavorites(token: string, signal?: AbortSignal) {
    return request<{ mixtapes: Mixtape[]; track_ids: string[] }>("/api/me/favorites", {
      token,
      signal,
    });
  },

  submitReport(
    token: string,
    targetType: "track" | "mixtape" | "user",
    targetId: string,
    reason: string
  ) {
    return request<{ id: string }>("/api/reports", {
      method: "POST",
      token,
      json: { target_type: targetType, target_id: targetId, reason },
    });
  },

  getArtistProfile(username: string, signal?: AbortSignal) {
    return request<ArtistProfile>(`/api/artists/${encodeURIComponent(username)}`, { signal });
  },

  listStudioMixtapes(token: string, signal?: AbortSignal) {
    return request<Mixtape[]>("/api/studio/mixtapes", { token, signal });
  },

  updateProfile(token: string, displayName: string, bio: string) {
    return request<User>("/api/me/profile", {
      method: "PATCH",
      token,
      json: { display_name: displayName, bio },
    });
  },

  getAdminOverview(token: string, range: "7d" | "30d" | "all", signal?: AbortSignal) {
    return request<AdminOverview>(`/api/admin/overview?range=${range}`, { token, signal });
  },

  createShadowModel(
    token: string,
    input: { name: string; version: string; min_played_ms: number; cooldown_seconds: number }
  ) {
    return request<{ id: string }>("/api/admin/stream-models", {
      method: "POST",
      token,
      json: input,
    });
  },

  promoteStreamModel(token: string, modelId: string) {
    return request<{ active_model_id: string }>(
      `/api/stream-models/${encodeURIComponent(modelId)}/promote`,
      {
        method: "POST",
        token,
      }
    );
  },

  replayStreamModel(token: string, modelId: string) {
    return request<{ model_id: string; events_processed: number; streams_counted: number }>(
      `/api/admin/stream-models/${encodeURIComponent(modelId)}/replay`,
      { method: "POST", token }
    );
  },

  listAdminReports(token: string, signal?: AbortSignal) {
    return request<Report[]>("/api/admin/reports", { token, signal });
  },

  resolveReport(token: string, reportId: string, status: "resolved" | "dismissed") {
    return request<{ status: string }>(
      `/api/admin/reports/${encodeURIComponent(reportId)}/resolve`,
      {
        method: "POST",
        token,
        json: { status },
      }
    );
  },

  adminUnpublishMixtape(token: string, mixtapeId: string) {
    return request<{ status: string }>(
      `/api/admin/mixtapes/${encodeURIComponent(mixtapeId)}/unpublish`,
      {
        method: "POST",
        token,
      }
    );
  },

  adminSuspendUser(token: string, userId: string) {
    return request<{ status: string }>(`/api/admin/users/${encodeURIComponent(userId)}/suspend`, {
      method: "POST",
      token,
    });
  },

  createMixtape(
    token: string,
    input: { title: string; description: string; genre: string; allow_downloads: boolean }
  ) {
    return request<Mixtape>("/api/mixtapes", { method: "POST", token, json: input });
  },

  publishMixtape(token: string, mixtapeId: string) {
    return request<{ status: string }>(`/api/mixtapes/${mixtapeId}/publish`, {
      method: "POST",
      token,
    });
  },

  uploadTrack(
    token: string,
    mixtapeId: string,
    fields: {
      title: string;
      trackNumber: number;
      featuredArtists: string;
      lyrics: string;
      explicit: boolean;
      allowDownload: boolean;
      audioFile: File;
    }
  ) {
    const form = new FormData();
    form.append("title", fields.title);
    form.append("track_number", String(fields.trackNumber));
    form.append("featured_artists", fields.featuredArtists);
    form.append("lyrics", fields.lyrics);
    form.append("explicit", String(fields.explicit));
    form.append("allow_download", String(fields.allowDownload));
    // Audio part goes last so the Go streaming multipart reader already has all metadata.
    form.append("audio", fields.audioFile);

    return request<Track>(`/api/mixtapes/${mixtapeId}/tracks`, {
      method: "POST",
      token,
      body: form,
    });
  },

  sendPlaybackTelemetry(token: string | null, payload: PlaybackEventPayload) {
    return request<void>("/api/telemetry/playback", {
      method: "POST",
      token,
      json: payload,
    });
  },

  getMixtapeAnalytics(
    token: string,
    mixtapeId: string,
    range: "7d" | "30d" | "all",
    signal?: AbortSignal
  ) {
    return request<MixtapeAnalytics>(`/api/analytics/mixtapes/${mixtapeId}?range=${range}`, {
      token,
      signal,
    });
  },
};

export function trackStreamUrl(trackId: string): string {
  return `/api/tracks/${encodeURIComponent(trackId)}/stream`;
}

export function trackDownloadUrl(trackId: string): string {
  return `/api/tracks/${encodeURIComponent(trackId)}/download`;
}

export function mixtapeCoverUrl(mixtapeId: string): string {
  return `/api/mixtapes/${encodeURIComponent(mixtapeId)}/cover`;
}

export function mixtapeZipUrl(mixtapeId: string): string {
  return `/api/mixtapes/${encodeURIComponent(mixtapeId)}/download`;
}
