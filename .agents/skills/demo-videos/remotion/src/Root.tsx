import { Composition } from 'remotion';
import { Framed, type Props } from './Framed';

const defaults: Props = { src: '', fps: 30, width: 1920, height: 1200, durationInFrames: 1, full: [] };

export const Root = () => (
  <Composition
    id="Framed"
    component={Framed}
    defaultProps={defaults}
    calculateMetadata={({ props }) => ({ fps: props.fps, width: props.width, height: props.height, durationInFrames: props.durationInFrames })}
  />
);
