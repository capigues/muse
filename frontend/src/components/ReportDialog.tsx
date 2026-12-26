import { useEffect, useId, useRef, useState, type FormEvent } from "react";
import { api, ApiError } from "../lib/api";

interface ReportDialogProps {
  open: boolean;
  token: string | null;
  targetType: "mixtape" | "track" | "user";
  targetId: string;
  targetLabel: string;
  onClose: () => void;
  onSubmitted: () => void;
}

const PRESET_REASONS = [
  "DMCA / copyright infringement",
  "Harassment or abusive content",
  "Spam or misleading metadata",
];

export function ReportDialog({
  open,
  token,
  targetType,
  targetId,
  targetLabel,
  onClose,
  onSubmitted,
}: ReportDialogProps) {
  const dialogRef = useRef<HTMLDialogElement | null>(null);
  const titleId = useId();

  const [reason, setReason] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;

    if (open && !dialog.open) {
      setError(null);
      dialog.showModal();
    } else if (!open && dialog.open) {
      dialog.close();
    }
  }, [open]);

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
    if (!token) return;
    const trimmed = reason.trim();
    if (trimmed.length < 5) {
      setError("Please provide at least 5 characters explaining the issue.");
      return;
    }

    setError(null);
    setSubmitting(true);
    try {
      await api.submitReport(token, targetType, targetId, trimmed);
      setReason("");
      onSubmitted();
      onClose();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Failed to submit report");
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
          marginBottom: "14px",
        }}
      >
        <h1 id={titleId} style={{ fontSize: "16px", fontWeight: 700, letterSpacing: "-0.02em" }}>
          REPORT {targetType.toUpperCase()}
        </h1>
        <button
          type="button"
          className="btn mono"
          onClick={onClose}
          aria-label="Close report dialog"
          style={{ padding: "4px 8px" }}
        >
          ✕
        </button>
      </div>

      <p
        className="mono"
        style={{ fontSize: "12px", color: "var(--text-muted)", marginBottom: "12px" }}
      >
        TARGET // {targetLabel}
      </p>

      <div style={{ display: "flex", flexWrap: "wrap", gap: "6px", marginBottom: "12px" }}>
        {PRESET_REASONS.map((preset) => (
          <button
            key={preset}
            type="button"
            className="btn mono"
            style={{ fontSize: "12px", padding: "4px 8px" }}
            onClick={() => setReason(preset)}
          >
            {preset}
          </button>
        ))}
      </div>

      <form
        onSubmit={(e) => {
          void handleSubmit(e);
        }}
        style={{ display: "grid", gap: "12px" }}
      >
        <label style={{ display: "grid", gap: "4px" }}>
          <span className="mono" style={{ fontSize: "12px", color: "var(--text-secondary)" }}>
            REASON
          </span>
          <textarea
            className="field"
            rows={3}
            required
            minLength={5}
            autoFocus
            placeholder="Describe the copyright or policy issue..."
            value={reason}
            onChange={(e) => setReason(e.target.value)}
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

        <div style={{ display: "flex", justifyContent: "flex-end", gap: "8px" }}>
          <button type="button" className="btn mono" onClick={onClose}>
            CANCEL
          </button>
          <button type="submit" className="btn btn-primary mono" disabled={submitting}>
            {submitting ? "SUBMITTING..." : "SUBMIT REPORT"}
          </button>
        </div>
      </form>
    </dialog>
  );
}
