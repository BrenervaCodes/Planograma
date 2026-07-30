# Migração das telas de domínio para a API — Plano de Implementação

> **Para quem executa:** use `superpowers:subagent-driven-development` (recomendado) ou
> `superpowers:executing-plans` para implementar tarefa por tarefa. Os passos usam checkbox
> (`- [ ]`) para acompanhamento.

**Objetivo:** fazer as telas de Lojas, Equipamentos, Produtos e Planogramas lerem e gravarem na API
Go em vez do `localStorage`, uma entidade por vez, com tratamento de erro de verdade em cada uma.

**Arquitetura:** `src/api/base44Client.js` já é um ponto único de troca — uma fábrica
`makeEntity(name)` com 6 métodos (`list`, `get`, `create`, `update`, `delete`) mais
`integrations.Core.UploadFile`. A interface dele é quase 1:1 com a API. Criamos uma implementação
paralela em cima de `src/api/http.js` e um **interruptor por entidade**: cada entidade migra e pode
ser revertida sozinha, sem tocar nos 45 pontos de chamada das páginas. As páginas só mudam onde o
formato de leitura difere e onde o erro precisa ser tratado.

**Stack:** React 19, Vite 8, `src/api/http.js` (fetch + `ApiError`), API Go em `/api`.

---

## Restrições globais

Valores copiados do que já existe e foi verificado contra a API rodando. Toda tarefa herda esta
seção.

- **Não** alterar `backend/`. Se algo parecer exigir mudança de API, pare e reporte — pode ser
  formato legado já aceito.
- **Não** mexer em `src/api/http.js`, `src/auth/`, `src/pages/Login.jsx`, `Register.jsx`, `Users.jsx`.
  Já estão migrados e verificados.
- **Não** adicionar biblioteca de estado (Redux, Zustand, React Query). O padrão do repo é `useState`
  + `useEffect` + refetch, e ele basta para 4 telas.
- Toda escrita passa por `request()` de `src/api/http.js`, que já faz `credentials: "include"`,
  converte `401` em handler global e lança `ApiError`.
- `ApiError` tem `status`, `error`, `message`, `details`, `requestId`, `retryAfter`,
  `fieldError(campo)` e `fieldErrors()`. `friendlyMessage(err)` traduz `429` com `Retry-After`.
- **Formatos legados que a API JÁ ACEITA na escrita** — verificado com `curl`, resposta `201`:
  - `layout_data` como **string JSON**: `"{\"bays\":1,\"shelves\":[]}"` → aceito
  - `shelf_heights` como **CSV**: `"45,45,45,45"` → aceito
  Não invente conversão na escrita para esses dois.
- **A API devolve na LEITURA**: `layout_data` como **objeto**, `shelf_heights` como **array de
  números**. É aqui que as telas precisam mudar.
- `decimal` volta como **número** JSON (`4.2`), não string. Aritmética do front continua valendo.
- `order` aceita `created_date` e `updated_date` (mapeados para `created_at`/`updated_at`), mais os
  campos de cada Spec. Fora da whitelist → `400`.
- `limit`: default 200, **máximo 1000**. Pedir mais → `400`.
- **Campos gerenciados pelo servidor, que a resposta traz mas a escrita REJEITA com `400
  unknown_field`:** `version`, `created_date`, `updated_date`, `id`. Nunca reenvie.
- `status` **não tem `CHECK`** em nenhuma tabela de domínio. `"Disponivel"`, `"Ativa"`, `"Ativo"` —
  todos passam.
- Escrita exige role `editor` ou `admin`. `viewer` recebe `403` com
  `details[0].field == "permission"`.
- `DELETE` de loja em uso responde **`409`** com `details` contendo a tabela dependente e a contagem.
- `DELETE` bem-sucedido responde `204`, e `request()` devolve `null`.

### Ordem das entidades é obrigatória

`Lojas → Equipamentos → Produtos → Planogramas → Editor`. Planogramas referencia `store_id` e
`equipment_id`; migrá-la antes das duas quebraria as referências.

### Descontinuidade de dados, aceita de propósito

Os registros hoje no `localStorage` (`store-1`, `equipment-1`, `product-1..3`, `planogram-1`) são
**dados de demonstração** e serão abandonados, não migrados. Assim que Lojas passa para a API, os
planogramas do `localStorage` que apontam para `store-1` ficam órfãos. O equivalente em Postgres vem
de `cd backend && make db-seed`. Escrever um migrador de `localStorage` para a API seria código
descartável para dados de mentira.

---

## Estrutura de arquivos

| Arquivo | Responsabilidade |
|---|---|
| `src/api/entities.js` | **novo** — fábrica `apiEntity(nome)` com os 6 métodos sobre `request()`, e `stripManaged()` que remove os campos gerenciados pelo servidor |
| `src/api/entities.test.js` | **novo** — testes das funções puras (`stripManaged`, montagem de query) |
| `src/api/base44Client.js` | **modificado** — passa a escolher entre implementação local e de API, por entidade |
| `src/api/uploads.js` | **novo** — `uploadFile(file)` sobre `POST /api/files` |
| `src/hooks/useEntityList.js` | **novo** — carrega lista, expõe `{itens, carregando, erro, recarregar}` com erro tratado |
| `src/components/ErrorBanner.jsx` | **novo** — faixa de erro reaproveitável, com `request_id` quando existir |
| `src/pages/Stores.jsx` | **modificado** — erro tratado em salvar e apagar |
| `src/pages/Equipment.jsx` | **modificado** — idem, mais leitura de `shelf_heights` como array |
| `src/pages/Products.jsx` | **modificado** — idem, mais upload pela API |
| `src/pages/Planograms.jsx` | **modificado** — remover `version`, corrigir "Sem equipamento", erro tratado |
| `src/pages/PlanogramEditor.jsx` | **modificado** — `layout_data` como objeto |

---

### Task 0: Fundação — cliente de API por entidade, com interruptor

**Arquivos:**
- Criar: `src/api/entities.js`
- Criar: `src/api/entities.test.js`
- Modificar: `src/api/base44Client.js`
- Modificar: `package.json` (devDependency `vitest`)
- Criar: `vitest.config.js`

**Interfaces:**
- Consome: `request`, `ApiError` de `src/api/http.js`
- Produz:
  - `apiEntity(nome: string) → { list, get, create, update, delete }` — `nome` é `"stores"`,
    `"equipment"`, `"products"` ou `"planograms"` (o segmento da URL)
  - `stripManaged(dados: object) → object` — remove `id`, `version`, `created_date`, `updated_date`
  - `buildListQuery({order, limit}) → string` — devolve `"?order=-created_date&limit=100"`
  - `MANAGED_FIELDS: string[]`
  - `ENTIDADES_NA_API: Set<string>` em `base44Client.js` — o interruptor

> **Decisão que esta tarefa toma:** adiciona `vitest` como devDependency. É a única dependência nova
> do plano. Justificativa: `stripManaged` e `buildListQuery` são funções puras onde moram os bugs de
> mapeamento, e testá-las custa segundos. Verificação de tela continua manual, no checklist de cada
> tarefa. Se você preferir zero dependência nova, pule os passos 1–4 e 12 e confie só no checklist
> manual — o resto da tarefa não depende deles.

- [ ] **Passo 1: instalar o vitest**

```bash
npm install --save-dev --save-exact vitest@3.2.4
```

- [ ] **Passo 2: criar `vitest.config.js`**

```js
import { defineConfig } from "vitest/config";
import path from "path";

export default defineConfig({
  resolve: { alias: { "@": path.resolve("./src") } },
  test: { environment: "node", include: ["src/**/*.test.js"] },
});
```

- [ ] **Passo 3: adicionar o script de teste ao `package.json`**

Dentro de `"scripts"`, ao lado de `"build"`:

```json
"test": "vitest run"
```

- [ ] **Passo 4: escrever o teste que falha**

Criar `src/api/entities.test.js`:

