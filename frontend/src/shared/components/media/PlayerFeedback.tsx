import { SeekIndicator, VolumeIndicator } from '@videojs/react';
import { BackwardOutlined, ForwardOutlined, MutedOutlined, SoundOutlined } from '@ant-design/icons';

/** Reuse the player's handled-action feedback; do not infer seeks from time updates. */
export function PlayerFeedback() {
  return (
    <>
      <SeekIndicator.Root className="lh-player-seek-feedback" aria-hidden="true">
        <span className="lh-player-seek-backward">
          <BackwardOutlined />
          快退
        </span>
        <span className="lh-player-seek-forward">
          <ForwardOutlined />
          快进
        </span>
        <SeekIndicator.Value />
      </SeekIndicator.Root>
      <VolumeIndicator.Root
        className="lh-player-volume-feedback"
        aria-hidden="true"
        render={(props, state) => (
          <div {...props}>
            {state.level === 'off' ? <MutedOutlined /> : <SoundOutlined />}
            <VolumeIndicator.Value />
          </div>
        )}
      />
    </>
  );
}
