import type { MouseEvent } from "react";
import { usePlayer } from "../context/PlayerContext";
import { formatDuration } from "../lib/format";

export function PlayerBar() {
  const {
    currentTrack,
    isPlaying,
    positionMs,
    durationMs,
    volume,
    togglePlay,
    prevTrack,
    nextTrack,
    seekToMs,
    setVolume,
  } = usePlayer();

  const progressPct = durationMs > 0 ? Math.min(100, (positionMs / durationMs) * 100) : 0;

  const handleScrub = (e: MouseEvent<HTMLDivElement>) => {
    if (!currentTrack || durationMs <= 0) return;
    const rect = e.currentTarget.getBoundingClientRect();
    const ratio = Math.min(1, Math.max(0, (e.clientX - rect.left) / rect.width));
    seekToMs(ratio * durationMs);
  };

  return (
    <footer className="player-bar" aria-label="Audio player">
      <div className="player-inner">
        <div style={{ minWidth: 0 }}>
          {currentTrack ? (
            <>
              <div
                style={{
                  fontWeight: 600,
                  whiteSpace: "nowrap",
                  overflow: "hidden",
                  textOverflow: "ellipsis",
                }}
              >
                {currentTrack.title}
              </div>
              <div className="mono" style={{ fontSize: "12px", color: "var(--text-muted)" }}>
                {currentTrack.artist} · {currentTrack.mixtapeTitle}
              </div>
            </>
          ) : (
            <span className="mono" style={{ fontSize: "12px", color: "var(--text-muted)" }}>
              DECK IDLE // SELECT A TRACK
            </span>
          )}
        </div>

        <div style={{ display: "flex", alignItems: "center", gap: "6px" }}>
          <button
            type="button"
            className="btn mono"
            onClick={prevTrack}
            disabled={!currentTrack}
            aria-label="Previous track"
          >
            |◀
          </button>
          <button
            type="button"
            className="btn btn-primary mono"
            onClick={togglePlay}
            disabled={!currentTrack}
            aria-label={isPlaying ? "Pause" : "Play"}
            style={{ minWidth: "74px" }}
          >
            {isPlaying ? "❚❚ PAUSE" : "▶ PLAY"}
          </button>
          <button
            type="button"
            className="btn mono"
            onClick={nextTrack}
            disabled={!currentTrack}
            aria-label="Next track"
          >
            ▶|
          </button>
        </div>

        <div
          className="player-scrubber-group"
          style={{ display: "flex", alignItems: "center", gap: "10px" }}
        >
          <span className="mono" style={{ fontSize: "12px", color: "var(--text-secondary)" }}>
            {formatDuration(positionMs)}
          </span>
          <div
            className="tape-scrubber"
            role="slider"
            tabIndex={currentTrack ? 0 : -1}
            aria-label="Seek track"
            aria-valuemin={0}
            aria-valuemax={Math.round(durationMs)}
            aria-valuenow={Math.round(positionMs)}
            onClick={handleScrub}
          >
            <div className="tape-rail">
              <div className="tape-rail-fill" style={{ width: `${progressPct}%` }} />
              <div className="tape-playhead" style={{ left: `${progressPct}%` }} />
            </div>
          </div>
          <span className="mono" style={{ fontSize: "12px", color: "var(--text-muted)" }}>
            {formatDuration(durationMs)}
          </span>
        </div>

        <label
          className="player-volume mono"
          style={{
            display: "flex",
            alignItems: "center",
            gap: "6px",
            fontSize: "12px",
            color: "var(--text-muted)",
          }}
        >
          VOL
          <input
            type="range"
            min={0}
            max={1}
            step={0.05}
            value={volume}
            onChange={(e) => setVolume(Number(e.target.value))}
            aria-label="Volume"
            style={{ width: "68px", accentColor: "var(--accent)" }}
          />
        </label>
      </div>
    </footer>
  );
}
