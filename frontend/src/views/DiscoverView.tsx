import { useEffect, useState } from "react";
import { api, mixtapeCoverUrl, type Mixtape } from "../lib/api";
import { catalogCode } from "../lib/format";

const GENRES = ["", "hip-hop", "electronic", "r&b", "ambient", "lo-fi"];

interface DiscoverViewProps {
  onSelectMixtape: (mixtape: Mixtape) => void;
}

export function DiscoverView({ onSelectMixtape }: DiscoverViewProps) {
  const [genre, setGenre] = useState("");
  const [sort, setSort] = useState<"latest" | "trending">("trending");
  const [query, setQuery] = useState("");
  const [debouncedQuery, setDebouncedQuery] = useState("");
  const [mixtapes, setMixtapes] = useState<Mixtape[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const id = window.setTimeout(() => setDebouncedQuery(query.trim()), 200);
    return () => window.clearTimeout(id);
  }, [query]);

  useEffect(() => {
    const controller = new AbortController();
    setLoading(true);
    setError(null);

    api
      .listMixtapes({ genre, q: debouncedQuery, sort }, controller.signal)
      .then((list) => setMixtapes(list))
      .catch((err: unknown) => {
        if ((err as { name?: string }).name === "AbortError") return;
        setError("Could not load catalog. Start the Go API to browse live mixtapes.");
      })
      .finally(() => setLoading(false));

    return () => controller.abort();
  }, [debouncedQuery, genre, sort]);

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
            CATALOG // {sort === "trending" ? "TRENDING TAPES" : "LATEST TAPES"}
          </h1>
          <p className="mono" style={{ fontSize: "12px", color: "var(--text-muted)" }}>
            STREAM · DOWNLOAD · ARCHIVE
          </p>
        </div>

        <div style={{ display: "flex", flexWrap: "wrap", alignItems: "center", gap: "8px" }}>
          <div style={{ display: "flex", gap: "4px" }}>
            <button
              type="button"
              className={`btn mono ${sort === "trending" ? "btn-primary" : ""}`}
              onClick={() => setSort("trending")}
            >
              TRENDING
            </button>
            <button
              type="button"
              className={`btn mono ${sort === "latest" ? "btn-primary" : ""}`}
              onClick={() => setSort("latest")}
            >
              LATEST
            </button>
          </div>
          <input
            type="search"
            className="field"
            placeholder="Search mixtapes or artists..."
            aria-label="Search mixtapes"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            style={{ width: "230px" }}
          />
        </div>
      </div>

      <div style={{ display: "flex", flexWrap: "wrap", gap: "6px" }}>
        {GENRES.map((g) => (
          <button
            key={g || "all"}
            type="button"
            className={`btn mono ${genre === g ? "btn-primary" : ""}`}
            onClick={() => setGenre(g)}
          >
            {g ? g.toUpperCase() : "ALL"}
          </button>
        ))}
      </div>

      {error && (
        <div
          className="panel mono"
          style={{ padding: "16px", fontSize: "12px", color: "var(--text-secondary)" }}
        >
          {error}
        </div>
      )}

      {!loading && !error && mixtapes.length === 0 && (
        <div
          className="panel mono"
          style={{ padding: "24px", fontSize: "13px", color: "var(--text-muted)" }}
        >
          NO MIXTAPES MATCHING FILTER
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
            <div style={{ padding: "10px 12px", display: "grid", gap: "4px" }}>
              <div style={{ fontWeight: 600, fontSize: "14px" }}>{m.title}</div>
              <div className="mono" style={{ fontSize: "12px", color: "var(--text-muted)" }}>
                {m.creator_username ? `@${m.creator_username} · ` : ""}
                {m.allow_downloads ? "STREAM + DL" : "STREAM ONLY"}
              </div>
            </div>
          </button>
        ))}
      </div>
    </section>
  );
}
