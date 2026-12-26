import { useEffect, useState } from "react";
import { useAuth } from "../context/AuthContext";
import { api, mixtapeCoverUrl, type Mixtape } from "../lib/api";
import { catalogCode } from "../lib/format";

interface FavoritesViewProps {
  onSelectMixtape: (mixtape: Mixtape) => void;
  onRequireAuth: () => void;
}

export function FavoritesView({ onSelectMixtape, onRequireAuth }: FavoritesViewProps) {
  const { user, token } = useAuth();
  const [mixtapes, setMixtapes] = useState<Mixtape[]>([]);
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    if (!token) return;
    const controller = new AbortController();
    setLoading(true);
    api
      .listFavorites(token, controller.signal)
      .then((res) => setMixtapes(res.mixtapes))
      .catch(() => {})
      .finally(() => setLoading(false));

    return () => controller.abort();
  }, [token]);

  if (!user || !token) {
    return (
      <section
        className="panel"
        style={{ padding: "24px", display: "grid", gap: "12px", maxWidth: "480px" }}
      >
        <h1 style={{ fontSize: "18px", fontWeight: 700 }}>FAVORITES // SIGN IN REQUIRED</h1>
        <p style={{ color: "var(--text-secondary)" }}>
          Sign in to access your saved mixtapes and liked tracks.
        </p>
        <div>
          <button type="button" className="btn btn-primary mono" onClick={onRequireAuth}>
            SIGN IN / REGISTER
          </button>
        </div>
      </section>
    );
  }

  return (
    <section style={{ display: "grid", gap: "20px" }}>
      <div style={{ borderBottom: "1px solid var(--border)", paddingBottom: "14px" }}>
        <h1 style={{ fontSize: "24px", fontWeight: 700, letterSpacing: "-0.02em" }}>
          FAVORITES // SAVED TAPES
        </h1>
      </div>

      {!loading && mixtapes.length === 0 && (
        <div
          className="panel mono"
          style={{ padding: "24px", fontSize: "13px", color: "var(--text-muted)" }}
        >
          NO SAVED TAPES YET
        </div>
      )}

      <div className="mixtape-grid">
        {mixtapes.map((m, idx) => (
          <button key={m.id} type="button" className="tape-card" onClick={() => onSelectMixtape(m)}>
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
    </section>
  );
}
