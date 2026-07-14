import { useEffect, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { base44 } from "@/api/base44Client";
import { ArrowLeft, ChevronRight, Copy, Edit2, Folder, Grid3X3, MapPin, Plus, Search, Store as StoreIcon, Trash2 } from "lucide-react";
import { motion } from "framer-motion";
import { Button } from "@/components/ui/button";
import { Dialog, DialogCloseButton, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem } from "@/components/ui/select";
import { useToast } from "@/components/ui/use-toast";

const SCENARIOS = ["Padrao", "Promocao", "Natal", "Pascoa", "Black Friday", "Verao", "Inverno", "Loja Pequena", "Loja Media", "Loja Grande"];
const STATUSES = ["Rascunho", "Em Revisao", "Aprovado", "Publicado", "Arquivado"];

export default function Planograms() {
  const [searchParams, setSearchParams] = useSearchParams();
  const storeId = searchParams.get("store");
  const [planograms, setPlanograms] = useState([]);
  const [stores, setStores] = useState([]);
  const [equipment, setEquipment] = useState([]);
  const [loading, setLoading] = useState(true);
  const [search, setSearch] = useState("");
  const [statusFilter, setStatusFilter] = useState("all");
  const [dialogOpen, setDialogOpen] = useState(false);
  const [form, setForm] = useState({ name: "", store_id: "", equipment_id: "", category: "", scenario: "Padrao", status: "Rascunho" });
  const [saving, setSaving] = useState(false);
  const { toast } = useToast();

  const load = () => {
    setLoading(true);
    Promise.all([
      base44.entities.Planogram.list("-created_date", 200),
      base44.entities.Store.list(),
      base44.entities.Equipment.list(),
    ]).then(([p, s, e]) => {
      setPlanograms(p);
      setStores(s);
      setEquipment(e);
    }).finally(() => setLoading(false));
  };
  useEffect(load, []);

  const selectedStore = stores.find((store) => store.id === storeId);
  const storePlanograms = storeId ? planograms.filter((planogram) => planogram.store_id === storeId) : planograms;
  const filtered = storePlanograms.filter((planogram) => {
    const matchSearch = !search || planogram.name?.toLowerCase().includes(search.toLowerCase());
    const matchStatus = statusFilter === "all" || planogram.status === statusFilter;
    return matchSearch && matchStatus;
  });
  const storePlanogramCount = {};
  planograms.forEach((planogram) => {
    if (planogram.store_id) storePlanogramCount[planogram.store_id] = (storePlanogramCount[planogram.store_id] || 0) + 1;
  });

  const openNewDialog = () => {
    setForm({ store_id: storeId || "", name: "", equipment_id: "", category: "", scenario: "Padrao", status: "Rascunho" });
    setDialogOpen(true);
  };

  const handleCreate = async () => {
    setSaving(true);
    try {
      await base44.entities.Planogram.create({ ...form, version: 1, layout_data: JSON.stringify({ bays: 1, shelves: [] }) });
      toast({ title: "Planograma criado" });
      setDialogOpen(false);
      load();
    } catch {
      toast({ title: "Erro ao criar", variant: "destructive" });
    }
    setSaving(false);
  };

  const handleDelete = async (id) => {
    if (!confirm("Excluir este planograma?")) return;
    await base44.entities.Planogram.delete(id);
    toast({ title: "Planograma excluido" });
    load();
  };

  const handleDuplicate = async (planogram) => {
    const { id, created_date, updated_date, ...copy } = planogram;
    await base44.entities.Planogram.create({ ...copy, name: `${planogram.name} (Copia)`, status: "Rascunho" });
    toast({ title: "Planograma duplicado" });
    load();
  };

  if (loading) return <Loader />;

  if (!storeId || !selectedStore) {
    return (
      <div className="mx-auto max-w-7xl space-y-6 p-6 lg:p-8">
        <div>
          <h1 className="text-2xl font-bold">Planogramas</h1>
          <p className="mt-1 text-sm text-muted-foreground">Selecione uma loja para ver seus planogramas</p>
        </div>
        {stores.length === 0 ? (
          <div className="py-20 text-center">
            <StoreIcon className="mx-auto mb-4 h-16 w-16 text-gray-200" />
            <p className="text-lg font-semibold text-muted-foreground">Nenhuma loja cadastrada</p>
            <Link to="/stores"><Button className="mt-4"><StoreIcon className="h-4 w-4" /> Ir para Lojas</Button></Link>
          </div>
        ) : (
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
            {stores.map((store, index) => (
              <motion.button key={store.id} initial={{ opacity: 0, y: 10 }} animate={{ opacity: 1, y: 0 }} transition={{ delay: index * 0.03 }} onClick={() => setSearchParams({ store: store.id })} className="group rounded-2xl border border-border bg-white p-5 text-left transition-all hover:border-blue-300 hover:shadow-md">
                <div className="mb-3 flex items-start justify-between">
                  <div className="flex h-12 w-12 items-center justify-center rounded-xl bg-gradient-to-br from-blue-500 to-indigo-600">
                    <Folder className="h-6 w-6 text-white" />
                  </div>
                  <ChevronRight className="h-4 w-4 text-muted-foreground transition group-hover:translate-x-0.5 group-hover:text-blue-600" />
                </div>
                <p className="text-sm font-semibold">{store.name}</p>
                <p className="mt-0.5 text-xs text-muted-foreground">{store.erp_code || "Sem codigo"}</p>
                {store.city && <div className="mt-2 flex items-center gap-1 text-xs text-muted-foreground"><MapPin className="h-3 w-3" /> {store.city}{store.state ? ` - ${store.state}` : ""}</div>}
                <div className="mt-3 flex items-center gap-2 border-t border-border pt-3">
                  <Grid3X3 className="h-3.5 w-3.5 text-muted-foreground" />
                  <span className="text-xs font-medium">{storePlanogramCount[store.id] || 0} planograma{(storePlanogramCount[store.id] || 0) !== 1 ? "s" : ""}</span>
                  {store.store_type && <span className="ml-auto text-xs text-muted-foreground">{store.store_type}</span>}
                </div>
              </motion.button>
            ))}
          </div>
        )}
      </div>
    );
  }

  return (
    <div className="mx-auto max-w-7xl space-y-6 p-6 lg:p-8">
      <div className="flex items-center gap-2 text-sm">
        <button onClick={() => setSearchParams({})} className="flex items-center gap-1 text-muted-foreground transition-colors hover:text-gray-950"><ArrowLeft className="h-3.5 w-3.5" /> Lojas</button>
        <ChevronRight className="h-3.5 w-3.5 text-muted-foreground" />
        <span className="font-medium">{selectedStore.name}</span>
      </div>
      <div className="flex flex-col justify-between gap-4 sm:flex-row sm:items-center">
        <div className="flex items-center gap-4">
          <div className="flex h-14 w-14 items-center justify-center rounded-2xl bg-gradient-to-br from-blue-500 to-indigo-600">
            <StoreIcon className="h-7 w-7 text-white" />
          </div>
          <div>
            <h1 className="text-2xl font-bold">{selectedStore.name}</h1>
            <div className="mt-0.5 flex flex-wrap items-center gap-3 text-sm text-muted-foreground">
              {selectedStore.city && <span className="flex items-center gap-1"><MapPin className="h-3 w-3" /> {selectedStore.city}</span>}
              <span className="text-xs">{storePlanograms.length} planograma{storePlanograms.length !== 1 ? "s" : ""}</span>
            </div>
          </div>
        </div>
        <Button onClick={openNewDialog} className="h-10"><Plus className="h-4 w-4" /> Novo Planograma</Button>
      </div>
      <div className="flex flex-col gap-3 sm:flex-row">
        <div className="relative flex-1">
          <Search className="absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
          <Input placeholder="Buscar planogramas..." value={search} onChange={(event) => setSearch(event.target.value)} className="h-10 pl-9" />
        </div>
        <Select value={statusFilter} onValueChange={setStatusFilter}>
          <SelectContent>
            <SelectItem value="all">Todos os status</SelectItem>
            {STATUSES.map((status) => <SelectItem key={status} value={status}>{status}</SelectItem>)}
          </SelectContent>
        </Select>
      </div>
      {filtered.length === 0 ? (
        <div className="py-20 text-center">
          <Grid3X3 className="mx-auto mb-4 h-16 w-16 text-gray-200" />
          <p className="text-lg font-semibold text-muted-foreground">Nenhum planograma nesta loja</p>
          <Button onClick={openNewDialog} className="mt-4"><Plus className="h-4 w-4" /> Criar Planograma</Button>
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3">
          {filtered.map((planogram, index) => (
            <motion.div key={planogram.id} initial={{ opacity: 0, y: 10 }} animate={{ opacity: 1, y: 0 }} transition={{ delay: index * 0.03 }} className="rounded-2xl border border-border bg-white p-5 transition-shadow hover:shadow-md">
              <div className="mb-3 flex items-start justify-between">
                <div className="flex items-center gap-3">
                  <div className="flex h-11 w-11 items-center justify-center rounded-xl bg-gradient-to-br from-emerald-500 to-teal-600">
                    <Grid3X3 className="h-5 w-5 text-white" />
                  </div>
                  <div><p className="text-sm font-semibold">{planogram.name}</p><p className="text-xs text-muted-foreground">v{planogram.version || 1}</p></div>
                </div>
                <span className="rounded-full bg-gray-100 px-2.5 py-1 text-[11px] font-medium text-gray-600">{planogram.status}</span>
              </div>
              <div className="mb-4 flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                {planogram.category && <span className="rounded bg-muted px-2 py-0.5">{planogram.category}</span>}
                {planogram.scenario && planogram.scenario !== "Padrao" && <span className="rounded bg-violet-50 px-2 py-0.5 text-violet-700">{planogram.scenario}</span>}
                {planogram.space_utilization != null && <span>{planogram.space_utilization}% utilizado</span>}
              </div>
              <div className="flex items-center justify-between">
                <div className="flex gap-1">
                  <Button variant="ghost" size="sm" className="h-8 text-xs" onClick={() => handleDuplicate(planogram)}><Copy className="h-3 w-3" /> Duplicar</Button>
                  <Button variant="ghost" size="sm" className="h-8 text-xs text-red-500" onClick={() => handleDelete(planogram.id)}><Trash2 className="h-3 w-3" /> Excluir</Button>
                </div>
                <Link to={`/planogram-editor/${planogram.id}`}><Button size="sm" className="h-8 text-xs"><Edit2 className="h-3 w-3" /> Editar</Button></Link>
              </div>
            </motion.div>
          ))}
        </div>
      )}
      <Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
        <DialogContent className="max-w-lg">
          <DialogCloseButton onClick={() => setDialogOpen(false)} />
          <DialogHeader><DialogTitle>Novo Planograma</DialogTitle></DialogHeader>
          <div className="mt-2 space-y-3">
            <div><Label className="text-xs font-medium text-muted-foreground">Nome</Label><Input value={form.name} onChange={(event) => setForm((current) => ({ ...current, name: event.target.value }))} className="mt-1 h-9" /></div>
            <div className="grid grid-cols-2 gap-3">
              <div><Label className="text-xs font-medium text-muted-foreground">Loja</Label><Select value={form.store_id} onValueChange={(value) => setForm((current) => ({ ...current, store_id: value }))}><SelectContent>{stores.map((store) => <SelectItem key={store.id} value={store.id}>{store.name}</SelectItem>)}</SelectContent></Select></div>
              <div><Label className="text-xs font-medium text-muted-foreground">Equipamento</Label><Select value={form.equipment_id} onValueChange={(value) => setForm((current) => ({ ...current, equipment_id: value }))}><SelectContent><SelectItem value="">Sem equipamento</SelectItem>{equipment.map((item) => <SelectItem key={item.id} value={item.id}>{item.name}</SelectItem>)}</SelectContent></Select></div>
            </div>
            <div className="grid grid-cols-2 gap-3">
              <div><Label className="text-xs font-medium text-muted-foreground">Categoria</Label><Input value={form.category} onChange={(event) => setForm((current) => ({ ...current, category: event.target.value }))} className="mt-1 h-9" /></div>
              <div><Label className="text-xs font-medium text-muted-foreground">Cenario</Label><Select value={form.scenario} onValueChange={(value) => setForm((current) => ({ ...current, scenario: value }))}><SelectContent>{SCENARIOS.map((scenario) => <SelectItem key={scenario} value={scenario}>{scenario}</SelectItem>)}</SelectContent></Select></div>
            </div>
          </div>
          <div className="mt-4 flex justify-end gap-2">
            <Button variant="outline" onClick={() => setDialogOpen(false)}>Cancelar</Button>
            <Button onClick={handleCreate} disabled={saving || !form.name || !form.store_id}>{saving ? "Criando..." : "Criar Planograma"}</Button>
          </div>
        </DialogContent>
      </Dialog>
    </div>
  );
}

function Loader() {
  return <div className="flex h-full items-center justify-center"><div className="h-8 w-8 animate-spin rounded-full border-4 border-blue-200 border-t-blue-600" /></div>;
}
