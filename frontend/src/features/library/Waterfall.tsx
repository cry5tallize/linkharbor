import { useLayoutEffect, useMemo, useRef, useState, type ReactNode } from 'react';

type WaterfallProps<T> = {
  items: T[];
  getKey: (item: T) => string;
  renderItem: (item: T) => ReactNode;
  /** Estimated rendered height at the current column width. */
  estimate: (item: T, columnWidth: number) => number;
  minColumnWidth?: number;
  maxColumns?: number;
  gap?: number;
  label: string;
};

/**
 * A balanced masonry. Items are assigned to the shortest estimated column in
 * source order, so appended pages extend the columns instead of reflowing the
 * cards already on screen. Column widths are real DOM widths, which keeps the
 * reserved aspect boxes honest across resizes.
 */
export function Waterfall<T>({
  items,
  getKey,
  renderItem,
  estimate,
  minColumnWidth = 210,
  maxColumns = 6,
  gap = 16,
  label,
}: WaterfallProps<T>) {
  const container = useRef<HTMLDivElement>(null);
  const [width, setWidth] = useState(0);
  useLayoutEffect(() => {
    const element = container.current;
    if (!element) return;
    const measure = () => {
      const next = element.clientWidth;
      setWidth((current) => (Math.abs(current - next) > 1 ? next : current));
    };
    measure();
    if (typeof ResizeObserver !== 'function') {
      window.addEventListener('resize', measure);
      return () => window.removeEventListener('resize', measure);
    }
    const observer = new ResizeObserver(measure);
    observer.observe(element);
    return () => observer.disconnect();
  }, []);

  const columns =
    width > 0
      ? Math.max(2, Math.min(maxColumns, Math.floor((width + gap) / (minColumnWidth + gap))))
      : 4;
  const columnWidth = width > 0 ? (width - gap * (columns - 1)) / columns : minColumnWidth;
  const buckets = useMemo(() => {
    const heights = new Array<number>(columns).fill(0);
    const result = Array.from({ length: columns }, () => [] as T[]);
    for (const item of items) {
      let target = 0;
      for (let index = 1; index < columns; index += 1) {
        if (heights[index] < heights[target] - 0.5) target = index;
      }
      result[target].push(item);
      heights[target] += estimate(item, columnWidth) + gap;
    }
    return result;
  }, [items, columns, columnWidth, estimate, gap]);

  return (
    <div
      ref={container}
      className="library-waterfall"
      style={{ gap }}
      role="list"
      aria-label={label}
    >
      {buckets.map((bucket, index) => (
        <div className="library-waterfall-column" style={{ gap }} role="presentation" key={index}>
          {bucket.map((item) => (
            <div className="library-waterfall-item" role="listitem" key={getKey(item)}>
              {renderItem(item)}
            </div>
          ))}
        </div>
      ))}
    </div>
  );
}
