import { createContext, useContext, useMemo } from "react";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem } from "@/components/ui/select";

/**
 * Campo de formulario das telas de cadastro (Lojas, Equipamentos, Produtos).
 *
 * ⚠️ **Este componente precisa ficar no nivel do modulo.** Ele nasceu declarado
 * *dentro* do corpo de cada pagina, e era o bug B2: a cada `setForm` a pagina
 * re-renderizava e criava uma **nova identidade de funcao** para o `Field`. O React
 * compara tipo de elemento por identidade — tipo diferente significa componente
 * diferente —, entao desmontava a subarvore e montava outra. O no `<input>` era
 * destruido e recriado, e o foco ia com ele: dava para digitar **uma tecla por
 * clique**.
 *
 * Declarado aqui, a identidade e a mesma em toda renderizacao, o React reconcilia
 * em vez de remontar, e o `<input>` sobrevive.
 *
 * `form` e `setForm` chegam por contexto, e nao por prop em cada campo, porque sao
 * 45 pontos de uso nas tres paginas: repetir `form={form} setForm={setForm}` em
 * cada um seria ruido sem informacao. O contexto muda de valor a cada tecla (e
 * tem que mudar, para o campo mostrar o texto novo), mas mudar o **valor** do
 * contexto nao muda o **tipo** do componente — e e o tipo que decide entre
 * reconciliar e remontar.
 */
const FormContext = createContext(null);

/**
 * Provider + wrapper do grid dos campos. Substitui o `<div className="grid ...">`
 * que existia em cada modal.
 */
export function FormFields({ form, setForm, className, children }) {
  const value = useMemo(() => ({ form, setForm }), [form, setForm]);

  return (
    <FormContext.Provider value={value}>
      <div className={className}>{children}</div>
    </FormContext.Provider>
  );
}

export function Field({ label, name, type = "text", options, half }) {
  const ctx = useContext(FormContext);
  if (!ctx) throw new Error("<Field> precisa estar dentro de <FormFields>");

  const { form, setForm } = ctx;
  const set = (valor) => setForm((current) => ({ ...current, [name]: valor }));

  return (
    <div className={half ? "col-span-1" : "col-span-2"}>
      <Label className="text-xs font-medium text-muted-foreground">{label}</Label>
      {options ? (
        <Select value={form[name] || ""} onValueChange={set}>
          <SelectContent>
            {options.map((option) => (
              <SelectItem key={option} value={option}>
                {option}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      ) : (
        <Input
          type={type}
          value={form[name] || ""}
          onChange={(event) => set(event.target.value)}
          className="mt-1 h-9 text-sm"
        />
      )}
    </div>
  );
}
