import {
  useCallback,
  useEffect,
  useMemo,
  useState,
  useSyncExternalStore,
  type ReactNode,
} from 'react';
import { App as AntApp, ConfigProvider, theme } from 'antd';
import zhCN from 'antd/locale/zh_CN';
import { ThemeMode } from '@/shared/contracts';
import { ThemeContext } from './context';
import { mirrorThemePreference, resolveDark } from './preferences';
import { TITLEBAR_HEIGHT } from '../shell/window-chrome';

const mediaQuery = '(prefers-color-scheme: dark)';
const getSystemDark = () => window.matchMedia(mediaQuery).matches;
const serverDark = () => false;

export function ThemeProvider({
  mode: savedMode,
  children,
}: {
  mode: ThemeMode;
  children: ReactNode;
}) {
  const [previewMode, setPreviewMode] = useState<ThemeMode>();
  const mode = previewMode ?? savedMode;
  const subscribe = useCallback(
    (notify: () => void) => {
      if (mode !== ThemeMode.ThemeSystem) return () => undefined;
      const query = window.matchMedia(mediaQuery);
      query.addEventListener('change', notify);
      return () => query.removeEventListener('change', notify);
    },
    [mode],
  );
  const systemDark = useSyncExternalStore(subscribe, getSystemDark, serverDark);
  const dark = resolveDark(mode, systemDark);
  const clearPreview = useCallback(() => setPreviewMode(undefined), []);
  const value = useMemo(
    () => ({ mode, dark, preview: setPreviewMode, clearPreview }),
    [mode, dark, clearPreview],
  );

  useEffect(() => {
    document.documentElement.dataset.theme = dark ? 'dark' : 'light';
    document.documentElement.style.colorScheme = dark ? 'dark' : 'light';
    document.documentElement.style.setProperty('--titlebar-height', TITLEBAR_HEIGHT + 'px');
  }, [dark]);
  useEffect(() => {
    mirrorThemePreference(savedMode);
  }, [savedMode]);

  return (
    <ThemeContext value={value}>
      <ConfigProvider
        locale={zhCN}
        popupOverflow="scroll"
        getPopupContainer={(trigger) =>
          !trigger || trigger === document.body || trigger === document.documentElement
            ? document.body
            : // The modal shell ignores pointer events; its content accepts them.
              trigger.closest<HTMLElement>('.ant-modal-container, [role="dialog"]') ||
              document.getElementById('workspace-popups') ||
              document.body
        }
        drawer={{ styles: { root: { top: TITLEBAR_HEIGHT } } }}
        modal={{ styles: { wrapper: { top: TITLEBAR_HEIGHT }, mask: { top: TITLEBAR_HEIGHT } } }}
        image={{ styles: { popup: { root: { top: TITLEBAR_HEIGHT } } } }}
        theme={{
          algorithm: dark ? theme.darkAlgorithm : theme.defaultAlgorithm,
          token: {
            colorPrimary: '#4F6BFF',
            borderRadius: 10,
            fontSize: 14,
            fontFamily: '"Segoe UI", "Microsoft YaHei", system-ui, sans-serif',
            colorBgLayout: dark ? '#000000' : '#F6F7FB',
            ...(dark
              ? {
                  colorBgBase: '#000000',
                  colorBgContainer: '#111113',
                  colorBgElevated: '#171719',
                  colorBorderSecondary: '#29292c',
                }
              : {}),
          },
          components: { Menu: { itemBorderRadius: 8 }, Button: { controlHeight: 36 } },
        }}
      >
        <AntApp
          className="application-root"
          message={{ top: TITLEBAR_HEIGHT + 8 }}
          notification={{ top: TITLEBAR_HEIGHT + 16 }}
        >
          {children}
        </AntApp>
      </ConfigProvider>
    </ThemeContext>
  );
}
