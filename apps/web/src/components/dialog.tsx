import type { ReactNode } from "react";

export function Dialog({
  title,
  children,
  busy = false,
  onClose,
}: {
  title: string;
  children: ReactNode;
  busy?: boolean;
  onClose: () => void;
}) {
  return (
    <pl-dialog
      open
      variant="sheet"
      className="modal"
      closable
      onpl-cancel={(event) => {
        if (busy) event.preventDefault();
      }}
      onpl-close={(event) => {
        if (event.detail.reason === "user") onClose();
      }}
    >
      <h2 slot="title">{title}</h2>
      {children}
    </pl-dialog>
  );
}
