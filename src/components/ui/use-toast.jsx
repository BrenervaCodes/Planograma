import { createContext, useContext, useMemo, useState } from "react";

const ToastContext = createContext(null);

export function ToastProvider({ children }) {
  const [toasts, setToasts] = useState([]);

  const api = useMemo(() => ({
    toast({ title, variant }) {
      const id = crypto.randomUUID();
      setToasts((items) => [...items, { id, title, variant }]);
      setTimeout(() => setToasts((items) => items.filter((item) => item.id !== id)), 2600);
    },
  }), []);

  return (
    <ToastContext.Provider value={api}>
      {children}
      <div className="fixed bottom-4 right-4 z-[60] space-y-2">
        {toasts.map((toast) => (
          <div
            key={toast.id}
            className={`rounded-lg px-4 py-3 text-sm font-medium shadow-lg ${
              toast.variant === "destructive" ? "bg-red-600 text-white" : "bg-gray-950 text-white"
            }`}
          >
            {toast.title}
          </div>
        ))}
      </div>
    </ToastContext.Provider>
  );
}

export function useToast() {
  return useContext(ToastContext) || { toast: () => {} };
}
