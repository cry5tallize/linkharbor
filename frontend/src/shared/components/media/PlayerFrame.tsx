import { Container } from '@videojs/react';
import type { ComponentProps } from 'react';

export function PlayerFrame({
  layout = 'fill',
  className = '',
  ...props
}: ComponentProps<typeof Container> & { layout?: 'fill' | 'inline' }) {
  return <Container {...props} className={`lh-player lh-player--${layout} ${className}`} />;
}
