import { useEffect, useState } from "react";
import { base44 } from "@/api/base44Client";
import { Edit2, Eye, Package, Plus, Search, Trash2, Upload } from "lucide-react";
import { AnimatePresence, motion } from "framer-motion";
import { Button } from "@/components/ui/button";
import { Dialog, DialogCloseButton, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem } from "@/components/ui/select";
import { useToast } from "@/components/ui/use-toast";

const CATEGORIES = ["Bebidas", "Laticinios", "Frios", "Mercearia", "Higiene", "Limpeza", "Hortifruti", "Padaria", "Congelados", "Pet"];
const PACKAGING = ["Caixa", "Garrafa", "Lata", "Sache", "Pacote", "Bandeja", "Pote", "Outro"];
const emptyProduct = { erp_code: "", internal_code: "", barcode: "", description: "", brand: "", category: "", subcategory: "", department: "", supplier: "", weight: "", height: "", width: "", depth: "", volume: "", dominant_color: "", photo: "", packaging: "", min_facing: 1, max_facing: 10, min_stock: "", max_stock: "", price: "", cost: "", monthly_sales: "", status: "Ativo" };

export default function Products() {
  const [products, setProducts] = useState([]);
  const [loading, setLoading] = useState(true);
  const [search, setSearch] = useState("");
  const [categoryFilter, setCategoryFilter] = useState("all");
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editProduct, setEditProduct] = useState(null);
  const [form, setForm] = useState(emptyProduct);
  const [saving, setSaving] = useState(false);
  const [viewProduct, setViewProduct] = useState(null);
  const { toast } = useToast();

  const load = () => {
    setLoading(true);
    base44.entities.Product.list("-created_date", 200).then(setProducts).finally(() => setLoading(false));
  };
  useEffect(load, []);

  const filtered = products.filter((product) => {
    const matchSearch = !search || product.description?.toLowerCase().includes(search.toLowerCase()) || product.barcode?.includes(search) || product.erp_code?.includes(search);
    const matchCat = categoryFilter === "all" || product.category === categoryFilter;
    return matchSearch && matchCat;
  });

  const openNew = () => {
    setEditProduct(null);
    setForm(emptyProduct);
    setDialogOpen(true);
  };

  const openEdit = (product) => {
    setEditProduct(product);
    setForm({ ...emptyProduct, ...product });
    setDialogOpen(true);
  };

  const handleSave = async () => {
    setSaving(true);
    const data = { ...form };
    ["weight", "height", "width", "depth", "volume", "min_facing", "max_facing", "min_stock", "max_stock", "price", "cost", "monthly_sales"].forEach((key) => {
      if (data[key] !== "" && data[key] !== undefined) data[key] = Number(data[key]);
      else delete data[key];
    });
    try {
      if (editProduct) await base44.entities.Product.update(editProduct.id, data);
      else await base44.entities.Product.create(data);
      toast({ title: editProduct ? "Produto atualizado" : "Produto criado" });
      setDialogOpen(false);
      load();
    } catch {
      toast({ title: "Erro ao salvar", variant: "destructive" });
    }
    setSaving(false);
  };

  const handleDelete = async (id) => {
    if (!confirm("Excluir este produto?")) return;
    await base44.entities.Product.delete(id);
    toast({ title: "Produto excluido" });
    load();
  };

  const handlePhotoUpload = async (event) => {
    const file = event.target.files?.[0];
    if (!file) return;
    const { file_url } = await base44.integrations.Core.UploadFile({ file });
    setForm((current) => ({ ...current, photo: file_url }));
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
          <h1 className="text-2xl font-bold">Produtos</h1>
          <p className="mt-1 text-sm text-muted-foreground">{products.length} produtos cadastrados</p>
        </div>
        <Button onClick={openNew} className="h-10"><Plus className="h-4 w-4" /> Novo Produto</Button>
      </div>
      <div className="flex flex-col gap-3 sm:flex-row">
        <div className="relative flex-1">
          <Search className="absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
          <Input placeholder="Buscar por nome, codigo ou EAN..." value={search} onChange={(event) => setSearch(event.target.value)} className="h-10 pl-9" />
        </div>
        <Select value={categoryFilter} onValueChange={setCategoryFilter}>
          <SelectContent>
            <SelectItem value="all">Todas categorias</SelectItem>
            {CATEGORIES.map((category) => <SelectItem key={category} value={category}>{category}</SelectItem>)}
          </SelectContent>
        </Select>
      </div>
      <div className="overflow-hidden rounded-2xl border border-border bg-white">
        <div className="overflow-x-auto">
          <table className="w-full">
            <thead>
              <tr className="border-b border-border bg-muted/50">
                {["Produto", "Categoria", "Marca", "Dimensoes", "Preco", "Status", "Acoes"].map((heading) => (
                  <th key={heading} className="px-4 py-3 text-left text-xs font-semibold uppercase tracking-wider text-muted-foreground">{heading}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              <AnimatePresence>
                {filtered.map((product) => (
                  <motion.tr key={product.id} initial={{ opacity: 0 }} animate={{ opacity: 1 }} exit={{ opacity: 0 }} className="border-b border-border transition-colors hover:bg-muted/30">
                    <td className="px-4 py-3">
                      <div className="flex items-center gap-3">
                        {product.photo ? <img src={product.photo} alt="" className="h-10 w-10 rounded-lg border object-cover" /> : <div className="flex h-10 w-10 items-center justify-center rounded-lg bg-muted"><Package className="h-4 w-4 text-muted-foreground" /></div>}
                        <div>
                          <p className="text-sm font-medium">{product.description}</p>
                          <p className="text-xs text-muted-foreground">{product.barcode || product.erp_code || "-"}</p>
                        </div>
                      </div>
                    </td>
                    <td className="px-4 py-3 text-sm">{product.category || "-"}</td>
                    <td className="px-4 py-3 text-sm">{product.brand || "-"}</td>
                    <td className="px-4 py-3 text-xs text-muted-foreground">{product.width && product.height && product.depth ? `${product.width}x${product.height}x${product.depth}cm` : "-"}</td>
                    <td className="px-4 py-3 text-sm font-medium">{product.price ? `R$ ${Number(product.price).toFixed(2)}` : "-"}</td>
                    <td className="px-4 py-3"><span className="rounded-full bg-emerald-50 px-2.5 py-1 text-[11px] font-medium text-emerald-700">{product.status}</span></td>
                    <td className="px-4 py-3">
                      <div className="flex items-center gap-1">
                        <Button variant="ghost" size="icon" className="h-8 w-8" onClick={() => setViewProduct(product)}><Eye className="h-3.5 w-3.5" /></Button>
                        <Button variant="ghost" size="icon" className="h-8 w-8" onClick={() => openEdit(product)}><Edit2 className="h-3.5 w-3.5" /></Button>
                        <Button variant="ghost" size="icon" className="h-8 w-8 text-red-500" onClick={() => handleDelete(product.id)}><Trash2 className="h-3.5 w-3.5" /></Button>
                      </div>
                    </td>
                  </motion.tr>
                ))}
              </AnimatePresence>
              {filtered.length === 0 && <tr><td colSpan={7} className="py-12 text-center text-sm text-muted-foreground">Nenhum produto encontrado</td></tr>}
            </tbody>
          </table>
        </div>
      </div>
      <Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
        <DialogContent className="max-h-[85vh] max-w-2xl overflow-y-auto">
          <DialogCloseButton onClick={() => setDialogOpen(false)} />
          <DialogHeader><DialogTitle>{editProduct ? "Editar Produto" : "Novo Produto"}</DialogTitle></DialogHeader>
          <div className="mt-2 grid grid-cols-2 gap-3">
            <Field label="Descricao" name="description" />
            <Field label="Codigo ERP" name="erp_code" half />
            <Field label="Codigo de Barras" name="barcode" half />
            <Field label="Marca" name="brand" half />
            <Field label="Categoria" name="category" options={CATEGORIES} half />
            <Field label="Subcategoria" name="subcategory" half />
            <Field label="Departamento" name="department" half />
            <Field label="Fornecedor" name="supplier" half />
            <Field label="Embalagem" name="packaging" options={PACKAGING} half />
            <Field label="Largura (cm)" name="width" type="number" half />
            <Field label="Altura (cm)" name="height" type="number" half />
            <Field label="Profundidade (cm)" name="depth" type="number" half />
            <Field label="Peso (kg)" name="weight" type="number" half />
            <Field label="Preco (R$)" name="price" type="number" half />
            <Field label="Custo (R$)" name="cost" type="number" half />
            <Field label="Vendas Mensais" name="monthly_sales" type="number" half />
            <Field label="Facing Minimo" name="min_facing" type="number" half />
            <Field label="Facing Maximo" name="max_facing" type="number" half />
            <Field label="Estoque Minimo" name="min_stock" type="number" half />
            <Field label="Estoque Maximo" name="max_stock" type="number" half />
            <Field label="Cor Predominante" name="dominant_color" half />
            <Field label="Status" name="status" options={["Ativo", "Inativo", "Descontinuado"]} half />
            <div className="col-span-2">
              <Label className="text-xs font-medium text-muted-foreground">Foto</Label>
              <div className="mt-1 flex items-center gap-3">
                {form.photo && <img src={form.photo} alt="" className="h-16 w-16 rounded-lg border object-cover" />}
                <label className="flex cursor-pointer items-center gap-2 rounded-lg border border-dashed border-border px-4 py-2 transition-colors hover:bg-muted">
                  <Upload className="h-4 w-4 text-muted-foreground" />
                  <span className="text-sm text-muted-foreground">Upload</span>
                  <input type="file" accept="image/*" className="hidden" onChange={handlePhotoUpload} />
                </label>
              </div>
            </div>
          </div>
          <div className="mt-4 flex justify-end gap-2">
            <Button variant="outline" onClick={() => setDialogOpen(false)}>Cancelar</Button>
            <Button onClick={handleSave} disabled={saving || !form.description}>{saving ? "Salvando..." : "Salvar"}</Button>
          </div>
        </DialogContent>
      </Dialog>
      <Dialog open={!!viewProduct} onOpenChange={() => setViewProduct(null)}>
        <DialogContent className="max-w-lg">
          <DialogCloseButton onClick={() => setViewProduct(null)} />
          <DialogHeader><DialogTitle>{viewProduct?.description}</DialogTitle></DialogHeader>
          {viewProduct && (
            <div className="mt-2 space-y-4">
              {viewProduct.photo && <img src={viewProduct.photo} alt="" className="h-48 w-full rounded-xl object-cover" />}
              <div className="grid grid-cols-2 gap-3 text-sm">
                {[["Codigo ERP", viewProduct.erp_code], ["Codigo de Barras", viewProduct.barcode], ["Marca", viewProduct.brand], ["Categoria", viewProduct.category], ["Fornecedor", viewProduct.supplier], ["Dimensoes", viewProduct.width && viewProduct.height && viewProduct.depth ? `${viewProduct.width}x${viewProduct.height}x${viewProduct.depth}cm` : null], ["Peso", viewProduct.weight ? `${viewProduct.weight}kg` : null], ["Preco", viewProduct.price ? `R$ ${Number(viewProduct.price).toFixed(2)}` : null], ["Facing", `${viewProduct.min_facing || 1} - ${viewProduct.max_facing || 10}`], ["Status", viewProduct.status]].filter(([, value]) => value).map(([key, value]) => (
                  <div key={key}><p className="text-xs text-muted-foreground">{key}</p><p className="font-medium">{value}</p></div>
                ))}
              </div>
            </div>
          )}
        </DialogContent>
      </Dialog>
    </div>
  );
}

function Loader() {
  return <div className="flex h-full items-center justify-center"><div className="h-8 w-8 animate-spin rounded-full border-4 border-blue-200 border-t-blue-600" /></div>;
}
