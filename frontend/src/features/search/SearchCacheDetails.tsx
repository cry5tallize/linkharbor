import { Button } from 'antd';
import { SafeTooltip as Tooltip } from '@/shared/components/SafeTooltip';
import { DatabaseOutlined } from '@ant-design/icons';
import { useNavigate } from 'react-router';
import type { SearchPage } from '@/shared/contracts';
import { formatTime } from '@/features/notes/labels';

export function SearchCacheDetails({ localHits, page }: { localHits: number; page: SearchPage }) {
  const navigate = useNavigate();
  return (
    <Tooltip
      title={
        '缓存指标 · 当前页获取于 ' +
        formatTime(page.fetched_at_ms) +
        ' · 本次本地切页 ' +
        localHits +
        ' 次'
      }
    >
      <Button
        type="text"
        size="small"
        icon={<DatabaseOutlined />}
        aria-label="查看搜索缓存指标"
        onClick={() => void navigate('/settings?section=cache')}
      />
    </Tooltip>
  );
}
