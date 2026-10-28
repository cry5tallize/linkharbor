import { render, screen, fireEvent } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router';
import { it, expect, vi } from 'vitest';
import { AuthorLink } from './AuthorLink';
function Location() {
  const location = useLocation();
  return <span data-testid="author-target">{location.pathname + location.search}</span>;
}
it('opens the author with the source account without selecting the note', () => {
  const onChoose = vi.fn();
  render(
    <MemoryRouter>
      <article onClick={onChoose}>
        <AuthorLink userID="aaaaaaaaaaaaaaaaaaaaaaaa" name="作者" accountID="account with spaces" />
      </article>
      <Location />
    </MemoryRouter>,
  );
  fireEvent.click(screen.getByRole('link', { name: '查看用户空间：作者' }));
  expect(screen.getByTestId('author-target')).toHaveTextContent(
    '/users?user=aaaaaaaaaaaaaaaaaaaaaaaa&account=account+with+spaces',
  );
  expect(onChoose).not.toHaveBeenCalled();
});
it('keeps unknown author identities as noninteractive text', () => {
  render(
    <MemoryRouter>
      {/* A bare Kuaishou author id is ID-shaped too, so "unknown" has to be a
          value that cannot be one on either platform. */}
      <AuthorLink userID="未知作者" name="作者" />
    </MemoryRouter>,
  );
  expect(screen.getByText('作者')).toBeInTheDocument();
  expect(screen.queryByRole('link')).not.toBeInTheDocument();
});
