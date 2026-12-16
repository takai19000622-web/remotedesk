import React, { useState } from 'react';
import {
  Keyboard,
  MousePointer2,
  Touchpad,
  SlidersHorizontal,
  ClipboardCopy,
  Maximize,
  Minimize,
  Power,
  ChevronUp,
  ChevronDown,
  Send,
  Monitor,
  ZoomIn,
  Wifi,
  X,
} from 'lucide-react';
import { ControlMessage, ScreenInfo } from '../lib/protocol';
import { ConnectionStats } from '../lib/webrtc';
import { TouchMode } from './RemoteViewport';

interface MobileToolbarProps {
  stats: ConnectionStats;
  screenInfo: ScreenInfo | null;
  touchMode: TouchMode;
  onTouchModeChange: (mode: TouchMode) => void;
  zoom: number;
  onResetZoom: () => void;
  sendControl: (msg: ControlMessage) => void;
  onDisconnect: () => void;
  hostClipboard: string;
  isTextInputOpen: boolean;
  onToggleTextInput: (open: boolean) => void;
}

const MODIFIERS = [
  { label: 'Ctrl', code: 'ControlLeft' },
  { label: 'Alt', code: 'AltLeft' },
  { label: 'Win', code: 'MetaLeft' },
  { label: 'Shift', code: 'ShiftLeft' },
];

const QUICK_KEYS = [
  { label: 'Esc', code: 'Escape' },
  { label: 'Tab', code: 'Tab' },
  { label: 'Del', code: 'Delete' },
  { label: 'Enter', code: 'Enter' },
  { label: '↑', code: 'ArrowUp' },
  { label: '↓', code: 'ArrowDown' },
  { label: '←', code: 'ArrowLeft' },
  { label: '→', code: 'ArrowRight' },
];

const SHORTCUTS = [
  { label: 'Alt+Tab', name: 'alt_tab' },
  { label: 'Win+D', name: 'win_d' },
  { label: '工作管理員', name: 'task_manager' },
  { label: '複製', name: 'ctrl_c' },
  { label: '貼上', name: 'ctrl_v' },
];

