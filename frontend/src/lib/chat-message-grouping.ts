import { formatDate, vietnamDate, vietnamDayOf } from "@/lib/activity-logs";
import type { ChatMessage } from "@/lib/admin-chat";

// Hai tin liên tiếp của cùng người gửi cách nhau không quá khoảng này thì dính vào cùng một cụm.
export const CHAT_GROUP_GAP_MS = 30_000;

export type ChatMessageRow = {
  message: ChatMessage;
  // Nhãn gạch ngang đặt TRƯỚC tin này: có ở tin đầu danh sách và ở tin đầu tiên của một ngày mới (giờ Việt Nam).
  // Cách tin trước quá 24h thì chắc chắn đã sang ngày khác nên quy tắc theo ngày bao luôn trường hợp đó.
  dayLabel?: string;
  startsGroup: boolean; // tin đầu cụm: hiện tên người gửi, cách cụm trước một khoảng
  endsGroup: boolean; // tin cuối cụm
};

function dayLabel(day: string): string {
  if (day === vietnamDate(0)) return "Hôm nay";
  if (day === vietnamDate(-1)) return "Hôm qua";
  return formatDate(day);
}

// groupChatMessages chia danh sách tin (cũ -> mới) thành cụm kiểu ứng dụng nhắn tin: cùng người gửi, cùng ngày, mỗi
// tin cách tin trước không quá CHAT_GROUP_GAP_MS. Gạch ngang ngày luôn cắt cụm.
export function groupChatMessages(messages: ChatMessage[]): ChatMessageRow[] {
  const rows: ChatMessageRow[] = [];
  let prevDay = "";
  messages.forEach((m, i) => {
    const day = m.created_at ? vietnamDayOf(m.created_at) : prevDay;
    const prev = messages[i - 1];
    const newDay = i === 0 || day !== prevDay;
    const gap = prev?.created_at && m.created_at ? Date.parse(m.created_at) - Date.parse(prev.created_at) : Infinity;
    const startsGroup = newDay || prev?.sender_id !== m.sender_id || gap > CHAT_GROUP_GAP_MS;
    if (startsGroup && rows.length > 0) rows[rows.length - 1].endsGroup = true;
    rows.push({ message: m, dayLabel: newDay && day ? dayLabel(day) : undefined, startsGroup, endsGroup: false });
    prevDay = day;
  });
  if (rows.length > 0) rows[rows.length - 1].endsGroup = true;
  return rows;
}
