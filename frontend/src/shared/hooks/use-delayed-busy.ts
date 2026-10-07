import { useEffect, useState } from 'react';

export function useDelayedBusy(busy: boolean, delay = 150) {
  const [visible, setVisible] = useState(false);
  useEffect(() => {
    const timer = setTimeout(() => setVisible(busy), busy ? delay : 0);
    return () => clearTimeout(timer);
  }, [busy, delay]);
  return busy && visible;
}
