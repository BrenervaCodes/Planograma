import { Link, NavLink, Navigate, Outlet, Route, Routes } from "react-router-dom";
import { Grid3X3, LogOut, Monitor, Package, Store, Users as UsersIcon } from "lucide-react";
import { ToastProvider } from "@/components/ui/use-toast";
import { AuthProvider, useAuth } from "@/auth/AuthContext";
import RequireAuth from "@/auth/RequireAuth";
import Login from "@/pages/Login";
import Register from "@/pages/Register";
import Users from "@/pages/Users";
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
  // adminOnly e **conveniencia de UI**: o backend recusa com 403 de qualquer forma.
  { to: "/users", label: "Usuarios", icon: UsersIcon, adminOnly: true },
];

export default function App() {
  return (
    <ToastProvider>
      <AuthProvider>
        <Routes>
          {/* Login e registro ficam fora do shell: sem sidebar nem topbar, porque
              quem esta aqui ainda nao tem sessao para navegar. */}
          <Route path="/login" element={<Login />} />
          <Route path="/register" element={<Register />} />

          <Route element={<RequireAuth />}>
            <Route element={<Shell />}>
              <Route path="/" element={<Navigate to="/planograms" replace />} />
              <Route path="/stores" element={<Stores />} />
              <Route path="/equipment" element={<EquipmentPage />} />
              <Route path="/products" element={<Products />} />
              <Route path="/planograms" element={<Planograms />} />
              <Route path="/planogram-editor/:id" element={<PlanogramEditor />} />
              <Route path="/users" element={<Users />} />
              <Route path="*" element={<Navigate to="/planograms" replace />} />
            </Route>
          </Route>
        </Routes>
      </AuthProvider>
    </ToastProvider>
  );
}

/** Shell autenticado: sidebar no desktop, topbar no mobile. */
function Shell() {
  const { user, isAdmin } = useAuth();
  const items = nav.filter((item) => !item.adminOnly || isAdmin);

  return (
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
          {items.map((item) => (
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

        {/* mt-auto empurra para o rodape da sidebar. */}
        <div className="mt-auto border-t border-gray-200 p-3">
          <AccountBox user={user} />
        </div>
      </aside>

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="flex h-14 items-center gap-2 border-b border-gray-200 bg-white px-3 lg:hidden">
          <div className="flex flex-1 items-center gap-2 overflow-x-auto">
            {items.map((item) => (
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
          </div>
          <SignOutButton compact />
        </header>

        <main className="min-h-0 flex-1 overflow-auto">
          <Outlet />
        </main>
      </div>
    </div>
  );
}

/** Nome, e-mail, role e o botao de sair, no rodape da sidebar. */
function AccountBox({ user }) {
  if (!user) return null;

  return (
    <div className="space-y-2">
      <div className="px-2">
        <p className="truncate text-sm font-medium text-gray-950" title={user.name}>
          {user.name}
        </p>
        <p className="truncate text-xs text-gray-500" title={user.email}>
          {user.email}
        </p>
        <p className="mt-1 inline-block rounded bg-gray-100 px-1.5 py-0.5 text-xs text-gray-600">
          {user.role}
        </p>
      </div>
      <SignOutButton />
    </div>
  );
}

function SignOutButton({ compact = false }) {
  const { signOut } = useAuth();

  if (compact) {
    return (
      <button
        type="button"
        onClick={() => void signOut()}
        aria-label="Sair"
        title="Sair"
        className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg text-gray-500 hover:bg-gray-100 hover:text-gray-950"
      >
        <LogOut className="h-4 w-4" />
      </button>
    );
  }

  return (
    <button
      type="button"
      onClick={() => void signOut()}
      className="flex w-full items-center gap-3 rounded-lg px-3 py-2 text-sm font-medium text-gray-600 transition hover:bg-gray-100 hover:text-gray-950"
    >
      <LogOut className="h-4 w-4" />
      Sair
    </button>
  );
}
