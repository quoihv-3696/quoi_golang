"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { SendHorizontal } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { Button } from "@/components/ui/button";
import { CHAT_THREADS_KEY, chatMessagesKey, isNoAccess, sendChatMessage, sendErrorMessage } from "@/lib/admin-chat";
import { insertOwnMessage } from "@/lib/chat-message-cache";
import { goTrimSpace, NOTE_MAX, runeCount } from "@/lib/text-length";

const TEXTAREA_CLASS =
  "max-h-40 min-h-10 w-full field-sizing-content resize-none rounded-lg border border-input bg-transparent px-2.5 py-2 text-base outline-none transition-colors placeholder:text-muted-foreground focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:border-destructive aria-invalid:ring-3 aria-invalid:ring-destructive/20 md:text-sm dark:bg-input/30";

// Ô soạn tin: Enter gửi, Shift+Enter xuống dòng (đang gõ IME thì Enter chỉ chốt chữ). Đếm theo rune sau trim như server.
export function ChatComposer({ threadId }: { threadId: number }) {
  const queryClient = useQueryClient();
  const [text, setText] = useState("");
  const [error, setError] = useState<string>();
  const input = useRef<HTMLTextAreaElement>(null);
  const composing = useRef(false);
  const count = runeCount(text);
  const overLimit = count > NOTE_MAX;

  const send = useMutation({
    mutationFn: (body: string) => sendChatMessage(threadId, body),
    onSuccess: (message) => {
      setText("");
      insertOwnMessage(queryClient, threadId, message); // chèn từ kết quả POST, không tải lại các trang tin
      void queryClient.invalidateQueries({ queryKey: CHAT_THREADS_KEY });
    },
    onError: (err) => {
      setError(sendErrorMessage(err));
      // Mất quyền: reset tin của thread (chỉ tải trang đầu) để khung trò chuyện chuyển sang thông báo không có quyền.
      if (isNoAccess(err)) void queryClient.resetQueries({ queryKey: chatMessagesKey(threadId), exact: true });
    },
  });

  // Ô bị khóa lúc gửi nên mất focus: trả lại để gõ tiếp ngay.
  useEffect(() => {
    if (!send.isPending) input.current?.focus();
  }, [send.isPending]);

  function submit() {
    if (send.isPending || count === 0 || overLimit) return;
    setError(undefined);
    send.mutate(goTrimSpace(text));
  }

  return (
    <form
      className="flex flex-col gap-1 border-t p-3"
      onSubmit={(e) => {
        e.preventDefault();
        submit();
      }}
    >
      <div className="flex items-end gap-2">
        <textarea
          ref={input}
          value={text}
          rows={1}
          disabled={send.isPending}
          aria-label="Nội dung tin nhắn"
          aria-invalid={overLimit || !!error}
          aria-describedby="chat-composer-hint"
          placeholder="Nhập tin nhắn…"
          className={TEXTAREA_CLASS}
          onChange={(e) => {
            setText(e.target.value);
            setError(undefined);
          }}
          onCompositionStart={() => (composing.current = true)}
          onCompositionEnd={() => (composing.current = false)}
          onKeyDown={(e) => {
            // keyCode 229: Safari báo Enter chốt IME sau compositionend.
            if (e.key !== "Enter" || e.shiftKey || composing.current || e.nativeEvent.isComposing) return;
            if (e.keyCode === 229) return;
            e.preventDefault();
            submit();
          }}
        />
        <Button type="submit" size="icon" aria-label="Gửi" disabled={send.isPending || count === 0 || overLimit}>
          <SendHorizontal />
        </Button>
      </div>
      <div id="chat-composer-hint" className="flex items-start justify-between gap-2 text-xs">
        <div className="min-w-0">
          <p role="alert" className="text-destructive">
            {error ?? (overLimit ? `Tin nhắn tối đa ${NOTE_MAX} ký tự.` : "")}
          </p>
          <p className="text-muted-foreground">Enter để gửi · Shift+Enter xuống dòng</p>
        </div>
        <span className={overLimit ? "text-destructive shrink-0" : "text-muted-foreground shrink-0"}>
          {count}/{NOTE_MAX}
        </span>
      </div>
    </form>
  );
}
