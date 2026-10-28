import { render } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { Waterfall } from './Waterfall';

const items = [1, 2, 3, 4, 5];

function renderWaterfall() {
  return render(
    <Waterfall
      items={items}
      getKey={(item) => String(item)}
      estimate={() => 100}
      renderItem={(item) => <div>文件{item}</div>}
      label="测试瀑布流"
    />,
  );
}

describe('waterfall layout', () => {
  it('keeps source order while filling the shortest column', () => {
    const { container, getByRole } = renderWaterfall();
    const columns = [...container.querySelectorAll('.library-waterfall-column')];
    expect(columns).toHaveLength(4);
    expect(columns.map((column) => column.children.length)).toEqual([2, 1, 1, 1]);
    expect(getByRole('list', { name: '测试瀑布流' })).toBeInTheDocument();
    expect(container.querySelectorAll('[role="listitem"]')).toHaveLength(items.length);
  });

  it('derives the column count from the measured container width', () => {
    const descriptor = Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'clientWidth');
    Object.defineProperty(HTMLElement.prototype, 'clientWidth', {
      configurable: true,
      get: () => 1380,
    });
    try {
      const { container } = renderWaterfall();
      expect(container.querySelectorAll('.library-waterfall-column')).toHaveLength(6);
    } finally {
      if (descriptor) Object.defineProperty(HTMLElement.prototype, 'clientWidth', descriptor);
      else delete (HTMLElement.prototype as { clientWidth?: number }).clientWidth;
    }
  });
});
