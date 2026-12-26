import { useEffect, useState } from "react";
import { usePlayer, type PlayableTrack } from "../context/PlayerContext";
import { api, mixtapeCoverUrl, trackStreamUrl, type ArtistProfile, type Mixtape } from "../lib/api";
import { catalogCode, formatCompactCount, formatDuration } from "../lib/format";

interface ArtistProfileViewProps {
  username: string;
  onBack: () => void;
  onSelectMixtape: (mixtape: Mixtape) => void;
}

export function ArtistProfileView({ username, onBack, onSelectMixtape }: ArtistProfileViewProps) {
  const { currentTrack, isPlaying, playQueue, togglePlay } = usePlayer();
  const [profile, setProfile] = useState<ArtistProfile | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    setLoading(true);
    setError(null);
    api
      .getArtistProfile(username, controller.signal)
      .then((res) => setProfile(res))
      .catch((err: unknown) => {
        if ((err as { name?: string }).name === "AbortError") return;
        setError("Artist not found.");
      })
      .finally(() => setLoading(false));

    return () => controller.abort();
  }, [username]);

  if (loading) {
    return (
      <div
        className="panel mono"
        style={{ padding: "24px", fontSize: "12px", color: "var(--text-muted)" }}
      >
        LOADING ARTIST @{username.toUpperCase()}...
      </div>
    );
  }

  if (error || !profile) {
    return (
      <section style={{ display: "grid", gap: "16px" }}>
        <button
          type="button"
          className="btn mono"
          onClick={onBack}
          style={{ width: "fit-content" }}
        >
          ← BACK
        </button>
        <div className="panel mono" style={{ padding: "24px", color: "var(--status-error)" }}>
          {error ?? "Artist not found"}
        </div>
      </section>
    );
  }

  const playablePopular: PlayableTrack[] = profile.popular_tracks.map((t) => ({
    id: t.id,
    title: t.title,
    artist: profile.display_name,
    mixtapeTitle: t.mixtape_title,
    streamUrl: trackStreamUrl(t.id),
    durationMs: t.duration_ms,
  }));

  return (
    <section style={{ display: "grid", gap: "24px" }}>
      <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between" }}>
        <button type="button" className="btn mono" onClick={onBack}>
          ← CATALOG
        </button>
        <span className="mono" style={{ fontSize: "12px", color: "var(--text-muted)" }}>
          ARTIST // @{profile.username.toUpperCase()}
        </span>
      </div>

      {/* Artist Header */}
      <div
        className="panel"
        style={{
          padding: "24px",
          display: "flex",
          flexWrap: "wrap",
          alignItems: "center",
          justifyContent: "space-between",
          gap: "20px",
        }}
      >
        <div style={{ display: "flex", alignItems: "center", gap: "18px", minWidth: 0 }}>
          <div
            className="mono"
            style={{
              width: "68px",
              height: "68px",
              flexShrink: 0,
              background: "var(--spine)",
              border: "1px solid var(--border)",
              borderLeft: "3px solid var(--accent)",
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
              fontSize: "22px",
              fontWeight: 700,
              color: "var(--accent)",
            }}
          >
            {profile.display_name.slice(0, 2).toUpperCase()}
          </div>
          <div style={{ minWidth: 0 }}>
            <div className="mono" style={{ fontSize: "12px", color: "var(--accent)" }}>
              VERIFIED ARTIST
            </div>
            <h1 style={{ fontSize: "24px", fontWeight: 700, letterSpacing: "-0.02em" }}>
              {profile.display_name}
            </h1>
            {profile.bio && (
              <p style={{ color: "var(--text-secondary)", marginTop: "4px" }}>{profile.bio}</p>
            )}
          </div>
        </div>

        <div style={{ display: "flex", gap: "20px" }}>
          <div>
            <div className="mono" style={{ fontSize: "12px", color: "var(--text-muted)" }}>
              STREAMS
            </div>
            <div className="mono" style={{ fontSize: "20px", fontWeight: 700 }}>
              {formatCompactCount(profile.total_streams)}
            </div>
          </div>
          <div>
            <div className="mono" style={{ fontSize: "12px", color: "var(--text-muted)" }}>
              RELEASES
            </div>
            <div className="mono" style={{ fontSize: "20px", fontWeight: 700 }}>
              {profile.mixtape_count}
            </div>
          </div>
        </div>
      </div>

      {/* Popular Tracks */}
      {profile.popular_tracks.length > 0 && (
        <div style={{ display: "grid", gap: "10px" }}>
          <h2 className="mono" style={{ fontSize: "13px", color: "var(--text-secondary)" }}>
            POPULAR TRACKS
          </h2>
          <div className="panel">
            {profile.popular_tracks.map((t, idx) => {
              const active = currentTrack?.id === t.id;
              return (
                <div key={t.id} className={`track-row ${active ? "is-active" : ""}`}>
                  <button
                    type="button"
                    className="mono track-index"
                    onClick={() => {
                      if (active) togglePlay();
                      else playQueue(playablePopular, idx);
                    }}
                    style={{
                      background: "none",
                      border: "none",
                      cursor: "pointer",
                      textAlign: "left",
                    }}
                  >
                    {active && isPlaying ? "●" : String(idx + 1).padStart(2, "0")}
                  </button>
                  <div style={{ minWidth: 0 }}>
                    <div className="track-title" style={{ fontWeight: 500 }}>
                      {t.title}
                    </div>
                    <div className="mono" style={{ fontSize: "12px", color: "var(--text-muted)" }}>
                      {t.mixtape_title}
                    </div>
                  </div>
                  <span
                    className="mono"
                    style={{ fontSize: "12px", color: "var(--text-secondary)" }}
                  >
                    {formatCompactCount(t.streams)} PLAYS
                  </span>
                  <span className="mono" style={{ fontSize: "12px", color: "var(--text-muted)" }}>
                    {formatDuration(t.duration_ms)}
                  </span>
                </div>
              );
            })}
          </div>
        </div>
      )}

      {/* Discography */}
      <div style={{ display: "grid", gap: "10px" }}>
        <h2 className="mono" style={{ fontSize: "13px", color: "var(--text-secondary)" }}>
          DISCOGRAPHY ({profile.mixtape_count})
        </h2>
        {profile.mixtapes.length === 0 ? (
          <div
            className="panel mono"
            style={{ padding: "20px", fontSize: "12px", color: "var(--text-muted)" }}
          >
            NO PUBLISHED MIXTAPES YET
          </div>
        ) : (
          <div className="mixtape-grid">
            {profile.mixtapes.map((m, idx) => (
              <button
                key={m.id}
                type="button"
                className="tape-card"
                onClick={() => onSelectMixtape(m)}
              >
                <div className="tape-cover-wrap">
                  <div className="tape-spine">{catalogCode(idx)}</div>
                  {m.cover_key ? (
                    <img
                      src={mixtapeCoverUrl(m.id)}
                      alt={`${m.title} cover`}
                      style={{ flex: 1, width: "100%", height: "100%", objectFit: "cover" }}
                    />
                  ) : (
                    <div className="tape-art">
                      <span className="mono" style={{ fontSize: "12px", color: "var(--accent)" }}>
                        {(m.genre || "TAPE").toUpperCase()}
                      </span>
                      <span style={{ fontWeight: 700, fontSize: "15px", lineHeight: 1.2 }}>
                        {m.title}
                      </span>
                    </div>
                  )}
                </div>
                <div style={{ padding: "10px 12px" }}>
                  <div style={{ fontWeight: 600, fontSize: "14px" }}>{m.title}</div>
                </div>
              </button>
            ))}
          </div>
        )}
      </div>
    </section>
  );
}
