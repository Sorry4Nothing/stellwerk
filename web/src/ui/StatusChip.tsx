import type { Status } from '../api/types';
import { STATUS_NAMEN, STATUS_TON } from './status';

const TON = { neutral: '', akzent: ' chip-akzent', blau: ' chip-blau', gruen: ' chip-gruen' };

export function StatusChip({ status }: { status: Status }) {
  return <span className={`chip${TON[STATUS_TON[status]]}`}>{STATUS_NAMEN[status]}</span>;
}