```js
import { describe, expect, it } from "vitest";
import { MANAGED_FIELDS, buildListQuery, stripManaged } from "@/api/entities";

describe("stripManaged", () => {
  it("remove os campos que a API rejeita com unknown_field", () => {
    const entrada = {
      id: "uuid-1",
      version: 3,
      created_date: "2026-01-01T00:00:00Z",
      updated_date: "2026-01-02T00:00:00Z",
      name: "Loja Centro",
      city: "Sao Paulo",
    };
    expect(stripManaged(entrada)).toEqual({ name: "Loja Centro", city: "Sao Paulo" });
  });

  it("nao muda o objeto recebido", () => {
    const entrada = { id: "uuid-1", name: "Loja" };
    stripManaged(entrada);
    expect(entrada.id).toBe("uuid-1");
  });

  it("lista os quatro campos gerenciados", () => {
    expect([...MANAGED_FIELDS].sort()).toEqual(
      ["created_date", "id", "updated_date", "version"]
    );
  });
});

describe("buildListQuery", () => {
  it("monta order e limit", () => {
    expect(buildListQuery({ order: "-created_date", limit: 100 }))
      .toBe("?order=-created_date&limit=100");
  });

  it("corta o limit no teto de 1000 da API", () => {
    expect(buildListQuery({ order: "name", limit: 5000 }))
      .toBe("?order=name&limit=1000");
  });

  it("omite order vazio", () => {
    expect(buildListQuery({ order: "", limit: 50 })).toBe("?limit=50");
  });
});
```

- [ ] **Passo 5: rodar e confirmar que falha**

Rodar: `npx vitest run src/api/entities.test.js`
Esperado: FAIL com "Failed to resolve import" ou "does not provide an export named".

- [ ] **Passo 6: escrever `src/api/entities.js`**

```js
import { request } from "@/api/http";

/**
 * Campos que a API devolve na leitura e **rejeita** na escrita com
 * `400 unknown_field`. O caso que morde de verdade e o `version`: reenviar um
 * registro lido, sem tirar o version, e um 400 que parece erro de validacao do
 * usuario.
 */
export const MANAGED_FIELDS = ["id", "version", "created_date", "updated_date"];

/** Teto de `limit` da API (platform.MaxListLimit). Pedir mais responde 400. */
const MAX_LIMIT = 1000;

export function stripManaged(dados) {
  const saida = { ...dados };
  for (const campo of MANAGED_FIELDS) delete saida[campo];
  return saida;
}

export function buildListQuery({ order, limit }) {
  const params = new URLSearchParams();
  if (order) params.set("order", order);
  if (limit) params.set("limit", String(Math.min(limit, MAX_LIMIT)));
  const query = params.toString();
  return query ? `?${query}` : "";
}

/**
 * Implementacao das entidades sobre a API, com a **mesma** interface do
 * base44Client em localStorage. E o que permite trocar por entidade sem tocar nos
 * 45 pontos de chamada das paginas.
 *
 * `nome` e o segmento da URL: "stores", "equipment", "products", "planograms".
 */
export function apiEntity(nome) {
  const base = `/${nome}`;

  return {
    async list(order = "-created_date", limit = 200) {
      return request(base + buildListQuery({ order, limit }));
    },

    async get(id) {
      return request(`${base}/${id}`);
    },

    async create(dados) {
      return request(base, { method: "POST", body: stripManaged(dados) });
    },

    async update(id, dados) {
      return request(`${base}/${id}`, { method: "PATCH", body: stripManaged(dados) });
    },

    async delete(id) {
      // 204 => request() devolve null. O contrato do cliente antigo era `true`.
      await request(`${base}/${id}`, { method: "DELETE" });
      return true;
    },
  };
}
```

- [ ] **Passo 7: rodar e confirmar que passa**

Rodar: `npx vitest run src/api/entities.test.js`
Esperado: PASS, 6 testes.

- [ ] **Passo 8: pôr o interruptor no `base44Client.js`**

No topo do arquivo, depois da linha `const STORAGE_KEY = ...`:

```js
import { apiEntity } from "@/api/entities";

/**
 * Entidades que já falam com a API. As de fora continuam em localStorage.
 *
 * O interruptor existe para a migracao acontecer uma entidade por vez e cada uma
 * poder ser revertida sozinha — tirar o nome daqui volta ao comportamento antigo
 * sem tocar em mais nada.
 *
 * A ORDEM importa: planograms referencia store_id e equipment_id, entao so pode
 * entrar depois de stores e equipment. Ver o plano da migracao.
 */
const ENTIDADES_NA_API = new Set([]);

/** Nome da entidade no cliente -> segmento da URL na API. */
const ROTA_DA_API = {
  Store: "stores",
  Equipment: "equipment",
  Product: "products",
  Planogram: "planograms",
};
```

E trocar o bloco `export const base44 = {...}` por:

```js
function entityFor(nome) {
  return ENTIDADES_NA_API.has(nome) ? apiEntity(ROTA_DA_API[nome]) : makeEntity(nome);
}

export const base44 = {
  entities: {
    Store: entityFor("Store"),
    Equipment: entityFor("Equipment"),
    Product: entityFor("Product"),
    Planogram: entityFor("Planogram"),
  },
  integrations: {
    Core: {
      async UploadFile({ file }) {
        return new Promise((resolve, reject) => {
          const reader = new FileReader();
          reader.onload = () => resolve({ file_url: reader.result });
          reader.onerror = reject;
          reader.readAsDataURL(file);
        });
      },
    },
  },
};
```

- [ ] **Passo 9: criar o `ErrorBanner`**

Criar `src/components/ErrorBanner.jsx`:

```jsx
import { AlertTriangle } from "lucide-react";

/**
 * Faixa de erro das telas de dominio.
 *
 * Mostra o `request_id` quando existe: e o que liga o que o usuario viu ao log do
 * servidor, e sem ele investigar um erro de producao vira adivinhacao.
 *
 * Declarado no nivel do modulo, como todo componente deste projeto — ver o
 * comentario em EntityField.jsx sobre o bug B2.
 */
export default function ErrorBanner({ mensagem, requestId, onFechar }) {
  if (!mensagem) return null;

  return (
    <div className="flex items-start gap-3 rounded-xl border border-red-200 bg-red-50 p-4 text-sm text-red-800">
      <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />
      <div className="min-w-0 flex-1">
        <p className="font-medium">{mensagem}</p>
        {requestId && (
          <p className="mt-1 font-mono text-xs text-red-600">request_id: {requestId}</p>
        )}
      </div>
      {onFechar && (
        <button type="button" onClick={onFechar} className="text-red-400 hover:text-red-600">
          ✕
        </button>
      )}
    </div>
  );
}
```

- [ ] **Passo 10: criar o hook de lista**

Criar `src/hooks/useEntityList.js`:

```js
import { useCallback, useEffect, useState } from "react";
import { ApiError, friendlyMessage } from "@/api/http";

/**
 * Carrega a lista de uma entidade e devolve estado de erro **tratado**.
 *
 * Existe porque as quatro telas repetiam
 * `list().then(setX).finally(() => setLoading(false))` — sem `catch`. Contra
 * localStorage isso nunca falha; contra a API, uma falha de rede deixava a tela
 * carregando para sempre.
 */
export function useEntityList(entidade, { order = "-created_date", limit = 200 } = {}) {
  const [itens, setItens] = useState([]);
  const [carregando, setCarregando] = useState(true);
  const [erro, setErro] = useState(null);

  const recarregar = useCallback(async () => {
    setCarregando(true);
    try {
      setItens(await entidade.list(order, limit));
      setErro(null);
    } catch (err) {
      setItens([]);
      setErro({
        mensagem: friendlyMessage(err),
        requestId: err instanceof ApiError ? err.requestId : undefined,
      });
    } finally {
      setCarregando(false);
    }
  }, [entidade, order, limit]);

  useEffect(() => {
    void recarregar();
  }, [recarregar]);

  return { itens, carregando, erro, recarregar, setItens };
}
```

- [ ] **Passo 11: conferir que nada quebrou (o interruptor está vazio)**

Rodar: `npx vite build`
Esperado: build passa. Com `ENTIDADES_NA_API` vazio, as 4 telas continuam em `localStorage` e o
comportamento é idêntico ao de antes.

- [ ] **Passo 12: rodar os testes**

