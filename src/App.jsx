import { Link, NavLink, Navigate, Route, Routes } from "react-router-dom";
import { Grid3X3, Monitor, Package, Store } from "lucide-react";
import { ToastProvider } from "@/components/ui/use-toast";
import Stores from "@/pages/Stores";
import EquipmentPage from "@/pages/Equipment";
import Products from "@/pages/Products";
import Planograms from "@/pages/Planograms";
import PlanogramEditor from "@/pages/PlanogramEditor";

const nav = [
  { to: "/stores", label: "Lojas", icon: Store },
  { to: "/equipment", label: "Equipamentos", icon: Monitor },
  { to: "/products", label: "Produtos", icon: Package },
  { to: "/planograms", label: "Planogramas", icon: Grid3X3 },
];

export default function App() {
  return (
    <ToastProvider>
      <div className="flex min-h-screen bg-gray-50 text-gray-950">
        <aside className="hidden w-64 border-r border-gray-200 bg-white lg:flex lg:flex-col">
          <Link to="/planograms" className="border-b border-gray-200 px-5 py-5">
            <div className="flex items-center gap-3">
              <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-blue-600 text-white">
                <Grid3X3 className="h-5 w-5" />
              </div>
              <div>
                <p className="text-sm font-bold">Planograma</p>
                <p className="text-xs text-gray-500">Editor local</p>
              </div>
            </div>
          </Link>
          <nav className="space-y-1 p-3">
            {nav.map((item) => (
              <NavLink
                key={item.to}
                to={item.to}
                className={({ isActive }) =>
                  `flex items-center gap-3 rounded-lg px-3 py-2.5 text-sm font-medium transition ${
                    isActive ? "bg-blue-50 text-blue-700" : "text-gray-600 hover:bg-gray-100 hover:text-gray-950"
                  }`
                }
              >
                <item.icon className="h-4 w-4" />
                {item.label}
              </NavLink>
            ))}
          </nav>
        </aside>
        <div className="flex min-w-0 flex-1 flex-col">
          <header className="flex h-14 items-center gap-2 overflow-x-auto border-b border-gray-200 bg-white px-3 lg:hidden">
            {nav.map((item) => (
              <NavLink
                key={item.to}
                to={item.to}
                className={({ isActive }) =>
                  `flex shrink-0 items-center gap-2 rounded-lg px-3 py-2 text-xs font-medium ${
                    isActive ? "bg-blue-50 text-blue-700" : "text-gray-600"
                  }`
                }
              >
                <item.icon className="h-4 w-4" />
                {item.label}
              </NavLink>
            ))}
          </header>
          <main className="min-h-0 flex-1 overflow-auto">
            <Routes>
              <Route path="/" element={<Navigate to="/planograms" replace />} />
              <Route path="/stores" element={<Stores />} />
              <Route path="/equipment" element={<EquipmentPage />} />
              <Route path="/products" element={<Products />} />
              <Route path="/planograms" element={<Planograms />} />
              <Route path="/planogram-editor/:id" element={<PlanogramEditor />} />
            </Routes>
          </main>
        </div>
      </div>
    </ToastProvider>
  );
}
