import { useCallback, useEffect, useState, type FormEvent } from "react";
import { useAuth } from "../context/AuthContext";
import { api, ApiError, type Mixtape, type MixtapeAnalytics } from "../lib/api";
import { formatCompactCount } from "../lib/format";

type StudioTab = "releases" | "upload" | "analytics" | "profile";

interface StudioViewProps {
  onRequireAuth: () => void;
  onViewPublicProfile: (username: string) => void;
}

export function StudioView({ onRequireAuth, onViewPublicProfile }: StudioViewProps) {
  const { user, token, upgradeToArtist } = useAuth();
  const [tab, setTab] = useState<StudioTab>("releases");
  const [upgrading, setUpgrading] = useState(false);

  const [releases, setReleases] = useState<Mixtape[]>([]);
  const [selectedMixtapeId, setSelectedMixtapeId] = useState<string>("");

  const [title, setTitle] = useState("");
  const [genre, setGenre] = useState("hip-hop");
  const [description, setDescription] = useState("");
  const [allowDownloads, setAllowDownloads] = useState(true);

  const [trackTitle, setTrackTitle] = useState("");
  const [trackNumber, setTrackNumber] = useState(1);
  const [lyrics, setLyrics] = useState("");
  const [audioFile, setAudioFile] = useState<File | null>(null);

  const [displayName, setDisplayName] = useState(user?.display_name ?? "");
  const [bio, setBio] = useState("");

  const [range, setRange] = useState<"7d" | "30d" | "all">("7d");
  const [analytics, setAnalytics] = useState<MixtapeAnalytics | null>(null);
  const [statusMsg, setStatusMsg] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const refreshReleases = useCallback(async () => {
    if (!token || !user || user.role === "listener") return;
    try {
      const list = await api.listStudioMixtapes(token);
      setReleases(list);
      if (list.length > 0 && !selectedMixtapeId) {
        setSelectedMixtapeId(list[0].id);
      }
    } catch {
      // Ignore transient studio list error.
    }
  }, [selectedMixtapeId, token, user]);

  useEffect(() => {
    void refreshReleases();
  }, [refreshReleases]);

  useEffect(() => {
    if (!token || !selectedMixtapeId || tab !== "analytics") return;
    const controller = new AbortController();
    api
      .getMixtapeAnalytics(token, selectedMixtapeId, range, controller.signal)
      .then((res) => setAnalytics(res))
      .catch(() => {});
    return () => controller.abort();
  }, [range, selectedMixtapeId, tab, token]);

  if (!user || !token) {
    return (
      <section
        className="panel"
        style={{ padding: "24px", display: "grid", gap: "12px", maxWidth: "480px" }}
      >
        <h1 style={{ fontSize: "18px", fontWeight: 700 }}>MUSE STUDIO // SIGN IN REQUIRED</h1>
        <p style={{ color: "var(--text-secondary)" }}>
          Sign in with your Muse account to activate an Artist profile, upload mixtapes, and view
          stream analytics.
        </p>
        <div>
          <button type="button" className="btn btn-primary mono" onClick={onRequireAuth}>
            SIGN IN / REGISTER
          </button>
        </div>
      </section>
    );
  }

  if (user.role === "listener") {
    const handleUpgrade = async () => {
      setError(null);
      setUpgrading(true);
      try {
        await upgradeToArtist();
      } catch (err) {
        setError(err instanceof ApiError ? err.message : "Could not upgrade account");
      } finally {
        setUpgrading(false);
      }
    };

    return (
      <section
        className="panel"
        style={{ padding: "24px", display: "grid", gap: "14px", maxWidth: "520px" }}
      >
        <div className="mono" style={{ fontSize: "12px", color: "var(--accent)" }}>
          FOR ARTISTS // ONE-TIME ACTIVATION
        </div>
        <h1 style={{ fontSize: "20px", fontWeight: 700, letterSpacing: "-0.02em" }}>
          UPGRADE @{user.username.toUpperCase()} TO ARTIST
        </h1>
        <p style={{ color: "var(--text-secondary)" }}>
          Keep one login for listening and publishing. Activating Artist mode unlocks Muse Studio
          for uploading mixtapes, cover artwork, lyrics, and tracking stream analytics.
        </p>
        {error && (
          <div
            className="mono"
            role="alert"
            style={{ fontSize: "12px", color: "var(--status-error)" }}
          >
            {error}
          </div>
        )}
        <div>
          <button
            type="button"
            className="btn btn-primary mono"
            disabled={upgrading}
            onClick={() => {
              void handleUpgrade();
            }}
          >
            {upgrading ? "ACTIVATING..." : "ACTIVATE ARTIST STUDIO"}
          </button>
        </div>
      </section>
    );
  }

  const activeMixtape = releases.find((m) => m.id === selectedMixtapeId) ?? null;

  const handleCreateMixtape = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    setStatusMsg(null);
    try {
      const created = await api.createMixtape(token, {
        title,
        description,
        genre,
        allow_downloads: allowDownloads,
      });
      setTitle("");
      setDescription("");
      setSelectedMixtapeId(created.id);
      setStatusMsg(`Created draft "${created.title}". Upload tracks and cover below.`);
      await refreshReleases();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Failed to create mixtape");
    }
  };

  const handleUploadTrack = async (e: FormEvent) => {
    e.preventDefault();
    if (!activeMixtape || !audioFile) return;
    setError(null);
    setStatusMsg(null);
    try {
      const uploaded = await api.uploadTrack(token, activeMixtape.id, {
        title: trackTitle,
        trackNumber,
        featuredArtists: "",
        lyrics,
        explicit: false,
        allowDownload: allowDownloads,
        audioFile,
      });
      setTrackTitle("");
      setLyrics("");
      setTrackNumber((n) => n + 1);
      setAudioFile(null);
      setStatusMsg(`Uploaded "${uploaded.title}" (${uploaded.status}).`);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Track upload failed");
    }
  };

  const handlePublish = async (mixtapeId: string) => {
    setError(null);
    try {
      await api.publishMixtape(token, mixtapeId);
      setStatusMsg("Mixtape published to catalog.");
      await refreshReleases();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Publish failed");
    }
  };

  const handleCoverChange = async (file: File | null) => {
    if (!activeMixtape || !file) return;
    setError(null);
    setStatusMsg(null);
    try {
      await api.uploadCover(token, activeMixtape.id, file);
      setStatusMsg("Uploaded cover artwork.");
      await refreshReleases();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Cover upload failed");
    }
  };

  const handleSaveProfile = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    setStatusMsg(null);
    try {
      await api.updateProfile(token, displayName, bio);
      setStatusMsg("Artist profile updated.");
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Profile update failed");
    }
  };

  return (
    <section style={{ display: "grid", gap: "20px" }}>
      <div
        style={{
          display: "flex",
          flexWrap: "wrap",
          alignItems: "center",
          justifyContent: "space-between",
          gap: "12px",
          paddingBottom: "14px",
          borderBottom: "1px solid var(--border)",
        }}
      >
        <div>
          <h1 style={{ fontSize: "24px", fontWeight: 700, letterSpacing: "-0.02em" }}>
            STUDIO // {user.display_name}
          </h1>
          <p className="mono" style={{ fontSize: "12px", color: "var(--text-muted)" }}>
            @{user.username} · ARTIST WORKSPACE
          </p>
        </div>

        <button
          type="button"
          className="btn mono"
          onClick={() => onViewPublicProfile(user.username)}
        >
          PUBLIC ARTIST PAGE ↗
        </button>
      </div>

      {/* Studio Sub-Navigation */}
      <div style={{ display: "flex", flexWrap: "wrap", gap: "6px" }}>
        {(["releases", "upload", "analytics", "profile"] as const).map((t) => (
          <button
            key={t}
            type="button"
            className={`btn mono ${tab === t ? "btn-primary" : ""}`}
            onClick={() => setTab(t)}
          >
            {t.toUpperCase()}
          </button>
        ))}
      </div>

      {statusMsg && (
        <div
          className="panel mono"
          style={{ padding: "12px", fontSize: "12px", color: "var(--status-ready)" }}
        >
          {statusMsg}
        </div>
      )}
      {error && (
        <div
          className="panel mono"
          role="alert"
          style={{ padding: "12px", fontSize: "12px", color: "var(--status-error)" }}
        >
          {error}
        </div>
      )}

      {tab === "releases" && (
        <div className="panel">
          {releases.length === 0 ? (
            <div
              className="mono"
              style={{ padding: "24px", fontSize: "12px", color: "var(--text-muted)" }}
            >
              NO RELEASES YET — SWITCH TO UPLOAD TO CREATE YOUR FIRST MIXTAPE
            </div>
          ) : (
            releases.map((m) => (
              <div
                key={m.id}
                style={{
                  display: "flex",
                  flexWrap: "wrap",
                  alignItems: "center",
                  justifyContent: "space-between",
                  gap: "12px",
                  padding: "14px 16px",
                  borderBottom: "1px solid var(--border)",
                }}
              >
                <div>
                  <div style={{ fontWeight: 600 }}>{m.title}</div>
                  <div className="mono" style={{ fontSize: "12px", color: "var(--text-muted)" }}>
                    {m.status.toUpperCase()} · {(m.genre || "UNCATEGORIZED").toUpperCase()}
                  </div>
                </div>
                <div style={{ display: "flex", gap: "8px" }}>
                  <button
                    type="button"
                    className="btn mono"
                    onClick={() => {
                      setSelectedMixtapeId(m.id);
                      setTab("upload");
                    }}
                  >
                    + TRACKS / COVER
                  </button>
                  <button
                    type="button"
                    className="btn mono"
                    onClick={() => {
                      setSelectedMixtapeId(m.id);
                      setTab("analytics");
                    }}
                  >
                    ANALYTICS
                  </button>
                  {m.status === "draft" && (
                    <button
                      type="button"
                      className="btn btn-primary mono"
                      onClick={() => {
                        void handlePublish(m.id);
                      }}
                    >
                      PUBLISH
                    </button>
                  )}
                </div>
              </div>
            ))
          )}
        </div>
      )}

      {tab === "upload" && (
        <div
          style={{
            display: "grid",
            gridTemplateColumns: "repeat(auto-fit, minmax(300px, 1fr))",
            gap: "20px",
          }}
        >
          <form
            className="panel"
            style={{ padding: "18px", display: "grid", gap: "12px" }}
            onSubmit={(e) => {
              void handleCreateMixtape(e);
            }}
          >
            <h2 className="mono" style={{ fontSize: "13px", color: "var(--text-secondary)" }}>
              01 // NEW MIXTAPE
            </h2>
            <input
              className="field"
              placeholder="Mixtape title"
              required
              value={title}
              onChange={(e) => setTitle(e.target.value)}
            />
            <input
              className="field"
              placeholder="Genre (e.g. hip-hop)"
              value={genre}
              onChange={(e) => setGenre(e.target.value)}
            />
            <textarea
              className="field"
              rows={3}
              placeholder="Liner notes / description"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
            />
            <label
              className="mono"
              style={{ display: "flex", alignItems: "center", gap: "8px", fontSize: "12px" }}
            >
              <input
                type="checkbox"
                checked={allowDownloads}
                onChange={(e) => setAllowDownloads(e.target.checked)}
              />
              ALLOW FREE DOWNLOADS
            </label>
            <button type="submit" className="btn btn-primary mono">
              CREATE DRAFT
            </button>
          </form>

          <form
            className="panel"
            style={{ padding: "18px", display: "grid", gap: "12px" }}
            onSubmit={(e) => {
              void handleUploadTrack(e);
            }}
          >
            <h2 className="mono" style={{ fontSize: "13px", color: "var(--text-secondary)" }}>
              02 // UPLOAD TRACK & COVER
            </h2>
            <select
              className="field mono"
              value={selectedMixtapeId}
              onChange={(e) => setSelectedMixtapeId(e.target.value)}
            >
              <option value="">Select target mixtape...</option>
              {releases.map((m) => (
                <option key={m.id} value={m.id}>
                  {m.title} ({m.status})
                </option>
              ))}
            </select>
            <input
              className="field"
              placeholder="Track title"
              required
              disabled={!activeMixtape}
              value={trackTitle}
              onChange={(e) => setTrackTitle(e.target.value)}
            />
            <input
              type="number"
              min={1}
              className="field mono"
              disabled={!activeMixtape}
              value={trackNumber}
              onChange={(e) => setTrackNumber(Number(e.target.value))}
            />
            <input
              type="file"
              accept="audio/mpeg,audio/wav,audio/flac,.mp3,.wav,.flac"
              className="field mono"
              disabled={!activeMixtape}
              onChange={(e) => setAudioFile(e.target.files?.[0] ?? null)}
            />
            <textarea
              className="field mono"
              rows={3}
              placeholder="Lyrics (plain text)"
              disabled={!activeMixtape}
              value={lyrics}
              onChange={(e) => setLyrics(e.target.value)}
            />
            <button
              type="submit"
              className="btn btn-primary mono"
              disabled={!activeMixtape || !audioFile}
            >
              UPLOAD AUDIO
            </button>
            <label style={{ display: "grid", gap: "4px", marginTop: "6px" }}>
              <span className="mono" style={{ fontSize: "12px", color: "var(--text-muted)" }}>
                COVER ARTWORK (JPG / PNG / WEBP)
              </span>
              <input
                type="file"
                accept="image/jpeg,image/png,image/webp"
                className="field mono"
                disabled={!activeMixtape}
                onChange={(e) => {
                  void handleCoverChange(e.target.files?.[0] ?? null);
                }}
              />
            </label>
          </form>
        </div>
      )}

      {tab === "analytics" && (
        <div className="panel" style={{ padding: "18px", display: "grid", gap: "16px" }}>
          <div
            style={{
              display: "flex",
              flexWrap: "wrap",
              justifyContent: "space-between",
              gap: "10px",
            }}
          >
            <select
              className="field mono"
              style={{ maxWidth: "280px" }}
              value={selectedMixtapeId}
              onChange={(e) => setSelectedMixtapeId(e.target.value)}
            >
              {releases.map((m) => (
                <option key={m.id} value={m.id}>
                  {m.title}
                </option>
              ))}
            </select>
            <div style={{ display: "flex", gap: "6px" }}>
              {(["7d", "30d", "all"] as const).map((r) => (
                <button
                  key={r}
                  type="button"
                  className={`btn mono ${range === r ? "btn-primary" : ""}`}
                  onClick={() => setRange(r)}
                >
                  {r.toUpperCase()}
                </button>
              ))}
            </div>
          </div>

          {analytics ? (
            <>
              <div style={{ display: "grid", gridTemplateColumns: "repeat(3, 1fr)", gap: "12px" }}>
                <div className="panel" style={{ padding: "12px" }}>
                  <div className="mono" style={{ fontSize: "12px", color: "var(--text-muted)" }}>
                    STREAMS
                  </div>
                  <div className="mono" style={{ fontSize: "20px", fontWeight: 700 }}>
                    {formatCompactCount(analytics.total_streams)}
                  </div>
                </div>
                <div className="panel" style={{ padding: "12px" }}>
                  <div className="mono" style={{ fontSize: "12px", color: "var(--text-muted)" }}>
                    DOWNLOADS
                  </div>
                  <div className="mono" style={{ fontSize: "20px", fontWeight: 700 }}>
                    {formatCompactCount(analytics.total_downloads)}
                  </div>
                </div>
                <div className="panel" style={{ padding: "12px" }}>
                  <div className="mono" style={{ fontSize: "12px", color: "var(--text-muted)" }}>
                    LIKES
                  </div>
                  <div className="mono" style={{ fontSize: "20px", fontWeight: 700 }}>
                    {formatCompactCount(analytics.total_likes)}
                  </div>
                </div>
              </div>

              {analytics.tracks.length > 0 && (
                <div style={{ display: "grid", gap: "4px" }}>
                  {analytics.tracks.map((t) => (
                    <div
                      key={t.track_id}
                      className="mono"
                      style={{
                        display: "grid",
                        gridTemplateColumns: "1fr auto auto auto",
                        gap: "16px",
                        padding: "8px 10px",
                        borderBottom: "1px solid var(--border)",
                        fontSize: "12px",
                      }}
                    >
                      <span>{t.title}</span>
                      <span>{formatCompactCount(t.streams)} PLAYS</span>
                      <span>{formatCompactCount(t.downloads)} DL</span>
                      <span>{formatCompactCount(t.likes)} ♥</span>
                    </div>
                  ))}
                </div>
              )}
            </>
          ) : (
            <div className="mono" style={{ fontSize: "12px", color: "var(--text-muted)" }}>
              SELECT A MIXTAPE TO VIEW STREAM ANALYTICS
            </div>
          )}
        </div>
      )}

      {tab === "profile" && (
        <form
          className="panel"
          style={{ padding: "18px", display: "grid", gap: "12px", maxWidth: "480px" }}
          onSubmit={(e) => {
            void handleSaveProfile(e);
          }}
        >
          <h2 className="mono" style={{ fontSize: "13px", color: "var(--text-secondary)" }}>
            ARTIST PROFILE
          </h2>
          <input
            className="field"
            placeholder="Display name"
            required
            value={displayName}
            onChange={(e) => setDisplayName(e.target.value)}
          />
          <textarea
            className="field"
            rows={4}
            placeholder="Artist bio"
            value={bio}
            onChange={(e) => setBio(e.target.value)}
          />
          <button type="submit" className="btn btn-primary mono">
            SAVE PROFILE
          </button>
        </form>
      )}
    </section>
  );
}
