import { Platform, ThemeMode } from './index';

export const themeModeLabels: Record<ThemeMode, string> = {
  [ThemeMode.ThemeUnknown]: '未知',
  [ThemeMode.ThemeSystem]: '跟随系统',
  [ThemeMode.ThemeLight]: '浅色',
  [ThemeMode.ThemeDark]: '深色',
};

export const platformLabels: Record<Platform, string> = {
  [Platform.Unknown]: '未知平台',
  [Platform.XHS]: '小红书',
  [Platform.Kuaishou]: '快手',
  [Platform.Douyin]: '抖音',
};

/** Short label for dense rows such as the note library. */
export const platformShortLabels: Record<Platform, string> = {
  [Platform.Douyin]: '抖音',
  [Platform.Unknown]: '未知',
  [Platform.XHS]: '小红书',
  [Platform.Kuaishou]: '快手',
};

/** Platforms a user can add an account for, in display order. */
export const selectablePlatforms = [Platform.XHS, Platform.Kuaishou, Platform.Douyin] as const;

/** What the user has to copy for each platform's account form. */
export const platformCookieHints: Record<Platform, string> = {
  [Platform.Unknown]: '',
  [Platform.Douyin]:
    '在 www.douyin.com 登录后复制接口请求头中的完整 Cookie，需要包含 sessionid 和 UIFID。',
  [Platform.XHS]: '在浏览器登录小红书，复制请求头中的 Cookie，需要包含 a1 和 web_session。',
  [Platform.Kuaishou]:
    '在 www.kuaishou.com 登录后复制 Cookie，需要包含 kuaishou.server.webday7_st；想要图集再登录一次直播站。',
};
