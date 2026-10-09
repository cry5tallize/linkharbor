import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { Layout } from 'antd';
import { Outlet, useLocation, useNavigation, useNavigationType, useNavigate } from 'react-router';
import { Sidebar } from './Sidebar';
import { useDelayedBusy } from '@/shared/hooks/use-delayed-busy';
import { rememberPage } from '../navigation-state';
import { TitleBar } from './TitleBar';
import { recordNavigation, useNavigationSession } from './navigation-session';
import { NoteEventSync } from '@/features/notes/NoteEventSync';
import { ReparseMessageSync } from '@/features/notes/ReparseMessageSync';

const scrollPositions = new Map<string, number>();

export function AppShell() {
  const [collapsed, setCollapsed] = useState(() => {
    try {
      return localStorage.getItem('xhs.sidebar.collapsed') === 'true';
    } catch {
      return false;
    }
  });
  useEffect(() => {
    try {
      localStorage.setItem('xhs.sidebar.collapsed', String(collapsed));
    } catch {
      /* Preference storage is optional. */
    }
  }, [collapsed]);
  const location = useLocation();
  const navigate = useNavigate();
  const navigationType = useNavigationType();
  const appHistory = useNavigationSession();
  useEffect(() => {
    recordNavigation(
      { key: location.key, pathname: location.pathname, search: location.search },
      navigationType,
    );
  }, [location.key, location.pathname, location.search, navigationType]);
  useEffect(() => {
    rememberPage(location.pathname, location.search);
  }, [location.pathname, location.search]);
  const navigation = useNavigation();
  const showLoading = useDelayedBusy(navigation.state !== 'idle');
  const content = useRef<HTMLDivElement>(null);
  const scrollKey =
    location.pathname === '/users' ? location.pathname + location.search : location.pathname;
  useLayoutEffect(() => {
    const element = content.current;
    if (!element) return;
    const frame = requestAnimationFrame(() => {
      element.scrollTop = scrollPositions.get(scrollKey) || 0;
    });
    return () => {
      cancelAnimationFrame(frame);
      scrollPositions.set(scrollKey, element.scrollTop);
      if (scrollPositions.size > 64) scrollPositions.delete(scrollPositions.keys().next().value!);
    };
  }, [scrollKey]);
  return (
    <Layout className="desktop-shell">
      <NoteEventSync />
      <ReparseMessageSync />
      <TitleBar
        collapsed={collapsed}
        onToggleSidebar={() => setCollapsed(!collapsed)}
        canGoBack={appHistory.index > 0}
        canGoForward={appHistory.index >= 0 && appHistory.index < appHistory.entries.length - 1}
        onBack={() => void navigate(-1)}
        onForward={() => void navigate(1)}
      />
      <Layout className="desktop-body">
        <Layout.Sider className="app-sidebar" width={232} collapsedWidth={76} collapsed={collapsed}>
          <Sidebar collapsed={collapsed} />
        </Layout.Sider>
        <Layout>
          <Layout.Content
            ref={content}
            className="page-content"
            aria-busy={navigation.state !== 'idle'}
          >
            {showLoading && <div className="route-loading" />}
            <Outlet />
          </Layout.Content>
        </Layout>
      </Layout>
      <div id="workspace-popups" />
    </Layout>
  );
}
