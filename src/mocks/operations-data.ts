import type {
  AssortmentItem,
  Fixture,
  Product,
  StoreExecution,
  StoreFixture,
  StoreIndicators,
} from '../contracts/operations'
import type { Store } from '../contracts/workspace'
import type { DemoTenant } from './data'

const productSamples: Record<string, { lines: string[]; sizes: string[]; brand: string }> = {
  Refrigerantes: {
    lines: ['Cola original', 'Guaraná', 'Laranja', 'Cola zero'],
    sizes: ['350 ml', '1,5 L', '2 L'],
    brand: 'Boa Fonte',
  },
  Cafés: {
    lines: ['Café torrado e moído', 'Café extraforte', 'Café especial'],
    sizes: ['250 g', '500 g', '1 kg'],
    brand: 'Serra Clara',
  },
  Biscoitos: {
    lines: ['Biscoito amanteigado', 'Cookie com gotas', 'Biscoito integral'],
    sizes: ['100 g', '160 g', '240 g'],
    brand: 'Casa do Trigo',
  },
  'Higiene pessoal': {
    lines: ['Creme dental menta', 'Shampoo neutro', 'Sabonete líquido'],
    sizes: ['90 g', '200 ml', '350 ml'],
    brand: 'Viva Bem',
  },
  Cervejas: {
    lines: ['Lager', 'Pilsen', 'IPA'],
    sizes: ['269 ml', '350 ml', '473 ml'],
    brand: 'Vale do Malte',
  },
  Limpeza: {
    lines: ['Detergente neutro', 'Limpador multiuso', 'Desinfetante floral'],
    sizes: ['500 ml', '1 L', '2 L'],
    brand: 'Casa Limpa',
  },
  Mercearia: {
    lines: ['Arroz tipo 1', 'Feijão carioca', 'Aveia em flocos'],
    sizes: ['500 g', '1 kg', '2 kg'],
    brand: 'Boa Safra',
  },
  Laticínios: {
    lines: ['Iogurte natural', 'Iogurte de morango', 'Bebida láctea'],
    sizes: ['170 g', '400 g', '900 g'],
    brand: 'Leite da Serra',
  },
  Congelados: {
    lines: ['Mix de vegetais', 'Pão de queijo', 'Batata em palitos'],
    sizes: ['300 g', '500 g', '1 kg'],
    brand: 'Frio do Vale',
  },
}

function demoGtin(index: number) {
  const base = `200${String(index).padStart(9, '0')}`
  const sum = [...base]
    .reverse()
    .reduce((total, digit, position) => total + Number(digit) * (position % 2 === 0 ? 3 : 1), 0)
  return `${base}${(10 - (sum % 10)) % 10}`
}

export function seedProducts(id: string, categories: string[]): Product[] {
  return categories.flatMap((category, group) => {
    const sample = productSamples[category]
    if (!sample) return []
    return sample.lines.flatMap((line, lineIndex) =>
      sample.sizes.map((size, variant) => {
        const number = (group + 1) * 100 + lineIndex * 10 + variant + 1
        return {
          id: `${id}-produto-${number}`,
          sku: `${String(group + 1).padStart(2, '0')}${String(lineIndex * 10 + variant + 1).padStart(4, '0')}`,
          ean: demoGtin(number + (id === 'aurora' ? 5000 : 0)),
          name: `${line} ${size}`,
          category,
          brand: sample.brand,
          supplier: `Distribuidora ${sample.brand}`,
          unit: 'un',
          dimensions:
            (lineIndex + variant) % 6 === 5
              ? null
              : { width: 58 + variant * 22, height: 115 + variant * 51, depth: 54 + variant * 21 },
          imageId: null,
          active: (lineIndex + variant) % 6 !== 5,
          updatedAt: new Date().toISOString(),
        }
      }),
    )
  })
}

export function seedFixtures(id: string): Fixture[] {
  const templates = [
    {
      name: 'Gôndola central',
      type: 'gondola',
      dimensions: { width: 1250, height: 1650, depth: 480 },
      shelfCount: 5,
    },
    {
      name: 'Gôndola de parede',
      type: 'gondola',
      dimensions: { width: 1000, height: 2100, depth: 520 },
      shelfCount: 6,
    },
    {
      name: 'Ponta promocional',
      type: 'endcap',
      dimensions: { width: 900, height: 1600, depth: 420 },
      shelfCount: 4,
    },
    {
      name: 'Refrigerador vertical',
      type: 'cooler',
      dimensions: { width: 1400, height: 2100, depth: 750 },
      shelfCount: 5,
    },
    {
      name: 'Ilha de congelados',
      type: 'freezer',
      dimensions: { width: 1800, height: 880, depth: 850 },
      shelfCount: 2,
    },
    {
      name: 'Expositor de balcão',
      type: 'display',
      dimensions: { width: 680, height: 1000, depth: 320 },
      shelfCount: 3,
    },
  ] as const
  return templates.map((fixture, index) => ({
    ...fixture,
    id: `${id}-equipamento-${index + 1}`,
    code: `EQ-${String(index + 1).padStart(3, '0')}`,
    active: true,
    updatedAt: new Date().toISOString(),
  }))
}