Rodar: `npm test`
Esperado: PASS, 6 testes.

- [ ] **Passo 13: commit**

```bash
git add src/api/entities.js src/api/entities.test.js src/api/base44Client.js \
        src/components/ErrorBanner.jsx src/hooks/useEntityList.js \
        vitest.config.js package.json package-lock.json
git commit -m "feat(api): cliente de entidades sobre a API, com interruptor por entidade

Fundacao da migracao. Nenhuma entidade ligada ainda: ENTIDADES_NA_API esta
vazio, entao o comportamento e identico ao de antes.

stripManaged existe para o caso que morde de verdade: reenviar um registro
lido sem tirar o version da 400 unknown_field, e o erro parece de
validacao do usuario."
```

---

### Task 1: Lojas na API

**Arquivos:**
- Modificar: `src/api/base44Client.js` (uma linha: ligar `Store`)
- Modificar: `src/pages/Stores.jsx`

**Interfaces:**
- Consome: `apiEntity`, `ENTIDADES_NA_API` (Task 0), `ErrorBanner`, `useEntityList`
- Produz: nada que tarefas seguintes consumam. É o piloto do padrão que as outras repetem.

Lojas primeiro porque é a mais simples e porque é a âncora de escopo: o escopo por loja do RBAC só
fica observável quando as lojas vêm do banco.

- [ ] **Passo 1: ligar a entidade**

Em `src/api/base44Client.js`:

```js
const ENTIDADES_NA_API = new Set(["Store"]);
```

- [ ] **Passo 2: ver o que quebra, antes de consertar**

Subir tudo:

```bash
cd backend && make up && make migrate && make db-seed && make run   # terminal 1
npm run dev                                                          # terminal 2
```

Abrir `http://localhost:5173/stores`, logar, e anotar. Esperado: a lista passa a vir do Postgres (as
lojas do `make db-seed`), e "Loja Centro" do `localStorage` **desaparece** — isso é o correto.

- [ ] **Passo 3: trocar o carregamento por `useEntityList`**

Em `src/pages/Stores.jsx`, trocar:

```js
  const [stores, setStores] = useState([]);
  const [loading, setLoading] = useState(true);

  const load = () => {
    setLoading(true);
    base44.entities.Store.list("-created_date", 100).then(setStores).finally(() => setLoading(false));
  };

  useEffect(load, []);
```

por:

```js
  const { itens: stores, carregando: loading, erro: erroLista, recarregar: load } =
    useEntityList(base44.entities.Store, { order: "-created_date", limit: 100 });
```

E acrescentar os imports:

```js
import ErrorBanner from "@/components/ErrorBanner";
import { useEntityList } from "@/hooks/useEntityList";
import { ApiError, friendlyMessage } from "@/api/http";
```

Remover `useEffect` do import de `react` se não sobrar outro uso.

- [ ] **Passo 4: mostrar o erro de lista na tela**

Logo depois do `<div className="relative max-w-md">` que contém a busca, acrescentar:

```jsx
      <ErrorBanner mensagem={erroLista?.mensagem} requestId={erroLista?.requestId} />
```

- [ ] **Passo 5: tratar erro por campo no salvar**

No corpo do componente, ao lado dos outros `useState`, acrescentar dois estados — **não** dentro do
`handleSave`, que quebraria a regra dos hooks:

```js
  const [fieldErrors, setFieldErrors] = useState({});
  const [erroForm, setErroForm] = useState(null);
```

E trocar o `handleSave` inteiro por:

```js
  const handleSave = async () => {
    setSaving(true);
    setFieldErrors({});
    setErroForm(null);

    const data = { ...form };
    ["sales_area", "num_aisles"].forEach((key) => {
      if (data[key]) data[key] = Number(data[key]);
      else delete data[key];
    });

    try {
      if (editStore) await base44.entities.Store.update(editStore.id, data);
      else await base44.entities.Store.create(data);
      toast({ title: editStore ? "Loja atualizada" : "Loja criada" });
      setDialogOpen(false);
      load();
    } catch (err) {
      // details por campo vem do 400/422 da API; o resto vira mensagem geral.
      if (err instanceof ApiError) setFieldErrors(err.fieldErrors());
      setErroForm({
        mensagem: friendlyMessage(err),
        requestId: err instanceof ApiError ? err.requestId : undefined,
      });
    } finally {
      // Sempre reabilita: um erro que trava o botao obriga a recarregar a pagina.
      setSaving(false);
    }
  };
```

- [ ] **Passo 6: mostrar o erro dentro do modal**

Dentro do `<DialogContent>`, entre o `<DialogHeader>` e o `<FormFields>`:

```jsx
          <ErrorBanner mensagem={erroForm?.mensagem} requestId={erroForm?.requestId} />
```

- [ ] **Passo 7: tratar o 409 no apagar** — este é o passo que corrige um defeito real

Trocar o `handleDelete` por:

```js
  const handleDelete = async (id) => {
    if (!confirm("Excluir esta loja?")) return;
    try {
      await base44.entities.Store.delete(id);
      toast({ title: "Loja excluida" });
      load();
    } catch (err) {
      // 409 = loja em uso por planograma. Sem este catch o await lançava, o toast
      // de sucesso nunca aparecia e o usuario ficava sem saber o que houve.
      toast({ title: friendlyMessage(err), variant: "destructive" });
    }
  };
```

- [ ] **Passo 8: passar os erros de campo para o formulário**

O `<Field>` de `EntityField.jsx` ainda não mostra erro. Acrescentar suporte — em
`src/components/EntityField.jsx`, dentro de `Field`, depois do `<Input .../>` e do `</Select>`:

```jsx
      {erro && <p className="mt-1 text-xs font-medium text-red-600">{erro}</p>}
```

E na assinatura:

```jsx
export function Field({ label, name, type = "text", options, half, erro }) {
```

Em `Stores.jsx`, passar em cada campo que a API valida:

```jsx
            <Field label="Nome" name="name" erro={fieldErrors.name} />
```

Fazer o mesmo para `erp_code`, `city`, `state`, `region`, `cluster`, `store_type`, `sales_area`,
`num_aisles`, `status`.

- [ ] **Passo 9: verificar no navegador, item por item**

Com a API no ar e logado como **admin**:

1. A lista mostra as lojas do Postgres (confirmar com
   `cd backend && make psql` → `select name from stores where deleted_at is null;`)
2. Criar loja com nome → aparece na lista
3. Criar loja **sem nome** → erro embaixo do campo Nome, modal não fecha, botão volta a habilitar
4. Editar loja, trocar cidade, salvar → persiste depois de F5
5. Apagar loja **sem** planograma → sai da lista
6. Apagar loja **com** planograma → toast vermelho dizendo que está em uso, e a loja **continua** na
   lista
7. Digitar nome completo no modal sem perder foco (não reintroduzimos o B2)
8. Parar a API (`Ctrl+C` no terminal 1) e recarregar → faixa de erro, não tela em branco nem spinner
   infinito

Depois, logado como **viewer** (crie um em `/users` como admin):

9. Salvar → mensagem de sem permissão, sem travar o formulário

- [ ] **Passo 10: rodar build e testes**

```bash
npx vite build && npm test
```

- [ ] **Passo 11: commit**

```bash
git add src/api/base44Client.js src/pages/Stores.jsx src/components/EntityField.jsx
git commit -m "feat(stores): tela de Lojas na API, com erro tratado

Primeira entidade migrada. Junto vem o tratamento de erro que o
localStorage nunca exigiu:

- handleDelete ganhou try/catch. Antes, o 409 de loja-em-uso fazia o await
  lançar, o toast de sucesso nunca aparecia e o usuario ficava sem saber
  o que houve.
- erro por campo vindo de details, em vez de um 'Erro ao salvar' generico.
- erro de lista visivel, em vez de spinner infinito quando a API cai.

Os dados de demonstracao do localStorage ficam para tras de proposito: o
equivalente em Postgres vem de make db-seed."
```

---

### Task 2: Equipamentos na API

**Arquivos:**
- Modificar: `src/api/base44Client.js` (ligar `Equipment`)
- Modificar: `src/pages/Equipment.jsx`

