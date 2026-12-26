import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { api } from "../lib/api";
import { useAuth } from "./AuthContext";

const HEARTBEAT_INTERVAL_MS = 10_000;

export interface PlayableTrack {
  id: string;
  title: string;
  artist: string;
  mixtapeTitle: string;
  streamUrl: string;
  durationMs: number;
}

interface PlayerContextValue {
  queue: PlayableTrack[];
  currentIndex: number;
  currentTrack: PlayableTrack | null;
  isPlaying: boolean;
  positionMs: number;
  durationMs: number;
  volume: number;
  playQueue: (tracks: PlayableTrack[], startIndex?: number) => void;
  togglePlay: () => void;
  nextTrack: () => void;
  prevTrack: () => void;
  seekToMs: (ms: number) => void;
  setVolume: (vol: number) => void;
}

const PlayerContext = createContext<PlayerContextValue | null>(null);

function newSessionId(): string {
  if (typeof crypto !== "undefined" && typeof crypto.randomUUID === "function") {
    return crypto.randomUUID();
  }
  return `${Date.now()}-${Math.random().toString(16).slice(2)}`;
}

export function PlayerProvider({ children }: { children: ReactNode }) {
  const { token } = useAuth();
  const audioRef = useRef<HTMLAudioElement | null>(null);
  const sessionIdRef = useRef<string>(newSessionId());
  const lastBeatAtRef = useRef<number>(0);

  const [queue, setQueue] = useState<PlayableTrack[]>([]);
  const [currentIndex, setCurrentIndex] = useState<number>(-1);
  const [isPlaying, setIsPlaying] = useState<boolean>(false);
  const [positionMs, setPositionMs] = useState<number>(0);
  const [durationMs, setDurationMs] = useState<number>(0);
  const [volume, setVolumeState] = useState<number>(0.85);

  const currentTrack =
    currentIndex >= 0 && currentIndex < queue.length ? queue[currentIndex] : null;

  const emitTelemetry = useCallback(
    (trackId: string, eventType: "start" | "heartbeat" | "end", posMs: number, deltaMs: number) => {
      api
        .sendPlaybackTelemetry(token, {
          session_id: sessionIdRef.current,
          track_id: trackId,
          event_type: eventType,
          position_ms: Math.max(0, Math.round(posMs)),
          played_delta_ms: Math.max(0, Math.round(deltaMs)),
        })
        .catch(() => {
          // Telemetry is best-effort and must never interrupt playback.
        });
    },
    [token]
  );

  const startAt = useCallback(
    (tracks: PlayableTrack[], index: number) => {
      const target = tracks[index];
      if (!target || !audioRef.current) return;

      sessionIdRef.current = newSessionId();
      lastBeatAtRef.current = Date.now();
      setCurrentIndex(index);
      setPositionMs(0);
      setDurationMs(target.durationMs);

      audioRef.current.src = target.streamUrl;
      audioRef.current.volume = volume;
      audioRef.current
        .play()
        .then(() => {
          setIsPlaying(true);
          emitTelemetry(target.id, "start", 0, 0);
        })
        .catch(() => {
          setIsPlaying(false);
        });
    },
    [emitTelemetry, volume]
  );

  const playQueue = useCallback(
    (tracks: PlayableTrack[], startIndex = 0) => {
      setQueue(tracks);
      startAt(tracks, startIndex);
    },
    [startAt]
  );

  const togglePlay = useCallback(() => {
    const audio = audioRef.current;
    if (!audio || !currentTrack) return;

    if (isPlaying) {
      audio.pause();
      setIsPlaying(false);
    } else {
      lastBeatAtRef.current = Date.now();
      audio
        .play()
        .then(() => setIsPlaying(true))
        .catch(() => setIsPlaying(false));
    }
  }, [currentTrack, isPlaying]);

  const nextTrack = useCallback(() => {
    if (currentIndex + 1 < queue.length) {
      startAt(queue, currentIndex + 1);
    }
  }, [currentIndex, queue, startAt]);

  const prevTrack = useCallback(() => {
    if (positionMs > 3000 && audioRef.current) {
      audioRef.current.currentTime = 0;
      setPositionMs(0);
      return;
    }
    if (currentIndex > 0) {
      startAt(queue, currentIndex - 1);
    }
  }, [currentIndex, positionMs, queue, startAt]);

  const seekToMs = useCallback((ms: number) => {
    if (!audioRef.current) return;
    const clamped = Math.max(0, ms);
    audioRef.current.currentTime = clamped / 1000;
    setPositionMs(clamped);
  }, []);

  const setVolume = useCallback((vol: number) => {
    const clamped = Math.min(1, Math.max(0, vol));
    setVolumeState(clamped);
    if (audioRef.current) {
      audioRef.current.volume = clamped;
    }
  }, []);

  // Periodic playback telemetry heartbeats while playing.
  useEffect(() => {
    if (!isPlaying || !currentTrack) return;

    const timer = window.setInterval(() => {
      const now = Date.now();
      const delta = now - lastBeatAtRef.current;
      lastBeatAtRef.current = now;
      const pos = (audioRef.current?.currentTime ?? 0) * 1000;
      emitTelemetry(currentTrack.id, "heartbeat", pos, delta);
    }, HEARTBEAT_INTERVAL_MS);

    return () => window.clearInterval(timer);
  }, [currentTrack, emitTelemetry, isPlaying]);

  // Global keyboard shortcuts (Space, Left/Right seek) outside form inputs.
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const tag = (e.target as HTMLElement | null)?.tagName;
      if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT") return;

      if (e.code === "Space" && currentTrack) {
        e.preventDefault();
        togglePlay();
      } else if (e.code === "ArrowRight" && currentTrack) {
        e.preventDefault();
        seekToMs(positionMs + 5000);
      } else if (e.code === "ArrowLeft" && currentTrack) {
        e.preventDefault();
        seekToMs(positionMs - 5000);
      }
    };

    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [currentTrack, positionMs, seekToMs, togglePlay]);

  return (
    <PlayerContext.Provider
      value={{
        queue,
        currentIndex,
        currentTrack,
        isPlaying,
        positionMs,
        durationMs,
        volume,
        playQueue,
        togglePlay,
        nextTrack,
        prevTrack,
        seekToMs,
        setVolume,
      }}
    >
      {children}
      <audio
        ref={audioRef}
        preload="metadata"
        onTimeUpdate={(e) => setPositionMs(e.currentTarget.currentTime * 1000)}
        onLoadedMetadata={(e) => {
          if (Number.isFinite(e.currentTarget.duration)) {
            setDurationMs(e.currentTarget.duration * 1000);
          }
        }}
        onEnded={() => {
          if (currentTrack) {
            const delta = Date.now() - lastBeatAtRef.current;
            emitTelemetry(currentTrack.id, "end", durationMs, delta);
          }
          setIsPlaying(false);
          nextTrack();
        }}
      />
    </PlayerContext.Provider>
  );
}

export function usePlayer(): PlayerContextValue {
  const ctx = useContext(PlayerContext);
  if (!ctx) throw new Error("usePlayer must be used inside PlayerProvider");
  return ctx;
}
