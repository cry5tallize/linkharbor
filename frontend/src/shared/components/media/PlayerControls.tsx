import {
  BufferingIndicator,
  Controls,
  FullscreenButton,
  Gesture,
  Hotkey,
  MuteButton,
  PiPButton,
  PlayButton,
  PlaybackRateRadioGroup,
  Menu,
  StatusAnnouncer,
  Time,
  TimeSlider,
  VolumeSlider,
} from '@videojs/react';
import { usePlayer } from '@videojs/react/video';
import {
  FullscreenExitOutlined,
  FullscreenOutlined,
  LoadingOutlined,
  MutedOutlined,
  PauseOutlined,
  PictureOutlined,
  PlayCircleFilled,
  SoundOutlined,
} from '@ant-design/icons';
import { PlayerFeedback } from './PlayerFeedback';

export function PlayerControls({
  variant,
  hideStart = false,
}: {
  variant: 'preview' | 'feed';
  hideStart?: boolean;
}) {
  const paused = usePlayer((state) => state.paused);
  const started = usePlayer((state) => state.started);
  return (
    <>
      {paused && !hideStart && (
        <PlayButton
          className="lh-player-start"
          render={(props) => (
            <button {...props} aria-label={started ? '继续播放' : '播放视频'}>
              <PlayCircleFilled />
            </button>
          )}
        />
      )}
      <BufferingIndicator
        className="lh-player-buffering"
        render={(props, state) =>
          state.visible ? (
            <div {...props} role="status" aria-label="正在缓冲">
              <LoadingOutlined />
            </div>
          ) : (
            <span hidden />
          )
        }
      />
      <Controls.Root>
        <Controls.Content className="lh-player-controls">
          <TimeSlider.Root className="lh-player-timeline" label="播放进度">
            <TimeSlider.Track className="lh-player-track">
              <TimeSlider.Buffer className="lh-player-buffer" />
              <TimeSlider.Fill className="lh-player-fill" />
            </TimeSlider.Track>
            <TimeSlider.Thumb className="lh-player-thumb" />
            <TimeSlider.Preview
              className="lh-player-time-preview"
              overflow="clamp"
              aria-hidden="true"
            >
              <TimeSlider.Value type="pointer" />
            </TimeSlider.Preview>
          </TimeSlider.Root>
          <Controls.Group className="lh-player-toolbar" aria-label="视频播放控制">
            <PlayButton
              className="lh-player-button"
              render={(props, state) => (
                <button
                  {...props}
                  title={state.paused ? '播放（空格）' : '暂停（空格）'}
                  aria-label={state.paused ? '播放' : '暂停'}
                >
                  {state.paused ? <PlayCircleFilled /> : <PauseOutlined />}
                </button>
              )}
            />
            <span className="lh-player-time">
              <Time.Value type="current" /> / <Time.Value type="duration" />
            </span>
            <span className="lh-player-toolbar-spacer" />
            <MuteButton
              className="lh-player-button"
              render={(props, state) => (
                <button
                  {...props}
                  title={state.muted ? '开启声音（M）' : '静音（M）'}
                  aria-label={state.muted ? '开启声音' : '静音'}
                >
                  {state.muted ? <MutedOutlined /> : <SoundOutlined />}
                </button>
              )}
            />
            <VolumeSlider.Root className="lh-player-volume" label="音量">
              <VolumeSlider.Track className="lh-player-track">
                <VolumeSlider.Fill className="lh-player-fill" />
              </VolumeSlider.Track>
              <VolumeSlider.Thumb className="lh-player-thumb" />
            </VolumeSlider.Root>
            <Menu.Root side="top" align="end">
              <PlaybackRateRadioGroup.Root rates={[0.5, 0.75, 1, 1.25, 1.5, 2]} label="播放速度">
                <Menu.Trigger
                  className="lh-player-button lh-player-rate"
                  title="播放速度"
                  aria-label="播放速度"
                >
                  <PlaybackRateRadioGroup.Value />
                </Menu.Trigger>
                <Menu.Popup className="lh-player-menu">
                  <Menu.Content>
                    <PlaybackRateRadioGroup.Options
                      renderItem={(props, item) => (
                        <Menu.RadioItem {...props} className="lh-player-menu-item">
                          {item.label}
                        </Menu.RadioItem>
                      )}
                    />
                  </Menu.Content>
                </Menu.Popup>
              </PlaybackRateRadioGroup.Root>
            </Menu.Root>
            <PiPButton
              className="lh-player-button lh-player-pip"
              title="画中画"
              aria-label="画中画"
            >
              <PictureOutlined />
            </PiPButton>
            <FullscreenButton
              className="lh-player-button"
              render={(props, state) => (
                <button
                  {...props}
                  title={state.fullscreen ? '退出全屏（F）' : '全屏（F）'}
                  aria-label={state.fullscreen ? '退出全屏' : '全屏'}
                >
                  {state.fullscreen ? <FullscreenExitOutlined /> : <FullscreenOutlined />}
                </button>
              )}
            />
          </Controls.Group>
        </Controls.Content>
      </Controls.Root>
      <Gesture type="tap" action="togglePaused" />
      <Gesture type="doubletap" action="toggleFullscreen" />
      <Hotkey keys="Space" action="togglePaused" />
      <Hotkey keys="m" action="toggleMuted" />
      <Hotkey keys="f" action="toggleFullscreen" />
      <Hotkey keys="ArrowLeft" action="seekStep" value={-5} />
      <Hotkey keys="ArrowRight" action="seekStep" value={5} />
      <PlayerFeedback />
      {variant === 'preview' && (
        <>
          <Hotkey keys="ArrowUp" action="volumeStep" value={0.1} />
          <Hotkey keys="ArrowDown" action="volumeStep" value={-0.1} />
        </>
      )}
      <StatusAnnouncer />
    </>
  );
}