**Interfaces:**
- Consome: tudo da Task 0 e o padrão da Task 1
- Produz: `shelfHeightsParaTexto(valor)` exportado de `src/api/entities.js`

O que muda além do padrão da Task 1: `shelf_heights`. Na **escrita** a API aceita o CSV que a tela já
manda — não mexa nisso. Na **leitura** ela devolve `[45, 45, 45, 45]`, e o campo é um `<input>` de
texto: sem conversão o usuário vê `45,45,45,45` por sorte do `Array.toString()`, mas
`shelf_heights: []` viraria string vazia e `[45.5]` viraria `"45.5"` — funciona por acidente, e
acidente quebra.

- [ ] **Passo 1: escrever o teste da conversão**

Acrescentar em `src/api/entities.test.js`:

```js
import { shelfHeightsParaTexto } from "@/api/entities";

describe("shelf_heights", () => {
  it("converte o array da API em texto para o input", () => {
    expect(shelfHeightsParaTexto([45, 45, 30.5])).toBe("45,45,30.5");
  });

  it("array vazio vira texto vazio", () => {
    expect(shelfHeightsParaTexto([])).toBe("");
  });

  it("null e undefined viram texto vazio", () => {
    expect(shelfHeightsParaTexto(null)).toBe("");
    expect(shelfHeightsParaTexto(undefined)).toBe("");
  });

  it("aceita o formato legado (string CSV) sem mexer", () => {
    expect(shelfHeightsParaTexto("45,45")).toBe("45,45");
  });
});
```

- [ ] **Passo 2: rodar e confirmar que falha**

Rodar: `npx vitest run src/api/entities.test.js`
Esperado: FAIL, "does not provide an export named 'shelfHeightsParaTexto'".

> **Só uma direção de conversão, de propósito.** Não existe `textoParaShelfHeights`: a API **aceita**
> o CSV que o input já produz (verificado: `201`), então converter na escrita seria código sem
> consumidor. A conversão existe só na leitura, onde o formato realmente difere.

- [ ] **Passo 3: implementar as conversões**

Acrescentar em `src/api/entities.js`:

```js
/**
 * `shelf_heights` e o unico campo com formato diferente entre leitura e escrita.
 *
 * A API **aceita** o CSV legado na escrita (verificado: 201), e **devolve** array
 * de numeros na leitura. So a leitura precisa de conversao, e ela existe para nao
 * depender do Array.toString(), que acerta por acidente em `[45,45]` e erra em
 * `[]` (viraria "" so por sorte) e em qualquer formatacao de casa decimal.
 */
export function shelfHeightsParaTexto(valor) {
  if (valor == null) return "";
  if (typeof valor === "string") return valor;
  if (!Array.isArray(valor)) return "";
  return valor.join(",");
}

```

- [ ] **Passo 4: rodar e confirmar que passa**

Rodar: `npx vitest run src/api/entities.test.js`
Esperado: PASS.

- [ ] **Passo 5: ligar a entidade**

```js
const ENTIDADES_NA_API = new Set(["Store", "Equipment"]);
```

- [ ] **Passo 6: trocar o carregamento e tratar os erros em `Equipment.jsx`**

Acrescentar os imports:

```js
import ErrorBanner from "@/components/ErrorBanner";
import { useEntityList } from "@/hooks/useEntityList";
import { ApiError, friendlyMessage } from "@/api/http";
import { shelfHeightsParaTexto } from "@/api/entities";
```

Trocar o bloco de carregamento por:

```js
  const { itens: items, carregando: loading, erro: erroLista, recarregar: load } =
    useEntityList(base44.entities.Equipment, { order: "-created_date", limit: 100 });
```

No corpo do componente, ao lado dos outros `useState`, acrescentar:

```js
  const [fieldErrors, setFieldErrors] = useState({});
  const [erroForm, setErroForm] = useState(null);
```

Trocar o `handleSave` inteiro por:

```js
  const handleSave = async () => {
    setSaving(true);
    setFieldErrors({});
    setErroForm(null);

    const data = { ...form };
    ["height", "width", "depth_cm", "num_shelves", "max_weight_per_shelf"].forEach((key) => {
      if (data[key]) data[key] = Number(data[key]);
      else delete data[key];
    });
    // shelf_heights NAO entra na conversao: vai como CSV, que a API aceita.

    try {
      if (editItem) await base44.entities.Equipment.update(editItem.id, data);
      else await base44.entities.Equipment.create(data);
      toast({ title: editItem ? "Equipamento atualizado" : "Equipamento criado" });
      setDialogOpen(false);
      load();
    } catch (err) {
      if (err instanceof ApiError) setFieldErrors(err.fieldErrors());
      setErroForm({
        mensagem: friendlyMessage(err),
        requestId: err instanceof ApiError ? err.requestId : undefined,
      });
    } finally {
      setSaving(false);
    }
  };
```

Trocar o `handleDelete` por:

```js
  const handleDelete = async (id) => {
    if (!confirm("Excluir este equipamento?")) return;
    try {
      await base44.entities.Equipment.delete(id);
      toast({ title: "Equipamento excluido" });
      load();
    } catch (err) {
      // 409 = equipamento em uso por planograma (Dependents do EquipmentSpec).
      toast({ title: friendlyMessage(err), variant: "destructive" });
    }
  };
```

Acrescentar o `ErrorBanner` em dois lugares — depois do campo de busca:

```jsx
      <ErrorBanner mensagem={erroLista?.mensagem} requestId={erroLista?.requestId} />
```

e dentro do `<DialogContent>`, entre o `<DialogHeader>` e o `<FormFields>`:

```jsx
          <ErrorBanner mensagem={erroForm?.mensagem} requestId={erroForm?.requestId} />
```

E passar o erro nos campos que a API valida (`name`, `equipment_type`, `height`, `width`,
`num_shelves` são os obrigatórios):

```jsx
            <Field label="Nome" name="name" erro={fieldErrors.name} />
            <Field label="Tipo" name="equipment_type" options={TYPES} half erro={fieldErrors.equipment_type} />
            <Field label="Altura (cm)" name="height" type="number" half erro={fieldErrors.height} />
            <Field label="Largura (cm)" name="width" type="number" half erro={fieldErrors.width} />
            <Field label="Numero de Prateleiras" name="num_shelves" type="number" half erro={fieldErrors.num_shelves} />
            <Field label="Alturas das Prateleiras (cm)" name="shelf_heights" erro={fieldErrors.shelf_heights} />
```

- [ ] **Passo 7: converter `shelf_heights` ao abrir a edição**

No `openEdit`, trocar:

```js
    setForm({ ...emptyEquip, ...item });
```

por:

```js
    // A API devolve array; o campo e um input de texto. Sem esta conversao o
    // valor chega como array e o React avisa sobre value nao-string.
    setForm({ ...emptyEquip, ...item, shelf_heights: shelfHeightsParaTexto(item.shelf_heights) });
```

- [ ] **Passo 8: converter na exibição do card**

Onde o card mostra as alturas (procurar `shelf_heights` no JSX), garantir que passa por
`shelfHeightsParaTexto`:

```jsx
{item.shelf_heights && <span>{shelfHeightsParaTexto(item.shelf_heights)} cm</span>}
```

- [ ] **Passo 9: verificar no navegador**

1. Criar equipamento com `shelf_heights = "45,45,45,45"` → salva, e o card mostra `45,45,45,45`
2. Reabrir em edição → o campo mostra `45,45,45,45`, não `[45,45,45,45]` nem `45454545`
3. Salvar de novo sem tocar no campo → continua igual (round-trip não corrompe)
4. Limpar o campo e salvar → não dá erro, e o card não mostra `undefined`
5. Repetir os itens 3–9 do checklist da Task 1 (erros, foco, API caída, viewer)
6. Confirmar no banco: `make psql` → `select name, shelf_heights from equipment;`

- [ ] **Passo 10: build e testes**

```bash
npx vite build && npm test
```

- [ ] **Passo 11: commit**

