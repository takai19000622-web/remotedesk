import { computeAuthProof } from './crypto';
import {
  AuthChallengePayload,
  AuthErrorPayload,
  AuthOKPayload,
  ControlMessage,
  ICEServer,
  ScreenInfo,
  SignalMessage,
  normalizeDeviceId,
} from './protocol';

export type ConnectionStage =
  | 'idle'
  | 'connecting_signaling'
  | 'authenticating'
  | 'negotiating_webrtc'
  | 'connected'
  | 'disconnected'
  | 'error';

export interface ConnectionStats {
  rttMs: number;
  fps: number;
  width: number;
  height: number;
  videoMode: string;
  transport: string; // "P2P" | "Relay (TURN)" | "WebRTC"
}

export interface RemoteSessionCallbacks {
  onStageChange: (stage: ConnectionStage, detail?: string) => void;
  onScreenInfo: (info: ScreenInfo) => void;
  onVideoStream: (stream: MediaStream) => void;
  onMJPEGFrame: (blob: Blob, width: number, height: number) => void;
  onClipboardFromHost: (text: string) => void;
  onStats: (stats: ConnectionStats) => void;
}

interface FrameAssembly {
  frameId: number;
  totalChunks: number;
  receivedChunks: number;
  width: number;
  height: number;
  parts: (Uint8Array | null)[];
}

export class RemoteSessionClient {
  private ws: WebSocket | null = null;
  private sse: EventSource | null = null;
  private ssePeerId = '';
  private httpBaseUrl = '';
  private wsOpened = false;

  private pc: RTCPeerConnection | null = null;
  private controlDC: RTCDataChannel | null = null;
  private mouseDC: RTCDataChannel | null = null;
  private framesDC: RTCDataChannel | null = null;

  private sessionId = '';
  private targetDeviceId = '';
  private password = '';
  private callbacks: RemoteSessionCallbacks;

  private assembly: FrameAssembly | null = null;
  private frameCounter = 0;
  private lastFpsTick = performance.now();
  private currentFps = 0;
  private currentRtt = 0;
  private currentWidth = 0;
  private currentHeight = 0;
  private currentVideoMode = 'mjpeg';
  private currentTransport = 'WebRTC';
  private statsTimer: number | null = null;
  private pendingCandidates: RTCIceCandidateInit[] = [];
  private remoteDescSet = false;
  private destroyed = false;

  constructor(callbacks: RemoteSessionCallbacks) {
    this.callbacks = callbacks;
  }

  private deriveHttpBase(signalingUrl: string): string {
    try {
      const u = new URL(signalingUrl);
      const proto = u.protocol === 'wss:' ? 'https:' : 'http:';
      return `${proto}//${u.host}`;
    } catch {
      return window.location.origin;
    }
  }

  public connect(signalingUrl: string, deviceId: string, password: string): void {
    this.disconnect();
    this.destroyed = false;
    this.wsOpened = false;
    this.ssePeerId = '';
    this.httpBaseUrl = this.deriveHttpBase(signalingUrl);
    this.targetDeviceId = normalizeDeviceId(deviceId);
    this.password = password;
    this.remoteDescSet = false;
    this.pendingCandidates = [];

    this.callbacks.onStageChange('connecting_signaling', '正在連線至信令伺服器...');

    let fallbackStarted = false;
    const startSSEFallback = () => {
      if (fallbackStarted || this.destroyed) return;
      fallbackStarted = true;
      this.ws = null;
      this.connectViaSSE();
    };

    try {
      const ws = new WebSocket(signalingUrl);
      this.ws = ws;

      ws.onopen = () => {
        this.wsOpened = true;
        this.sendSignal({
          type: 'join',
          payload: { deviceId: this.targetDeviceId },
        });
      };

      ws.onmessage = (evt) => {
        try {
          const msg = JSON.parse(evt.data as string) as SignalMessage;
          void this.handleSignal(msg);
        } catch {
          // ignore malformed signaling packet
        }
      };

      ws.onerror = () => {
        if (!this.wsOpened && !this.destroyed) {
          startSSEFallback();
        }
      };

      ws.onclose = () => {
        if (!this.wsOpened && !this.destroyed) {
          startSSEFallback();
          return;
        }
        if (!this.destroyed && this.pc?.connectionState !== 'connected') {
          this.callbacks.onStageChange('disconnected', '與信令伺服器的連線已中斷');
        }
      };
    } catch {
      startSSEFallback();
    }
  }

