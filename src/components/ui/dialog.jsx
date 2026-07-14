import { X } from "lucide-react";
import { Button } from "./button";

export function Dialog({ open, onOpenChange, children }) {
  if (!open) return null;
  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4" onMouseDown={() => onOpenChange?.(false)}>
      <div onMouseDown={(e) => e.stopPropagation()}>{children}</div>
    </div>
  );
}

export function DialogContent({ className = "", children }) {
  return (
    <div className={`relative w-[calc(100vw-2rem)] rounded-xl border border-gray-200 bg-white p-5 shadow-2xl ${className}`}>
      {children}
    </div>
  );
}

export function DialogHeader({ children }) {
  return <div className="mb-3 pr-8">{children}</div>;
}

export function DialogTitle({ children }) {
  return <h2 className="text-lg font-semibold">{children}</h2>;
}

export function DialogCloseButton({ onClick }) {
  return (
    <Button variant="ghost" size="icon" className="absolute right-3 top-3 h-8 w-8" onClick={onClick}>
      <X className="h-4 w-4" />
    </Button>
  );
}
