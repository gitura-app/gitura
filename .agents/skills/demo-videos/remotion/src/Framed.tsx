import { AbsoluteFill, OffthreadVideo, spring, staticFile, useCurrentFrame, useVideoConfig } from 'remotion';
import { CameraMotionBlur } from '@remotion/motion-blur';

export type Props = { src: string; fps: number; width: number; height: number; durationInFrames: number; full: [number, number][] };

const BG = 'radial-gradient(ellipse at 78% 12%, rgba(52,211,153,.22), transparent 55%), linear-gradient(160deg, #27272a 0%, #18181b 45%, #09090b 100%)';

// 0 = framed window, 1 = filling the frame; useCurrentFrame() so CameraMotionBlur's sub-frame samples see their own pose.
const useFull = (full: Props['full']) => {
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const go = (at: number) => spring({ frame: frame - at * fps, fps, config: { damping: 200 }, durationInFrames: Math.round(0.6 * fps) });
  return Math.max(0, ...full.map(([a, b]) => (a <= 0 ? 1 : go(a)) - go(b)));
};

const Window = ({ src, full }: Pick<Props, 'src' | 'full'>) => {
  const f = useFull(full);
  const { width, height } = useVideoConfig();
  const s = 0.88 + 0.12 * f, k = width / 1920, o = 1 - f;
  return (
    <AbsoluteFill style={{ alignItems: 'center', justifyContent: 'center' }}>
      <div style={{
        width: width * s, height: height * s, overflow: 'hidden', borderRadius: 16 * k * o,
        boxShadow: `0 0 0 ${k}px rgba(255,255,255,${0.12 * o}), 0 ${40 * k}px ${120 * k}px rgba(0,0,0,${0.55 * o}), 0 ${12 * k}px ${36 * k}px rgba(0,0,0,${0.35 * o})`,
      }}>
        <OffthreadVideo src={staticFile(src)} muted style={{ width: '100%', height: '100%' }} />
      </div>
    </AbsoluteFill>
  );
};

export const Framed = ({ src, full }: Props) => {
  const f = useFull(full);
  const moving = f > 0.001 && f < 0.999;
  return (
    <AbsoluteFill style={{ background: BG }}>
      {moving ? <CameraMotionBlur shutterAngle={180} samples={8}><Window src={src} full={full} /></CameraMotionBlur> : <Window src={src} full={full} />}
    </AbsoluteFill>
  );
};
