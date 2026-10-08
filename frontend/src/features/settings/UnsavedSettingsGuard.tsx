import { useContext } from 'react';
import { Button } from 'antd';
import { UNSAFE_DataRouterContext, useBlocker } from 'react-router';
import { AppModal } from '@/shared/components/AppModal';
export function UnsavedSettingsGuard({ dirty }: { dirty: boolean }) {
  const context = useContext(UNSAFE_DataRouterContext);
  return context ? <NavigationGuard dirty={dirty} /> : null;
}
function NavigationGuard({ dirty }: { dirty: boolean }) {
  const blocker = useBlocker(
    ({ currentLocation, nextLocation }) =>
      dirty && currentLocation.pathname !== nextLocation.pathname,
  );
  return (
    <AppModal
      title="有未保存的设置"
      open={blocker.state === 'blocked'}
      onCancel={() => blocker.state === 'blocked' && blocker.reset()}
      footer={
        <>
          <Button onClick={() => blocker.state === 'blocked' && blocker.reset()}>继续编辑</Button>
          <Button danger onClick={() => blocker.state === 'blocked' && blocker.proceed()}>
            放弃更改并离开
          </Button>
        </>
      }
    >
      尚未保存的偏好会被丢弃。
    </AppModal>
  );
}