```bash
git add src/api/base44Client.js src/api/entities.js src/api/entities.test.js src/pages/Equipment.jsx
git commit -m "feat(equipment): tela de Equipamentos na API

shelf_heights e o unico campo com formato diferente entre leitura e
escrita: a API aceita o CSV legado que a tela ja manda (verificado: 201) e
devolve array na leitura. A conversao ficou explicita em vez de depender
do Array.toString(), que acerta em [45,45] por acidente e erra em [] e em
casa decimal."
```

---

### Task 3: Produtos na API, com upload de verdade

**Arquivos:**
- Criar: `src/api/uploads.js`
- Modificar: `src/api/base44Client.js` (ligar `Product` e trocar `UploadFile`)
- Modificar: `src/pages/Products.jsx`

**Interfaces:**
- Consome: tudo da Task 0, padrão da Task 1
- Produz: `uploadFile(file) → Promise<{file_url: string}>` de `src/api/uploads.js`

O que muda além do padrão: a foto. Hoje o `FileReader` gera um `data:` URL inteiro e ele vai para
`products.photo` — no `localStorage` isso estoura a cota rápido. A API grava em disco e devolve URL
de verdade. `photo` é campo gravável (`String`, aceita null); `photo_file_id` **não** é gravável, e
não vamos usá-lo.

- [ ] **Passo 1: descobrir o contrato do upload**

Rodar, com a API no ar:

```bash
cd backend
J=$(mktemp)
curl -sS -o /dev/null -c "$J" -X POST http://localhost:8080/api/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"SEU_ADMIN","password":"SUA_SENHA"}'
printf '\x89PNG\r\n\x1a\n' > /tmp/t.png
curl -sS -b "$J" -F 'file=@/tmp/t.png' http://localhost:8080/api/files
```

Esperado: `{"file_url":"http://localhost:8080/api/files/<uuid>", ...}`. Anote o nome exato do campo
do multipart (`file`) e o do retorno (`file_url`).

- [ ] **Passo 2: escrever `src/api/uploads.js`**

```js
const BASE = import.meta.env.VITE_API_URL ?? "http://localhost:8080/api";

/**
 * Envia arquivo para POST /api/files e devolve `{file_url}`.
 *
 * Nao usa o `request()` de http.js porque aquele serializa o corpo como JSON, e
 * upload e multipart. O `credentials: "include"` continua obrigatorio: a API esta
 * em outra origem e a rota exige sessao.
 *
 * **Nao** definimos Content-Type: o browser precisa gerar o boundary do
 * multipart, e passar o header a mao quebra o parse no servidor.
 */
export async function uploadFile(file) {
  const dados = new FormData();
  dados.append("file", file);

  const res = await fetch(`${BASE}/files`, {
    method: "POST",
    credentials: "include",
    body: dados,
  });

  const texto = await res.text();
  const corpo = texto ? JSON.parse(texto) : null;

  if (!res.ok) {
    const erro = new Error(corpo?.message ?? "falha ao enviar o arquivo");
    erro.status = res.status;
    erro.details = corpo?.details;
    erro.requestId = corpo?.request_id;
    throw erro;
  }

  return { file_url: corpo.file_url };
}
```

- [ ] **Passo 3: ligar a entidade e o upload**

Em `src/api/base44Client.js`:

```js
const ENTIDADES_NA_API = new Set(["Store", "Equipment", "Product"]);
```

E trocar `integrations.Core.UploadFile` por:

```js
import { uploadFile } from "@/api/uploads";

// ...

  integrations: {
    Core: {
      // Antes gerava um data: URL inteiro via FileReader e gravava no
      // localStorage, o que estoura a cota com poucas fotos. Agora vai para
      // disco no servidor e volta uma URL de verdade.
      UploadFile: ({ file }) => uploadFile(file),
    },
  },
```

- [ ] **Passo 4: tratar erro no upload da tela**

Em `src/pages/Products.jsx`, trocar `handlePhotoUpload` por:

```js
  const [enviandoFoto, setEnviandoFoto] = useState(false);

  const handlePhotoUpload = async (event) => {
    const file = event.target.files?.[0];
    if (!file) return;

    setEnviandoFoto(true);
    setErroForm(null);
    try {
      const { file_url } = await base44.integrations.Core.UploadFile({ file });
      setForm((current) => ({ ...current, photo: file_url }));
    } catch (err) {
      // 400 de tipo nao suportado e 413 de arquivo grande sao os casos comuns.
      setErroForm({ mensagem: err.message, requestId: err.requestId });
    } finally {
      setEnviandoFoto(false);
      // Zera o input: sem isso, escolher o MESMO arquivo de novo nao dispara
      // change e a tela parece travada.
      event.target.value = "";
    }
  };
```

E no JSX do campo de foto, desabilitar durante o envio:

```jsx
<input type="file" accept="image/*" onChange={handlePhotoUpload} disabled={enviandoFoto} />
{enviandoFoto && <p className="mt-1 text-xs text-muted-foreground">Enviando...</p>}
```

- [ ] **Passo 5: aplicar o padrão da Task 1 no resto da tela**

`useEntityList`, `ErrorBanner` na lista e no modal, `fieldErrors` no `handleSave`, `try/catch` no
`handleDelete`, `erro={fieldErrors.X}` nos 22 `<Field>` — no mínimo em `description` (o único
obrigatório), `erp_code`, `barcode`, `price`, `cost`.

- [ ] **Passo 6: verificar no navegador**

1. Criar produto só com Descrição → salva
2. Criar produto **sem** Descrição → erro embaixo do campo
3. Enviar um `.png` de verdade → aparece a prévia, e a URL é `http://localhost:8080/api/files/...`,
   não `data:image/...`
4. Renomear um `.txt` para `.png` e enviar → mensagem de tipo não suportado, e **nada** é gravado
5. Enviar o mesmo arquivo duas vezes seguidas → funciona nas duas (o `event.target.value = ""`)
6. Salvar o produto, F5, reabrir → a foto continua aparecendo
7. Preço `4.20` → salva e volta como `4.2` (número, não string). Confirmar que a exibição
   `R$ ${Number(price).toFixed(2)}` mostra `R$ 4.20`
8. Repetir os itens 3–9 do checklist da Task 1
9. Confirmar no banco: `select description, photo, price from products;`

- [ ] **Passo 7: build e testes**

```bash
npx vite build && npm test
```

- [ ] **Passo 8: commit**

```bash
git add src/api/uploads.js src/api/base44Client.js src/pages/Products.jsx
git commit -m "feat(products): tela de Produtos na API, com upload no servidor

O upload deixa de gerar data: URL via FileReader — que ia inteiro para o
localStorage e estourava a cota com poucas fotos — e passa a POST
/api/files, que grava em disco, valida o tipo por magic bytes e devolve
URL de verdade.

uploads.js nao usa o request() de http.js porque aquele serializa JSON e
upload e multipart. E nao define Content-Type de proposito: o browser
precisa gerar o boundary."
```

---

### Task 4: Planogramas na API — os dois bloqueadores

**Arquivos:**
- Modificar: `src/api/base44Client.js` (ligar `Planogram`)
- Modificar: `src/pages/Planograms.jsx`

**Interfaces:**
- Consome: tudo das tarefas anteriores
- Produz: nada novo

Esta tarefa contém os **dois erros que só aparecem contra a API**, ambos confirmados com `curl`:

1. `handleCreate` manda `version: 1` → `400 {"field":"version","code":"unknown_field"}`
2. O `<SelectItem value="">Sem equipamento</SelectItem>` manda `equipment_id: ""` →
   `400 {"field":"equipment_id","code":"not_nullable"}`

`equipment_id` é obrigatório no schema (`NOT NULL REFERENCES equipment(id)`), então "Sem
equipamento" **não é um estado válido** — a opção precisa sair.

- [ ] **Passo 1: ligar a entidade**

```js
const ENTIDADES_NA_API = new Set(["Store", "Equipment", "Product", "Planogram"]);
```

- [ ] **Passo 2: remover o `version` do create**

Em `src/pages/Planograms.jsx`, no `handleCreate`, trocar:

```js
      await base44.entities.Planogram.create({ ...form, version: 1, layout_data: JSON.stringify({ bays: 1, shelves: [] }) });
```

por:

