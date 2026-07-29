import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";

/**
 * Campo de formulario com label e erro.
 *
 * ⚠️ Declarado no **nivel do modulo**, de proposito. Declarar um componente dentro
 * do corpo da pagina (`function Page() { const Field = () => ... }`) faz o React ver
 * um tipo novo a cada render, desmontar e remontar o `<input>`, e o foco se perde a
 * cada tecla digitada. E o bug B2 do PLANEJAMENTO.md, que ainda existe nas telas de
 * dominio (Stores.jsx, Equipment.jsx, Products.jsx).
 */
export function FormField({
  id,
  label,
  type = "text",
  value,
  onChange,
  error,
  hint,
  autoComplete,
  autoFocus = false,
  required = false,
  disabled = false,
  placeholder,
}) {
  const describedBy = error ? `${id}-error` : hint ? `${id}-hint` : undefined;

  return (
    <div className="space-y-1.5">
      <Label htmlFor={id}>{label}</Label>
      <Input
        id={id}
        name={id}
        type={type}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        autoComplete={autoComplete}
        autoFocus={autoFocus}
        required={required}
        disabled={disabled}
        placeholder={placeholder}
        aria-invalid={error ? "true" : undefined}
        aria-describedby={describedBy}
        className={error ? "border-red-300 focus:border-red-400 focus:ring-red-100" : undefined}
      />
      {error ? (
        <p id={`${id}-error`} className="text-xs font-medium text-red-600">
          {error}
        </p>
      ) : hint ? (
        <p id={`${id}-hint`} className="text-xs text-gray-500">
          {hint}
        </p>
      ) : null}
    </div>
  );
}

/** Erro geral do formulario, acima dos campos. */
export function FormAlert({ children }) {
  if (!children) return null;
  return (
    <div role="alert" className="rounded-lg border border-red-200 bg-red-50 px-3 py-2.5 text-sm text-red-700">
      {children}
    </div>
  );
}

/** Confirmacao de sucesso. */
export function FormSuccess({ children }) {
  if (!children) return null;
  return (
    <div role="status" className="rounded-lg border border-green-200 bg-green-50 px-3 py-2.5 text-sm text-green-800">
      {children}
    </div>
  );
}
