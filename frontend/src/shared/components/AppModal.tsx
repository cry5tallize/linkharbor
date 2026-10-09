import { useEffect } from 'react';
import { Modal, type ModalProps } from 'antd';
import { registerWindowBlocker } from '@/shared/overlay-state';
export function AppModal(props: ModalProps) {
  useEffect(() => {
    if (props.open) return registerWindowBlocker();
  }, [props.open]);
  return (
    <Modal
      {...props}
      style={{ top: 24, ...props.style }}
      styles={(info) => {
        const styles = typeof props.styles === 'function' ? props.styles(info) : props.styles;
        return {
          ...styles,
          body: { maxHeight: 'calc(100dvh - 192px)', overflow: 'auto', ...styles?.body },
        };
      }}
    />
  );
}
