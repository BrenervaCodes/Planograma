import { useEffect, useState } from "react";
import { base44 } from "@/api/base44Client";
import { Edit2, Monitor, Plus, Ruler, Search, Trash2 } from "lucide-react";
import { motion } from "framer-motion";
import { Button } from "@/components/ui/button";
import { Dialog, DialogCloseButton, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem } from "@/components/ui/select";
import { useToast } from "@/components/ui/use-toast";

const TYPES = ["Gondola", "Refrigerador", "Freezer", "Ponta de Gondola", "Ilha", "Checkstand", "Expositor"];
const emptyEquip = { name: "", equipment_type: "", height: "", width: "", depth_cm: "", num_shelves: "", shelf_heights: "", max_weight_per_shelf: "", color: "", aisle: "", position: "", status: "Disponivel" };

export default function EquipmentPage() {
  const [items, setItems] = useState([]);
  const [loading, setLoading] = useState(true);
  const [search, setSearch] = useState("");
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editItem, setEditItem] = useState(null);
  const [form, setForm] = useState(emptyEquip);
  const [saving, setSaving] = useState(false);
  const { toast } = useToast();

  const load = () => {
    setLoading(true);
    base44.entities.Equipment.list("-created_date", 200).then(setItems).finally(() => setLoading(false));
  };
  useEffect(load, []);

  const filtered = items.filter((item) => !search || item.name?.toLowerCase().includes(search.toLowerCase()) || item.equipment_type?.toLowerCase().includes(search.toLowerCase()));

  const openNew = () => {
    setEditItem(null);
    setForm(emptyEquip);
    setDialogOpen(true);
  };

  const openEdit = (item) => {
    setEditItem(item);
    setForm({ ...emptyEquip, ...item });
    setDialogOpen(true);
  };

  const handleSave = async () => {
    setSaving(true);
    const data = { ...form };
    ["height", "width", "depth_cm", "num_shelves", "max_weight_per_shelf"].forEach((key) => {
      if (data[key]) data[key] = Number(data[key]);
      else delete data[key];
    });
    try {
      if (editItem) await base44.entities.Equipment.update(editItem.id, data);
      else await base44.entities.Equipment.create(data);
      toast({ title: editItem ? "Equipamento atualizado" : "Equipamento criado" });
      setDialogOpen(false);
      load();
    } catch {
      toast({ title: "Erro ao salvar", variant: "destructive" });
    }
    setSaving(false);
  };

  const handleDelete = async (id) => {
    if (!confirm("Excluir este equipamento?")) return;
    await base44.entities.Equipment.delete(id);
    toast({ title: "Equipamento excluido" });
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
          <h1 className="text-2xl font-bold">Equipamentos</h1>
          <p className="mt-1 text-sm text-muted-foreground">{items.length} equipamentos</p>
        </div>
        <Button onClick={openNew} className="h-10"><Plus className="h-4 w-4" /> Novo Equipamento</Button>
      </div>
      <div className="relative max-w-md">
        <Search className="absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
        <Input placeholder="Buscar equipamentos..." value={search} onChange={(event) => setSearch(event.target.value)} className="h-10 pl-9" />
      </div>
      <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3">
        {filtered.map((item, index) => (
          <motion.div key={item.id} initial={{ opacity: 0, y: 10 }} animate={{ opacity: 1, y: 0 }} transition={{ delay: index * 0.03 }} className="rounded-2xl border border-border bg-white p-5 transition-shadow hover:shadow-md">
            <div className="mb-3 flex items-start justify-between">
              <div className="flex items-center gap-3">
                <div className="flex h-11 w-11 items-center justify-center rounded-xl bg-gradient-to-br from-violet-500 to-purple-600">
                  <Monitor className="h-5 w-5 text-white" />
                </div>
                <div>
                  <p className="text-sm font-semibold">{item.name}</p>
                  <p className="text-xs text-muted-foreground">{item.equipment_type}</p>
                </div>
              </div>
              <span className="rounded-full bg-emerald-50 px-2 py-0.5 text-[11px] font-medium text-emerald-700">{item.status}</span>
            </div>
            <div className="mb-4 space-y-1.5 text-xs text-muted-foreground">
              {item.width && item.height && item.depth_cm && <div className="flex items-center gap-1.5"><Ruler className="h-3 w-3" /> {item.width}x{item.height}x{item.depth_cm}cm</div>}
              {item.num_shelves && <div>{item.num_shelves} prateleiras</div>}
              {item.aisle && <div>Corredor: {item.aisle}</div>}
            </div>
            <div className="flex justify-end gap-1">
              <Button variant="ghost" size="sm" onClick={() => openEdit(item)} className="h-8 text-xs"><Edit2 className="h-3 w-3" /> Editar</Button>
              <Button variant="ghost" size="sm" onClick={() => handleDelete(item.id)} className="h-8 text-xs text-red-500"><Trash2 className="h-3 w-3" /> Excluir</Button>
            </div>
          </motion.div>
        ))}
      </div>
      <Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
        <DialogContent className="max-w-lg">
          <DialogCloseButton onClick={() => setDialogOpen(false)} />
          <DialogHeader><DialogTitle>{editItem ? "Editar Equipamento" : "Novo Equipamento"}</DialogTitle></DialogHeader>
          <div className="mt-2 grid grid-cols-2 gap-3">
            <Field label="Nome" name="name" />
            <Field label="Tipo" name="equipment_type" options={TYPES} half />
            <Field label="Status" name="status" options={["Disponivel", "Em Uso", "Manutencao"]} half />
            <Field label="Largura (cm)" name="width" type="number" half />
            <Field label="Altura (cm)" name="height" type="number" half />
            <Field label="Profundidade (cm)" name="depth_cm" type="number" half />
            <Field label="Numero de Prateleiras" name="num_shelves" type="number" half />
            <Field label="Alturas das Prateleiras (cm)" name="shelf_heights" />
            <Field label="Peso maximo por prateleira (kg)" name="max_weight_per_shelf" type="number" half />
            <Field label="Cor" name="color" half />
            <Field label="Corredor" name="aisle" half />
            <Field label="Posicao" name="position" half />
          </div>
          <div className="mt-4 flex justify-end gap-2">
            <Button variant="outline" onClick={() => setDialogOpen(false)}>Cancelar</Button>
            <Button onClick={handleSave} disabled={saving || !form.name || !form.equipment_type}>{saving ? "Salvando..." : "Salvar"}</Button>
          </div>
        </DialogContent>
      </Dialog>
    </div>
  );
}

function Loader() {
  return <div className="flex h-full items-center justify-center"><div className="h-8 w-8 animate-spin rounded-full border-4 border-blue-200 border-t-blue-600" /></div>;
}
