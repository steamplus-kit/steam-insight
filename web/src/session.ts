/**
 * 一次游玩会话（Steam 客户端自己不保存的那部分历史）。
 */
export interface Session {
  /** 游戏的应用 ID。 */
  appId: number;
  /** 开始时间（unix 毫秒）。 */
  start: number;
  /** 结束时间（unix 毫秒）。 */
  end: number;
  /** 来源：process（本机进程扫描）/ api（Web API 推断）/ manual（手动补录）。 */
  source: 'process' | 'api' | 'manual';
  /** 备注（可空）。 */
  note?: string;
}

/** 会话时长（分钟，向下取整）。 */
export function sessionMinutes(s: Session): number {
  const d = s.end - s.start;
  return d < 0 ? 0 : Math.floor(d / 60_000);
}
