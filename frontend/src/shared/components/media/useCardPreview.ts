import { useEffect, useRef, useState } from 'react';

/** Intent-delayed, visible-only previews; merely rendering a card loads no player. */
export function useCardPreview() {
  const ref = useRef<HTMLElement>(null);
  const counter = useRef(0);
  const [request, setRequest] = useState<number | null>(null);
  const [ready, setReady] = useState<number | null>(null);
  const [visible, setVisible] = useState(true);
  useEffect(() => {
    if (request === null) return;
    const timer = setTimeout(() => setReady(request), 250);
    return () => clearTimeout(timer);
  }, [request]);
  useEffect(() => {
    const element = ref.current;
    if (!element || typeof IntersectionObserver !== 'function') return;
    const observer = new IntersectionObserver(([entry]) => setVisible(entry.isIntersecting));
    observer.observe(element);
    return () => observer.disconnect();
  }, []);
  const stop = () => setRequest(null);
  return {
    ref,
    previewing: request !== null && ready === request && visible,
    start: () => setRequest(++counter.current),
    stop,
  };
}