```js
      // Sem `version`: e gerenciado pelo servidor e a API responde
      // 400 unknown_field se vier no corpo. O stripManaged do cliente ja
      // removeria, mas nao mandar e mais honesto que mandar e deixar limpar.
      //
      // layout_data como string JSON continua valendo: a API aceita as duas
      // formas (verificado: 201).
      await base44.entities.Planogram.create({
        ...form,
        layout_data: JSON.stringify({ bays: 1, shelves: [] }),
      });
```

- [ ] **Passo 3: tirar a opção "Sem equipamento"**

Procurar o `<Select>` de equipamento e remover a linha:

```jsx
<SelectItem value="">Sem equipamento</SelectItem>
```

E no `openNewDialog`, já selecionar o primeiro equipamento em vez de vazio:

```js
  const openNewDialog = () => {
    // equipment_id e NOT NULL no banco: "sem equipamento" nao e estado valido, e
    // mandar "" responde 400 not_nullable. Ja abre com o primeiro da lista.
    setForm({
      store_id: storeId || "",
      name: "",
      equipment_id: equipment[0]?.id || "",
      category: "",
      scenario: "Padrao",
      status: "Rascunho",
    });
    setDialogOpen(true);
  };
```

- [ ] **Passo 4: bloquear o botão quando não há equipamento cadastrado**

No `<Button onClick={handleCreate}>`, trocar a condição de `disabled`:

```jsx
<Button onClick={handleCreate} disabled={saving || !form.name || !form.equipment_id}>
```

E acrescentar, antes do formulário do modal:

```jsx
          {equipment.length === 0 && (
            <ErrorBanner mensagem="Cadastre um equipamento antes: todo planograma precisa de um." />
          )}
```

- [ ] **Passo 5: corrigir o `handleDuplicate`**

Ele espalha o registro lido inteiro, incluindo `version`, `total_products` e `space_utilization`.
`version` daria 400. Trocar por:

```js
  const handleDuplicate = async (planogram) => {
    // Sem id/version/created_date/updated_date: sao gerenciados pelo servidor.
    // total_products e space_utilization sao gravaveis e fazem sentido copiar.
    const { id, version, created_date, updated_date, ...copy } = planogram;
    try {
      await base44.entities.Planogram.create({
        ...copy,
        name: `${planogram.name} (Copia)`,
        status: "Rascunho",
      });
      toast({ title: "Planograma duplicado" });
      load();
    } catch (err) {
      toast({ title: friendlyMessage(err), variant: "destructive" });
    }
  };
```

- [ ] **Passo 6: reestruturar o carregamento com erro tratado**

O filtro por loja **continua no cliente nesta tarefa**, e isso é deliberado: passá-lo para o servidor
exige estender `apiEntity.list`, que é escopo da Task 6. Aqui só o erro passa a ser tratado. Trocar o
carregamento por:

```js
  // O filtro por loja vai para o servidor: `store_id` esta nos Filters do
  // PlanogramSpec. Filtrar no cliente obriga a baixar os planogramas de todas as
  // lojas para mostrar os de uma.
  const [planograms, setPlanograms] = useState([]);
  const [erroLista, setErroLista] = useState(null);
  const [loading, setLoading] = useState(true);

  const load = useCallback(async () => {
    if (!storeId) { setPlanograms([]); setLoading(false); return; }
    setLoading(true);
    try {
      setPlanograms(await base44.entities.Planogram.list("-created_date", 200));
      setErroLista(null);
    } catch (err) {
      setPlanograms([]);
      setErroLista({
        mensagem: friendlyMessage(err),
        requestId: err instanceof ApiError ? err.requestId : undefined,
      });
    } finally {
      setLoading(false);
    }
  }, [storeId]);

  useEffect(() => { void load(); }, [load]);
```

O `const storePlanograms = planograms.filter(...)` que já existe **fica** — a Task 6 o remove quando
`store_id` passar a ir na query.

- [ ] **Passo 7: aplicar o resto do padrão da Task 1**

`ErrorBanner` na lista e no modal, `fieldErrors` no `handleCreate`, `try/catch` no `handleDelete`.

- [ ] **Passo 8: verificar no navegador**

1. Entrar numa loja → lista os planogramas dela
2. Criar planograma com nome e equipamento → **201**, aparece na lista (este é o teste do `version`)
3. Abrir o modal numa loja **sem** equipamento cadastrado → faixa avisando, botão Criar desabilitado
4. Duplicar um planograma → cria a cópia (este é o teste do `handleDuplicate`)
5. Apagar planograma → sai da lista (é hard delete, some do banco: confirmar com
   `select count(*) from planograms;`)
6. Como **viewer**, tentar criar → mensagem de sem permissão
7. Loja fora do escopo: crie um editor com escopo restrito
   (`make psql` → `update users set scope_all_stores=false where email='...'` e insira em
   `user_stores`), logue com ele e confirme que só as lojas do escopo aparecem
8. Repetir os itens 3–8 do checklist da Task 1

- [ ] **Passo 9: build e testes**

```bash
npx vite build && npm test
```

- [ ] **Passo 10: commit**

```bash
git add src/api/base44Client.js src/pages/Planograms.jsx
git commit -m "feat(planograms): tela de Planogramas na API

Dois erros que so existiam contra a API, ambos confirmados com curl antes
de corrigir:

- handleCreate mandava version: 1 -> 400 unknown_field. version e
  gerenciado pelo servidor.
- a opcao 'Sem equipamento' mandava equipment_id: '' -> 400 not_nullable.
  equipment_id e NOT NULL no schema, entao 'sem equipamento' nunca foi
  estado valido: a opcao saiu.

handleDuplicate espalhava o registro lido inteiro, version incluido, e
tomaria o mesmo 400.

layout_data continua indo como string JSON: a API aceita as duas formas."
```

---

### Task 5: Editor de planograma — `layout_data` como objeto

**Arquivos:**
- Modificar: `src/pages/PlanogramEditor.jsx`

**Interfaces:**
- Consome: tudo anterior
- Produz: nada novo

O bug conhecido: a linha 44 faz `JSON.parse(p.layout_data)`. A API devolve **objeto**, e
`JSON.parse` de objeto lança `SyntaxError: "[object Object]" is not valid JSON`. Isso derruba o
editor.

Na **escrita** o `handleSave` manda `JSON.stringify(layout)` e a API aceita — não mexa.

- [ ] **Passo 1: reproduzir a quebra antes de corrigir**

Com Planogramas já na API (Task 4), abrir um planograma no editor. Esperado: tela branca, e no
console `SyntaxError: "[object Object]" is not valid JSON`. **Anote a mensagem** — é a prova de que o
conserto é do problema certo.

- [ ] **Passo 2: aceitar as duas formas na leitura**

Trocar a linha 44:

```js
        if (p.layout_data) layoutData = JSON.parse(p.layout_data);
```

por:

```js
        // A API devolve objeto; o localStorage guardava string. Aceitar as duas
        // formas evita quebrar quem tiver planograma antigo em cache, e o
        // JSON.parse de um objeto lanca SyntaxError ("[object Object]").
        if (p.layout_data) {
          layoutData = typeof p.layout_data === "string"
            ? JSON.parse(p.layout_data)
            : p.layout_data;
        }
```

- [ ] **Passo 3: tratar erro no salvar do editor**

O `handleSave` não tem `try/catch`. Trocar o final por:

```js
      try {
        await base44.entities.Planogram.update(id, {
          layout_data: JSON.stringify(layout),
          total_products: totalProducts,
          space_utilization: utilization,
        });
        toast({ title: "Planograma salvo" });
      } catch (err) {
        // Sem catch, um 403 de viewer ou queda de rede perdia o trabalho do
        // usuario em silencio: o toast de sucesso nao aparecia e nada explicava.
        toast({ title: friendlyMessage(err), variant: "destructive" });
      } finally {
        setSaving(false);
      }
```

Removendo o `setSaving(false)` que estava solto no fim.

E o import:

```js
import { friendlyMessage } from "@/api/http";
```

- [ ] **Passo 4: verificar no navegador**

