export function routeTitle(pathname: string) {
  if (pathname === '/' || pathname === '') return '工作空间';
  if (pathname === '/parse') return '解析笔记';
  if (pathname.startsWith('/parse/collections/')) return '解析结果';
  if (pathname === '/search') return '搜索笔记';
  if (pathname === '/users') return '用户空间';
  if (pathname === '/notes') return '笔记库';
  if (pathname.startsWith('/notes/')) return '笔记详情';
  if (pathname === '/downloads') return '下载任务';
  if (pathname === '/library') return '本地空间';
  if (pathname === '/history') return '下载任务';
  if (pathname === '/accounts') return '账号管理';
  if (pathname === '/settings') return '设置';
  return '工作空间';
}
