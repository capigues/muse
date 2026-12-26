import { useCallback, useEffect, useRef, useState } from "react";
import { AuthProvider, useAuth } from "./context/AuthContext";
import { PlayerProvider } from "./context/PlayerContext";
import { AuthDialog } from "./components/AuthDialog";
import { PlayerBar } from "./components/PlayerBar";
import { AdminView } from "./views/AdminView";
import { ArtistProfileView } from "./views/ArtistProfileView";
import { DiscoverView } from "./views/DiscoverView";
import { FavoritesView } from "./views/FavoritesView";
import { MixtapeDetailView } from "./views/MixtapeDetailView";
import { StudioView } from "./views/StudioView";
import type { Mixtape } from "./lib/api";
import { parseRoute, routeToPath, type Route } from "./lib/router";

function AppShell() {
  const { user, logout } = useAuth();
  const [route, setRoute] = useState<Route>(() => parseRoute(window.location.pathname));
  const [cachedMixtape, setCachedMixtape] = useState<Mixtape | null>(null);
  const [authOpen, setAuthOpen] = useState(false);
  const [menuOpen, setMenuOpen] = useState(false);
  const menuRef = useRef<HTMLDivElement | null>(null);

  const navigate = useCallback((next: Route) => {
    const path = routeToPath(next);
    if (window.location.pathname !== path) {
      window.history.pushState(null, "", path);
    }
    setRoute(next);
  }, []);

  useEffect(() => {
    const onPopState = () => setRoute(parseRoute(window.location.pathname));
    window.addEventListener("popstate", onPopState);
    return () => window.removeEventListener("popstate", onPopState);
  }, []);

  useEffect(() => {
    if (!menuOpen) return;
    const onPointerDown = (e: MouseEvent) => {
      if (menuRef.current && !menuRef.current.contains(e.target as Node)) {
        setMenuOpen(false);
      }
    };
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") setMenuOpen(false);
    };
    window.addEventListener("mousedown", onPointerDown);
    window.addEventListener("keydown", onKeyDown);
    return () => {
      window.removeEventListener("mousedown", onPointerDown);
      window.removeEventListener("keydown", onKeyDown);
    };
  }, [menuOpen]);

  const isStudio = route.name === "studio";
  const isAdminView = route.name === "admin";
  const isArtist = user?.role === "artist" || user?.role === "admin";
  const isAdmin = user?.role === "admin";

  const openMixtape = (m: Mixtape) => {
    setCachedMixtape(m);
    navigate({ name: "mixtape", id: m.id });
  };

  const openArtist = (username: string) => {
    navigate({ name: "artist", username });
  };

  return (
    <>
      <header className="topbar">
        <div className="topbar-inner">
          <div className="topbar-left">
            <button type="button" className="brand" onClick={() => navigate({ name: "discover" })}>
              <span className="brand-mark" aria-hidden="true" />
              <span>MUSE</span>
              {isStudio && <span className="brand-badge mono">STUDIO</span>}
              {isAdminView && <span className="brand-badge mono">ADMIN</span>}
            </button>

            <span className="topbar-divider" aria-hidden="true" />

            {isStudio || isAdminView ? (
              <nav className="nav-links" aria-label="Workspace navigation">
                <button
                  type="button"
                  className="nav-btn mono"
                  onClick={() => navigate({ name: "discover" })}
                >
                  ← LISTENER APP
                </button>
              </nav>
            ) : (
              <nav className="nav-links" aria-label="Listener navigation">
                <button
                  type="button"
                  className="nav-btn mono"
                  aria-current={
                    route.name === "discover" || route.name === "mixtape" || route.name === "artist"
                      ? "page"
                      : undefined
                  }
                  onClick={() => navigate({ name: "discover" })}
                >
                  DISCOVER
                </button>
                <button
                  type="button"
                  className="nav-btn mono"
                  aria-current={route.name === "library" ? "page" : undefined}
                  onClick={() => navigate({ name: "library" })}
                >
                  LIBRARY
                </button>
              </nav>
            )}
          </div>

          <div className="topbar-right">
            {!isStudio && !isAdminView && (
              <button
                type="button"
                className={isArtist ? "btn mono" : "btn-ghost mono"}
                style={{ height: "32px", padding: "0 10px", fontSize: "12px" }}
                onClick={() => navigate({ name: "studio" })}
              >
                {isArtist ? "STUDIO ↗" : "FOR ARTISTS"}
              </button>
            )}

            {user ? (
              <div className="account-menu-wrap" ref={menuRef}>
                <button
                  type="button"
                  className="account-trigger mono"
                  aria-expanded={menuOpen}
                  aria-haspopup="menu"
                  onClick={() => setMenuOpen((o) => !o)}
                >
                  <span className={`role-dot ${isArtist ? "is-artist" : ""}`} aria-hidden="true" />
                  <span>@{user.username}</span>
                  <span style={{ color: "var(--text-muted)" }}>▾</span>
                </button>

                {menuOpen && (
                  <div className="account-dropdown" role="menu">
                    <div className="dropdown-header">
                      <div style={{ fontWeight: 600, fontSize: "13px" }}>{user.display_name}</div>
                      <div
                        className="mono"
                        style={{ fontSize: "12px", color: "var(--text-muted)" }}
                      >
                        {user.role.toUpperCase()} ACCOUNT
                      </div>
                    </div>

                    {isArtist && (
                      <button
                        type="button"
                        className="dropdown-item mono"
                        role="menuitem"
                        onClick={() => {
                          openArtist(user.username);
                          setMenuOpen(false);
                        }}
                      >
                        MY ARTIST PAGE
                      </button>
                    )}

                    {isStudio ? (
                      <button
                        type="button"
                        className="dropdown-item mono"
                        role="menuitem"
                        onClick={() => {
                          navigate({ name: "discover" });
                          setMenuOpen(false);
                        }}
                      >
                        SWITCH TO LISTENING
                      </button>
                    ) : (
                      <button
                        type="button"
                        className="dropdown-item mono"
                        role="menuitem"
                        onClick={() => {
                          navigate({ name: "studio" });
                          setMenuOpen(false);
                        }}
                      >
                        {isArtist ? "OPEN ARTIST STUDIO" : "BECOME AN ARTIST"}
                      </button>
                    )}

                    {isAdmin && (
                      <button
                        type="button"
                        className="dropdown-item mono"
                        role="menuitem"
                        onClick={() => {
                          navigate({ name: "admin" });
                          setMenuOpen(false);
                        }}
                      >
                        ADMIN ANALYTICS
                      </button>
                    )}

                    <button
                      type="button"
                      className="dropdown-item is-danger mono"
                      role="menuitem"
                      onClick={() => {
                        logout();
                        setMenuOpen(false);
                        if (isStudio || isAdminView) navigate({ name: "discover" });
                      }}
                    >
                      LOG OUT
                    </button>
                  </div>
                )}
              </div>
            ) : (
              <button
                type="button"
                className="btn btn-primary mono"
                style={{ height: "32px", padding: "0 12px", fontSize: "12px" }}
                onClick={() => setAuthOpen(true)}
              >
                SIGN IN
              </button>
            )}
          </div>
        </div>
      </header>

      <main className="shell">
        {route.name === "discover" && <DiscoverView onSelectMixtape={openMixtape} />}
        {route.name === "library" && (
          <FavoritesView onSelectMixtape={openMixtape} onRequireAuth={() => setAuthOpen(true)} />
        )}
        {route.name === "mixtape" && (
          <MixtapeDetailView
            mixtapeId={route.id}
            initialMixtape={cachedMixtape?.id === route.id ? cachedMixtape : null}
            onBack={() => navigate({ name: "discover" })}
            onRequireAuth={() => setAuthOpen(true)}
            onSelectArtist={openArtist}
          />
        )}
        {route.name === "artist" && (
          <ArtistProfileView
            username={route.username}
            onBack={() => navigate({ name: "discover" })}
            onSelectMixtape={openMixtape}
          />
        )}
        {route.name === "studio" && (
          <StudioView onRequireAuth={() => setAuthOpen(true)} onViewPublicProfile={openArtist} />
        )}
        {route.name === "admin" && <AdminView />}
      </main>

      <PlayerBar />
      <AuthDialog open={authOpen} onClose={() => setAuthOpen(false)} />
    </>
  );
}

export function App() {
  return (
    <AuthProvider>
      <PlayerProvider>
        <AppShell />
      </PlayerProvider>
    </AuthProvider>
  );
}