1. Abrir um planograma no editor → carrega, **sem** tela branca e sem erro no console
2. Selecionar uma prateleira → o painel "Altura (cm)" abre (não reintroduzimos o B1)
3. Arrastar um produto para uma prateleira → aparece
4. Salvar → toast de sucesso
5. F5 → o layout salvo **volta** (este é o teste real do round-trip objeto ↔ string)
6. Conferir no banco que é JSONB de verdade:
   `make psql` → `select layout_data -> 'shelves' from planograms limit 1;`
7. Como **viewer**, salvar → toast vermelho de sem permissão, e o layout na tela não é perdido
8. Parar a API e salvar → toast de erro de rede

- [ ] **Passo 5: build**

```bash
npx vite build
```

- [ ] **Passo 6: commit**

```bash
git add src/pages/PlanogramEditor.jsx
git commit -m "fix(editor): layout_data vem como objeto da API, nao string

JSON.parse de um objeto lanca SyntaxError ('[object Object]' is not valid
JSON) e derrubava o editor. Agora aceita as duas formas na leitura; a
escrita continua mandando string, que a API aceita.

handleSave ganhou try/catch: sem ele, um 403 de viewer ou queda de rede
perdia o trabalho do usuario em silencio."
```

---

### Task 6: Busca e filtro no servidor

**Arquivos:**
- Modificar: `src/api/entities.js`
- Modificar: `src/api/entities.test.js`
- Modificar: `src/pages/Stores.jsx`, `Equipment.jsx`, `Products.jsx`, `Planograms.jsx`

**Interfaces:**
- Consome: `apiEntity` (Task 0)
- Produz: `apiEntity(nome).list(order, limit, {q, filtros})` — assinatura estendida, retrocompatível

Hoje as quatro telas baixam até 200 registros e filtram no cliente. A API tem `q` (busca em várias
colunas, no banco) e filtros por coluna. Enquanto há poucos registros o cliente funciona; a partir de
algumas centenas, a tela passa a mostrar "resultado" que é só o pedaço que caiu nos 200 primeiros —
e o usuário não tem como saber.

**Filtros disponíveis, por entidade** (do Spec de cada uma):

| Entidade | `q` busca em | Filtros |
|---|---|---|
| `stores` | name, erp_code, address, city, state, region, cluster, store_type | status, city, region |
| `equipment` | name, equipment_type, aisle, position | status, equipment_type |
| `products` | description, erp_code, internal_code, barcode, brand, category, subcategory, department, supplier | status, category, subcategory, brand, department |
| `planograms` | name, category, scenario | status, category, scenario, store_id, equipment_id |

- [ ] **Passo 1: teste da query estendida**

Acrescentar em `src/api/entities.test.js`:

```js
describe("buildListQuery com q e filtros", () => {
  it("inclui q", () => {
    expect(buildListQuery({ order: "name", limit: 50, q: "centro" }))
      .toBe("?order=name&limit=50&q=centro");
  });

  it("escapa caractere especial no q", () => {
    expect(buildListQuery({ limit: 10, q: "a&b c" })).toBe("?limit=10&q=a%26b+c");
  });

  it("inclui filtros", () => {
    expect(buildListQuery({ limit: 10, filtros: { status: "Ativa", city: "Sao Paulo" } }))
      .toBe("?limit=10&status=Ativa&city=Sao+Paulo");
  });

  it("omite filtro vazio, nulo ou 'all'", () => {
    expect(buildListQuery({ limit: 10, filtros: { status: "", city: null, region: "all" } }))
      .toBe("?limit=10");
  });
});
```

- [ ] **Passo 2: rodar e confirmar que falha**

Rodar: `npx vitest run src/api/entities.test.js`
Esperado: FAIL nos 4 testes novos.

- [ ] **Passo 3: estender `buildListQuery` e `list`**

Em `src/api/entities.js`, trocar `buildListQuery`:

```js
export function buildListQuery({ order, limit, q, filtros } = {}) {
  const params = new URLSearchParams();
  if (order) params.set("order", order);
  if (limit) params.set("limit", String(Math.min(limit, MAX_LIMIT)));
  if (q) params.set("q", q);

  for (const [chave, valor] of Object.entries(filtros ?? {})) {
    // "all" e o valor que os selects das telas usam para "sem filtro"; mandar
    // isso para a API filtraria por um status literal chamado "all".
    if (valor == null || valor === "" || valor === "all") continue;
    params.set(chave, String(valor));
  }

  const query = params.toString();
  return query ? `?${query}` : "";
}
```

E o `list` de `apiEntity`:

```js
    async list(order = "-created_date", limit = 200, extra = {}) {
      return request(base + buildListQuery({ order, limit, ...extra }));
    },
```

- [ ] **Passo 4: rodar e confirmar que passa**

Rodar: `npx vitest run src/api/entities.test.js`
Esperado: PASS, todos.

- [ ] **Passo 5: usar `q` em Lojas, com debounce**

Em `src/pages/Stores.jsx`, trocar o filtro no cliente por busca no servidor:

```js
  const [search, setSearch] = useState("");
  const [buscaAplicada, setBuscaAplicada] = useState("");

  // Debounce: sem ele, cada tecla dispara uma requisicao e o rate limit global
  // (600/min) fica a alcance de quem digita rapido.
  useEffect(() => {
    const t = setTimeout(() => setBuscaAplicada(search), 350);
    return () => clearTimeout(t);
  }, [search]);
```

E o carregamento passa a depender de `buscaAplicada`:

```js
  const load = useCallback(async () => {
    setLoading(true);
    try {
      setStores(await base44.entities.Store.list("-created_date", 100, { q: buscaAplicada }));
      setErroLista(null);
    } catch (err) {
      setStores([]);
      setErroLista({
        mensagem: friendlyMessage(err),
        requestId: err instanceof ApiError ? err.requestId : undefined,
      });
    } finally {
      setLoading(false);
    }
  }, [buscaAplicada]);

  useEffect(() => { void load(); }, [load]);
```

E remover o `const filtered = stores.filter(...)`, usando `stores` direto no `map`.

- [ ] **Passo 6: fazer o mesmo em Equipamentos**

Em `src/pages/Equipment.jsx`, acrescentar o debounce e trocar a chamada de `list`:

```js
  const [buscaAplicada, setBuscaAplicada] = useState("");

  useEffect(() => {
    const t = setTimeout(() => setBuscaAplicada(search), 350);
    return () => clearTimeout(t);
  }, [search]);
```

```js
      setItems(await base44.entities.Equipment.list("-created_date", 100, { q: buscaAplicada }));
```

E remover `const filtered = items.filter(...)`, passando `items` direto para o `map`.

- [ ] **Passo 7: fazer o mesmo em Produtos, com o filtro de categoria**

`category` está nos `Filters` do `ProductSpec`, então vai junto:

```js
      setProducts(await base44.entities.Product.list("-created_date", 200, {
        q: buscaAplicada,
        category: categoryFilter,   // "all" e descartado pelo buildListQuery
      }));
```

E remover o `const filtered = products.filter(...)`.

- [ ] **Passo 8: fazer o mesmo em Planogramas, com status e loja**

`status` e `store_id` estão nos `Filters` do `PlanogramSpec`:

```js
      setPlanograms(await base44.entities.Planogram.list("-created_date", 200, {
        q: buscaAplicada,
        status: statusFilter,
        store_id: storeId,
      }));
```

E aí saem **os dois** filtros de cliente desta tela:

```js
  // remover:
  const storePlanograms = storeId ? planograms.filter((p) => p.store_id === storeId) : planograms;
  const filtered = storePlanograms.filter((planogram) => { /* ... */ });
```

passando `planograms` direto para o `map`.

- [ ] **Passo 9: verificar no navegador**

1. Em Lojas, digitar "centro" → a lista filtra, e na aba Network aparece **uma** requisição com
   `?q=centro`, não uma por tecla