  private connectViaSSE(): void {
    if (this.destroyed) return;
    const es = new EventSource(`${this.httpBaseUrl}/api/signal/stream`);
    this.sse = es;

    es.addEventListener('ready', (evt) => {
      try {
        const data = JSON.parse((evt as MessageEvent).data as string) as { peerId: string };
        this.ssePeerId = data.peerId;
        this.sendSignal({
          type: 'join',
          payload: { deviceId: this.targetDeviceId },
        });
      } catch {
        this.callbacks.onStageChange('error', '信令通道初始化失敗');
      }
    });

    es.addEventListener('signal', (evt) => {
      try {
        const msg = JSON.parse((evt as MessageEvent).data as string) as SignalMessage;
        void this.handleSignal(msg);
      } catch {
        // ignore malformed packet
      }
    });

    es.onerror = () => {
      if (!this.destroyed && this.pc?.connectionState !== 'connected') {
        es.close();
        this.sse = null;
        this.callbacks.onStageChange('error', '無法連線至信令伺服器，請確認網路或伺服器狀態');
      }
    };
  }

  public disconnect(): void {
    this.destroyed = true;
    if (this.statsTimer !== null) {
      window.clearInterval(this.statsTimer);
      this.statsTimer = null;
    }
    if (this.sessionId && ((this.ws && this.ws.readyState === WebSocket.OPEN) || this.ssePeerId)) {
      this.sendSignal({
        type: 'disconnect',
        sessionId: this.sessionId,
        payload: { reason: 'client_closed' },
      });
    }
    this.controlDC?.close();
    this.mouseDC?.close();
    this.framesDC?.close();
    this.pc?.close();
    this.ws?.close();
    this.sse?.close();
    this.controlDC = null;
    this.mouseDC = null;
    this.framesDC = null;
    this.pc = null;
    this.ws = null;
    this.sse = null;
    this.ssePeerId = '';
    this.sessionId = '';
    this.assembly = null;
  }

  public sendControl(msg: ControlMessage): void {
    if (msg.type === 'mouse_move' && this.mouseDC?.readyState === 'open') {
      this.mouseDC.send(JSON.stringify(msg));
      return;
    }
    if (this.controlDC?.readyState === 'open') {
      this.controlDC.send(JSON.stringify(msg));
    }
  }

