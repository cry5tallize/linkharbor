import { Navigate, useLocation } from 'react-router';
export function LegacyHistoryRedirect() {
  const location = useLocation();
  const params = new URLSearchParams(location.search);
  params.set('group', 'finished');
  return <Navigate replace to={'/downloads?' + params.toString()} />;
}