export function seedAssignments(
  stores: Store[],
  products: Product[],
  fixtures: Fixture[],
  categories: string[],
) {
  return {
    assortment: stores.flatMap((store, storeIndex) =>
      products
        .filter((_, index) => (index + storeIndex) % 4 !== 0)
        .map((product, index) => ({
          storeId: store.id,
          productId: product.id,
          stock: (index * 17 + storeIndex * 13) % 180,
          price: 2.99 + ((index * 73) % 5700) / 100,
          active: (index + storeIndex) % 11 !== 0,
        })),
    ),
    fixtureAssignments: stores.flatMap((store, storeIndex) =>
      fixtures
        .filter((_, index) => (index + storeIndex) % 5 !== 0)
        .map((fixture, index) => ({
          id: `${store.id}-eq-${index + 1}`,
          storeId: store.id,
          fixtureId: fixture.id,
          aisle: `Corredor ${index + 1}`,
          position: `P-${String(index + 1).padStart(2, '0')}`,
          active: true,
          revision: 1,
          category: categories[(storeIndex + index) % categories.length],
        })),
    ),
  }
}

export function storeAssortment(tenant: DemoTenant, storeId: string): AssortmentItem[] {
  const products = new Map(tenant.products.map((product) => [product.id, product]))
  return tenant.assortment
    .filter((item) => item.storeId === storeId)
    .flatMap((item) => {
      const product = products.get(item.productId)
      return product ? [projectAssortmentItem(item, product)] : []
    })
}

export function projectAssortmentItem(
  item: DemoTenant['assortment'][number],
  product: Product,
): AssortmentItem {
  return {
    productId: product.id,
    sku: product.sku,
    name: product.name,
    category: product.category,
    unit: product.unit,
    stock: item.stock,
    price: item.price,
    active: item.active && product.active,
  }
}

export function storeFixtures(tenant: DemoTenant, storeId: string): StoreFixture[] {
  const fixtures = new Map(tenant.fixtures.map((item) => [item.id, item]))
  return tenant.fixtureAssignments
    .filter((item) => item.storeId === storeId)
    .flatMap((item) => {
      const fixture = fixtures.get(item.fixtureId)
      return fixture ? [projectStoreFixture(fixture, item)] : []
    })
}

export function projectStoreFixture(
  fixture: Fixture,
  item: DemoTenant['fixtureAssignments'][number],
): StoreFixture {
  return {
    ...fixture,
    assignmentId: item.id,
    assignmentActive: item.active,
    assignmentRevision: item.revision,
    modelActive: fixture.active,
    active: fixture.active && item.active,
    aisle: item.aisle,
    position: item.position,
    category: item.category,
  }
}

export function storeExecutions(tenant: DemoTenant, storeId: string): StoreExecution[] {
  return tenant.publications
    .filter(
      (publication) => publication.storeIds.includes(storeId) && publication.status !== 'scheduled',
    )
    .map((publication, index) => {
      const executionRate =
        publication.executionRate === 100 ? 100 : index % 3 === 0 ? 0 : publication.executionRate
      return {
        id: `${publication.id}-${storeId}`,
        publicationId: publication.id,
        planogramId: publication.planogramId,
        planogram: publication.planogram,
        status: executionRate === 100 ? 'done' : executionRate === 0 ? 'pending' : 'in_progress',
        dueAt: publication.dueAt,
        executionRate,
        completedAt: executionRate === 100 ? publication.publishedAt : null,
      }
    })
}

export function storeIndicators(tenant: DemoTenant, storeId: string): StoreIndicators {
  const executions = storeExecutions(tenant, storeId)
  const completedExecutions = executions.filter((item) => item.status === 'done').length
  return {
    updatedAt: new Date().toISOString(),
    activeSkus: storeAssortment(tenant, storeId).filter((item) => item.active).length,
    fixtures: storeFixtures(tenant, storeId).filter((item) => item.active).length,
    linkedPlanograms: tenant.planograms.filter((item) => item.storeIds.includes(storeId)).length,
    publications: tenant.publications.filter((item) => item.storeIds.includes(storeId)).length,
    pendingExecutions: executions.length - completedExecutions,
    completedExecutions,
    executionRate: executions.length ? (completedExecutions / executions.length) * 100 : null,
  }
}
