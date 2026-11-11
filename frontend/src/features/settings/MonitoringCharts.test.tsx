import { render, screen, fireEvent } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import MonitoringCharts from './MonitoringCharts';

vi.mock('@ant-design/plots', () => ({ Line: () => <div>趋势曲线</div> }));
vi.mock('@/app/theme/context', () => ({ useTheme: () => ({ dark: false }) }));

describe('monitoring trend help', () => {
  it('explains every trend, including allocation versus net growth and GC versus elapsed time', async () => {
    render(<MonitoringCharts points={[]} resolutionMS={5000} />);
    const helps = screen.getAllByRole('button', { name: /^说明：/ });
    expect(helps).toHaveLength(6);
    fireEvent.focus(screen.getByRole('button', { name: '说明：分配速率' }));
    expect(await screen.findByText(/不是内存净增长速度/)).toBeInTheDocument();
    fireEvent.focus(screen.getByRole('button', { name: '说明：GC 暂停' }));
    expect(await screen.findByText(/不是一次完整 GC 回收耗时/)).toBeInTheDocument();
  });
});
