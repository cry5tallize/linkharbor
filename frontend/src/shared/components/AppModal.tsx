import { useEffect } from 'react';
import { Modal, type ModalProps } from 'antd';
import { registerWindowBlocker } from '@/shared/overlay-state';
export function AppModal(props: ModalProps) {
  useEffect(() => {
    if (props.open) return registerWindowBlocker();
  }, [props.open]);
  return <Modal {...props} />;
}
