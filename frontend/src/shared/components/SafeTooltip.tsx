import { Tooltip, type TooltipProps } from 'antd';
export function SafeTooltip(props: TooltipProps) {
  return <Tooltip placement="bottom" {...props} />;
}
