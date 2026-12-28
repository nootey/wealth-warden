export interface User {
  id?: number;
  display_name: string;
  email: string;
  email_confirmed?: Date | null;
  role_id?: number;
  role?: Role;
  has_completed_setup: boolean;
  features?: string[];
  deleted_at?: Date | null;
}

export interface UserLookup {
  id: number;
  email: string;
}

export interface Invitation {
  id?: number;
  email: string;
  role_id?: number;
  role?: Role;
  created_at?: Date;
}

export interface Role {
  id?: number;
  name: string;
  description?: string | null;
  is_default: boolean;
  permissions?: Permission[];
}

export interface Permission {
  id: number;
  name: string;
  description: string | null;
}
