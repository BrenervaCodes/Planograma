import React from "react";
import { cn } from "@/lib/utils";

const variants = {
  default: "bg-blue-600 text-white hover:bg-blue-700 border-transparent",
  destructive: "bg-red-600 text-white hover:bg-red-700 border-transparent",
  outline: "bg-white text-gray-700 border-gray-200 hover:bg-gray-50",
  secondary: "bg-gray-100 text-gray-900 border-transparent hover:bg-gray-200",
  ghost: "bg-transparent text-gray-700 border-transparent hover:bg-gray-100",
};

const sizes = {
  default: "h-10 px-4 py-2",
  sm: "h-9 px-3",
  icon: "h-10 w-10",
};

export const Button = React.forwardRef(
  ({ className, variant = "default", size = "default", type = "button", ...props }, ref) => (
    <button
      ref={ref}
      type={type}
      className={cn(
        "inline-flex items-center justify-center gap-2 rounded-lg border text-sm font-medium transition-colors disabled:pointer-events-none disabled:opacity-50",
        variants[variant] || variants.default,
        sizes[size] || sizes.default,
        className
      )}
      {...props}
    />
  )
);

Button.displayName = "Button";