export const MobileToolbar: React.FC<MobileToolbarProps> = ({
  stats,
  screenInfo,
  touchMode,
  onTouchModeChange,
  zoom,
  onResetZoom,
  sendControl,
  onDisconnect,
  hostClipboard,
  isTextInputOpen,
  onToggleTextInput,
}) => {
  const [collapsed, setCollapsed] = useState(false);
  const [showKeyBar, setShowKeyBar] = useState(false);
  const [showQuality, setShowQuality] = useState(false);
  const [showClipboard, setShowClipboard] = useState(false);
  const [isFullscreen, setIsFullscreen] = useState(false);
  const [lockedMods, setLockedMods] = useState<Record<string, boolean>>({});
  const [textDraft, setTextDraft] = useState('');
  const [clipDraft, setClipDraft] = useState('');

  const toggleModifier = (code: string) => {
    const next = !lockedMods[code];
    setLockedMods((prev) => ({ ...prev, [code]: next }));
    sendControl({ type: 'key_event', code, down: next });
  };

  const tapKey = (code: string) => {
    sendControl({ type: 'key_event', code, down: true });
    sendControl({ type: 'key_event', code, down: false });
  };

  const sendTextDraft = (e: React.FormEvent) => {
    e.preventDefault();
    if (!textDraft) return;
    sendControl({ type: 'text_input', text: textDraft });
    setTextDraft('');
  };

  const toggleFullscreen = async () => {
    try {
      if (!document.fullscreenElement) {
        await document.documentElement.requestFullscreen();
        setIsFullscreen(true);
      } else {
        await document.exitFullscreen();
        setIsFullscreen(false);
      }
    } catch {
      // iOS Safari does not support Fullscreen API on non-video elements
    }
  };

  const applyPreset = (preset: 'smooth' | 'standard' | 'sharp') => {
    if (preset === 'smooth') {
      sendControl({ type: 'stream_config', maxWidth: 960, fps: 20, quality: 55, bitrateKbps: 1400 });
    } else if (preset === 'standard') {
      sendControl({ type: 'stream_config', maxWidth: 1280, fps: 24, quality: 70, bitrateKbps: 2800 });
    } else {
      sendControl({ type: 'stream_config', maxWidth: 1920, fps: 30, quality: 85, bitrateKbps: 5500 });
    }
    setShowQuality(false);
  };

  return (
    <>
      {/* Top Floating Control Pill */}
      <div className="fixed top-2 left-1/2 -translate-x-1/2 z-40 max-w-[96vw]">
        {collapsed ? (
          <button
            type="button"
            onClick={() => setCollapsed(false)}
            className="flex items-center gap-2 px-3 py-1.5 rounded-full bg-slate-900/85 backdrop-blur-md border border-slate-700/80 text-xs text-slate-200 shadow-xl"
          >
            <span className="w-2 h-2 rounded-full bg-emerald-400 animate-pulse" />
            <span>{stats.rttMs}ms · {stats.fps}fps</span>
            <ChevronDown className="w-3.5 h-3.5" />
          </button>
        ) : (
          <div className="flex items-center gap-1 sm:gap-1.5 px-2.5 py-1.5 rounded-2xl bg-slate-900/90 backdrop-blur-xl border border-slate-700/80 shadow-2xl overflow-x-auto">
            {/* Live Stats Pill */}
            <div className="hidden sm:flex items-center gap-1.5 px-2.5 py-1 rounded-xl bg-slate-950/80 border border-slate-800 text-[11px] font-mono text-slate-300 shrink-0">
              <Wifi className="w-3 h-3 text-emerald-400" />
              <span>{stats.transport}</span>
              <span className="text-slate-600">|</span>
              <span>{stats.rttMs}ms</span>
              <span className="text-slate-600">|</span>
              <span>{stats.fps}fps</span>
              <span className="text-slate-600">|</span>
              <span className="uppercase text-sky-400">{stats.videoMode}</span>
            </div>

            {/* Touchpad vs Direct Touch */}
            <button
              type="button"
              onClick={() => onTouchModeChange(touchMode === 'trackpad' ? 'direct' : 'trackpad')}
              title={touchMode === 'trackpad' ? '目前：虛擬觸控板（點擊切換直接觸控）' : '目前：直接觸控（點擊切換虛擬觸控板）'}
              className={`flex items-center gap-1 px-2.5 py-1.5 rounded-xl text-xs font-medium shrink-0 transition ${
                touchMode === 'trackpad'
                  ? 'bg-sky-500/20 text-sky-300 border border-sky-500/40'
                  : 'bg-slate-800 text-slate-300 hover:bg-slate-700'
              }`}
            >
              {touchMode === 'trackpad' ? (
                <>
                  <Touchpad className="w-3.5 h-3.5" />
                  <span className="hidden xs:inline">觸控板</span>
                </>
              ) : (
                <>
                  <MousePointer2 className="w-3.5 h-3.5" />
                  <span className="hidden xs:inline">直接點</span>
                </>
              )}
            </button>

            {/* Unicode Text / Soft Keyboard Drawer */}
            <button
              type="button"
              onClick={() => onToggleTextInput(!isTextInputOpen)}
              title="輸入中文 / 軟鍵盤文字"
              className={`flex items-center gap-1 px-2.5 py-1.5 rounded-xl text-xs font-medium shrink-0 transition ${
                isTextInputOpen
                  ? 'bg-sky-500 text-white'
                  : 'bg-slate-800 text-slate-200 hover:bg-slate-700'
              }`}
            >
              <Keyboard className="w-3.5 h-3.5" />
              <span>文字</span>
            </button>

            {/* Modifier / Function Key Bar */}
            <button
              type="button"
              onClick={() => setShowKeyBar((v) => !v)}
              title="顯示快捷功能鍵列"
              className={`px-2.5 py-1.5 rounded-xl text-xs font-medium shrink-0 transition ${
                showKeyBar
                  ? 'bg-indigo-500 text-white'
                  : 'bg-slate-800 text-slate-200 hover:bg-slate-700'
              }`}
            >
              功能鍵
            </button>

            {/* Quality & Monitor Selector */}
            <button
              type="button"
              onClick={() => {
                setShowQuality((v) => !v);
                setShowClipboard(false);
              }}
              title="畫質與螢幕切換"
              className="p-2 rounded-xl bg-slate-800 text-slate-200 hover:bg-slate-700 shrink-0"
            >
              <SlidersHorizontal className="w-3.5 h-3.5" />
            </button>

            {/* Clipboard Sync */}
            <button
              type="button"
              onClick={() => {
                setShowClipboard((v) => !v);
                setShowQuality(false);
                sendControl({ type: 'clipboard_sync' });
              }}
              title="剪貼簿同步"
              className="p-2 rounded-xl bg-slate-800 text-slate-200 hover:bg-slate-700 shrink-0"
            >
              <ClipboardCopy className="w-3.5 h-3.5" />
            </button>

            {/* Zoom Reset */}
            {zoom > 1.02 && (
              <button
                type="button"
                onClick={onResetZoom}
                title="重設縮放"
                className="flex items-center gap-1 px-2 py-1.5 rounded-xl bg-amber-500/20 text-amber-300 border border-amber-500/40 text-xs font-mono shrink-0"
              >
                <ZoomIn className="w-3.5 h-3.5" />
                {zoom.toFixed(1)}x
              </button>
            )}

            {/* Fullscreen */}
            <button
              type="button"
              onClick={toggleFullscreen}
              title="全螢幕"
              className="hidden sm:block p-2 rounded-xl bg-slate-800 text-slate-200 hover:bg-slate-700 shrink-0"
            >
              {isFullscreen ? <Minimize className="w-3.5 h-3.5" /> : <Maximize className="w-3.5 h-3.5" />}
            </button>

            {/* Collapse */}
            <button
              type="button"
              onClick={() => setCollapsed(true)}
              title="收合工具列"
              className="p-2 rounded-xl bg-slate-800 text-slate-400 hover:text-white shrink-0"
            >
              <ChevronUp className="w-3.5 h-3.5" />
            </button>

            {/* Disconnect */}
            <button
              type="button"
              onClick={onDisconnect}
              title="中斷遠端連線"
              className="p-2 rounded-xl bg-red-600/90 hover:bg-red-500 text-white shrink-0"
            >
              <Power className="w-3.5 h-3.5" />
            </button>
          </div>
        )}
      </div>

      {/* Quality & Monitor Popover */}
      {showQuality && (
        <div className="fixed top-16 left-1/2 -translate-x-1/2 z-50 w-72 bg-slate-900/95 backdrop-blur-xl border border-slate-700 rounded-2xl p-4 shadow-2xl space-y-3">
          <div className="flex items-center justify-between text-xs font-semibold text-slate-300">
            <span>畫質與顯示器</span>
            <button type="button" onClick={() => setShowQuality(false)}>
              <X className="w-4 h-4 text-slate-400" />
            </button>
          </div>
          <div className="grid grid-cols-3 gap-2">
            <button
              type="button"
              onClick={() => applyPreset('smooth')}
              className="py-2 px-2 rounded-xl bg-slate-800 hover:bg-sky-600/30 border border-slate-700 text-xs text-slate-200"
            >
              流暢 720p
            </button>
            <button
              type="button"
              onClick={() => applyPreset('standard')}
              className="py-2 px-2 rounded-xl bg-slate-800 hover:bg-sky-600/30 border border-slate-700 text-xs text-slate-200"
            >
              標準 1080p
            </button>
            <button
              type="button"
              onClick={() => applyPreset('sharp')}
              className="py-2 px-2 rounded-xl bg-slate-800 hover:bg-sky-600/30 border border-slate-700 text-xs text-slate-200"
            >
              高畫質
            </button>
          </div>

          {screenInfo && screenInfo.monitors.length > 1 && (
            <div className="space-y-1.5 pt-2 border-t border-slate-800">
              <div className="text-[11px] text-slate-400 flex items-center gap-1">
                <Monitor className="w-3 h-3" /> 切換遠端螢幕
              </div>
              <div className="flex flex-wrap gap-1.5">
                {screenInfo.monitors.map((m) => (
                  <button
                    key={m.index}
                    type="button"
                    onClick={() => {
                      sendControl({ type: 'stream_config', monitorIndex: m.index });
                      setShowQuality(false);
                    }}
                    className={`px-2.5 py-1.5 rounded-lg text-xs border ${
                      screenInfo.activeIndex === m.index
                        ? 'bg-sky-500/20 border-sky-500 text-sky-300'
                        : 'bg-slate-800 border-slate-700 text-slate-300'
                    }`}
                  >
                    螢幕 {m.index + 1} ({m.width}×{m.height})
                  </button>
                ))}
              </div>
            </div>
          )}
        </div>
      )}

      {/* Clipboard Sync Modal */}
      {showClipboard && (
        <div className="fixed top-16 left-1/2 -translate-x-1/2 z-50 w-80 max-w-[92vw] bg-slate-900/95 backdrop-blur-xl border border-slate-700 rounded-2xl p-4 shadow-2xl space-y-3">
          <div className="flex items-center justify-between text-xs font-semibold text-slate-300">
            <span>剪貼簿同步</span>
            <button type="button" onClick={() => setShowClipboard(false)}>
              <X className="w-4 h-4 text-slate-400" />
            </button>
          </div>
          {hostClipboard && (
            <div className="p-2.5 rounded-xl bg-slate-950 border border-slate-800 space-y-1.5">
              <div className="text-[11px] text-slate-400">遠端電腦目前剪貼簿：</div>
              <div className="text-xs text-emerald-300 break-all max-h-20 overflow-y-auto">
                {hostClipboard}
              </div>
              <button
                type="button"
                onClick={() => navigator.clipboard?.writeText(hostClipboard)}
                className="text-[11px] text-sky-400 hover:underline"
              >
                複製到本機裝置
              </button>
            </div>
          )}
          <textarea
            rows={3}
            value={clipDraft}
            onChange={(e) => setClipDraft(e.target.value)}
            placeholder="貼上或輸入文字以同步到遠端 Windows 剪貼簿..."
            className="w-full p-2.5 rounded-xl bg-slate-950 border border-slate-700 text-xs text-slate-100 focus:outline-none focus:border-sky-500"
          />
          <button
            type="button"
            onClick={() => {
              if (clipDraft.trim()) {
                sendControl({ type: 'clipboard_sync', text: clipDraft });
                setClipDraft('');
                setShowClipboard(false);
              }
            }}
            className="w-full py-2 rounded-xl bg-sky-600 hover:bg-sky-500 text-xs font-semibold text-white"
          >
            推送至遠端剪貼簿
          </button>
        </div>
      )}

      {/* Bottom Floating Modifier Key Bar & Unicode Text Input Drawer */}
      <div className="fixed bottom-2 left-1/2 -translate-x-1/2 z-40 w-[96vw] max-w-2xl space-y-2">
        {isTextInputOpen && (
          <form
            onSubmit={sendTextDraft}
            className="flex items-center gap-2 p-2 rounded-2xl bg-slate-900/95 backdrop-blur-xl border border-sky-500/50 shadow-2xl"
          >
            <input
              type="text"
              autoFocus
              value={textDraft}
              onChange={(e) => setTextDraft(e.target.value)}
              placeholder="輸入中文、英文或符號並按送出..."
              className="flex-1 px-3 py-2 rounded-xl bg-slate-950 border border-slate-700 text-sm text-white focus:outline-none focus:border-sky-500"
            />
            <button
              type="submit"
              className="flex items-center gap-1 px-3.5 py-2 rounded-xl bg-sky-500 hover:bg-sky-400 text-sm font-semibold text-white shrink-0"
            >
              <Send className="w-3.5 h-3.5" />
              送出
            </button>
            <button
              type="button"
              onClick={() => onToggleTextInput(false)}
              className="p-2 rounded-xl bg-slate-800 text-slate-400 hover:text-white"
            >
              <X className="w-4 h-4" />
            </button>
          </form>
        )}

        {showKeyBar && (
          <div className="p-2 rounded-2xl bg-slate-900/92 backdrop-blur-xl border border-slate-700/80 shadow-2xl space-y-1.5">
            <div className="flex items-center gap-1.5 overflow-x-auto pb-0.5">
              {MODIFIERS.map((m) => (
                <button
                  key={m.code}
                  type="button"
                  onClick={() => toggleModifier(m.code)}
                  className={`px-3 py-1.5 rounded-lg text-xs font-semibold shrink-0 transition ${
                    lockedMods[m.code]
                      ? 'bg-sky-500 text-white shadow-sm shadow-sky-500/40'
                      : 'bg-slate-800 text-slate-200 hover:bg-slate-700'
                  }`}
                >
                  {m.label}
                </button>
              ))}
              <div className="w-px h-5 bg-slate-700 mx-0.5 shrink-0" />
              {QUICK_KEYS.map((k) => (
                <button
                  key={k.code}
                  type="button"
                  onClick={() => tapKey(k.code)}
                  className="px-2.5 py-1.5 rounded-lg bg-slate-800 hover:bg-slate-700 text-xs text-slate-200 shrink-0"
                >
                  {k.label}
                </button>
              ))}
            </div>
            <div className="flex items-center gap-1.5 overflow-x-auto">
              {SHORTCUTS.map((s) => (
                <button
                  key={s.name}
                  type="button"
                  onClick={() => sendControl({ type: 'shortcut', shortcut: s.name })}
                  className="px-2.5 py-1 rounded-lg bg-slate-950 hover:bg-slate-800 border border-slate-800 text-[11px] text-slate-300 shrink-0"
                >
                  {s.label}
                </button>
              ))}
            </div>
          </div>
        )}
      </div>
    </>
  );
};