  private sendSignal(msg: SignalMessage): void {
    if (this.ws && this.ws.readyState === WebSocket.OPEN) {
      this.ws.send(JSON.stringify(msg));
      return;
    }
    if (this.ssePeerId) {
      void fetch(`${this.httpBaseUrl}/api/signal/send?peerId=${encodeURIComponent(this.ssePeerId)}`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(msg),
      }).catch(() => {});
    }
  }

  private async handleSignal(msg: SignalMessage): Promise<void> {
    if (this.destroyed) return;

    switch (msg.type) {
      case 'auth_challenge': {
        this.sessionId = msg.sessionId ?? '';
        const chal = msg.payload as AuthChallengePayload;
        this.callbacks.onStageChange('authenticating', '正在進行端對端密碼安全驗證...');
        try {
          const proof = await computeAuthProof(
            this.password,
            chal.salt,
            chal.iterations,
            chal.nonce,
            this.sessionId
          );
          this.sendSignal({
            type: 'auth_response',
            sessionId: this.sessionId,
            payload: { proof },
          });
        } catch {
          this.callbacks.onStageChange('error', '瀏覽器加密驗證模組初始化失敗（請確認使用 HTTPS 或 localhost）');
        }
        break;
      }

      case 'auth_error': {
        const err = msg.payload as AuthErrorPayload;
        this.destroyed = true;
        this.callbacks.onStageChange('error', err.message || '連線密碼錯誤');
        this.ws?.close();
        this.sse?.close();
        break;
      }

      case 'auth_ok': {
        const ok = msg.payload as AuthOKPayload;
        this.currentVideoMode = ok.screenInfo.videoMode || 'mjpeg';
        this.currentWidth = ok.screenInfo.width;
        this.currentHeight = ok.screenInfo.height;
        this.callbacks.onScreenInfo(ok.screenInfo);
        this.callbacks.onStageChange('negotiating_webrtc', '驗證成功，正在建立 WebRTC P2P 加密通道...');
        await this.startWebRTC(ok.iceServers || []);
        break;
      }

      case 'sdp_answer': {
        const ans = msg.payload as { type: RTCSdpType; sdp: string };
        if (this.pc) {
          await this.pc.setRemoteDescription(new RTCSessionDescription(ans));
          this.remoteDescSet = true;
          for (const c of this.pendingCandidates) {
            await this.pc.addIceCandidate(c).catch(() => {});
          }
          this.pendingCandidates = [];
        }
        break;
      }

      case 'ice_candidate': {
        const cand = msg.payload as RTCIceCandidateInit;
        if (!cand?.candidate) return;
        if (this.pc && this.remoteDescSet) {
          await this.pc.addIceCandidate(cand).catch(() => {});
        } else {
          this.pendingCandidates.push(cand);
        }
        break;
      }

      case 'disconnect': {
        const info = msg.payload as { reason?: string } | undefined;
        const msgText =
          info?.reason === 'disconnected_by_host'
            ? '遠端電腦端已主動中斷連線'
            : '遠端連線已中斷';
        this.callbacks.onStageChange('disconnected', msgText);
        this.disconnect();
        break;
      }

      case 'error': {
        const err = msg.payload as { code?: string; message?: string };
        this.destroyed = true;
        this.callbacks.onStageChange('error', err.message || '連線發生錯誤');
        this.ws?.close();
        this.sse?.close();
        break;
      }
    }
  }

  private async startWebRTC(iceServers: ICEServer[]): Promise<void> {
    const rtcConfig: RTCConfiguration = {
      iceServers: iceServers.map((s) => ({
        urls: s.urls,
        username: s.username,
        credential: s.credential,
      })),
    };

    const pc = new RTCPeerConnection(rtcConfig);
    this.pc = pc;

    // Negotiate a recvonly video transceiver when the host streams H.264.
    if (this.currentVideoMode === 'h264') {
      pc.addTransceiver('video', { direction: 'recvonly' });
    }

    // Create 3 specialized DataChannels
    this.controlDC = pc.createDataChannel('control', { ordered: true });
    this.mouseDC = pc.createDataChannel('mouse', { ordered: false, maxRetransmits: 0 });
    this.framesDC = pc.createDataChannel('frames', { ordered: true });
    this.framesDC.binaryType = 'arraybuffer';

    this.controlDC.onmessage = (evt) => {
      try {
        const msg = JSON.parse(evt.data as string) as ControlMessage;
        if (msg.type === 'pong' && msg.timestamp) {
          this.currentRtt = Math.max(0, Math.round(performance.now() - msg.timestamp));
        } else if (msg.type === 'clipboard_sync' && typeof msg.text === 'string') {
          this.callbacks.onClipboardFromHost(msg.text);
        } else if (msg.type === 'host_info' && msg.screenInfo) {
          this.currentVideoMode = msg.screenInfo.videoMode;
          this.currentWidth = msg.screenInfo.width;
          this.currentHeight = msg.screenInfo.height;
          this.callbacks.onScreenInfo(msg.screenInfo);
        }
      } catch {
        // ignore invalid control message
      }
    };

    this.framesDC.onmessage = (evt) => {
      if (evt.data instanceof ArrayBuffer) {
        this.currentVideoMode = 'mjpeg';
        this.handleFrameChunk(evt.data);
      }
    };

    pc.ontrack = (evt) => {
      if (this.currentVideoMode !== 'h264') return;
      if (evt.streams && evt.streams[0]) {
        this.callbacks.onVideoStream(evt.streams[0]);
      } else {
        const stream = new MediaStream([evt.track]);
        this.callbacks.onVideoStream(stream);
      }
    };

    pc.onicecandidate = (evt) => {
      if (evt.candidate) {
        this.sendSignal({
          type: 'ice_candidate',
          sessionId: this.sessionId,
          payload: evt.candidate.toJSON(),
        });
      }
    };

    pc.onconnectionstatechange = () => {
      if (this.destroyed) return;
      switch (pc.connectionState) {
        case 'connected':
          this.callbacks.onStageChange('connected');
          this.startStatsLoop();
          break;
        case 'failed':
          this.callbacks.onStageChange('error', 'WebRTC P2P/中繼連線失敗，請檢查防火牆或 TURN 設定');
          break;
        case 'disconnected':
        case 'closed':
          this.callbacks.onStageChange('disconnected', '遠端桌面連線已斷開');
          break;
      }
    };

    const offer = await pc.createOffer();
    await pc.setLocalDescription(offer);

    this.sendSignal({
      type: 'sdp_offer',
      sessionId: this.sessionId,
      payload: {
        type: offer.type,
        sdp: offer.sdp,
      },
    });
  }

  private handleFrameChunk(buf: ArrayBuffer): void {
    if (buf.byteLength <= 12) return;
    const view = new DataView(buf);
    const frameId = view.getUint32(0, false);
    const chunkIndex = view.getUint16(4, false);
    const chunkCount = view.getUint16(6, false);
    const width = view.getUint16(8, false);
    const height = view.getUint16(10, false);
    const payload = new Uint8Array(buf, 12);

    if (!this.assembly || this.assembly.frameId !== frameId) {
      this.assembly = {
        frameId,
        totalChunks: chunkCount,
        receivedChunks: 0,
        width,
        height,
        parts: new Array<Uint8Array | null>(chunkCount).fill(null),
      };
    }

    if (chunkIndex < this.assembly.totalChunks && !this.assembly.parts[chunkIndex]) {
      this.assembly.parts[chunkIndex] = payload;
      this.assembly.receivedChunks++;
    }

    if (this.assembly.receivedChunks === this.assembly.totalChunks) {
      const completeParts = this.assembly.parts.filter((p): p is Uint8Array => p !== null);
      const blob = new Blob(completeParts as BlobPart[], { type: 'image/jpeg' });
      this.currentWidth = this.assembly.width;
      this.currentHeight = this.assembly.height;
      this.frameCounter++;
      this.callbacks.onMJPEGFrame(blob, this.assembly.width, this.assembly.height);
      this.assembly = null;
    }
  }

  private startStatsLoop(): void {
    if (this.statsTimer !== null) {
      window.clearInterval(this.statsTimer);
    }
    this.lastFpsTick = performance.now();
    this.frameCounter = 0;

    this.statsTimer = window.setInterval(async () => {
      if (this.destroyed || !this.pc) return;

      // Send DataChannel ping to measure exact control latency.
      this.sendControl({ type: 'ping', timestamp: performance.now() });

      const now = performance.now();
      const elapsedSec = (now - this.lastFpsTick) / 1000;
      if (elapsedSec > 0) {
        this.currentFps = Math.round(this.frameCounter / elapsedSec);
        this.frameCounter = 0;
        this.lastFpsTick = now;
      }

      try {
        const report = await this.pc.getStats();
        let candidateType = '';
        let videoFps = 0;
        report.forEach((stat) => {
          if (stat.type === 'candidate-pair' && stat.state === 'succeeded') {
            if (typeof stat.currentRoundTripTime === 'number' && this.currentRtt === 0) {
              this.currentRtt = Math.round(stat.currentRoundTripTime * 1000);
            }
          }
          if (stat.type === 'remote-candidate' && stat.candidateType) {
            candidateType = stat.candidateType as string;
          }
          if (stat.type === 'inbound-rtp' && stat.kind === 'video') {
            if (typeof stat.framesPerSecond === 'number') {
              videoFps = Math.round(stat.framesPerSecond);
            }
          }
        });
        if (candidateType === 'relay') {
          this.currentTransport = 'TURN 中繼';
        } else if (candidateType) {
          this.currentTransport = 'P2P 直連';
        }
        const fps = this.currentVideoMode === 'h264' && videoFps > 0 ? videoFps : this.currentFps;
        this.callbacks.onStats({
          rttMs: this.currentRtt,
          fps,
          width: this.currentWidth,
          height: this.currentHeight,
          videoMode: this.currentVideoMode,
          transport: this.currentTransport,
        });
      } catch {
        // ignore stats error
      }
    }, 1000);
  }
}
