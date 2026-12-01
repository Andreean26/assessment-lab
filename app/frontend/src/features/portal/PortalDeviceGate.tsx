import { useEffect, useState, type ReactNode } from 'react';
import { APP_NAME } from '../../lib/env';

function supportsDesktop(): boolean {
  if (typeof window === 'undefined') return true;
  const finePointer = window.matchMedia('(pointer: fine)').matches;
  const wideEnough = window.innerWidth >= 1024;
  return finePointer && wideEnough;
}

export function PortalDeviceGate({ children }: { children: ReactNode }) {
  const [supported, setSupported] = useState(supportsDesktop);

  useEffect(() => {
    const update = () => setSupported(supportsDesktop());
    window.addEventListener('resize', update);
    const media = window.matchMedia('(pointer: fine)');
    media.addEventListener('change', update);
    return () => {
      window.removeEventListener('resize', update);
      media.removeEventListener('change', update);
    };
  }, []);

  if (supported) return <>{children}</>;

  return (
    <div className="flex min-h-screen items-center justify-center bg-slate-950 px-6 py-12">
      <div className="w-full max-w-md space-y-4 rounded-2xl border border-slate-800 bg-slate-900 p-8 text-center text-slate-100">
        <span className="mx-auto flex h-12 w-12 items-center justify-center rounded-xl bg-indigo-600 text-lg font-bold">
          A
        </span>
        <h1 className="text-lg font-semibold">Gunakan laptop atau komputer</h1>
        <p className="text-sm leading-relaxed text-slate-300">
          Portal ujian {APP_NAME} hanya dapat dikerjakan di laptop atau komputer desktop dengan
          lebar layar minimal 1024 px dan pointer presisi (mouse/trackpad). Layar ponsel atau tablet
          tidak didukung agar pengalaman ujian setara untuk semua kandidat.
        </p>
        <p className="text-xs text-slate-500">
          Buka kembali tautan ini dari laptop Anda. Sesi ujian yang sedang berjalan tidak hilang; Anda
          dapat melanjutkannya dari perangkat desktop.
        </p>
      </div>
    </div>
  );
}
