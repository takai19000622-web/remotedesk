export interface ICEServer {
  urls: string[];
  username?: string;
  credential?: string;
}

export interface MonitorInfo {
  index: number;
  name: string;
  width: number;
  height: number;
  offsetX: number;
  offsetY: number;
  primary: boolean;
}

export interface ScreenInfo {
  hostname: string;
  os: string;
  monitors: MonitorInfo[];
  activeIndex: number;
  videoMode: 'h264' | 'mjpeg' | string;
  width: number;
  height: number;
}

export interface SignalMessage<T = unknown> {
  type: string;
  sessionId?: string;
  deviceId?: string;
  payload?: T;
}

export interface AuthChallengePayload {
  nonce: string;
  salt: string;
  iterations: number;
}

export interface AuthOKPayload {
  iceServers: ICEServer[];
  screenInfo: ScreenInfo;
}

export interface AuthErrorPayload {
  code: string;
  message: string;
  retryAfter?: number;
}

export interface ControlMessage {
  type:
    | 'mouse_move'
    | 'mouse_button'
    | 'mouse_wheel'
    | 'key_event'
    | 'text_input'
    | 'shortcut'
    | 'clipboard_sync'
    | 'stream_config'
    | 'ping'
    | 'pong'
    | 'host_info';
  x?: number;
  y?: number;
  button?: 'left' | 'right' | 'middle' | 'back' | 'forward';
  down?: boolean;
  deltaX?: number;
  deltaY?: number;
  code?: string;
  key?: string;
  shift?: boolean;
  ctrl?: boolean;
  alt?: boolean;
  meta?: boolean;
  repeat?: boolean;
  text?: string;
  shortcut?: string;
  monitorIndex?: number;
  maxWidth?: number;
  fps?: number;
  quality?: number;
  bitrateKbps?: number;
  requestKeyframe?: boolean;
  videoMode?: 'h264' | 'mjpeg';
  timestamp?: number;
  screenInfo?: ScreenInfo;
}

export function normalizeDeviceId(input: string): string {
  return input.replace(/\D/g, '').slice(0, 9);
}

export function formatDeviceId(input: string): string {
  const digits = normalizeDeviceId(input);
  if (digits.length <= 3) return digits;
  if (digits.length <= 6) return `${digits.slice(0, 3)} ${digits.slice(3)}`;
  return `${digits.slice(0, 3)} ${digits.slice(3, 6)} ${digits.slice(6, 9)}`;
}