2. Limpar a busca → volta a lista inteira
3. Buscar por algo com `&` (ex.: `a&b`) → não dá 400 (o escape do `URLSearchParams`)
4. Em Produtos, escolher uma categoria → `?category=...` na URL da requisição
5. Selecionar "Todos os status" → o parâmetro **não** vai na URL
6. Em Planogramas, entrar numa loja → `?store_id=<uuid>` na requisição
7. Criar 250 lojas por script e confirmar que a busca acha uma que **não** está nas 100 primeiras:
   ```bash
   for i in $(seq 1 250); do
     curl -sS -b "$J" -o /dev/null -X POST http://localhost:8080/api/stores \
       -H 'Content-Type: application/json' -d "{\"name\":\"Loja Volume $i\"}"
   done
   ```
   Buscar "Volume 249" → tem que aparecer. É o teste que prova que a busca é do servidor.

- [ ] **Passo 10: build e testes**

```bash
npx vite build && npm test
```

- [ ] **Passo 11: commit**

```bash
git add src/api/entities.js src/api/entities.test.js src/pages/Stores.jsx \
        src/pages/Equipment.jsx src/pages/Products.jsx src/pages/Planograms.jsx
git commit -m "feat(listas): busca e filtro no servidor, com debounce

As telas baixavam 200 registros e filtravam no cliente. Com poucos dados
funciona; a partir de algumas centenas a tela mostra 'resultado' que e so
o pedaco que caiu nos 200 primeiros, e o usuario nao tem como saber.

Debounce de 350ms porque sem ele cada tecla e uma requisicao, e o rate
limit global (600/min) fica a alcance de quem digita rapido.

'all' dos selects e descartado: mandar para a API filtraria por um status
literal chamado 'all'."
```

---

### Task 7: Esconder escrita de `viewer` e remover o caminho localStorage

**Arquivos:**
- Modificar: `src/pages/Stores.jsx`, `Equipment.jsx`, `Products.jsx`, `Planograms.jsx`,
  `PlanogramEditor.jsx`
- Modificar: `src/api/base44Client.js`
- Modificar: `backend/README.md`, `README.md`

**Interfaces:**
- Consome: `useAuth()` de `src/auth/AuthContext` — expõe `{status, user, isAdmin, isViewer, ...}`
- Produz: nada

Duas coisas: o `viewer` para de ver botões que vão dar 403, e o código de `localStorage` sai. Só
depois de as quatro entidades estarem na API — antes disso o `localStorage` é o fallback que permite
reverter uma entidade.

> Isto é **conveniência de UI, não controle de acesso.** O backend nega igual, e é ele que garante.
> Esconder o botão só evita o usuário descobrir a permissão por tentativa e erro.

- [ ] **Passo 1: esconder os botões de escrita**

Em cada uma das 4 telas de lista, acrescentar:

```js
import { useAuth } from "@/auth/AuthContext";

// dentro do componente:
  const { isViewer } = useAuth();
```

E envolver os gatilhos de escrita:

```jsx
{!isViewer && (
  <Button onClick={openNew} className="h-10 bg-blue-600 hover:bg-blue-700">
    <Plus className="h-4 w-4" /> Nova Loja
  </Button>
)}
```

Idem para os botões "Editar" e "Excluir" de cada card, e para "Salvar" no editor.

- [ ] **Passo 2: verificar**

Logado como **viewer**: nenhuma das 4 telas mostra Novo/Editar/Excluir, e o editor não mostra Salvar.
Logado como **editor**: todos aparecem e funcionam.

- [ ] **Passo 3: remover o caminho localStorage**

Em `src/api/base44Client.js`, apagar `seed`, `readDb`, `writeDb`, `makeEntity`, `STORAGE_KEY` e o
interruptor, deixando só:

```js
import { apiEntity } from "@/api/entities";
import { uploadFile } from "@/api/uploads";

/**
 * Cliente de dados das telas de dominio.
 *
 * O nome `base44` e historico — era um backend-as-a-service. Hoje e so um
 * adaptador fino sobre a nossa API, mantido porque as paginas o chamam em 45
 * lugares e renomear seria churn sem ganho.
 *
 * A implementacao em localStorage foi removida quando as quatro entidades
 * passaram para a API. Ela esta no historico do git se alguem precisar.
 */
export const base44 = {
  entities: {
    Store: apiEntity("stores"),
    Equipment: apiEntity("equipment"),
    Product: apiEntity("products"),
    Planogram: apiEntity("planograms"),
  },
  integrations: {
    Core: {
      UploadFile: ({ file }) => uploadFile(file),
    },
  },
};
```

- [ ] **Passo 4: limpar o `localStorage` antigo do navegador**

O `planograma-local-db` continua no navegador de quem já usou o app, ocupando espaço sem servir para
nada. Acrescentar em `src/main.jsx`, antes do `render`:

```js
// Limpeza de uma vez: a base local foi substituida pela API. Sem isto a chave
// antiga fica no navegador de quem ja usou o app, ocupando cota de localStorage
// para sempre.
localStorage.removeItem("planograma-local-db");
```

- [ ] **Passo 5: verificação final, com o app inteiro**

1. Passar por todas as 5 telas como **admin**: criar, editar, apagar em cada uma
2. Confirmar no banco que tudo que a tela mostra está lá:
   ```bash
   cd backend && make psql
   select 'stores' t, count(*) from stores where deleted_at is null
   union all select 'equipment', count(*) from equipment where deleted_at is null
   union all select 'products', count(*) from products where deleted_at is null
   union all select 'planograms', count(*) from planograms;
   ```
3. Abrir o DevTools → Application → Local Storage: **nenhuma** chave `planograma-local-db`
4. Repetir tudo como **editor**
5. Como **viewer**: navegar as 5 telas, confirmar que só lê
6. Parar a API e navegar as 5 telas: faixa de erro em todas, nenhuma tela branca

- [ ] **Passo 6: atualizar a documentação**

Em `README.md` (raiz), remover o bloco de aviso que começa com "⚠️ **As telas de domínio ... ainda
gravam em `localStorage`**" e trocar por:

```markdown
Todas as telas gravam na API. O `localStorage` não é mais usado para dados de domínio.
```

Em `backend/README.md`, remover o aviso equivalente e o parágrafo sobre os ajustes pendentes
(`JSON.parse(layout_data)`, `shelf_heights` CSV) — os três foram resolvidos.

- [ ] **Passo 7: build e testes**

```bash
npx vite build && npm test
cd backend && make test && make test-int
```

- [ ] **Passo 8: commit**

```bash
git add src/pages src/api/base44Client.js src/main.jsx README.md backend/README.md
git commit -m "feat: esconder escrita de viewer e remover o caminho localStorage

O viewer para de ver botoes que vao dar 403. E conveniencia de UI, nao
controle de acesso: o backend nega igual, e e ele que garante.

A implementacao em localStorage sai agora que as quatro entidades estao na
API — antes disso ela era o fallback que permitia reverter uma entidade
tirando o nome de ENTIDADES_NA_API.

main.jsx remove a chave planograma-local-db uma vez: sem isso ela fica no
navegador de quem ja usou o app, ocupando cota para sempre."
```

---

## Riscos e o que fazer se der errado

**Reverter uma entidade** (Tasks 1–4): tirar o nome de `ENTIDADES_NA_API` em
`src/api/base44Client.js`. Ela volta ao `localStorage` na hora, sem tocar nas páginas. Isso deixa de
funcionar depois da Task 7, que é o ponto sem volta — por isso ela é a última.

**Dados de demonstração desaparecem** na Task 1. É esperado, não é bug. `make db-seed` repovoa o
Postgres.

**Escopo por loja pode surpreender.** Um `editor` com `scope_all_stores = false` e nenhuma linha em
`user_stores` **não vê loja nenhuma**, e a tela fica legitimamente vazia. Se acontecer, confirme com
`select scope_all_stores from users where email = '...'` antes de suspeitar do frontend.

**`429` durante os testes.** O rate limit de auth é 20 tentativas por 15 minutos. Reiniciar a API
zera o contador (é in-memory).

**O que NÃO está neste plano, de propósito:** paginação de verdade (a API não tem cursor, e o plano
original a lista como anti-objetivo), `ETag`/`If-Match` para concorrência, e teste automatizado de
comportamento de tela. O último é a lacuna que eu recomendo fechar antes ou depois desta migração,
mas não como parte dela — misturar as duas coisas torna cada regressão ambígua.
