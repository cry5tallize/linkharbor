import { Button, Input, Popover } from 'antd';
import { SafeTooltip as Tooltip } from '@/shared/components/SafeTooltip';
import { isUserID, userSpaceTarget } from '@/shared/navigation/user-space-target';
import { primeUserEntry } from '@/features/users/state';
import {
  ArrowLeftOutlined,
  ArrowRightOutlined,
  BorderOutlined,
  CloseOutlined,
  CopyOutlined,
  MenuFoldOutlined,
  MenuUnfoldOutlined,
  MinusOutlined,
  UserOutlined,
} from '@ant-design/icons';
import { useLocation, useNavigate } from 'react-router';
import { routeTitle } from './route-metadata';
import {
  closeWindow,
  isWindowMaximised,
  maximizeWindow,
  minimizeWindow,
  subscribeWindowState,
} from '@/shared/bridge';
import { useEffect, useRef, useState } from 'react';
import { TITLEBAR_HEIGHT, TITLEBAR_Z_INDEX_OFFSET } from './window-chrome';
import { theme } from 'antd';
import { useWindowNavigationBlocked } from '@/shared/overlay-state';

export function TitleBar({
  collapsed,
  onToggleSidebar,
  canGoBack,
  canGoForward,
  onBack,
  onForward,
}: {
  collapsed: boolean;
  onToggleSidebar: () => void;
  canGoBack: boolean;
  canGoForward: boolean;
  onBack: () => void;
  onForward: () => void;
}) {
  const location = useLocation();
  const blocked = useWindowNavigationBlocked();
  const navigate = useNavigate();
  const [userInput, setUserInput] = useState('');
  const [userError, setUserError] = useState('');
  const [userOpen, setUserOpen] = useState('');
  function openUser() {
    const value = userInput.trim();
    let id = value;
    if (!isUserID(value)) {
      try {
        const url = new URL(value);
        if (
          !['https:', 'http:'].includes(url.protocol) ||
          !(url.hostname === 'xiaohongshu.com' || url.hostname.endsWith('.xiaohongshu.com')) ||
          !/^\/user\/profile\/[a-f\d]{24}\/?$/i.test(url.pathname)
        )
          throw new Error();
        id = url.pathname.split('/')[3];
      } catch {
        setUserError('请输入完整用户主页链接或24位用户 ID');
        return;
      }
    }
    id = id.toLowerCase();
    primeUserEntry(id, value);
    setUserError('');
    setUserOpen('');
    void navigate(userSpaceTarget(id));
  }
  const { token } = theme.useToken();
  const [maximised, setMaximised] = useState(false);
  const toggling = useRef(false);
  useEffect(() => {
    let mounted = true;
    const sync = () => {
      void isWindowMaximised()
        .then((value) => {
          if (mounted) setMaximised(value);
        })
        .catch(console.error);
    };
    sync();
    const off = subscribeWindowState(sync);
    return () => {
      mounted = false;
      off();
    };
  }, []);
  const toggleMaximise = async () => {
    if (toggling.current) return;
    toggling.current = true;
    try {
      await maximizeWindow();
      setMaximised(await isWindowMaximised());
    } catch (error) {
      console.error(error);
    } finally {
      toggling.current = false;
    }
  };
  return (
    <header
      className="titlebar"
      onDoubleClick={(event) => {
        if (
          !(event.target instanceof Element) ||
          event.target.closest('.no-drag, button, a, input, [role="button"]')
        )
          return;
        event.preventDefault();
        void toggleMaximise();
      }}
      style={{
        position: 'relative',
        zIndex: token.zIndexPopupBase + TITLEBAR_Z_INDEX_OFFSET,
        height: TITLEBAR_HEIGHT,
        background: token.colorBgContainer,
        borderBottom: `1px solid ${token.colorBorderSecondary}`,
      }}
    >
      <div className="titlebar-leading">
        <Tooltip title={collapsed ? '展开导航' : '收起导航'}>
          <Button
            type="text"
            className="no-drag"
            disabled={blocked}
            aria-label={collapsed ? '展开导航' : '收起导航'}
            icon={collapsed ? <MenuUnfoldOutlined /> : <MenuFoldOutlined />}
            onClick={onToggleSidebar}
          />
        </Tooltip>
        <div className="titlebar-history">
          <Tooltip title="后退">
            <Button
              type="text"
              className="no-drag"
              aria-label="后退"
              icon={<ArrowLeftOutlined />}
              disabled={blocked || !canGoBack}
              onClick={onBack}
            />
          </Tooltip>
          <Tooltip title="前进">
            <Button
              type="text"
              className="no-drag"
              aria-label="前进"
              icon={<ArrowRightOutlined />}
              disabled={blocked || !canGoForward}
              onClick={onForward}
            />
          </Tooltip>
        </div>
        <h1 className="titlebar-label">{routeTitle(location.pathname)}</h1>
      </div>
      <div className="titlebar-drag-space" aria-hidden="true" />
      <div className="titlebar-actions no-drag">
        <Popover
          title="打开用户空间"
          trigger="click"
          placement="bottomRight"
          open={userOpen === location.key && !blocked}
          onOpenChange={(open) => setUserOpen(open ? location.key : '')}
          zIndex={token.zIndexPopupBase + TITLEBAR_Z_INDEX_OFFSET + 100}
          content={
            <form
              className="titlebar-user-form"
              onSubmit={(event) => {
                event.preventDefault();
                openUser();
              }}
            >
              <Input
                aria-label="快速打开用户链接或ID"
                placeholder="用户主页链接或用户 ID"
                value={userInput}
                onChange={(event) => {
                  setUserInput(event.target.value);
                  setUserError('');
                }}
                maxLength={8192}
              />
              {userError && <span role="alert">{userError}</span>}
              <Button type="primary" htmlType="submit" icon={<UserOutlined />}>
                打开
              </Button>
            </form>
          }
        >
          <Tooltip title="打开用户空间" placement="bottom">
            <Button
              type="text"
              aria-label="打开用户空间"
              disabled={blocked}
              icon={<UserOutlined />}
            />
          </Tooltip>
        </Popover>
        <Tooltip title="最小化">
          <Button
            type="text"
            aria-label="最小化"
            icon={<MinusOutlined />}
            onClick={() => void minimizeWindow().catch(console.error)}
          />
        </Tooltip>
        <Tooltip title={maximised ? '还原' : '最大化'}>
          <Button
            type="text"
            aria-label={maximised ? '还原' : '最大化'}
            icon={maximised ? <CopyOutlined /> : <BorderOutlined />}
            onClick={() => void toggleMaximise()}
          />
        </Tooltip>
        <Tooltip title="关闭">
          <Button
            className="close-window"
            type="text"
            aria-label="关闭"
            icon={<CloseOutlined />}
            onClick={() => void closeWindow().catch(console.error)}
          />
        </Tooltip>
      </div>
    </header>
  );
}
