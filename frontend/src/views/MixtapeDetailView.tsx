import { useEffect, useState } from "react";
import { ReportDialog } from "../components/ReportDialog";
import { useAuth } from "../context/AuthContext";
import { usePlayer, type PlayableTrack } from "../context/PlayerContext";
import {
  api,
  mixtapeCoverUrl,
  mixtapeZipUrl,
  trackDownloadUrl,
  trackStreamUrl,
  type Mixtape,
  type Track,
} from "../lib/api";
import { formatDuration } from "../lib/format";

interface MixtapeDetailViewProps {
  mixtapeId: string;
  initialMixtape?: Mixtape | null;
  onBack: () => void;
  onRequireAuth: () => void;
  onSelectArtist: (username: string) => void;
}

export function MixtapeDetailView({
  mixtapeId,
  initialMixtape,
  onBack,
  onRequireAuth,
  onSelectArtist,
}: MixtapeDetailViewProps) {
  const { token } = useAuth();
  const { currentTrack, isPlaying, playQueue, togglePlay } = usePlayer();
  const [mixtape, setMixtape] = useState<Mixtape | null>(initialMixtape ?? null);
  const [tracks, setTracks] = useState<Track[]>([]);
  const [loading, setLoading] = useState(true);
  const [lyricsTrackId, setLyricsTrackId] = useState<string | null>(null);
  const [likedIds, setLikedIds] = useState<Set<string>>(() => new Set());
  const [reported, setReported] = useState(false);
  const [reportOpen, setReportOpen] = useState(false);

  useEffect(() => {
    const controller = new AbortController();
    setLoading(true);
    const loadMixtape =
      initialMixtape && initialMixtape.id === mixtapeId
        ? Promise.resolve(initialMixtape)
        : api.getMixtape(mixtapeId, controller.signal);

    Promise.all([loadMixtape, api.listTracks(mixtapeId, controller.signal)])
      .then(([m, list]) => {
        setMixtape(m);
        setTracks(list);
      })
      .catch(() => {
        if (!initialMixtape) setMixtape(null);
        setTracks([]);
      })
      .finally(() => setLoading(false));

    return () => controller.abort();
  }, [initialMixtape, mixtapeId]);

  useEffect(() => {
    if (!token) return;
    const controller = new AbortController();
    api
      .listFavorites(token, controller.signal)
      .then((favs) => {
        const next = new Set<string>(favs.track_ids);
        for (const m of favs.mixtapes) next.add(m.id);
        setLikedIds(next);
      })
      .catch(() => {});

    return () => controller.abort();
  }, [token]);

  const toggleLike = async (targetType: "track" | "mixtape", targetId: string) => {
    if (!token) {
      onRequireAuth();
      return;
    }
    const alreadyLiked = likedIds.has(targetId);
    setLikedIds((prev) => {
      const next = new Set(prev);
      if (alreadyLiked) next.delete(targetId);
      else next.add(targetId);
      return next;
    });
    try {
      if (alreadyLiked) await api.removeLike(token, targetType, targetId);
      else await api.addLike(token, targetType, targetId);
    } catch {
      // Revert optimistic toggle on failure.
      setLikedIds((prev) => {
        const next = new Set(prev);
        if (alreadyLiked) next.add(targetId);
        else next.delete(targetId);
        return next;
      });
    }
  };

  if (!mixtape) {
    return (
      <section style={{ display: "grid", gap: "16px" }}>
        <button
          type="button"
          className="btn mono"
          onClick={onBack}
          style={{ width: "fit-content" }}
        >
          ← CATALOG
        </button>
        <div
          className="panel mono"
          style={{ padding: "24px", fontSize: "12px", color: "var(--text-muted)" }}
        >
          {loading ? "LOADING MIXTAPE..." : "MIXTAPE NOT FOUND"}
        </div>
      </section>
    );
  }

  const playableTracks: PlayableTrack[] = tracks
    .filter((t) => t.status === "ready")
    .map((t) => ({
      id: t.id,
      title: t.title,
      artist: t.featured_artists || "Artist",
      mixtapeTitle: mixtape.title,
      streamUrl: trackStreamUrl(t.id),
      durationMs: t.duration_ms,
    }));

  const handlePlayIndex = (trackId: string) => {
    if (currentTrack?.id === trackId) {
      togglePlay();
      return;
    }
    const idx = playableTracks.findIndex((t) => t.id === trackId);
    if (idx >= 0) {
      playQueue(playableTracks, idx);
    }
  };

  const mixtapeLiked = likedIds.has(mixtape.id);

  return (
    <section style={{ display: "grid", gap: "20px" }}>
      <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between" }}>
        <button type="button" className="btn mono" onClick={onBack}>
          ← CATALOG
        </button>
        <span className="mono" style={{ fontSize: "12px", color: "var(--text-muted)" }}>
          MUSE // {mixtape.slug.toUpperCase()}
        </span>
      </div>

      <div
        className="panel"
        style={{
          padding: "20px",
          display: "flex",
          flexWrap: "wrap",
          gap: "20px",
          alignItems: "center",
        }}
      >
        <div
          className="tape-cover-wrap"
          style={{ width: "132px", height: "132px", border: "1px solid var(--border)" }}
        >
          <div className="tape-spine">SIDE A</div>
          {mixtape.cover_key ? (
            <img
              src={mixtapeCoverUrl(mixtape.id)}
              alt={`${mixtape.title} cover artwork`}
              style={{ flex: 1, width: "100%", height: "100%", objectFit: "cover" }}
            />
          ) : (
            <div className="tape-art">
              <span className="mono" style={{ fontSize: "12px", color: "var(--accent)" }}>
                {(mixtape.genre || "TAPE").toUpperCase()}
              </span>
              <span style={{ fontWeight: 700, fontSize: "13px" }}>{mixtape.title}</span>
            </div>
          )}
        </div>

        <div style={{ flex: 1, minWidth: "220px", display: "grid", gap: "8px" }}>
          <h1 style={{ fontSize: "24px", fontWeight: 700, letterSpacing: "-0.02em" }}>
            {mixtape.title}
          </h1>
          {mixtape.creator_username && (
            <button
              type="button"
              className="mono"
              onClick={() => onSelectArtist(mixtape.creator_username!)}
              style={{
                width: "fit-content",
                background: "none",
                border: "none",
                padding: 0,
                fontSize: "13px",
                color: "var(--accent)",
                cursor: "pointer",
              }}
            >
              @{mixtape.creator_username} ↗
            </button>
          )}
          {mixtape.description && (
            <p style={{ color: "var(--text-secondary)", fontSize: "14px" }}>
              {mixtape.description}
            </p>
          )}
          <div style={{ display: "flex", flexWrap: "wrap", gap: "8px", marginTop: "6px" }}>
            <button
              type="button"
              className="btn btn-primary mono"
              disabled={playableTracks.length === 0}
              onClick={() => playQueue(playableTracks, 0)}
            >
              ▶ PLAY TAPE
            </button>
            <button
              type="button"
              className="btn mono"
              aria-pressed={mixtapeLiked}
              onClick={() => {
                void toggleLike("mixtape", mixtape.id);
              }}
              style={{ color: mixtapeLiked ? "var(--accent)" : undefined }}
            >
              {mixtapeLiked ? "♥ SAVED" : "♡ SAVE"}
            </button>
            {mixtape.allow_downloads && playableTracks.length > 0 && (
              <a
                href={mixtapeZipUrl(mixtape.id)}
                className="btn mono"
                style={{ textDecoration: "none" }}
              >
                ↓ ZIP
              </a>
            )}
            <button
              type="button"
              className="btn mono"
              disabled={reported}
              onClick={() => {
                if (!token) {
                  onRequireAuth();
                  return;
                }
                setReportOpen(true);
              }}
            >
              {reported ? "REPORTED" : "REPORT"}
            </button>
          </div>
        </div>
      </div>

      <div className="panel">
        {loading ? (
          <div
            className="mono"
            style={{ padding: "20px", fontSize: "12px", color: "var(--text-muted)" }}
          >
            LOADING TRACKLIST...
          </div>
        ) : tracks.length === 0 ? (
          <div
            className="mono"
            style={{ padding: "20px", fontSize: "12px", color: "var(--text-muted)" }}
          >
            NO TRACKS UPLOADED TO THIS TAPE YET
          </div>
        ) : (
          tracks.map((t) => {
            const active = currentTrack?.id === t.id;
            const ready = t.status === "ready";
            const liked = likedIds.has(t.id);
            return (
              <div key={t.id}>
                <div className={`track-row ${active ? "is-active" : ""}`}>
                  <button
                    type="button"
                    className="mono track-index"
                    disabled={!ready}
                    onClick={() => handlePlayIndex(t.id)}
                    style={{
                      background: "none",
                      border: "none",
                      cursor: ready ? "pointer" : "not-allowed",
                      textAlign: "left",
                    }}
                  >
                    {active && isPlaying ? "●" : String(t.track_number).padStart(2, "0")}
                  </button>

                  <div style={{ minWidth: 0 }}>
                    <div className="track-title" style={{ fontWeight: 500 }}>
                      {t.title}
                    </div>
                    <div className="mono" style={{ fontSize: "12px", color: "var(--text-muted)" }}>
                      {ready ? t.featured_artists || "READY" : t.status.toUpperCase()}
                    </div>
                  </div>

                  <div style={{ display: "flex", gap: "6px" }}>
                    <button
                      type="button"
                      className="btn mono"
                      aria-label={liked ? `Unlike ${t.title}` : `Like ${t.title}`}
                      aria-pressed={liked}
                      onClick={() => {
                        void toggleLike("track", t.id);
                      }}
                      style={{ color: liked ? "var(--accent)" : undefined }}
                    >
                      {liked ? "♥" : "♡"}
                    </button>
                    {t.lyrics && (
                      <button
                        type="button"
                        className="btn mono"
                        onClick={() => setLyricsTrackId(lyricsTrackId === t.id ? null : t.id)}
                      >
                        LYRICS
                      </button>
                    )}
                    {ready && mixtape.allow_downloads && t.allow_download && (
                      <a
                        href={trackDownloadUrl(t.id)}
                        className="btn mono"
                        style={{ textDecoration: "none" }}
                      >
                        ↓ MP3
                      </a>
                    )}
                  </div>

                  <span className="mono" style={{ fontSize: "12px", color: "var(--text-muted)" }}>
                    {formatDuration(t.duration_ms)}
                  </span>
                </div>

                {lyricsTrackId === t.id && (
                  <pre
                    className="mono"
                    style={{
                      padding: "14px 20px",
                      fontSize: "12px",
                      whiteSpace: "pre-wrap",
                      color: "var(--text-secondary)",
                      background: "var(--bg)",
                      borderBottom: "1px solid var(--border)",
                    }}
                  >
                    {t.lyrics}
                  </pre>
                )}
              </div>
            );
          })
        )}
      </div>

      <ReportDialog
        open={reportOpen}
        token={token}
        targetType="mixtape"
        targetId={mixtape.id}
        targetLabel={mixtape.title}
        onClose={() => setReportOpen(false)}
        onSubmitted={() => setReported(true)}
      />
    </section>
  );
}
