import { useCallback, useEffect, useState, type FormEvent } from "react";
import { useAuth } from "../context/AuthContext";
import { api, ApiError, type AdminOverview, type Report } from "../lib/api";
import { formatCompactCount } from "../lib/format";

export function AdminView() {
  const { user, token } = useAuth();
  const [range, setRange] = useState<"7d" | "30d" | "all">("7d");
  const [overview, setOverview] = useState<AdminOverview | null>(null);
  const [reports, setReports] = useState<Report[]>([]);

  const [modelName, setModelName] = useState("threshold_dedup");
  const [modelVersion, setModelVersion] = useState("v2");
  const [minPlayedSec, setMinPlayedSec] = useState(45);
  const [cooldownSec, setCooldownSec] = useState(1800);

  const [statusMsg, setStatusMsg] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const loadAll = useCallback(async () => {
    if (!token || user?.role !== "admin") return;
    try {
      const [ov, reps] = await Promise.all([
        api.getAdminOverview(token, range),
        api.listAdminReports(token),
      ]);
      setOverview(ov);
      setReports(reps);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Failed to load admin dashboard");
    }
  }, [range, token, user?.role]);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  if (!user || !token || user.role !== "admin") {
    return (
      <div className="panel mono" style={{ padding: "24px", color: "var(--status-error)" }}>
        403 // ADMIN ROLE REQUIRED
      </div>
    );
  }

  const handleCreateShadow = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    setStatusMsg(null);
    try {
      await api.createShadowModel(token, {
        name: modelName,
        version: modelVersion,
        min_played_ms: minPlayedSec * 1000,
        cooldown_seconds: cooldownSec,
      });
      setStatusMsg(`Registered shadow model ${modelName}@${modelVersion}.`);
      await loadAll();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Failed to create shadow model");
    }
  };

  const handlePromote = async (modelId: string) => {
    setError(null);
    setStatusMsg(null);
    try {
      await api.promoteStreamModel(token, modelId);
      setStatusMsg("Promoted shadow model to active.");
      await loadAll();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Failed to promote model");
    }
  };

  const handleReplay = async (modelId: string) => {
    setError(null);
    setStatusMsg(null);
    try {
      const res = await api.replayStreamModel(token, modelId);
      setStatusMsg(
        `Replayed ${res.events_processed} historical events → ${res.streams_counted} new streams counted.`
      );
      await loadAll();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Failed to replay shadow model");
    }
  };

  const handleResolve = async (reportId: string, status: "resolved" | "dismissed") => {
    setError(null);
    try {
      await api.resolveReport(token, reportId, status);
      await loadAll();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Failed to update report");
    }
  };

  const handleUnpublish = async (mixtapeId: string, reportId: string) => {
    setError(null);
    try {
      await api.adminUnpublishMixtape(token, mixtapeId);
      await api.resolveReport(token, reportId, "resolved");
      setStatusMsg(`Unpublished mixtape ${mixtapeId.slice(0, 8)} and resolved report.`);
      await loadAll();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Action failed");
    }
  };

  return (
    <section style={{ display: "grid", gap: "24px" }}>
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
            ADMIN // PLATFORM ANALYTICS
          </h1>
          <p className="mono" style={{ fontSize: "12px", color: "var(--text-muted)" }}>
            STREAM MODEL LAB · TOP CHARTS · MODERATION
          </p>
        </div>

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

      {/* Platform KPI Strip */}
      {overview && (
        <div
          style={{
            display: "grid",
            gridTemplateColumns: "repeat(auto-fit, minmax(160px, 1fr))",
            gap: "12px",
          }}
        >
          {[
            ["STREAMS (ACTIVE)", formatCompactCount(overview.total_streams)],
            ["DOWNLOADS", formatCompactCount(overview.total_downloads)],
            ["PUBLISHED TAPES", String(overview.total_mixtapes)],
            ["LISTENERS", String(overview.listeners_count)],
            ["ARTISTS", String(overview.artists_count)],
          ].map(([label, val]) => (
            <div key={label} className="panel" style={{ padding: "14px" }}>
              <div className="mono" style={{ fontSize: "12px", color: "var(--text-muted)" }}>
                {label}
              </div>
              <div className="mono" style={{ fontSize: "22px", fontWeight: 700, marginTop: "4px" }}>
                {val}
              </div>
            </div>
          ))}
        </div>
      )}

      {/* Stream Model Lab (Active vs. Shadow) */}
      <div className="panel" style={{ padding: "18px", display: "grid", gap: "14px" }}>
        <h2 className="mono" style={{ fontSize: "13px", color: "var(--text-secondary)" }}>
          STREAM MODEL LAB // ACTIVE VS. SHADOW
        </h2>

        {overview && (
          <div style={{ display: "grid", gap: "6px" }}>
            {overview.models.map((m) => (
              <div
                key={m.id}
                className="mono"
                style={{
                  display: "grid",
                  gridTemplateColumns: "1fr auto auto auto auto",
                  alignItems: "center",
                  gap: "14px",
                  padding: "10px 12px",
                  border: "1px solid var(--border)",
                  borderLeft:
                    m.mode === "active" ? "3px solid var(--accent)" : "3px solid var(--border)",
                  fontSize: "12px",
                }}
              >
                <div>
                  <span style={{ fontWeight: 700 }}>
                    {m.name}@{m.version}
                  </span>
                  <span style={{ color: "var(--text-muted)", marginLeft: "8px" }}>
                    min={(m.config.min_played_ms ?? 30000) / 1000}s · cd=
                    {m.config.cooldown_seconds ?? 1800}s
                  </span>
                </div>
                <span
                  style={{ color: m.mode === "active" ? "var(--accent)" : "var(--text-muted)" }}
                >
                  {m.mode.toUpperCase()}
                </span>
                <span>{formatCompactCount(m.total_streams)} PLAYS</span>
                <span style={{ color: "var(--text-secondary)" }}>
                  {m.mode === "active"
                    ? "BASE"
                    : `${m.delta_pct >= 0 ? "+" : ""}${m.delta_pct.toFixed(1)}%`}
                </span>
                {m.mode === "shadow" ? (
                  <div style={{ display: "flex", gap: "6px" }}>
                    <button
                      type="button"
                      className="btn mono"
                      onClick={() => {
                        void handleReplay(m.id);
                      }}
                    >
                      REPLAY
                    </button>
                    <button
                      type="button"
                      className="btn btn-primary mono"
                      onClick={() => {
                        void handlePromote(m.id);
                      }}
                    >
                      PROMOTE
                    </button>
                  </div>
                ) : (
                  <span style={{ color: "var(--status-ready)" }}>LIVE</span>
                )}
              </div>
            ))}
          </div>
        )}

        <form
          onSubmit={(e) => {
            void handleCreateShadow(e);
          }}
          style={{
            display: "grid",
            gridTemplateColumns: "repeat(auto-fit, minmax(140px, 1fr))",
            gap: "8px",
            paddingTop: "10px",
            borderTop: "1px solid var(--border)",
          }}
        >
          <input
            className="field mono"
            placeholder="Model name"
            value={modelName}
            onChange={(e) => setModelName(e.target.value)}
          />
          <input
            className="field mono"
            placeholder="Version (e.g. v2)"
            value={modelVersion}
            onChange={(e) => setModelVersion(e.target.value)}
          />
          <input
            type="number"
            min={1}
            className="field mono"
            title="Min played seconds"
            value={minPlayedSec}
            onChange={(e) => setMinPlayedSec(Number(e.target.value))}
          />
          <input
            type="number"
            min={0}
            className="field mono"
            title="Cooldown seconds"
            value={cooldownSec}
            onChange={(e) => setCooldownSec(Number(e.target.value))}
          />
          <button type="submit" className="btn mono">
            + ADD SHADOW MODEL
          </button>
        </form>
      </div>

      {/* Top Mixtapes & Moderation Queue */}
      <div
        style={{
          display: "grid",
          gridTemplateColumns: "repeat(auto-fit, minmax(320px, 1fr))",
          gap: "20px",
        }}
      >
        <div className="panel" style={{ padding: "18px", display: "grid", gap: "10px" }}>
          <h2 className="mono" style={{ fontSize: "13px", color: "var(--text-secondary)" }}>
            TOP MIXTAPES
          </h2>
          {!overview || overview.top_mixtapes.length === 0 ? (
            <div className="mono" style={{ fontSize: "12px", color: "var(--text-muted)" }}>
              NO STREAM DATA YET
            </div>
          ) : (
            overview.top_mixtapes.map((t, i) => (
              <div
                key={t.id}
                className="mono"
                style={{
                  display: "grid",
                  gridTemplateColumns: "28px 1fr auto auto",
                  gap: "10px",
                  padding: "8px 0",
                  borderBottom: "1px solid var(--border)",
                  fontSize: "12px",
                }}
              >
                <span style={{ color: "var(--text-muted)" }}>{String(i + 1).padStart(2, "0")}</span>
                <span
                  style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}
                >
                  {t.title} <span style={{ color: "var(--text-muted)" }}>@{t.artist}</span>
                </span>
                <span>{formatCompactCount(t.streams)} PLAYS</span>
                <span style={{ color: "var(--text-muted)" }}>
                  {formatCompactCount(t.downloads)} DL
                </span>
              </div>
            ))
          )}
        </div>

        <div className="panel" style={{ padding: "18px", display: "grid", gap: "10px" }}>
          <h2 className="mono" style={{ fontSize: "13px", color: "var(--text-secondary)" }}>
            MODERATION QUEUE ({reports.length})
          </h2>
          {reports.length === 0 ? (
            <div className="mono" style={{ fontSize: "12px", color: "var(--text-muted)" }}>
              QUEUE CLEAR — NO OPEN REPORTS
            </div>
          ) : (
            reports.map((rep) => (
              <div
                key={rep.id}
                style={{
                  padding: "10px",
                  border: "1px solid var(--border)",
                  display: "grid",
                  gap: "8px",
                }}
              >
                <div className="mono" style={{ fontSize: "12px", color: "var(--accent)" }}>
                  {rep.target_type.toUpperCase()} // {rep.target_id.slice(0, 8)}
                </div>
                <div style={{ fontSize: "13px" }}>{rep.reason}</div>
                <div style={{ display: "flex", flexWrap: "wrap", gap: "6px" }}>
                  {rep.target_type === "mixtape" && (
                    <button
                      type="button"
                      className="btn btn-primary mono"
                      onClick={() => {
                        void handleUnpublish(rep.target_id, rep.id);
                      }}
                    >
                      UNPUBLISH
                    </button>
                  )}
                  <button
                    type="button"
                    className="btn mono"
                    onClick={() => {
                      void handleResolve(rep.id, "dismissed");
                    }}
                  >
                    DISMISS
                  </button>
                </div>
              </div>
            ))
          )}
        </div>
      </div>
    </section>
  );
}
