import { render, screen } from '@testing-library/react';
import { MemoryRouter, Routes, Route, useLocation } from 'react-router';
import { expect, it } from 'vitest';
import { LegacyHistoryRedirect } from './LegacyHistoryRedirect';
function Target() {
  const location = useLocation();
  return <span>{location.pathname + location.search}</span>;
}
it('redirects old history locations without losing file, time or state filters', async () => {
  render(
    <MemoryRouter initialEntries={['/history?task=note&file=photo&state=6&since=100&until=200']}>
      <Routes>
        <Route path="/history" element={<LegacyHistoryRedirect />} />
        <Route path="/downloads" element={<Target />} />
      </Routes>
    </MemoryRouter>,
  );
  expect(
    await screen.findByText(
      '/downloads?task=note&file=photo&state=6&since=100&until=200&group=finished',
    ),
  ).toBeInTheDocument();
});
