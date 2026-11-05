"use client";

import { useState } from "react";

import { ForwardDialog } from "@/components/applications/actions/forward-dialog";
import { NoteActionDialog, type NoteAction } from "@/components/applications/actions/note-action-dialog";
import { ResponseUploadDialog } from "@/components/applications/actions/response-upload-dialog";
import { Button } from "@/components/ui/button";
import type { ApplicationAction } from "@/lib/admin-application-actions";

// Thứ tự cố định của các nút; chỉ hiện nút có trong allowed_actions (nguồn duy nhất do server quyết định).
const BUTTONS: { action: ApplicationAction; label: string; destructive?: boolean }[] = [
  { action: "forward", label: "Chuyển hồ sơ" },
  { action: "request_supplement", label: "Yêu cầu bổ sung" },
  { action: "reject", label: "Từ chối", destructive: true },
  { action: "approve", label: "Duyệt" },
  { action: "return_result", label: "Trả kết quả" },
  { action: "upload_response", label: "Tải tài liệu phản hồi" },
];

type Props = { id: number; assigneeId?: number; allowed: readonly ApplicationAction[] };

export function ApplicationActionBar({ id, assigneeId, allowed }: Props) {
  const [active, setActive] = useState<ApplicationAction | null>(null);
  const visible = BUTTONS.filter((b) => allowed.includes(b.action));
  if (visible.length === 0) return null;

  const close = (open: boolean) => !open && setActive(null);
  const noteAction = active && active !== "forward" && active !== "upload_response" ? (active as NoteAction) : null;
  return (
    <>
      <div role="toolbar" aria-label="Thao tác hồ sơ" className="flex flex-wrap gap-2">
        {visible.map((b) => (
          <Button
            key={b.action}
            type="button"
            variant={b.destructive ? "destructive" : b.action === "forward" ? "outline" : "default"}
            onClick={() => setActive(b.action)}
          >
            {b.label}
          </Button>
        ))}
      </div>
      {/* Chỉ dựng dialog đang mở: mỗi lần mở là một form mới, không giữ chữ đã nhập lần trước. */}
      {active === "forward" && <ForwardDialog id={id} assigneeId={assigneeId} open onOpenChange={close} />}
      {active === "upload_response" && <ResponseUploadDialog id={id} open onOpenChange={close} />}
      {noteAction && <NoteActionDialog action={noteAction} id={id} open onOpenChange={close} />}
    </>
  );
}
