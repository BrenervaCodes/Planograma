const STORAGE_KEY = "planograma-local-db";

const seed = {
  Store: [
    {
      id: "store-1",
      name: "Loja Centro",
      erp_code: "001",
      address: "Rua Principal, 100",
      city: "Sao Paulo",
      state: "SP",
      region: "Sudeste",
      cluster: "Premium",
      store_type: "Supermercado",
      sales_area: 950,
      num_aisles: 12,
      status: "Ativa",
      created_date: new Date().toISOString(),
    },
  ],
  Equipment: [
    {
      id: "equipment-1",
      name: "Gondola Bebidas",
      equipment_type: "Gondola",
      height: 180,
      width: 120,
      depth_cm: 45,
      num_shelves: 4,
      shelf_heights: "45,45,45,45",
      max_weight_per_shelf: 40,
      color: "#475569",
      aisle: "A1",
      position: "Entrada",
      status: "Disponivel",
      created_date: new Date().toISOString(),
    },
  ],
  Product: [
    {
      id: "product-1",
      erp_code: "P001",
      barcode: "789000000001",
      description: "Refrigerante Cola 2L",
      brand: "Marca A",
      category: "Bebidas",
      supplier: "Distribuidora A",
      height: 32,
      width: 11,
      depth: 11,
      dominant_color: "#dc2626",
      packaging: "Garrafa",
      min_facing: 2,
      max_facing: 8,
      price: 8.99,
      monthly_sales: 430,
      status: "Ativo",
      created_date: new Date().toISOString(),
    },
    {
      id: "product-2",
      erp_code: "P002",
      barcode: "789000000002",
      description: "Agua Mineral 1,5L",
      brand: "Fonte Azul",
      category: "Bebidas",
      height: 30,
      width: 9,
      depth: 9,
      dominant_color: "#0284c7",
      packaging: "Garrafa",
      min_facing: 3,
      max_facing: 10,
      price: 3.49,
      monthly_sales: 780,
      status: "Ativo",
      created_date: new Date().toISOString(),
    },
    {
      id: "product-3",
      erp_code: "P003",
      barcode: "789000000003",
      description: "Suco Uva 1L",
      brand: "Campo Bom",
      category: "Bebidas",
      height: 22,
      width: 7,
      depth: 7,
      dominant_color: "#7c3aed",
      packaging: "Caixa",
      min_facing: 2,
      max_facing: 7,
      price: 6.79,
      monthly_sales: 260,
      status: "Ativo",
      created_date: new Date().toISOString(),
    },
  ],
  Planogram: [
    {
      id: "planogram-1",
      name: "Bebidas - Padrao",
      store_id: "store-1",
      equipment_id: "equipment-1",
      category: "Bebidas",
      scenario: "Padrao",
      status: "Rascunho",
      version: 1,
      total_products: 0,
      space_utilization: 0,
      layout_data: JSON.stringify({ bays: 1, shelves: [] }),
      created_date: new Date().toISOString(),
    },
  ],
};

function readDb() {
  const raw = localStorage.getItem(STORAGE_KEY);
  if (!raw) {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(seed));
    return structuredClone(seed);
  }
  return JSON.parse(raw);
}

function writeDb(db) {
  localStorage.setItem(STORAGE_KEY, JSON.stringify(db));
}

function makeEntity(name) {
  return {
    async list(order = "-created_date", limit = 1000) {
      const db = readDb();
      let items = [...(db[name] || [])];
      const desc = order?.startsWith("-");
      const field = desc ? order.slice(1) : order;
      if (field) {
        items.sort((a, b) => {
          const av = a[field] || "";
          const bv = b[field] || "";
          return desc ? String(bv).localeCompare(String(av)) : String(av).localeCompare(String(bv));
        });
      }
      return items.slice(0, limit);
    },
    async get(id) {
      const db = readDb();
      const item = (db[name] || []).find((entry) => entry.id === id);
      if (!item) throw new Error(`${name} nao encontrado`);
      return item;
    },
    async create(data) {
      const db = readDb();
      const item = {
        ...data,
        id: data.id || `${name.toLowerCase()}-${crypto.randomUUID()}`,
        created_date: data.created_date || new Date().toISOString(),
        updated_date: new Date().toISOString(),
      };
      db[name] = [item, ...(db[name] || [])];
      writeDb(db);
      return item;
    },
    async update(id, data) {
      const db = readDb();
      db[name] = (db[name] || []).map((entry) =>
        entry.id === id ? { ...entry, ...data, updated_date: new Date().toISOString() } : entry
      );
      writeDb(db);
      return db[name].find((entry) => entry.id === id);
    },
    async delete(id) {
      const db = readDb();
      db[name] = (db[name] || []).filter((entry) => entry.id !== id);
      writeDb(db);
      return true;
    },
  };
}

export const base44 = {
  entities: {
    Store: makeEntity("Store"),
    Equipment: makeEntity("Equipment"),
    Product: makeEntity("Product"),
    Planogram: makeEntity("Planogram"),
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
