"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { MessageSquarePlus } from "lucide-react";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { adminMessagesPath } from "@/lib/admin-paths";
import { STAFF_ROLE_LABELS } from "@/lib/admin-roles";
import {
  type ChatContact,
  chatContactsKey,
  chatThreadRefKey,
  fetchChatContacts,
  openDirectThread,
} from "@/lib/admin-chat";

const DEBOUNCE_MS = 300;

// Nút "Nhắn tin": tìm cán bộ trong danh bạ (debounce 300ms), chọn thì mở / tạo thread 1-1 rồi chuyển tới đó.
export function ChatNewDirectDialog() {
  const router = useRouter();
  const queryClient = useQueryClient();
  const [open, setOpen] = useState(false);
  const [input, setInput] = useState("");
  const [q, setQ] = useState("");

  useEffect(() => {
    const timer = setTimeout(() => setQ(input.trim()), DEBOUNCE_MS);
    return () => clearTimeout(timer);
  }, [input]);

  const contacts = useQuery({
    queryKey: chatContactsKey(q),
    queryFn: () => fetchChatContacts(q),
    enabled: open,
    retry: false,
  });

  const openThread = useMutation({
    mutationFn: (contact: ChatContact) => openDirectThread(contact.id ?? 0),
    onSuccess: (thread) => {
      // Thread mới chưa có tin nên chưa nằm trong danh sách: lưu sẵn tên để khung trò chuyện có tiêu đề.
      if (thread.id) queryClient.setQueryData(chatThreadRefKey(thread.id), thread);
      handleOpenChange(false);
      router.push(adminMessagesPath(thread.id));
    },
    onError: (err) => toast.error(err.message),
  });

  // Đóng hộp thoại thì xoá ô tìm kiếm để lần mở sau bắt đầu sạch.
  function handleOpenChange(next: boolean) {
    setOpen(next);
    if (!next) {
      setInput("");
      setQ("");
    }
  }

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogTrigger
        render={
          <Button size="sm">
            <MessageSquarePlus />
            Nhắn tin
          </Button>
        }
      />
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Nhắn tin cho cán bộ</DialogTitle>
          <DialogDescription>Tìm theo họ tên hoặc email, chọn một người để bắt đầu trò chuyện.</DialogDescription>
        </DialogHeader>
        <Input
          value={input}
          onChange={(e) => setInput(e.target.value)}
          placeholder="Tìm cán bộ…"
          aria-label="Tìm cán bộ"
          autoFocus
        />
        <div className="flex max-h-72 flex-col overflow-y-auto" aria-live="polite">
          {contacts.isPending && <Skeleton className="h-24" />}
          {contacts.error && <p className="text-destructive text-sm">{contacts.error.message}</p>}
          {contacts.data?.length === 0 && (
            <p className="text-muted-foreground p-2 text-sm">Không tìm thấy cán bộ nào.</p>
          )}
          {contacts.data?.map((c) => (
            <button
              key={c.id}
              type="button"
              disabled={openThread.isPending}
              onClick={() => openThread.mutate(c)}
              className="hover:bg-muted flex flex-col items-start rounded-lg px-2 py-2 text-left text-sm disabled:opacity-50"
            >
              <span className="font-medium">{c.full_name}</span>
              <span className="text-muted-foreground text-xs">
                {c.email} · {c.role ? STAFF_ROLE_LABELS[c.role] : ""}
                {c.department_name && ` · ${c.department_name}`}
              </span>
            </button>
          ))}
        </div>
      </DialogContent>
    </Dialog>
  );
}
