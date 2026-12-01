import type { ReactNode } from 'react';
import { Link, Navigate, Outlet, Route, Routes } from 'react-router-dom';
import { useSessionProfileSync } from './features/auth/useAuth';
import { LoginPage } from './features/auth/LoginPage';
import { AccessDeniedPage } from './features/auth/AccessDeniedPage';
import { AccountPage } from './features/auth/AccountPage';
import { BackOfficeLayout } from './layouts/BackOfficeLayout';
import { PortalLayout } from './layouts/PortalLayout';
import { RequireAuth, RequirePermission } from './routes/guards';
import { CandidatesPage } from './features/candidates/CandidatesPage';
import { CandidateFormPage } from './features/candidates/CandidateFormPage';
import { CandidateDetailPage } from './features/candidates/CandidateDetailPage';
import { QuestionsPage } from './features/questions/QuestionsPage';
import { QuestionEditorPage } from './features/questions/QuestionEditorPage';
import { QuestionDetailPage } from './features/questions/QuestionDetailPage';
import { GroupsPage } from './features/groups/GroupsPage';
import { GroupCreatePage } from './features/groups/GroupCreatePage';
import { GroupDetailPage } from './features/groups/GroupDetailPage';
import { UsersPage } from './features/users/UsersPage';
import { DivisionsPage } from './features/divisions/DivisionsPage';
import { CategoriesPage } from './features/categories/CategoriesPage';
import { AuditLogsPage } from './features/audit/AuditLogsPage';
import { AttemptDetailPage } from './features/attempts/AttemptDetailPage';
import { PortalDeviceGate } from './features/portal/PortalDeviceGate';
import { PortalSessionProvider } from './features/portal/PortalSession';
import { PortalDeniedPage } from './features/portal/PortalDeniedPage';
import { PortalExamsPage } from './features/portal/PortalExamsPage';
import { PortalRulesPage } from './features/portal/PortalRulesPage';
import { PortalExamPage } from './features/portal/PortalExamPage';
import { PortalSubmittedPage } from './features/portal/PortalSubmittedPage';

function AuthGate({ children }: { children: ReactNode }) {
  useSessionProfileSync();
  return <>{children}</>;
}

function NotFoundPage() {
  return (
    <div className="mx-auto max-w-lg space-y-3 py-16 text-center">
      <p className="text-xs font-semibold uppercase tracking-wide text-indigo-600">404</p>
      <h1 className="text-xl font-semibold text-slate-900">Halaman tidak ditemukan</h1>
      <p className="text-sm text-slate-600">
        Tautan yang Anda buka tidak dikenal atau sudah tidak tersedia.
      </p>
      <Link
        to="/candidates"
        className="inline-flex h-10 items-center rounded-lg bg-indigo-600 px-4 text-sm font-medium text-white hover:bg-indigo-700"
      >
        Kembali ke kandidat
      </Link>
    </div>
  );
}

export function App() {
  return (
    <Routes>
      <Route element={<AuthGate><Outlet /></AuthGate>}>
        <Route path="/login" element={<LoginPage />} />
        <Route path="/access-denied" element={<AccessDeniedPage />} />

        <Route
          path="/"
          element={
            <RequireAuth>
              <BackOfficeLayout />
            </RequireAuth>
          }
        >
          <Route index element={<Navigate to="/candidates" replace />} />
          <Route
            path="candidates"
            element={
              <RequirePermission permission="candidates.read">
                <CandidatesPage />
              </RequirePermission>
            }
          />
          <Route
            path="candidates/new"
            element={
              <RequirePermission permission="candidates.write">
                <CandidateFormPage />
              </RequirePermission>
            }
          />
          <Route
            path="candidates/:id"
            element={
              <RequirePermission permission="candidates.read">
                <CandidateDetailPage />
              </RequirePermission>
            }
          />
          <Route
            path="candidates/:id/edit"
            element={
              <RequirePermission permission="candidates.write">
                <CandidateFormPage />
              </RequirePermission>
            }
          />
          <Route
            path="questions"
            element={
              <RequirePermission permission="questions.read">
                <QuestionsPage />
              </RequirePermission>
            }
          />
          <Route
            path="questions/new"
            element={
              <RequirePermission permission="questions.write">
                <QuestionEditorPage />
              </RequirePermission>
            }
          />
          <Route
            path="questions/:id"
            element={
              <RequirePermission permission="questions.read">
                <QuestionDetailPage />
              </RequirePermission>
            }
          />
          <Route
            path="questions/:id/edit"
            element={
              <RequirePermission permission="questions.write">
                <QuestionEditorPage />
              </RequirePermission>
            }
          />
          <Route
            path="groups"
            element={
              <RequirePermission permission="groups.read">
                <GroupsPage />
              </RequirePermission>
            }
          />
          <Route
            path="groups/new"
            element={
              <RequirePermission permission="groups.write">
                <GroupCreatePage />
              </RequirePermission>
            }
          />
          <Route
            path="groups/:id"
            element={
              <RequirePermission permission="groups.read">
                <GroupDetailPage />
              </RequirePermission>
            }
          />
          <Route
            path="groups/:id/:tab"
            element={
              <RequirePermission permission="groups.read">
                <GroupDetailPage />
              </RequirePermission>
            }
          />
          <Route
            path="attempts/:attemptId"
            element={
              <RequirePermission permission="attempts.read">
                <AttemptDetailPage />
              </RequirePermission>
            }
          />
          <Route
            path="users"
            element={
              <RequirePermission permission="users.manage">
                <UsersPage />
              </RequirePermission>
            }
          />
          <Route
            path="divisions"
            element={
              <RequirePermission permission="divisions.read">
                <DivisionsPage />
              </RequirePermission>
            }
          />
          <Route
            path="categories"
            element={
              <RequirePermission permission="groups.read">
                <CategoriesPage />
              </RequirePermission>
            }
          />
          <Route
            path="audit-logs"
            element={
              <RequirePermission permission="audit.read">
                <AuditLogsPage />
              </RequirePermission>
            }
          />
          <Route path="account" element={<AccountPage />} />
          <Route path="*" element={<NotFoundPage />} />
        </Route>
      </Route>

        <Route path="/portal/denied" element={<PortalDeniedPage />} />
        <Route
          path="/portal"
          element={
            <PortalDeviceGate>
              <PortalSessionProvider>
                <PortalLayout />
              </PortalSessionProvider>
            </PortalDeviceGate>
          }
        >
          <Route index element={<PortalExamsPage />} />
          <Route path="exams/:groupId/rules" element={<PortalRulesPage />} />
          <Route path="attempts/:attemptId" element={<PortalExamPage />} />
          <Route path="submitted" element={<PortalSubmittedPage />} />
        </Route>

        <Route path="*" element={<NotFoundPage />} />
      </Routes>
  );
}
