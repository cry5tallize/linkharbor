import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { Button, Drawer, Modal, Popover, Select } from 'antd';
import { describe, expect, it, vi } from 'vitest';
import { ThemeMode } from '@/shared/contracts';
import { ThemeProvider } from './ThemeProvider';

describe('popup ownership', () => {
  it.each(
    (['drawer', 'nested drawer', 'modal'] as const).flatMap((surface) =>
      ([undefined, 'multiple', 'tags'] as const).map((mode) => ({ surface, mode })),
    ),
  )(
    'keeps $mode Select options inside their owning $surface, above its mask',
    async ({ surface, mode }) => {
      const onChange = vi.fn();
      const select = (
        <Select
          mode={mode}
          aria-label="测试选择"
          options={[{ value: 'chosen', label: '可选择的选项' }]}
          onChange={onChange}
        />
      );
      const inner = (
        <Drawer open title="内部抽屉">
          {select}
        </Drawer>
      );
      render(
        <ThemeProvider mode={ThemeMode.ThemeLight}>
          <div id="workspace-popups" />
          {surface === 'modal' ? (
            <Modal open title="测试弹窗">
              {select}
            </Modal>
          ) : surface === 'nested drawer' ? (
            <Drawer open title="外部抽屉">
              {inner}
            </Drawer>
          ) : (
            inner
          )}
        </ThemeProvider>,
      );
      const trigger = screen.getByRole('combobox', { name: '测试选择' });
      fireEvent.mouseDown(trigger);
      const option = await screen.findByText('可选择的选项', {
        selector: '.ant-select-item-option-content',
      });
      expect(trigger.closest('[role="dialog"]')).toContainElement(option);
      if (surface === 'modal') {
        expect(trigger.closest('.ant-modal-container')).toContainElement(option);
      }
      expect(document.getElementById('workspace-popups')).not.toContainElement(option);
      fireEvent.click(option);
      await waitFor(() =>
        expect(onChange).toHaveBeenCalledWith(mode ? ['chosen'] : 'chosen', expect.anything()),
      );
    },
  );

  it('keeps workspace Select menus in the bounded workspace popup layer', async () => {
    render(
      <ThemeProvider mode={ThemeMode.ThemeLight}>
        <div id="workspace-popups" />
        <Select aria-label="页面选择" options={[{ value: 'page', label: '页面选项' }]} />
      </ThemeProvider>,
    );
    fireEvent.mouseDown(screen.getByRole('combobox', { name: '页面选择' }));
    const option = await screen.findByText('页面选项', {
      selector: '.ant-select-item-option-content',
    });
    expect(document.getElementById('workspace-popups')).toContainElement(option);
  });

  it('keeps a Select opened from a filter popover above the popover', async () => {
    const onChange = vi.fn();
    render(
      <ThemeProvider mode={ThemeMode.ThemeLight}>
        <div id="workspace-popups" />
        <Popover
          open
          content={
            <Select
              aria-label="浮层筛选"
              onChange={onChange}
              options={[{ value: 'filter', label: '筛选选项' }]}
            />
          }
        >
          <Button>更多筛选</Button>
        </Popover>
      </ThemeProvider>,
    );
    fireEvent.mouseDown(await screen.findByRole('combobox', { name: '浮层筛选' }));
    const option = await screen.findByText('筛选选项', {
      selector: '.ant-select-item-option-content',
    });
    expect(document.getElementById('workspace-popups')).toContainElement(option);
    const dropdown = option.closest<HTMLElement>('.ant-select-dropdown')!;
    const popover = document.querySelector<HTMLElement>('.ant-popover')!;
    expect(Number(dropdown.style.zIndex)).toBeGreaterThan(Number(popover.style.zIndex));
    fireEvent.click(option);
    expect(onChange).toHaveBeenCalledWith('filter', expect.anything());
  });
});
