import React, { useCallback, useEffect, useRef, useState } from 'react';
import { ConnectScreen, RecentDevice } from './components/ConnectScreen';
import { MobileToolbar } from './components/MobileToolbar';
import { RemoteViewport, TouchMode } from './components/RemoteViewport';
import { ControlMessage, ScreenInfo } from './lib/protocol';
import { ConnectionStage, ConnectionStats, RemoteSessionClient } from './lib/webrtc';

const RECENT_STORAGE_KEY = 'remotedesk_recent_devices_v1';

function loadRecentDevices(): RecentDevice[] {
  try {
    const raw = localStorage.getItem(RECENT_STORAGE_KEY);
    if (!raw) return [];
    const parsed = JSON.parse(raw) as RecentDevice[];
    return Array.isArray(parsed) ? parsed.slice(0, 6) : [];
  } catch {
    return [];
  }
}

export const App: React.FC = () => {
  const clientRef = useRef<RemoteSessionClient | null>(null);
  const currentDeviceIdRef = useRef<string>('');

  const [stage, setStage] = useState<ConnectionStage>('idle');
  const [stageDetail, setStageDetail] = useState('');
  const [screenInfo, setScreenInfo] = useState<ScreenInfo | null>(null);
  const [videoStream, setVideoStream] = useState<MediaStream | null>(null);
  const [latestFrame, setLatestFrame] = useState<{ blob: Blob; width: number; height: number } | null>(null);
  const [hostClipboard, setHostClipboard] = useState('');
  const [stats, setStats] = useState<ConnectionStats>({
    rttMs: 0,
    fps: 0,
    width: 0,
    height: 0,
    videoMode: 'mjpeg',
    transport: 'WebRTC',
  });

  const [touchMode, setTouchMode] = useState<TouchMode>('trackpad');
  const [zoom, setZoom] = useState(1);
  const [isTextInputOpen, setIsTextInputOpen] = useState(false);
  const [recentDevices, setRecentDevices] = useState<RecentDevice[]>(loadRecentDevices);

  const saveRecentDevice = useCallback((id: string, hostname?: string) => {
    setRecentDevices((prev) => {
      const next = [
        { id, hostname, lastUsed: Date.now() },
        ...prev.filter((item) => item.id !== id),
      ].slice(0, 6);
      try {
        localStorage.setItem(RECENT_STORAGE_KEY, JSON.stringify(next));
      } catch {
        // ignore storage quota errors
      }
      return next;
    });
  }, []);

  const removeRecentDevice = useCallback((id: string) => {
    setRecentDevices((prev) => {
      const next = prev.filter((item) => item.id !== id);
      try {
        localStorage.setItem(RECENT_STORAGE_KEY, JSON.stringify(next));
      } catch {
        // ignore
      }
      return next;
    });
  }, []);

  useEffect(() => {
    const client = new RemoteSessionClient({
      onStageChange: (nextStage, detail) => {
        setStage(nextStage);
        setStageDetail(detail ?? '');
        if (nextStage === 'disconnected' || nextStage === 'error') {
          setVideoStream(null);
          setLatestFrame(null);
          setIsTextInputOpen(false);
          setZoom(1);
        }
      },
      onScreenInfo: (info) => {
        setScreenInfo(info);
        if (currentDeviceIdRef.current) {
          saveRecentDevice(currentDeviceIdRef.current, info.hostname);
        }
      },
      onVideoStream: (stream) => {
        setVideoStream(stream);
      },
      onMJPEGFrame: (blob, width, height) => {
        setLatestFrame({ blob, width, height });
      },
      onClipboardFromHost: (text) => {
        setHostClipboard(text);
      },
      onStats: (s) => {
        setStats(s);
      },
    });

    clientRef.current = client;
    return () => {
      client.disconnect();
    };
  }, [saveRecentDevice]);

  const handleConnect = useCallback((serverUrl: string, deviceId: string, password: string) => {
    currentDeviceIdRef.current = deviceId;
    setVideoStream(null);
    setLatestFrame(null);
    setZoom(1);
    clientRef.current?.connect(serverUrl, deviceId, password);
  }, []);

  const handleDisconnect = useCallback(() => {
    clientRef.current?.disconnect();
    setStage('idle');
    setStageDetail('');
    setVideoStream(null);
    setLatestFrame(null);
    setScreenInfo(null);
    setIsTextInputOpen(false);
    setZoom(1);
  }, []);

  const sendControl = useCallback((msg: ControlMessage) => {
    clientRef.current?.sendControl(msg);
  }, []);

  if (stage === 'connected') {
    return (
      <div className="relative w-screen h-[100dvh] bg-black overflow-hidden">
        <RemoteViewport
          videoStream={videoStream}
          latestFrame={latestFrame}
          videoMode={screenInfo?.videoMode ?? stats.videoMode}
          touchMode={touchMode}
          zoom={zoom}
          onZoomChange={setZoom}
          sendControl={sendControl}
          isTextInputOpen={isTextInputOpen}
        />
        <MobileToolbar
          stats={stats}
          screenInfo={screenInfo}
          touchMode={touchMode}
          onTouchModeChange={setTouchMode}
          zoom={zoom}
          onResetZoom={() => setZoom(1)}
          sendControl={sendControl}
          onDisconnect={handleDisconnect}
          hostClipboard={hostClipboard}
          isTextInputOpen={isTextInputOpen}
          onToggleTextInput={setIsTextInputOpen}
        />
      </div>
    );
  }

  return (
    <ConnectScreen
      stage={stage}
      stageDetail={stageDetail}
      onConnect={handleConnect}
      recentDevices={recentDevices}
      onRemoveRecent={removeRecentDevice}
    />
  );
};

export default App;
