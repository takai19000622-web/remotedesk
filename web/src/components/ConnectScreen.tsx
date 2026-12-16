import React, { useEffect, useState } from 'react';
import {
  Monitor,
  Lock,
  Eye,
  EyeOff,
  ArrowRight,
  Clock,
  Trash2,
  ShieldCheck,
  Settings2,
  AlertCircle,
  Loader2,
  Smartphone,
  Laptop,
} from 'lucide-react';
import { formatDeviceId, normalizeDeviceId } from '../lib/protocol';
import { ConnectionStage } from '../lib/webrtc';

export interface RecentDevice {
  id: string;
  hostname?: string;
  lastUsed: number;
}

interface ConnectScreenProps {
  stage: ConnectionStage;
  stageDetail: string;
  onConnect: (serverUrl: string, deviceId: string, password: string) => void;
  recentDevices: RecentDevice[];
  onRemoveRecent: (id: string) => void;
}

function defaultSignalingUrl(): string {
  const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
  return `${proto}//${window.location.host}/ws`;
}

export const ConnectScreen: React.FC<ConnectScreenProps> = ({
  stage,
  stageDetail,
  onConnect,
  recentDevices,
  onRemoveRecent,
}) => {
  const [deviceId, setDeviceId] = useState('');
  const [password, setPassword] = useState('');
  const [showPassword, setShowPassword] = useState(false);
  const [showAdvanced, setShowAdvanced] = useState(false);
  const [serverUrl, setServerUrl] = useState(defaultSignalingUrl);

  useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    const idParam = params.get('id');
    if (idParam) {
      setDeviceId(formatDeviceId(idParam));
    }
    const srvParam = params.get('server');
    if (srvParam) {
      setServerUrl(srvParam);
    }
  }, []);

  const isBusy =
    stage === 'connecting_signaling' ||
    stage === 'authenticating' ||
    stage === 'negotiating_webrtc';

  const normalized = normalizeDeviceId(deviceId);
  const canSubmit = normalized.length === 9 && password.trim().length > 0 && !isBusy;

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!canSubmit) return;
    onConnect(serverUrl.trim() || defaultSignalingUrl(), normalized, password);
  };

  return (
    <div className="min-h-full flex flex-col items-center justify-center p-4 sm:p-6 bg-[radial-gradient(ellipse_at_top,_var(--tw-gradient-stops))] from-sky-950/40 via-[#090d16] to-[#090d16]">
      <div className="w-full max-w-md space-y-6">
        {/* Brand Header */}
        <div className="text-center space-y-2">
          <div className="inline-flex items-center justify-center w-14 h-14 rounded-2xl bg-gradient-to-br from-sky-500 to-blue-600 shadow-lg shadow-sky-500/25 mb-1">
            <Monitor className="w-7 h-7 text-white" />
          </div>
          <h1 className="text-2xl sm:text-3xl font-bold tracking-tight text-white">
            RemoteDesk
          </h1>
          <p className="text-sm text-slate-400">
            透過瀏覽器從手機或電腦安全操控遠端 Windows 桌面
          </p>
        </div>

        {/* Main Card */}
        <form
          onSubmit={handleSubmit}
          className="bg-slate-900/80 backdrop-blur-xl border border-slate-800/90 rounded-2xl p-5 sm:p-6 shadow-2xl space-y-4"
        >
          {/* Device ID */}
          <div className="space-y-1.5">
            <label
              htmlFor="device-id-input"
              className="block text-xs font-medium uppercase tracking-wider text-slate-400"
            >
              遠端電腦裝置 ID（9 位數字）
            </label>
            <div className="relative">
              <Monitor className="w-4 h-4 text-slate-500 absolute left-3.5 top-1/2 -translate-y-1/2" />
              <input
                id="device-id-input"
                type="text"
                inputMode="numeric"
                autoComplete="off"
                placeholder="123 456 789"
                value={deviceId}
                onChange={(e) => setDeviceId(formatDeviceId(e.target.value))}
                disabled={isBusy}
                className="w-full pl-10 pr-4 py-3 rounded-xl bg-slate-950/90 border border-slate-700/80 text-lg font-mono tracking-widest text-white placeholder:text-slate-600 focus:outline-none focus:ring-2 focus:ring-sky-500/70 focus:border-sky-500 transition"
              />
            </div>
          </div>

          {/* Password */}
          <div className="space-y-1.5">
            <label
              htmlFor="password-input"
              className="block text-xs font-medium uppercase tracking-wider text-slate-400"
            >
              連線密碼
            </label>
            <div className="relative">
              <Lock className="w-4 h-4 text-slate-500 absolute left-3.5 top-1/2 -translate-y-1/2" />
              <input
                id="password-input"
                type={showPassword ? 'text' : 'password'}
                autoComplete="current-password"
                placeholder="輸入遠端電腦顯示的密碼"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                disabled={isBusy}
                className="w-full pl-10 pr-11 py-3 rounded-xl bg-slate-950/90 border border-slate-700/80 text-base text-white placeholder:text-slate-600 focus:outline-none focus:ring-2 focus:ring-sky-500/70 focus:border-sky-500 transition"
              />
              <button
                type="button"
                onClick={() => setShowPassword((v) => !v)}
                aria-label={showPassword ? '隱藏密碼' : '顯示密碼'}
                className="absolute right-3 top-1/2 -translate-y-1/2 text-slate-400 hover:text-slate-200 p-1"
              >
                {showPassword ? <EyeOff className="w-4 h-4" /> : <Eye className="w-4 h-4" />}
              </button>
            </div>
          </div>

          {/* Advanced Signaling Server */}
          <div>
            <button
              type="button"
              onClick={() => setShowAdvanced((v) => !v)}
              className="inline-flex items-center gap-1.5 text-xs text-slate-400 hover:text-sky-400 transition"
            >
              <Settings2 className="w-3.5 h-3.5" />
              {showAdvanced ? '隱藏信令伺服器設定' : '自訂信令伺服器位址'}
            </button>
            {showAdvanced && (
              <div className="mt-2">
                <input
                  type="text"
                  value={serverUrl}
                  onChange={(e) => setServerUrl(e.target.value)}
                  disabled={isBusy}
                  placeholder="wss://your-domain.com/ws"
                  className="w-full px-3 py-2 rounded-lg bg-slate-950 border border-slate-800 text-xs font-mono text-slate-300 focus:outline-none focus:border-sky-500"
                />
              </div>
            )}
          </div>

          {/* Status / Error Banner */}
          {(stage === 'error' || stage === 'disconnected') && stageDetail && (
            <div
              role="alert"
              className="flex items-start gap-2.5 p-3 rounded-xl bg-red-950/50 border border-red-800/70 text-red-200 text-sm"
            >
              <AlertCircle className="w-4 h-4 text-red-400 shrink-0 mt-0.5" />
              <span>{stageDetail}</span>
            </div>
          )}

          {isBusy && (
            <div className="flex items-center gap-2.5 p-3 rounded-xl bg-sky-950/40 border border-sky-800/60 text-sky-200 text-sm">
              <Loader2 className="w-4 h-4 animate-spin text-sky-400 shrink-0" />
              <span>{stageDetail || '正在連線中...'}</span>
            </div>
          )}

          {/* Submit */}
          <button
            type="submit"
            disabled={!canSubmit}
            className="w-full py-3.5 px-4 rounded-xl font-semibold text-white bg-gradient-to-r from-sky-500 to-blue-600 hover:from-sky-400 hover:to-blue-500 disabled:opacity-40 disabled:cursor-not-allowed shadow-lg shadow-sky-500/20 flex items-center justify-center gap-2 transition active:scale-[0.99]"
          >
            {isBusy ? (
              <>
                <Loader2 className="w-4 h-4 animate-spin" />
                連線建立中
              </>
            ) : (
              <>
                開始遠端連線
                <ArrowRight className="w-4 h-4" />
              </>
            )}
          </button>

          {/* Security Footer */}
          <div className="pt-2 border-t border-slate-800/80 flex items-center justify-between text-[11px] text-slate-500">
            <span className="inline-flex items-center gap-1">
              <ShieldCheck className="w-3.5 h-3.5 text-emerald-500" />
              WebRTC DTLS-SRTP 端對端加密
            </span>
            <span className="inline-flex items-center gap-1.5">
              <Smartphone className="w-3.5 h-3.5" />
              <Laptop className="w-3.5 h-3.5" />
              手機 / 電腦通用
            </span>
          </div>
        </form>

        {/* Recent Devices */}
        {recentDevices.length > 0 && (
          <div className="bg-slate-900/50 border border-slate-800/70 rounded-2xl p-4 space-y-2.5">
            <div className="flex items-center gap-1.5 text-xs font-medium text-slate-400">
              <Clock className="w-3.5 h-3.5" />
              最近連線裝置
            </div>
            <div className="space-y-1.5">
              {recentDevices.map((d) => (
                <div
                  key={d.id}
                  className="flex items-center justify-between gap-2 px-3 py-2 rounded-xl bg-slate-950/70 hover:bg-slate-800/70 border border-slate-800/60 transition"
                >
                  <button
                    type="button"
                    onClick={() => setDeviceId(formatDeviceId(d.id))}
                    className="flex-1 text-left"
                  >
                    <div className="font-mono text-sm font-semibold text-slate-100">
                      {formatDeviceId(d.id)}
                    </div>
                    {d.hostname && (
                      <div className="text-[11px] text-slate-500">{d.hostname}</div>
                    )}
                  </button>
                  <button
                    type="button"
                    onClick={() => onRemoveRecent(d.id)}
                    aria-label="移除紀錄"
                    className="p-1.5 text-slate-500 hover:text-red-400 transition"
                  >
                    <Trash2 className="w-3.5 h-3.5" />
                  </button>
                </div>
              ))}
            </div>
          </div>
        )}
      </div>
    </div>
  );
};
