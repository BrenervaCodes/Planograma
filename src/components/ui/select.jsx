import { cn } from "@/lib/utils";

export function Select({ value, onValueChange, children }) {
  const options = [];
  const collect = (node) => {
    if (!node) return;
    if (Array.isArray(node)) return node.forEach(collect);
    if (node.type === SelectItem) options.push(node.props);
    if (node.props?.children) collect(node.props.children);
  };
  collect(children);

  return (
    <select
      value={value || ""}
      onChange={(e) => onValueChange?.(e.target.value)}
      className="w-full rounded-lg border border-gray-200 bg-white px-3 py-2 text-sm outline-none focus:border-blue-400 focus:ring-2 focus:ring-blue-100"
    >
      {options.map((option) => (
        <option key={option.value} value={option.value}>
          {option.children}
        </option>
      ))}
    </select>
  );
}

export function SelectTrigger({ className = "", children }) {
  return <div className={cn(className)}>{children}</div>;
}

export function SelectValue({ placeholder }) {
  return null;
}

export function SelectContent({ children }) {
  return <>{children}</>;
}

export function SelectItem({ value, children }) {
  return <option value={value}>{children}</option>;
}
