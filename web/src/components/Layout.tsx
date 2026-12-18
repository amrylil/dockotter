import { useEffect, useState } from 'react';
import { Link, NavLink, Outlet, useLocation, useNavigate, useParams } from 'react-router-dom';
import {
  Activity,
  Box,
  ChevronRight,
  FileText,
  KeyRound,
  LayoutDashboard,
  LogOut,
  Menu,
  Plus,
  Server,
  Settings,
  Terminal,
  X,
} from 'lucide-react';
import { api } from '../lib/api';
import type { HealthInfo, User } from '../lib/types';

interface LayoutProps {
  user: User;
  onLogout: () => void;
}

export function Layout({ user, onLogout }: LayoutProps) {
  const [health, setHealth] = useState<HealthInfo | null>(null);
  const [mobileOpen, setMobileOpen] = useState(false);
  const { id: projectId } = useParams<{ id: string }>();
  const location = useLocation();
  const navigate = useNavigate();

  useEffect(() => {
    let active = true;
    api
      .getHealth()
      .then((h) => {
        if (active) setHealth(h);
      })
      .catch(() => {
        if (active) setHealth(null);
      });
    return () => {
      active = false;
    };
  }, [location.pathname]);

  useEffect(() => {
    setMobileOpen(false);
  }, [location.pathname]);

  const handleLogout = async () => {
    try {
      await api.logout();
    } finally {
      onLogout();
      navigate('/login');
    }
  };

  const navItemClass = ({ isActive }: { isActive: boolean }) =>
    `flex items-center gap-2.5 rounded-lg px-3 py-2 text-sm font-medium transition-colors ${
      isActive
        ? 'bg-sky-500/15 text-sky-300 border border-sky-500/30'
        : 'text-slate-400 hover:bg-slate-800/70 hover:text-slate-100 border border-transparent'
    }`;

  const sidebarContent = (
    <div className="flex h-full flex-col justify-between bg-[#0d1320] border-r border-slate-800/90">
      <div>
        <div className="flex items-center justify-between px-4 py-4 border-b border-slate-800/80">
          <Link to="/" className="flex items-center gap-2.5">
            <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-sky-500/15 border border-sky-500/30 text-sky-400">
              <Box className="h-4 w-4" />
            </div>
            <div>
              <div className="text-sm font-semibold tracking-tight text-slate-100">DockPilot</div>
              <div className="text-[11px] text-slate-400">Self-Hosted PaaS</div>
            </div>
          </Link>
          <button
            type="button"
            onClick={() => setMobileOpen(false)}
            className="rounded-md p-1 text-slate-400 hover:text-slate-100 lg:hidden"
            aria-label="Close sidebar"
          >
            <X className="h-5 w-5" />
          </button>
        </div>

        <nav className="space-y-1 p-3">
          <NavLink to="/" end className={navItemClass}>
            <LayoutDashboard className="h-4 w-4" />
            Overview
          </NavLink>
          <NavLink to="/projects/new" className={navItemClass}>
            <Plus className="h-4 w-4" />
            New Project
          </NavLink>
          <NavLink to="/nodes" className={navItemClass}>
            <Server className="h-4 w-4" />
            Nodes
          </NavLink>

          {projectId && (
            <div className="pt-4 mt-4 border-t border-slate-800/80 space-y-1">
              <div className="px-3 pb-1 text-[11px] font-semibold uppercase tracking-wider text-slate-500">
                Project #{projectId}
              </div>
              <NavLink to={`/projects/${projectId}`} end className={navItemClass}>
                <ChevronRight className="h-4 w-4" />
                Detail &amp; Deploys
              </NavLink>
              <NavLink to={`/projects/${projectId}/logs`} className={navItemClass}>
                <Terminal className="h-4 w-4" />
                Unified Logs
              </NavLink>
              <NavLink to={`/projects/${projectId}/env`} className={navItemClass}>
                <KeyRound className="h-4 w-4" />
                Env Vault
              </NavLink>
              <NavLink to={`/projects/${projectId}/settings`} className={navItemClass}>
                <Settings className="h-4 w-4" />
                Settings
              </NavLink>
            </div>
          )}
        </nav>
      </div>

      <div className="p-3 border-t border-slate-800/80 space-y-3">
        <div className="rounded-lg bg-slate-900/80 border border-slate-800 px-3 py-2.5 text-xs space-y-1">
          <div className="flex items-center justify-between">
            <span className="inline-flex items-center gap-1.5 text-slate-300 font-medium">
              <Activity className="h-3.5 w-3.5 text-emerald-400" />
              Host {health?.status === 'ok' ? 'Online' : 'Checking'}
            </span>
            <span className="font-mono text-[11px] text-sky-400">{health?.version ?? 'dev'}</span>
          </div>
          {health?.commit && health.commit !== 'none' && (
            <div className="font-mono text-[10px] text-slate-500">
              commit {health.commit}
            </div>
          )}
        </div>

        <div className="flex items-center justify-between px-1">
          <div className="flex items-center gap-2 min-w-0">
            <div className="flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-slate-800 text-xs font-semibold text-slate-200 uppercase">
              {user.username.slice(0, 1)}
            </div>
            <div className="min-w-0">
              <div className="truncate text-xs font-medium text-slate-200">{user.username}</div>
              <div className="text-[10px] text-slate-500 uppercase">{user.role}</div>
            </div>
          </div>
          <button
            type="button"
            onClick={handleLogout}
            title="Logout"
            className="rounded-md p-1.5 text-slate-400 hover:bg-slate-800 hover:text-rose-300 transition-colors"
          >
            <LogOut className="h-4 w-4" />
          </button>
        </div>
      </div>
    </div>
  );

  return (
    <div className="min-h-screen flex bg-[#090d16] text-slate-100">
      {/* Desktop sidebar */}
      <aside className="hidden lg:block w-64 shrink-0 sticky top-0 h-screen">{sidebarContent}</aside>

      {/* Mobile drawer */}
      {mobileOpen && (
        <div className="fixed inset-0 z-50 flex lg:hidden">
          <div className="fixed inset-0 bg-black/60 backdrop-blur-xs" onClick={() => setMobileOpen(false)} />
          <aside className="relative z-10 w-64 h-full">{sidebarContent}</aside>
        </div>
      )}

      <div className="flex-1 flex flex-col min-w-0">
        <header className="lg:hidden flex items-center justify-between px-4 py-3 border-b border-slate-800 bg-[#0d1320]">
          <button
            type="button"
            onClick={() => setMobileOpen(true)}
            className="rounded-md p-1.5 text-slate-300 hover:bg-slate-800"
            aria-label="Open menu"
          >
            <Menu className="h-5 w-5" />
          </button>
          <span className="inline-flex items-center gap-1.5 text-sm font-semibold">
            <FileText className="h-4 w-4 text-sky-400" />
            DockPilot
          </span>
          <span className="font-mono text-xs text-sky-400">{health?.version ?? ''}</span>
        </header>

        <main className="flex-1 p-4 sm:p-6 lg:p-8 max-w-7xl w-full mx-auto">
          <Outlet />
        </main>
      </div>
    </div>
  );
}
