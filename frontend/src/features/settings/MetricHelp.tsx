import { InfoCircleOutlined } from '@ant-design/icons';
import { SafeTooltip as Tooltip } from '@/shared/components/SafeTooltip';

export function MetricHelp({ label, explanation }: { label: string; explanation: string }) {
  return (
    <span className="monitoring-metric-label">
      <span>{label}</span>
      <Tooltip title={explanation} trigger={['hover', 'focus', 'click']}>
        <button type="button" className="monitoring-help" aria-label={`说明：${label}`}>
          <InfoCircleOutlined aria-hidden="true" />
        </button>
      </Tooltip>
    </span>
  );
}
