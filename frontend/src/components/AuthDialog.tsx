import { useEffect, useId, useRef, useState, type FormEvent } from "react";
import { useAuth } from "../context/AuthContext";
import { ApiError } from "../lib/api";

interface AuthDialogProps {
  open: boolean;
  onClose: () => void;
}

export function AuthDialog({ open, onClose }: AuthDialogProps) {
  const { login, register } = useAuth();
  const dialogRef = useRef<HTMLDialogElement | null>(null);
  const titleId = useId();

  const [mode, setMode] = useState<"login" | "register">("login");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [username, setUsername] = useState("");
  const [displayName, setDisplayName] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;

    if (open && !dialog.open) {
      dialog.showModal();
    } else if (!open && dialog.open) {
      dialog.close();
    }
  }, [open]);

  // Progressive enhancement fallback for light-dismiss where closedby="any" is unsupported.
  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog || "closedBy" in HTMLDialogElement.prototype) return;

    let pressedOutside = false;
    const isOutside = (e: PointerEvent) => {
      const r = dialog.getBoundingClientRect();
      return e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom;
    };
    const onDown = (e: PointerEvent) => {
      pressedOutside = isOutside(e);
    };
    const onUp = (e: PointerEvent) => {
      if (pressedOutside && isOutside(e)) dialog.close();
    };

    dialog.addEventListener("pointerdown", onDown);
    dialog.addEventListener("pointerup", onUp);
    return () => {
      dialog.removeEventListener("pointerdown", onDown);
      dialog.removeEventListener("pointerup", onUp);
    };
  }, []);

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    setSubmitting(true);
    try {
      if (mode === "login") {
        await login(email, password);
      } else {
        await register({ email, password, username, display_name: displayName });
      }
      onClose();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Authentication failed");
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <dialog
      ref={dialogRef}
      className="muse-dialog"
      aria-labelledby={titleId}
      onClose={() => {
        if (dialogRef.current) dialogRef.current.returnValue = "";
        onClose();
      }}
      {...({ closedby: "any" } as Record<string, string>)}
    >
      <div
        style={{
          display: "flex",
          justifyContent: "space-between",
          alignItems: "center",
          marginBottom: "16px",
        }}
      >
        <h1 id={titleId} style={{ fontSize: "18px", fontWeight: 700, letterSpacing: "-0.02em" }}>
          {mode === "login" ? "SIGN IN // MUSE" : "CREATE ACCOUNT // MUSE"}
        </h1>
        <button
          type="button"
          className="btn mono"
          onClick={onClose}
          aria-label="Close dialog"
          style={{ padding: "4px 8px" }}
        >
          ✕
        </button>
      </div>

      <div style={{ display: "grid", gap: "8px", marginBottom: "14px" }}>
        <button
          type="button"
          className="btn mono"
          onClick={() => setError("Google OAuth coming soon — configure OAuth client ID.")}
        >
          CONTINUE WITH GOOGLE
        </button>
        <button
          type="button"
          className="btn mono"
          onClick={() => setError("Apple OAuth coming soon — configure OAuth client ID.")}
        >
          CONTINUE WITH APPLE
        </button>
      </div>

      <div
        className="mono"
        style={{
          display: "flex",
          alignItems: "center",
          gap: "10px",
          fontSize: "12px",
          color: "var(--text-muted)",
          marginBottom: "14px",
        }}
      >
        <span style={{ flex: 1, height: "1px", background: "var(--border)" }} />
        <span>OR EMAIL</span>
        <span style={{ flex: 1, height: "1px", background: "var(--border)" }} />
      </div>

      <form
        onSubmit={(e) => {
          void handleSubmit(e);
        }}
        style={{ display: "grid", gap: "12px" }}
      >
        <label style={{ display: "grid", gap: "4px" }}>
          <span className="mono" style={{ fontSize: "12px", color: "var(--text-secondary)" }}>
            EMAIL
          </span>
          <input
            type="email"
            className="field"
            required
            autoFocus
            value={email}
            onChange={(e) => setEmail(e.target.value)}
          />
        </label>

        {mode === "register" && (
          <>
            <label style={{ display: "grid", gap: "4px" }}>
              <span className="mono" style={{ fontSize: "12px", color: "var(--text-secondary)" }}>
                USERNAME
              </span>
              <input
                type="text"
                className="field"
                required
                pattern="[a-z0-9_]{3,24}"
                placeholder="dj_muse"
                value={username}
                onChange={(e) => setUsername(e.target.value)}
              />
            </label>
            <label style={{ display: "grid", gap: "4px" }}>
              <span className="mono" style={{ fontSize: "12px", color: "var(--text-secondary)" }}>
                DISPLAY NAME
              </span>
              <input
                type="text"
                className="field"
                placeholder="DJ Muse"
                value={displayName}
                onChange={(e) => setDisplayName(e.target.value)}
              />
            </label>
          </>
        )}

        <label style={{ display: "grid", gap: "4px" }}>
          <span className="mono" style={{ fontSize: "12px", color: "var(--text-secondary)" }}>
            PASSWORD
          </span>
          <input
            type="password"
            className="field"
            required
            minLength={8}
            value={password}
            onChange={(e) => setPassword(e.target.value)}
          />
        </label>

        {error && (
          <div
            className="mono"
            role="alert"
            style={{ fontSize: "12px", color: "var(--status-error)" }}
          >
            {error}
          </div>
        )}

        <button type="submit" className="btn btn-primary mono" disabled={submitting}>
          {submitting ? "PROCESSING..." : mode === "login" ? "SIGN IN" : "CREATE ACCOUNT"}
        </button>

        <button
          type="button"
          className="btn mono"
          onClick={() => {
            setError(null);
            setMode(mode === "login" ? "register" : "login");
          }}
        >
          {mode === "login" ? "NEED AN ACCOUNT? REGISTER" : "HAVE AN ACCOUNT? SIGN IN"}
        </button>
      </form>
    </dialog>
  );
}
