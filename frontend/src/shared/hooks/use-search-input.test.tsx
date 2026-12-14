import { fireEvent, render, screen } from '@testing-library/react';
import { Input } from 'antd';
import { useState } from 'react';
import { expect, it, vi } from 'vitest';
import { useSearchInput } from './use-search-input';

it('keeps IME drafts local and only commits the selected text', () => {
  const commit = vi.fn();
  function Search() {
    const [value, setValue] = useState('');
    const input = useSearchInput(value, (next) => {
      commit(next);
      setValue(next);
    });
    return <Input {...input} allowClear />;
  }
  render(<Search />);
  const input = screen.getByRole('textbox');
  fireEvent.compositionStart(input);
  for (const value of ['huan', "huan'jian", '缓建']) {
    fireEvent.change(input, { target: { value } });
    expect(input).toHaveValue(value);
  }
  expect(commit).not.toHaveBeenCalled();
  fireEvent.compositionEnd(input);
  expect(commit.mock.calls).toEqual([['缓建']]);
  fireEvent.change(input, { target: { value: '' } });
  expect(commit).toHaveBeenLastCalledWith('');
});
