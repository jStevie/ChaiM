import { useEffect, useReducer, useRef, useState } from "react";
import { Room, RoomEvent, type Track } from "livekit-client";
import { Mic, MicOff, MonitorUp, PhoneOff, Video, VideoOff } from "lucide-react";
import { api, errorMessage, type Flags } from "../lib/chat";

function Stream({ track, label, local }: { track: Track; label: string; local: boolean }) {
  const video = useRef<HTMLVideoElement>(null);
  const audio = useRef<HTMLAudioElement>(null);
  useEffect(() => {
    const element = video.current ?? audio.current;
    if (!element) return;
    track.attach(element);
    return () => { track.detach(element); };
  }, [track]);
  return track.kind === "video" ? <video ref={video} aria-label={label} autoPlay playsInline muted={local} />
    : <audio ref={audio} aria-label={label} autoPlay />;
}

export default function CallPanel({ channel, flags, leave }: { channel: number; flags: Flags; leave: () => void }) {
  const [room, setRoom] = useState<Room>();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [, redraw] = useReducer(n => n + 1, 0);

  useEffect(() => {
    const session = new Room();
    let closed = false;
    async function connect() {
      try {
        const { token, port } = await api<{ token: string; port: number }>(`channels/${channel}/call`, {});
        if (closed) return;
        session.on(RoomEvent.ParticipantConnected, redraw)
          .on(RoomEvent.ParticipantDisconnected, redraw)
          .on(RoomEvent.TrackSubscribed, redraw).on(RoomEvent.TrackUnsubscribed, redraw)
          .on(RoomEvent.TrackMuted, redraw).on(RoomEvent.TrackUnmuted, redraw)
          .on(RoomEvent.LocalTrackPublished, redraw).on(RoomEvent.LocalTrackUnpublished, redraw)
          .on(RoomEvent.AudioPlaybackStatusChanged, redraw)
          .on(RoomEvent.Disconnected, () => {
            if (!closed) {
              setRoom(undefined);
              setError("Call disconnected. Leave and join again.");
            }
          });
        const scheme = location.protocol === "https:" ? "wss" : "ws";
        await session.connect(`${scheme}://${location.hostname}:${port}/api/media/${channel}`, token);
        if (closed) { await session.disconnect(); return; }
        setRoom(session);
      } catch (cause) {
        if (!closed) setError(`Could not join the call. ${errorMessage(cause)}`);
      }
    }
    void connect();
    return () => {
      closed = true;
      session.removeAllListeners();
      void session.disconnect();
    };
  }, [channel]);

  useEffect(() => {
    if (!room) return;
    const participant = room.localParticipant;
    if (!flags.camera && participant.isCameraEnabled) {
      void participant.setCameraEnabled(false).catch(cause => setError(errorMessage(cause)));
    }
    if (!flags.screen && participant.isScreenShareEnabled) {
      void participant.setScreenShareEnabled(false).catch(cause => setError(errorMessage(cause)));
    }
  }, [flags.camera, flags.screen, room]);

  async function toggle(change: () => Promise<unknown>) {
    setBusy(true);
    setError("");
    try {
      await change();
    } catch (cause) {
      setError(errorMessage(cause));
    } finally {
      setBusy(false);
    }
  }
  const me = room?.localParticipant;
  const participants = me && room ? [me, ...room.remoteParticipants.values()] : [];
  return <section className="call" aria-label="Channel call">
    <div className="row">
      <strong>{room ? `${participants.length} in call` : !error && "Connecting..."}</strong>
      <div>
        {me && <>
          <button disabled={busy} aria-label="Microphone" aria-pressed={me.isMicrophoneEnabled}
            onClick={() => toggle(() => me.setMicrophoneEnabled(!me.isMicrophoneEnabled))}>
            {me.isMicrophoneEnabled ? <Mic /> : <MicOff />}</button>
          {flags.camera && <button disabled={busy} aria-label="Camera" aria-pressed={me.isCameraEnabled}
            onClick={() => toggle(() => me.setCameraEnabled(!me.isCameraEnabled))}>
            {me.isCameraEnabled ? <Video /> : <VideoOff />}</button>}
          {flags.screen && <button disabled={busy} aria-label="Share screen" aria-pressed={me.isScreenShareEnabled}
            onClick={() => toggle(() => me.setScreenShareEnabled(!me.isScreenShareEnabled))}><MonitorUp /></button>}
        </>}
        <button className="leave" aria-label="Leave call" onClick={leave}><PhoneOff /></button>
      </div>
    </div>
    {room && !room.canPlaybackAudio && <button onClick={() => toggle(() => room.startAudio())}>Enable sound</button>}
    {error && <p role="alert" className="error">{error}</p>}
    {room && <small>{participants.map(p => p.name).join(", ")} &middot; Switching chats leaves the call.</small>}
    <div className="streams">{participants.flatMap(person => [...person.trackPublications.values()].map(pub => {
      if (!pub.track || pub.isMuted || (person === me && pub.kind === "audio")) return null;
      return <Stream key={pub.trackSid} track={pub.track} local={person === me} label={`${person.name} ${pub.source}`} />;
    }))}</div>
  </section>;
}
