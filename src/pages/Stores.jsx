import { useEffect, useState } from "react";
import { base44 } from "@/api/base44Client";
import { Edit2, MapPin, Plus, Search, Store as StoreIcon, Trash2 } from "lucide-react";
import { motion } from "framer-motion";
import { Button } from "@/components/ui/button";
import { Dialog, DialogCloseButton, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem } from "@/components/ui/select";
import { useToast } from "@/components/ui/use-toast";

const STORE_TYPES = ["Hipermercado", "Supermercado", "Loja de Conveniencia", "Atacado", "Express", "Outro"];
const CLUSTERS = ["Premium", "Standard", "Economico", "Express"];
const emptyStore = { name: "", erp_code: "", address: "", city: "", state: "", region: "", cluster: "", store_type: "", sales_area: "", num_aisles: "", status: "Ativa" };

export default function Stores() {
  const [stores, setStores] = useState([]);
  const [loading, setLoading] = useState(true);
  const [search, setSearch] = useState("");
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editStore, setEditStore] = useState(null);
  const [form, setForm] = useState(emptyStore);
  const [saving, setSaving] = useState(false);
  const { toast } = useToast();

  const load = () => {
    setLoading(true);
    base44.entities.Store.list("-created_date", 100).then(setStores).finally(() => setLoading(false));
  };

  useEffect(load, []);

  const filtered = stores.filter((store) =>
    !search || store.name?.toLowerCase().includes(search.toLowerCase()) || store.erp_code?.includes(search)
  );

  const openNew = () => {
    setEditStore(null);
    setForm(emptyStore);
    setDialogOpen(true);
  };

  const openEdit = (store) => {
    setEditStore(store);
    setForm({ ...emptyStore, ...store });
    setDialogOpen(true);
  };

  const handleSave = async () => {
    setSaving(true);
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
    } catch {
      toast({ title: "Erro ao salvar", variant: "destructive" });
    }
    setSaving(false);
  };

  const handleDelete = async (id) => {
    if (!confirm("Excluir esta loja?")) return;
    await base44.entities.Store.delete(id);
    toast({ title: "Loja excluida" });
    load();
  };

  const Field = ({ label, name, type = "text", options, half }) => (
    <div className={half ? "col-span-1" : "col-span-2"}>
      <Label className="text-xs font-medium text-muted-foreground">{label}</Label>
      {options ? (
        <Select value={form[name] || ""} onValueChange={(value) => setForm((current) => ({ ...current, [name]: value }))}>
          <SelectContent>{options.map((option) => <SelectItem key={option} value={option}>{option}</SelectItem>)}</SelectContent>
        </Select>
      ) : (
        <Input type={type} value={form[name] || ""} onChange={(event) => setForm((current) => ({ ...current, [name]: event.target.value }))} className="mt-1 h-9 text-sm" />
      )}
    </div>
  );

  if (loading) return <Loader />;

  return (
    <div className="mx-auto max-w-7xl space-y-6 p-6 lg:p-8">
      <div className="flex flex-col justify-between gap-4 sm:flex-row sm:items-center">
        <div>
          <h1 className="text-2xl font-bold">Lojas</h1>
          <p className="mt-1 text-sm text-muted-foreground">{stores.length} lojas cadastradas</p>
        </div>
        <Button onClick={openNew} className="h-10 bg-blue-600 hover:bg-blue-700"><Plus className="h-4 w-4" /> Nova Loja</Button>
      </div>

      <div className="relative max-w-md">
        <Search className="absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
        <Input placeholder="Buscar lojas..." value={search} onChange={(event) => setSearch(event.target.value)} className="h-10 pl-9" />
      </div>

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3">
        {filtered.map((store, index) => (
          <motion.div key={store.id} initial={{ opacity: 0, y: 10 }} animate={{ opacity: 1, y: 0 }} transition={{ delay: index * 0.03 }} className="rounded-2xl border border-border bg-white p-5 transition-shadow hover:shadow-md">
            <div className="mb-3 flex items-start justify-between">
              <div className="flex items-center gap-3">
                <div className="flex h-11 w-11 items-center justify-center rounded-xl bg-gradient-to-br from-blue-500 to-indigo-600">
                  <StoreIcon className="h-5 w-5 text-white" />
                </div>
                <div>
                  <p className="text-sm font-semibold">{store.name}</p>
                  <p className="text-xs text-muted-foreground">{store.erp_code || "Sem codigo"}</p>
                </div>
              </div>
              <span className={`rounded-full px-2 py-0.5 text-[11px] font-medium ${store.status === "Ativa" ? "bg-emerald-50 text-emerald-700" : "bg-gray-100 text-gray-600"}`}>{store.status}</span>
            </div>
            {store.address && (
              <div className="mb-3 flex items-start gap-2 text-xs text-muted-foreground">
                <MapPin className="mt-0.5 h-3 w-3 shrink-0" />
                <span>{store.address}{store.city ? `, ${store.city}` : ""}{store.state ? ` - ${store.state}` : ""}</span>
              </div>
            )}
            <div className="mb-4 flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
              {store.store_type && <span className="rounded bg-muted px-2 py-0.5">{store.store_type}</span>}
              {store.cluster && <span className="rounded bg-muted px-2 py-0.5">{store.cluster}</span>}
              {store.sales_area && <span>{store.sales_area}m2</span>}
            </div>
            <div className="flex justify-end gap-1">
              <Button variant="ghost" size="sm" onClick={() => openEdit(store)} className="h-8 text-xs"><Edit2 className="h-3 w-3" /> Editar</Button>
              <Button variant="ghost" size="sm" onClick={() => handleDelete(store.id)} className="h-8 text-xs text-red-500"><Trash2 className="h-3 w-3" /> Excluir</Button>
            </div>
          </motion.div>
        ))}
      </div>

      <Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
        <DialogContent className="max-w-lg">
          <DialogCloseButton onClick={() => setDialogOpen(false)} />
          <DialogHeader><DialogTitle>{editStore ? "Editar Loja" : "Nova Loja"}</DialogTitle></DialogHeader>
          <div className="mt-2 grid grid-cols-2 gap-3">
            <Field label="Nome" name="name" />
            <Field label="Codigo ERP" name="erp_code" half />
            <Field label="Tipo" name="store_type" options={STORE_TYPES} half />
            <Field label="Endereco" name="address" />
            <Field label="Cidade" name="city" half />
            <Field label="Estado" name="state" half />
            <Field label="Regiao" name="region" half />
            <Field label="Cluster" name="cluster" options={CLUSTERS} half />
            <Field label="Area de Vendas (m2)" name="sales_area" type="number" half />
            <Field label="Numero de Corredores" name="num_aisles" type="number" half />
            <Field label="Status" name="status" options={["Ativa", "Inativa", "Em Reforma"]} half />
          </div>
          <div className="mt-4 flex justify-end gap-2">
            <Button variant="outline" onClick={() => setDialogOpen(false)}>Cancelar</Button>
            <Button onClick={handleSave} disabled={saving || !form.name}>{saving ? "Salvando..." : "Salvar"}</Button>
          </div>
        </DialogContent>
      </Dialog>
    </div>
  );
}

function Loader() {
  return <div className="flex h-full items-center justify-center"><div className="h-8 w-8 animate-spin rounded-full border-4 border-blue-200 border-t-blue-600" /></div>;
}
