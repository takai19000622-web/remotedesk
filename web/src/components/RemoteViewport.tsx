import React, { useCallback, useEffect, useRef, useState } from 'react';
import { ControlMessage } from '../lib/protocol';

export type TouchMode = 'trackpad' | 'direct';

interface RemoteViewportProps {
  videoStream: MediaStream | null;
  latestFrame: { blob: Blob; width: number; height: number } | null;
  videoMode: string;
  touchMode: TouchMode;
  zoom: number;
  onZoomChange: (zoom: number) => void;
  sendControl: (msg: ControlMessage) => void;
  isTextInputOpen: boolean;
}

interface TouchPoint {
  id: number;
  x: number;
  y: number;
}

function clamp(v: number, min: number, max: number): number {
  return Math.max(min, Math.min(max, v));
}

export const RemoteViewport: React.FC<RemoteViewportProps> = ({
  videoStream,
  latestFrame,
  videoMode,
  touchMode,
  zoom,
  onZoomChange,
  sendControl,
  isTextInputOpen,
}) => {
  const containerRef = useRef<HTMLDivElement>(null);
  const videoRef = useRef<HTMLVideoElement>(null);
  const canvasRef = useRef<HTMLCanvasElement>(null);

  const [pan, setPan] = useState({ x: 0, y: 0 });
  const [virtualCursor, setVirtualCursor] = useState({ x: 0.5, y: 0.5, visible: false });
  const virtualCursorRef = useRef({ x: 0.5, y: 0.5 });
  const pressedKeysRef = useRef<Set<string>>(new Set());

  // Touch gesture tracking
  const touchesRef = useRef<Map<number, TouchPoint>>(new Map());
  const gestureRef = useRef<{
    startTime: number;
    moved: boolean;
    fingerCount: number;
    lastX: number;
    lastY: number;
    pinchStartDist: number;
    pinchStartZoom: number;
    lastTapTime: number;
    draggingLeft: boolean;
  }>({
    startTime: 0,
    moved: false,
    fingerCount: 0,
    lastX: 0,
    lastY: 0,
    pinchStartDist: 0,
    pinchStartZoom: 1,
    lastTapTime: 0,
    draggingLeft: false,
  });

  // Reset pan when zoom resets to 1
  useEffect(() => {
    if (zoom <= 1) {
      setPan({ x: 0, y: 0 });
    }
  }, [zoom]);

  // Attach H.264 MediaStream to <video>
  useEffect(() => {
    if (videoRef.current && videoStream) {
      videoRef.current.srcObject = videoStream;
      void videoRef.current.play().catch(() => {});
    }
  }, [videoStream]);

  // Render MJPEG frame onto <canvas>
  useEffect(() => {
    if (!latestFrame || !canvasRef.current) return;
    let canceled = false;
    const canvas = canvasRef.current;

    createImageBitmap(latestFrame.blob)
      .then((bitmap) => {
        if (canceled) {
          bitmap.close();
          return;
        }
        if (canvas.width !== bitmap.width || canvas.height !== bitmap.height) {
          canvas.width = bitmap.width;
          canvas.height = bitmap.height;
        }
        const ctx = canvas.getContext('2d');
        if (ctx) {
          ctx.drawImage(bitmap, 0, 0);
        }
        bitmap.close();
      })
      .catch(() => {});

    return () => {
      canceled = true;
    };
  }, [latestFrame]);

  // Map viewport client coordinates to normalized [0, 1] inside the actual rendered surface
  const getNormalizedCoords = useCallback((clientX: number, clientY: number) => {
    const mediaEl = videoMode === 'h264' && videoStream ? videoRef.current : canvasRef.current;
    if (!mediaEl) return { x: 0.5, y: 0.5 };
    const rect = mediaEl.getBoundingClientRect();
    if (rect.width <= 0 || rect.height <= 0) return { x: 0.5, y: 0.5 };
    const x = clamp((clientX - rect.left) / rect.width, 0, 1);
    const y = clamp((clientY - rect.top) / rect.height, 0, 1);
    return { x, y };
  }, [videoMode, videoStream]);

  // Desktop Mouse Handlers
  const handleMouseMove = (e: React.MouseEvent) => {
    const { x, y } = getNormalizedCoords(e.clientX, e.clientY);
    virtualCursorRef.current = { x, y };
    sendControl({ type: 'mouse_move', x, y });
  };

  const mapButton = (btn: number): 'left' | 'middle' | 'right' | 'back' | 'forward' => {
    if (btn === 2) return 'right';
    if (btn === 1) return 'middle';
    if (btn === 3) return 'back';
    if (btn === 4) return 'forward';
    return 'left';
  };

  const handleMouseDown = (e: React.MouseEvent) => {
    e.preventDefault();
    containerRef.current?.focus();
    const { x, y } = getNormalizedCoords(e.clientX, e.clientY);
    virtualCursorRef.current = { x, y };
    sendControl({ type: 'mouse_button', x, y, button: mapButton(e.button), down: true });
  };

  const handleMouseUp = (e: React.MouseEvent) => {
    e.preventDefault();
    const { x, y } = getNormalizedCoords(e.clientX, e.clientY);
    sendControl({ type: 'mouse_button', x, y, button: mapButton(e.button), down: false });
  };

  const handleWheel = (e: React.WheelEvent) => {
    e.preventDefault();
    sendControl({
      type: 'mouse_wheel',
      deltaX: Math.round(e.deltaX),
      deltaY: Math.round(e.deltaY),
    });
  };

  // Global Keyboard Capture (paused when mobile Unicode text input drawer is focused)
  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      if (isTextInputOpen) return;
      const target = e.target as HTMLElement | null;
      if (target && (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA')) {
        return;
      }
      e.preventDefault();
      pressedKeysRef.current.add(e.code);
      sendControl({
        type: 'key_event',
        code: e.code,
        key: e.key,
        down: true,
        repeat: e.repeat,
        shift: e.shiftKey,
        ctrl: e.ctrlKey,
        alt: e.altKey,
        meta: e.metaKey,
      });
    };

    const handleKeyUp = (e: KeyboardEvent) => {
      if (isTextInputOpen) return;
      const target = e.target as HTMLElement | null;
      if (target && (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA')) {
        return;
      }
      e.preventDefault();
      pressedKeysRef.current.delete(e.code);
      sendControl({
        type: 'key_event',
        code: e.code,
        key: e.key,
        down: false,
        shift: e.shiftKey,
        ctrl: e.ctrlKey,
        alt: e.altKey,
        meta: e.metaKey,
      });
    };

    const releaseAllKeys = () => {
      pressedKeysRef.current.forEach((code) => {
        sendControl({ type: 'key_event', code, down: false });
      });
      pressedKeysRef.current.clear();
    };

    window.addEventListener('keydown', handleKeyDown);
    window.addEventListener('keyup', handleKeyUp);
    window.addEventListener('blur', releaseAllKeys);
    return () => {
      window.removeEventListener('keydown', handleKeyDown);
      window.removeEventListener('keyup', handleKeyUp);
      window.removeEventListener('blur', releaseAllKeys);
      releaseAllKeys();
    };
  }, [isTextInputOpen, sendControl]);

  // Mobile Touch Gesture Handlers (Trackpad, Direct Touch, Pinch-to-Zoom, 2-Finger Right-Click & Scroll)
  const handleTouchStart = (e: React.TouchEvent) => {
    if (e.touches.length > 0) {
      setVirtualCursor((prev) => ({ ...prev, visible: touchMode === 'trackpad' }));
    }
    touchesRef.current.clear();
    for (let i = 0; i < e.touches.length; i++) {
      const t = e.touches[i];
      touchesRef.current.set(t.identifier, { id: t.identifier, x: t.clientX, y: t.clientY });
    }

    const g = gestureRef.current;
    g.startTime = performance.now();
    g.moved = false;
    g.fingerCount = e.touches.length;

    if (e.touches.length === 1) {
      const t = e.touches[0];
      g.lastX = t.clientX;
      g.lastY = t.clientY;

      // Double-tap-and-hold starts left-button drag in trackpad mode
      if (touchMode === 'trackpad' && g.startTime - g.lastTapTime < 280) {
        g.draggingLeft = true;
        sendControl({
          type: 'mouse_button',
          x: virtualCursorRef.current.x,
          y: virtualCursorRef.current.y,
          button: 'left',
          down: true,
        });
      }
    } else if (e.touches.length === 2) {
      const t0 = e.touches[0];
      const t1 = e.touches[1];
      g.lastX = (t0.clientX + t1.clientX) / 2;
      g.lastY = (t0.clientY + t1.clientY) / 2;
      g.pinchStartDist = Math.hypot(t1.clientX - t0.clientX, t1.clientY - t0.clientY);
      g.pinchStartZoom = zoom;
    }
  };

  const handleTouchMove = (e: React.TouchEvent) => {
    const g = gestureRef.current;
    const container = containerRef.current;
    const rect = container?.getBoundingClientRect();
    if (!rect) return;

    if (e.touches.length === 1) {
      const t = e.touches[0];
      const dx = t.clientX - g.lastX;
      const dy = t.clientY - g.lastY;
      if (Math.hypot(dx, dy) > 3) {
        g.moved = true;
      }
      g.lastX = t.clientX;
      g.lastY = t.clientY;

      if (touchMode === 'trackpad') {
        // Sensitivity scaled nicely for mobile screens
        const speed = 1.35 / Math.max(zoom, 1);
        const nx = clamp(virtualCursorRef.current.x + (dx / rect.width) * speed, 0, 1);
        const ny = clamp(virtualCursorRef.current.y + (dy / rect.height) * speed, 0, 1);
        virtualCursorRef.current = { x: nx, y: ny };
        setVirtualCursor({ x: nx, y: ny, visible: true });
        sendControl({ type: 'mouse_move', x: nx, y: ny });
      } else {
        // Direct mode: pan if zoomed, otherwise move cursor to finger
        if (zoom > 1.05) {
          setPan((p) => ({ x: p.x + dx, y: p.y + dy }));
        } else {
          const { x, y } = getNormalizedCoords(t.clientX, t.clientY);
          virtualCursorRef.current = { x, y };
          sendControl({ type: 'mouse_move', x, y });
        }
      }
    } else if (e.touches.length === 2) {
      const t0 = e.touches[0];
      const t1 = e.touches[1];
      const cx = (t0.clientX + t1.clientX) / 2;
      const cy = (t0.clientY + t1.clientY) / 2;
      const dist = Math.hypot(t1.clientX - t0.clientX, t1.clientY - t0.clientY);
      const dx = cx - g.lastX;
      const dy = cy - g.lastY;

      if (Math.hypot(dx, dy) > 4 || Math.abs(dist - g.pinchStartDist) > 12) {
        g.moved = true;
      }

      // Pinch zoom if finger spread changes noticeably; otherwise 2-finger scroll
      if (g.pinchStartDist > 10 && Math.abs(dist - g.pinchStartDist) > 18) {
        const nextZoom = clamp(g.pinchStartZoom * (dist / g.pinchStartDist), 1, 3.5);
        onZoomChange(Number(nextZoom.toFixed(2)));
        if (nextZoom > 1) {
          setPan((p) => ({ x: p.x + dx, y: p.y + dy }));
        }
      } else if (Math.abs(dy) > 2) {
        sendControl({ type: 'mouse_wheel', deltaX: 0, deltaY: Math.round(-dy * 2.5) });
      }

      g.lastX = cx;
      g.lastY = cy;
    }
  };

  const handleTouchEnd = (e: React.TouchEvent) => {
    const g = gestureRef.current;
    if (g.draggingLeft && e.touches.length === 0) {
      g.draggingLeft = false;
      sendControl({
        type: 'mouse_button',
        x: virtualCursorRef.current.x,
        y: virtualCursorRef.current.y,
        button: 'left',
        down: false,
      });
      return;
    }

    const elapsed = performance.now() - g.startTime;
    if (!g.moved && elapsed < 260 && e.touches.length === 0) {
      if (g.fingerCount === 2) {
        // Two-finger tap = right click
        const { x, y } = virtualCursorRef.current;
        sendControl({ type: 'mouse_button', x, y, button: 'right', down: true });
        sendControl({ type: 'mouse_button', x, y, button: 'right', down: false });
      } else if (g.fingerCount === 1) {
        g.lastTapTime = performance.now();
        let x = virtualCursorRef.current.x;
        let y = virtualCursorRef.current.y;
        if (touchMode === 'direct' && e.changedTouches.length > 0) {
          const t = e.changedTouches[0];
          const pos = getNormalizedCoords(t.clientX, t.clientY);
          x = pos.x;
          y = pos.y;
          virtualCursorRef.current = { x, y };
        }
        sendControl({ type: 'mouse_button', x, y, button: 'left', down: true });
        sendControl({ type: 'mouse_button', x, y, button: 'left', down: false });
      }
    }
  };

  const useH264 = videoMode === 'h264' && Boolean(videoStream);

  return (
    <div
      ref={containerRef}
      tabIndex={0}
      onContextMenu={(e) => e.preventDefault()}
      onMouseMove={handleMouseMove}
      onMouseDown={handleMouseDown}
      onMouseUp={handleMouseUp}
      onWheel={handleWheel}
      onTouchStart={handleTouchStart}
      onTouchMove={handleTouchMove}
      onTouchEnd={handleTouchEnd}
      className="remote-surface relative w-full h-full bg-black flex items-center justify-center overflow-hidden outline-none cursor-crosshair"
    >
      <div
        className="relative flex items-center justify-center max-w-full max-h-full transition-transform duration-75 ease-out"
        style={{
          transform: `translate3d(${pan.x}px, ${pan.y}px, 0) scale(${zoom})`,
        }}
      >
        {useH264 ? (
          <video
            ref={videoRef}
            autoPlay
            playsInline
            muted
            className="max-w-[100vw] max-h-[100dvh] object-contain pointer-events-none select-none"
          />
        ) : (
          <canvas
            ref={canvasRef}
            data-testid="remote-canvas"
            className="max-w-[100vw] max-h-[100dvh] object-contain pointer-events-none select-none"
          />
        )}

        {/* Mobile Trackpad Virtual Cursor Overlay */}
        {virtualCursor.visible && touchMode === 'trackpad' && (
          <div
            className="pointer-events-none absolute w-4 h-4 -ml-2 -mt-2 rounded-full border-2 border-sky-400 bg-sky-400/30 shadow-[0_0_12px_rgba(56,189,248,0.85)]"
            style={{
              left: `${virtualCursor.x * 100}%`,
              top: `${virtualCursor.y * 100}%`,
            }}
          />
        )}
      </div>

      {/* Waiting for first frame overlay */}
      {!useH264 && !latestFrame && (
        <div className="absolute inset-0 flex items-center justify-center pointer-events-none">
          <div className="px-4 py-2.5 rounded-xl bg-slate-900/90 border border-slate-700 text-slate-300 text-sm">
            正在接收遠端畫面串流...
          </div>
        </div>
      )}
    </div>
  );
};
