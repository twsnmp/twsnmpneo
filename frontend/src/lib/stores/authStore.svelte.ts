import { get } from 'svelte/store';
import { _ } from 'svelte-i18n';
import type { UserEnt } from '../api';

class AuthStore {
  user = $state<UserEnt | null>(null);

  isAdmin = $derived(this.user?.role === 'admin');
  isReadonly = $derived(this.user?.role === 'readonly');
  canEdit = $derived(this.user?.role === 'admin' || this.user?.role === 'user');

  setUser = (u: UserEnt | null) => {
    this.user = u;
  };
}

export const authStore = new AuthStore();

export function getRoleBadgeLabel(role?: string): string {
  if (role === 'user') return 'operator';
  return role || '';
}

export function formatPermissionError(err: unknown): string {
  const msg = err instanceof Error ? err.message : String(err || '');
  const lower = msg.toLowerCase();
  const t = get(_);
  if (lower.includes('read-only user cannot perform write operations') || lower.includes('read-only user')) {
    return t('auth.errReadonlyForbidden') || msg;
  }
  if (lower.includes('only administrator can change roles')) {
    return t('auth.errForbiddenChangeRole') || msg;
  }
  if (lower.includes('cannot modify other users')) {
    return t('auth.errForbiddenModifyOther') || msg;
  }
  if (lower.includes('admin privilege required to create users')) {
    return t('auth.errAdminRequiredCreate') || msg;
  }
  if (lower.includes('admin privilege required to delete users')) {
    return t('auth.errAdminRequiredDelete') || msg;
  }
  if (lower.includes('admin role required') || lower.includes('admin privilege required')) {
    return t('auth.errAdminRequired') || msg;
  }
  return msg;
}
