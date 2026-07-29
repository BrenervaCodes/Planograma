import { useEffect, useState } from "react";
import { Link, useParams } from "react-router-dom";
import { base44 } from "@/api/base44Client";
import { ArrowLeft, BarChart3, ChevronDown, ChevronUp, Columns, Copy, Grid3X3, Layers, Minus, Package, Plus, Save, Search, Trash2, ZoomIn, ZoomOut } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useToast } from "@/components/ui/use-toast";

const SCALE = 3;
const SHELF_BAR_THICKNESS = 6;
const DEFAULT_SHELF_HEIGHT = 40;
const DEFAULT_EQUIPMENT_WIDTH = 120;

export default function PlanogramEditor() {
  const { id } = useParams();
  const [planogram, setPlanogram] = useState(null);
  const [equipment, setEquipment] = useState(null);
  const [products, setProducts] = useState([]);
  const [layout, setLayout] = useState({ bays: 1, shelves: [] });
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [zoom, setZoom] = useState(1);
  const [showGrid, setShowGrid] = useState(true);
  const [showStats, setShowStats] = useState(true);
  const [productSearch, setProductSearch] = useState("");
  const [dragProduct, setDragProduct] = useState(null);
  const [selectedItem, setSelectedItem] = useState(null);
  const [selectedShelf, setSelectedShelf] = useState(null);
  const { toast } = useToast();

  useEffect(() => {
    Promise.all([
      base44.entities.Planogram.get(id),
      base44.entities.Product.list("-description", 500),
      base44.entities.Equipment.list(),
    ]).then(([p, prods, equips]) => {
      setPlanogram(p);
      setProducts(prods);
      const eq = equips.find((item) => item.id === p.equipment_id);
      setEquipment(eq);
      let layoutData = { bays: 1, shelves: [] };
      try {
        if (p.layout_data) layoutData = JSON.parse(p.layout_data);
      } catch {
        layoutData = { bays: 1, shelves: [] };
      }
      if (!layoutData.shelves || layoutData.shelves.length === 0) {
        const numShelves = eq?.num_shelves || 4;
        const shelfHeight = eq?.height ? Math.floor(eq.height / numShelves) : DEFAULT_SHELF_HEIGHT;
        layoutData = {
          bays: layoutData.bays || 1,
          shelves: Array.from({ length: numShelves }, (_, index) => ({
            id: `shelf-${Date.now()}-${index}`,
            height: shelfHeight,
            products: [],
          })),
        };
      }
      if (!layoutData.bays) layoutData.bays = 1;
      setLayout(layoutData);
    }).finally(() => setLoading(false));
  }, [id]);

  const addShelf = () => {
    setLayout((current) => ({
      ...current,
      shelves: [...current.shelves, { id: `shelf-${Date.now()}`, height: DEFAULT_SHELF_HEIGHT, products: [] }],
    }));
  };

  const removeShelf = (shelfIdx) => {
    setLayout((current) => ({ ...current, shelves: current.shelves.filter((_, index) => index !== shelfIdx) }));
    if (selectedShelf === shelfIdx) setSelectedShelf(null);
  };

  const updateShelfHeight = (shelfIdx, height) => {
    setLayout((current) => {
      const shelves = [...current.shelves];
      shelves[shelfIdx] = { ...shelves[shelfIdx], height: Math.max(10, height) };
      return { ...current, shelves };
    });
  };

  const addBay = () => setLayout((current) => ({ ...current, bays: Math.min(6, (current.bays || 1) + 1) }));
  const removeBay = () => setLayout((current) => ({ ...current, bays: Math.max(1, (current.bays || 1) - 1) }));

  const addProductToShelf = (shelfIdx, product) => {
    setLayout((current) => {
      const shelves = [...current.shelves];
      shelves[shelfIdx] = {
        ...shelves[shelfIdx],
        products: [...shelves[shelfIdx].products, {
          id: `${product.id}-${Date.now()}`,
          productId: product.id,
          name: product.description,
          brand: product.brand,
          category: product.category,
          width: product.width || 8,
          height: product.height || 20,
          depth: product.depth || 10,
          color: product.dominant_color || "#94a3b8",
          photo: product.photo,
          facing: product.min_facing || 1,
          stacking: 1,
          price: product.price,
        }],
      };
      return { ...current, shelves };
    });
  };

  const removeProductFromShelf = (shelfIdx, productIdx) => {
    setLayout((current) => {
      const shelves = [...current.shelves];
      shelves[shelfIdx] = { ...shelves[shelfIdx], products: shelves[shelfIdx].products.filter((_, index) => index !== productIdx) };
      return { ...current, shelves };
    });
    setSelectedItem(null);
  };

  const duplicateProduct = (shelfIdx, productIdx) => {
    setLayout((current) => {
      const shelves = [...current.shelves];
      const item = { ...shelves[shelfIdx].products[productIdx], id: `dup-${Date.now()}` };
      shelves[shelfIdx] = { ...shelves[shelfIdx], products: [...shelves[shelfIdx].products, item] };
      return { ...current, shelves };
    });
  };

  const updateProductProp = (shelfIdx, productIdx, prop, value) => {
    setLayout((current) => {
      const shelves = [...current.shelves];
      const newProducts = [...shelves[shelfIdx].products];
      newProducts[productIdx] = { ...newProducts[productIdx], [prop]: value };
      shelves[shelfIdx] = { ...shelves[shelfIdx], products: newProducts };
      return { ...current, shelves };
    });
  };

  const handleDrop = (shelfIdx, event) => {
    event.preventDefault();
    if (dragProduct) {
      addProductToShelf(shelfIdx, dragProduct);
      setDragProduct(null);
    }
  };

  const handleSave = async () => {
    setSaving(true);
    const totalProducts = layout.shelves.reduce((acc, shelf) => acc + shelf.products.length, 0);
    const totalWidth = equipment?.width || DEFAULT_EQUIPMENT_WIDTH;
    const usedWidth = layout.shelves.reduce((acc, shelf) => acc + shelf.products.reduce((sum, product) => sum + (product.width || 10) * (product.facing || 1), 0), 0);
    const totalAvail = totalWidth * layout.shelves.length;
    const utilization = totalAvail > 0 ? Math.round((usedWidth / totalAvail) * 100) : 0;
    await base44.entities.Planogram.update(id, {
      layout_data: JSON.stringify(layout),
      total_products: totalProducts,
      space_utilization: utilization,
    });
    toast({ title: "Planograma salvo" });
    setSaving(false);
  };

  const stats = (() => {
    const totalWidth = equipment?.width || DEFAULT_EQUIPMENT_WIDTH;
    const categories = {};
    const brands = {};
    let totalItems = 0;
    let totalUsedWidth = 0;
    layout.shelves.forEach((shelf) => {
      let shelfUsed = 0;
      shelf.products.forEach((product) => {
        const width = (product.width || 8) * (product.facing || 1);
        shelfUsed += width;
        totalItems += 1;
        if (product.category) categories[product.category] = (categories[product.category] || 0) + 1;
        if (product.brand) brands[product.brand] = (brands[product.brand] || 0) + 1;
      });
      totalUsedWidth += shelfUsed;
    });
    const totalAvail = totalWidth * layout.shelves.length;
    return {
      totalItems,
      utilization: totalAvail > 0 ? Math.round((totalUsedWidth / totalAvail) * 100) : 0,
      categories: Object.entries(categories).sort((a, b) => b[1] - a[1]).slice(0, 5),
      brands: Object.entries(brands).sort((a, b) => b[1] - a[1]).slice(0, 5),
    };
  })();

  const filteredProducts = products.filter((product) =>
    product.status === "Ativo" && (!productSearch || product.description?.toLowerCase().includes(productSearch.toLowerCase()) || product.brand?.toLowerCase().includes(productSearch.toLowerCase()))
  );

  const equipmentWidth = equipment?.width || DEFAULT_EQUIPMENT_WIDTH;
  const totalHeight = layout.shelves.reduce((acc, shelf) => acc + (shelf.height || DEFAULT_SHELF_HEIGHT), 0);
  const bays = layout.bays || 1;
  const bayWidth = equipmentWidth / bays;

  if (loading) return <div className="flex h-screen items-center justify-center"><div className="h-8 w-8 animate-spin rounded-full border-4 border-blue-200 border-t-blue-600" /></div>;

  const backUrl = planogram?.store_id ? `/planograms?store=${planogram.store_id}` : "/planograms";

  return (
    <div className="flex h-screen flex-col overflow-hidden bg-gray-50">
      <div className="flex h-14 shrink-0 items-center justify-between gap-3 border-b border-border bg-white px-4">
        <div className="flex min-w-0 items-center gap-3">
          <Link to={backUrl}><Button variant="ghost" size="icon" className="h-9 w-9"><ArrowLeft className="h-4 w-4" /></Button></Link>
          <div className="min-w-0">
            <h2 className="truncate text-sm font-semibold">{planogram?.name}</h2>
            <p className="text-[11px] text-muted-foreground">v{planogram?.version || 1} | {planogram?.scenario || "Padrao"}</p>
          </div>
        </div>
        <div className="flex items-center gap-1.5 overflow-x-auto">
          <Button variant="ghost" size="sm" className="h-8 text-xs" onClick={addShelf}><Plus className="h-3.5 w-3.5" /> Prateleira</Button>
          <Button variant="ghost" size="sm" className="h-8 text-xs" onClick={addBay}><Plus className="h-3.5 w-3.5" /> Baia</Button>
          <Button variant="ghost" size="sm" className="h-8 text-xs" onClick={removeBay} disabled={bays <= 1}><Minus className="h-3.5 w-3.5" /> Baia</Button>
          <Button variant={showGrid ? "secondary" : "ghost"} size="icon" className="h-9 w-9" onClick={() => setShowGrid(!showGrid)}><Grid3X3 className="h-4 w-4" /></Button>
          <Button variant={showStats ? "secondary" : "ghost"} size="icon" className="h-9 w-9" onClick={() => setShowStats(!showStats)}><BarChart3 className="h-4 w-4" /></Button>
          <div className="flex items-center gap-1 rounded-lg bg-muted p-0.5">
            <Button variant="ghost" size="icon" className="h-8 w-8" onClick={() => setZoom((value) => Math.max(0.4, value - 0.1))}><ZoomOut className="h-3.5 w-3.5" /></Button>
            <span className="w-12 text-center text-xs font-medium">{Math.round(zoom * 100)}%</span>
            <Button variant="ghost" size="icon" className="h-8 w-8" onClick={() => setZoom((value) => Math.min(2.5, value + 0.1))}><ZoomIn className="h-3.5 w-3.5" /></Button>
          </div>
          <Button onClick={handleSave} disabled={saving} className="h-9"><Save className="h-3.5 w-3.5" /> {saving ? "Salvando..." : "Salvar"}</Button>
        </div>
      </div>

      <div className="flex min-h-0 flex-1 overflow-hidden">
        <div className="flex w-60 shrink-0 flex-col border-r border-border bg-white">
          <div className="border-b border-border p-3">
            <p className="mb-2 text-xs font-semibold uppercase tracking-wider text-muted-foreground">Produtos</p>
            <div className="relative">
              <Search className="absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-muted-foreground" />
              <Input placeholder="Buscar..." value={productSearch} onChange={(event) => setProductSearch(event.target.value)} className="h-8 pl-8 text-xs" />
            </div>
          </div>
          <div className="flex-1 space-y-1 overflow-y-auto p-2">
            {filteredProducts.map((product) => (
              <div key={product.id} draggable onDragStart={() => setDragProduct(product)} onDragEnd={() => setDragProduct(null)} className="flex cursor-grab items-center gap-2 rounded-lg border border-transparent p-2 transition-colors hover:border-blue-200 hover:bg-blue-50 active:cursor-grabbing">
                {product.photo ? <img src={product.photo} alt="" className="h-8 w-8 shrink-0 rounded object-cover" /> : <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded" style={{ backgroundColor: product.dominant_color || "#e2e8f0" }}><Package className="h-3 w-3 text-white" /></div>}
                <div className="min-w-0"><p className="truncate text-[11px] font-medium">{product.description}</p><p className="text-[10px] text-muted-foreground">{product.brand || product.category || ""}</p></div>
              </div>
            ))}
          </div>
        </div>

        <div className="flex-1 overflow-auto p-8">
          <div className={`mx-auto ${showGrid ? "planogram-grid" : ""}`} style={{ transform: `scale(${zoom})`, transformOrigin: "top center", width: "fit-content" }}>
            <div className="flex">
              <div className="flex w-10 flex-col justify-end pr-2" style={{ height: totalHeight * SCALE }}>
                {layout.shelves.map((shelf, index) => {
                  const cumulative = layout.shelves.slice(0, index + 1).reduce((acc, item) => acc + item.height, 0);
                  return <div key={shelf.id} className="relative" style={{ height: shelf.height * SCALE }}><span className="absolute bottom-0 right-0 text-[9px] text-muted-foreground">{cumulative}cm</span></div>;
                })}
              </div>
              <div className="relative rounded-lg border-2 border-gray-700 bg-white shadow-lg" style={{ width: equipmentWidth * SCALE, minHeight: totalHeight * SCALE }}>
                {bays > 1 && Array.from({ length: bays - 1 }, (_, index) => (
                  <div key={index} className="absolute bottom-0 top-0 z-20 w-0.5 bg-gray-700" style={{ left: `${((index + 1) * equipmentWidth / bays) * SCALE}px` }} />
                ))}
                {layout.shelves.map((shelf, shelfIdx) => {
                  const shelfH = (shelf.height || DEFAULT_SHELF_HEIGHT) * SCALE;
                  const isShelfSelected = selectedShelf === shelfIdx;
                  return (
                    // A classe `group` e o que faz o botao de remover prateleira aparecer no
                    // hover. Sem ela ele fica em opacity-0 para sempre: invisivel e clicavel,
                    // dando para apagar uma prateleira sem ver o que se clicou.
                    <div key={shelf.id} className="group relative" style={{ height: shelfH }} onClick={(event) => { if (event.target === event.currentTarget) setSelectedShelf(shelfIdx); }}>
                      <div className={`relative h-full transition-colors ${dragProduct ? "bg-blue-50/40" : ""} ${isShelfSelected ? "bg-amber-50/30" : ""}`} onDragOver={(event) => event.preventDefault()} onDrop={(event) => handleDrop(shelfIdx, event)}>
                        <div className="flex h-full items-end gap-px px-1">
                          {shelf.products.map((item, productIdx) => {
                            const itemW = (item.width || 8) * (item.facing || 1) * SCALE;
                            const itemH = Math.min((item.height || 20) * SCALE, shelfH - SHELF_BAR_THICKNESS - 2);
                            const isSelected = selectedItem?.shelfIdx === shelfIdx && selectedItem?.productIdx === productIdx;
                            return (
                              <div key={item.id} className={`shelf-product relative flex flex-col items-center justify-end overflow-hidden rounded-sm border border-gray-300 ${isSelected ? "z-10 ring-2 ring-blue-500" : "hover:ring-1 hover:ring-blue-300"}`} style={{ width: itemW, height: itemH, backgroundColor: item.color || "#94a3b8" }} onClick={(event) => { event.stopPropagation(); setSelectedItem({ shelfIdx, productIdx }); setSelectedShelf(null); }}>
                                {item.photo ? <img src={item.photo} alt="" className="absolute inset-0 h-full w-full object-contain" /> : <div className="absolute inset-0 bg-gradient-to-t from-black/30 to-transparent" />}
                                {itemH > 28 && <div className="relative z-10 px-0.5 pb-0.5 text-center"><p className="truncate text-[8px] font-medium leading-tight text-white" style={{ maxWidth: itemW - 4 }}>{item.name}</p>{item.facing > 1 && <p className="text-[7px] text-white/80">x{item.facing}</p>}</div>}
                              </div>
                            );
                          })}
                        </div>
                        {shelf.products.length === 0 && <div className="pointer-events-none absolute inset-0 flex items-center justify-center"><p className="text-[11px] font-medium text-muted-foreground/40">Prateleira {shelfIdx + 1} - arraste produtos</p></div>}
                        <div className="absolute left-1 top-1 z-20"><span className="rounded bg-white/80 px-1.5 py-0.5 text-[9px] font-semibold text-muted-foreground/50">P{shelfIdx + 1}</span></div>
                        <button onClick={(event) => { event.stopPropagation(); removeShelf(shelfIdx); }} className="absolute right-1 top-1 z-20 flex h-5 w-5 items-center justify-center rounded bg-red-500 text-[10px] text-white opacity-0 transition-opacity hover:bg-red-600 group-hover:opacity-100" title="Remover prateleira">x</button>
                      </div>
                      <div className="absolute bottom-0 left-0 right-0 border-t border-gray-600 bg-gray-500" style={{ height: SHELF_BAR_THICKNESS }} />
                    </div>
                  );
                })}
                <button onClick={addShelf} className="flex w-full items-center justify-center gap-1 border-t-2 border-dashed border-gray-300 py-2 text-xs text-muted-foreground transition-colors hover:bg-blue-50 hover:text-blue-600"><Plus className="h-3 w-3" /> Adicionar prateleira</button>
              </div>
            </div>
            <div className="ml-10 mt-1 flex"><div className="flex" style={{ width: equipmentWidth * SCALE }}>{Array.from({ length: bays }, (_, index) => <div key={index} className="flex flex-1 justify-center"><span className="text-[9px] text-muted-foreground">Baia {index + 1} ({Math.round(bayWidth)}cm)</span></div>)}</div></div>
          </div>
        </div>

        <div className="flex w-72 shrink-0 flex-col overflow-y-auto border-l border-border bg-white">
          {selectedItem && layout.shelves[selectedItem.shelfIdx]?.products[selectedItem.productIdx] ? (() => {
            const item = layout.shelves[selectedItem.shelfIdx].products[selectedItem.productIdx];
            return (
              <div className="border-b border-border p-4">
                <div className="mb-3 flex items-center justify-between"><p className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">Produto</p><Button variant="ghost" size="icon" className="h-7 w-7" onClick={() => setSelectedItem(null)}>x</Button></div>
                <p className="mb-3 text-sm font-semibold">{item.name}</p>
                <Stepper label="Facings" value={item.facing || 1} onDec={() => updateProductProp(selectedItem.shelfIdx, selectedItem.productIdx, "facing", Math.max(1, (item.facing || 1) - 1))} onInc={() => updateProductProp(selectedItem.shelfIdx, selectedItem.productIdx, "facing", (item.facing || 1) + 1)} />
                <Stepper label="Empilhamento" value={item.stacking || 1} onDec={() => updateProductProp(selectedItem.shelfIdx, selectedItem.productIdx, "stacking", Math.max(1, (item.stacking || 1) - 1))} onInc={() => updateProductProp(selectedItem.shelfIdx, selectedItem.productIdx, "stacking", (item.stacking || 1) + 1)} />
                <div className="mt-3 flex gap-2">
                  <Button variant="outline" size="sm" className="h-8 flex-1 text-xs" onClick={() => duplicateProduct(selectedItem.shelfIdx, selectedItem.productIdx)}><Copy className="h-3 w-3" /> Duplicar</Button>
                  <Button variant="outline" size="sm" className="h-8 flex-1 border-red-200 text-xs text-red-500 hover:bg-red-50" onClick={() => removeProductFromShelf(selectedItem.shelfIdx, selectedItem.productIdx)}><Trash2 className="h-3 w-3" /> Remover</Button>
                </div>
              </div>
            );
          })() : null}
          {selectedShelf !== null && !selectedItem && layout.shelves[selectedShelf] && (
            <div className="border-b border-border p-4">
              <div className="mb-3 flex items-center justify-between"><p className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">Prateleira {selectedShelf + 1}</p><Button variant="ghost" size="icon" className="h-7 w-7" onClick={() => setSelectedShelf(null)}>x</Button></div>
              <Label className="text-[11px] text-muted-foreground">Altura (cm)</Label>
              <Input type="number" value={layout.shelves[selectedShelf].height || DEFAULT_SHELF_HEIGHT} onChange={(event) => updateShelfHeight(selectedShelf, parseInt(event.target.value) || DEFAULT_SHELF_HEIGHT)} className="mt-1 h-9 text-sm" />
              <Button variant="outline" size="sm" className="mt-3 h-8 w-full border-red-200 text-xs text-red-500 hover:bg-red-50" onClick={() => removeShelf(selectedShelf)}><Trash2 className="h-3 w-3" /> Remover prateleira</Button>
            </div>
          )}
          <div className="border-b border-border p-4">
            <p className="mb-3 text-xs font-semibold uppercase tracking-wider text-muted-foreground">Estrutura</p>
            <div className="grid grid-cols-2 gap-2 text-xs">
              <StatBox icon={Layers} label="Prateleiras" value={layout.shelves.length} />
              <StatBox icon={Columns} label="Baias" value={bays} />
            </div>
            <div className="mt-2 space-y-0.5 text-[11px] text-muted-foreground"><p>Largura: {equipmentWidth}cm {bays > 1 && `(${Math.round(bayWidth)}cm/baia)`}</p><p>Altura total: {totalHeight}cm</p></div>
          </div>
          {showStats && (
            <div className="space-y-4 p-4">
              <p className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">Estatisticas</p>
              <div className="grid grid-cols-2 gap-2">
                <div className="rounded-xl bg-blue-50 p-3 text-center"><p className="text-lg font-bold text-blue-700">{stats.totalItems}</p><p className="text-[10px] text-blue-600">Produtos</p></div>
                <div className="rounded-xl bg-emerald-50 p-3 text-center"><p className="text-lg font-bold text-emerald-700">{stats.utilization}%</p><p className="text-[10px] text-emerald-600">Utilizacao</p></div>
              </div>
              <div><div className="mb-1 flex justify-between text-[11px] text-muted-foreground"><span>Espaco</span><span>{stats.utilization}%</span></div><div className="h-2 overflow-hidden rounded-full bg-gray-100"><div className="h-full rounded-full bg-gradient-to-r from-blue-500 to-emerald-500 transition-all" style={{ width: `${Math.min(100, stats.utilization)}%` }} /></div></div>
              <Breakdown title="Por Categoria" items={stats.categories} />
              <Breakdown title="Por Marca" items={stats.brands} />
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

function Stepper({ label, value, onDec, onInc }) {
  return (
    <div className="mb-2.5">
      <label className="text-[11px] text-muted-foreground">{label}</label>
      <div className="mt-1 flex items-center gap-2">
        <Button variant="outline" size="icon" className="h-7 w-7" onClick={onDec}><ChevronDown className="h-3 w-3" /></Button>
        <span className="w-8 text-center text-sm font-semibold">{value}</span>
        <Button variant="outline" size="icon" className="h-7 w-7" onClick={onInc}><ChevronUp className="h-3 w-3" /></Button>
      </div>
    </div>
  );
}

function StatBox({ icon: Icon, label, value }) {
  return <div className="rounded-lg bg-muted/50 p-2.5"><div className="mb-0.5 flex items-center gap-1.5 text-muted-foreground"><Icon className="h-3 w-3" /> {label}</div><p className="text-lg font-bold">{value}</p></div>;
}

function Breakdown({ title, items }) {
  if (!items.length) return null;
  return (
    <div>
      <p className="mb-2 text-[11px] font-medium text-muted-foreground">{title}</p>
      <div className="space-y-1.5">
        {items.map(([label, count]) => <div key={label} className="flex items-center justify-between text-xs"><span className="truncate text-muted-foreground">{label}</span><span className="font-semibold">{count}</span></div>)}
      </div>
    </div>
  );
}
